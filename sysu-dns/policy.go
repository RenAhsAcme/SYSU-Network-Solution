package main

import (
	"bytes"
	"context"
	"fmt"
	"hash/maphash"
	"net/netip"
	"slices"
	"strings"
	"time"

	"github.com/IrineSistiana/mosdns/v5/coremain"
	"github.com/IrineSistiana/mosdns/v5/pkg/cache"
	"github.com/IrineSistiana/mosdns/v5/pkg/dnsutils"
	"github.com/IrineSistiana/mosdns/v5/pkg/matcher/domain"
	"github.com/IrineSistiana/mosdns/v5/pkg/matcher/netlist"
	qc "github.com/IrineSistiana/mosdns/v5/pkg/query_context"
	"github.com/IrineSistiana/mosdns/v5/plugin/data_provider/domain_set"
	"github.com/IrineSistiana/mosdns/v5/plugin/data_provider/ip_set"
	"github.com/IrineSistiana/mosdns/v5/plugin/executable/sequence"
	"github.com/go-chi/chi/v5"
	"github.com/miekg/dns"
	"github.com/prometheus/client_golang/prometheus"
	"golang.org/x/sync/singleflight"
)

type options struct {
	Rules              string
	Speculate, Routing bool
}
type key string

var seed = maphash.MakeSeed()

func (k key) Sum() uint64 { return maphash.String(seed, string(k)) }

type decision struct {
	a, aaaa *dns.Msg
	source  sequence.Executable
	expires time.Time
	proxy   bool
}
type policy struct {
	campus, domestic, overseas sequence.Executable
	prefixes                   *netlist.List
	company, cn, foreign       *domain.MixMatcher[struct{}]
	entries                    *cache.Cache[key, *decision]
	pending                    singleflight.Group
	opts                       options
	rounds                     *prometheus.CounterVec
}

func init() {
	coremain.RegNewPluginFunc("sysu_policy", newPolicy, func() any { return new(options) })
}
func newPolicy(bp *coremain.BP, raw any) (any, error) {
	p := &policy{opts: *raw.(*options), prefixes: netlist.NewList()}
	for tag, dst := range map[string]*sequence.Executable{"campus": &p.campus, "domestic": &p.domestic, "overseas": &p.overseas} {
		exec, ok := bp.M().GetPlugin(tag).(sequence.Executable)
		if !ok {
			return nil, fmt.Errorf("missing upstream %s", tag)
		}
		*dst = exec
	}
	dir := p.opts.Rules + "/"
	if err := ip_set.LoadFromFile(dir+"peers6", p.prefixes); err != nil {
		return nil, err
	}
	p.prefixes.Sort()
	for name, dst := range map[string]**domain.MixMatcher[struct{}]{"company": &p.company, "domestic": &p.cn, "overseas": &p.foreign} {
		*dst = domain.NewDomainMixMatcher()
		if err := domain_set.LoadFile(dir+name, *dst); err != nil {
			return nil, err
		}
	}
	p.rounds = prometheus.NewCounterVec(prometheus.CounterOpts{Name: "sysu_dns_decisions_total", Help: "Completed DNS decisions by selected policy."}, []string{"policy"})
	if err := bp.M().GetMetricsReg().Register(p.rounds); err != nil {
		return nil, err
	}
	p.entries = cache.New[key, *decision](cache.Opts{Size: 8192})
	if p.opts.Routing {
		api := chi.NewRouter()
		api.Post("/restore", p.restoreRoutes)
		bp.RegAPI(api)
	}
	return p, nil
}
func (p *policy) Close() error { return p.entries.Close() }

type result struct {
	msg *dns.Msg
	err error
}

type lookup struct {
	name string
	cd   bool
}

func (l lookup) query(ctx context.Context, upstream sequence.Executable, typ uint16) result {
	name := l.name
	q := qc.NewContext(new(dns.Msg).SetQuestion(name, typ))
	q.Q().CheckingDisabled = l.cd
	if err := upstream.Exec(ctx, q); err != nil {
		return result{err: err}
	}
	r := q.R()
	if r == nil || r.Truncated || len(r.Question) != 1 || !strings.EqualFold(r.Question[0].Name, name) || r.Question[0].Qtype != typ || r.Question[0].Qclass != dns.ClassINET || (r.Rcode != dns.RcodeSuccess && r.Rcode != dns.RcodeNameError) {
		return result{err: fmt.Errorf("invalid upstream answer for %s %d", name, typ)}
	}
	return result{msg: r}
}
func (l lookup) start(ctx context.Context, up sequence.Executable, typ uint16) <-chan result {
	ch := make(chan result, 1)
	go func() { ch <- l.query(ctx, up, typ) }()
	return ch
}
func ttl(r *dns.Msg) uint32 {
	t := dnsutils.GetMinimalTTL(r)
	for _, rr := range r.Ns {
		if soa, ok := rr.(*dns.SOA); ok {
			t = min(t, soa.Minttl)
		}
	}
	return t
}

// 只接受从问题名称沿 CNAME 链可达的地址。
func answerName(r *dns.Msg) string {
	name := r.Question[0].Name
	for range len(r.Answer) + 1 {
		next := ""
		for _, rr := range r.Answer {
			if c, ok := rr.(*dns.CNAME); ok && strings.EqualFold(c.Hdr.Name, name) {
				next = c.Target
				break
			}
		}
		if next == "" {
			return name
		}
		name = next
	}
	return ""
}
func filterAddresses(r *dns.Msg, typ uint16, allow func(netip.Addr) bool) bool {
	end := answerName(r)
	hit := false
	r.Answer = slices.DeleteFunc(r.Answer, func(rr dns.RR) bool {
		var addr netip.Addr
		switch v := rr.(type) {
		case *dns.AAAA:
			addr, _ = netip.AddrFromSlice(v.AAAA)
		case *dns.A:
			addr, _ = netip.AddrFromSlice(v.A.To4())
		case *dns.CNAME:
			return false
		default:
			return true
		}
		keep := rr.Header().Rrtype == typ && strings.EqualFold(rr.Header().Name, end) && addr.IsValid() && (allow == nil || allow(addr))
		hit = hit || keep
		return !keep
	})
	r.AuthenticatedData = false
	r.Extra = nil
	return hit
}
func (p *policy) resolve(ctx context.Context, l lookup) (*decision, error) {
	name := l.name
	begin := time.Now()
	ac := l.start(ctx, p.campus, dns.TypeA)
	vc := l.start(ctx, p.campus, dns.TypeAAAA)
	source, label := p.overseas, "overseas"
	_, company := p.company.Match(name)
	_, cn := p.cn.Match(name)
	_, foreign := p.foreign.Match(name)
	if company {
		source, label = p.campus, "company"
	} else if cn && !foreign {
		source, label = p.domestic, "domestic"
	}
	var backup <-chan result
	if !company && p.opts.Speculate {
		backup = l.start(ctx, source, dns.TypeA)
	}
	v := <-vc
	if v.err != nil {
		return nil, v.err
	}
	lifetime := ttl(v.msg)
	hit := v.msg.Rcode == dns.RcodeSuccess && filterAddresses(v.msg, dns.TypeAAAA, p.prefixes.Match)
	if hit {
		source, label = p.campus, "cernet"
	} else {
		// 未命中时，AAAA 的存在性取决于最终上游的 A 应答。
		if !company {
			if backup == nil {
				backup = l.start(ctx, source, dns.TypeA)
			}
			ac = backup
		}
	}
	a := <-ac
	if a.err != nil {
		return nil, a.err
	}
	if hit && a.msg.Rcode != dns.RcodeSuccess {
		return nil, fmt.Errorf("contradictory campus A and AAAA answers")
	}
	lifetime = min(lifetime, ttl(a.msg), 300)
	filterAddresses(a.msg, dns.TypeA, nil)
	if !hit {
		v.msg = a.msg.Copy()
		v.msg.Question[0].Qtype = dns.TypeAAAA
		v.msg.Answer = slices.DeleteFunc(v.msg.Answer, func(rr dns.RR) bool { return rr.Header().Rrtype != dns.TypeCNAME })
		if len(v.msg.Ns) == 0 {
			soa := dnsutils.FakeSOA(name)
			soa.Hdr.Ttl = lifetime
			soa.Minttl = lifetime
			v.msg.Ns = []dns.RR{soa}
		}
	}
	d := &decision{a.msg, v.msg, source, begin.Add(time.Duration(lifetime) * time.Second), label == "overseas"}
	if p.opts.Routing {
		var batch bytes.Buffer
		d.routes(&batch)
		if err := publish(ctx, &batch); err != nil {
			return nil, err
		}
	}
	p.rounds.WithLabelValues(label).Inc()
	return d, nil
}
func (p *policy) Exec(ctx context.Context, q *qc.Context) error {
	question := q.QQuestion()
	if question.Qclass != dns.ClassINET || q.Q().Opcode != dns.OpcodeQuery || !q.Q().RecursionDesired {
		q.SetResponse(new(dns.Msg).SetRcode(q.Q(), dns.RcodeRefused))
		return nil
	}
	l := lookup{strings.ToLower(question.Name), q.Q().CheckingDisabled}
	name := key(l.name)
	if l.cd {
		name += "\x00"
	}
	d, _, ok := p.entries.Get(name)
	if !ok {
		ch := p.pending.DoChan(string(name), func() (any, error) {
			if d, _, ok := p.entries.Get(name); ok {
				return d, nil
			}
			shared, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			d, err := p.resolve(shared, l)
			if err == nil {
				p.entries.Store(name, d, d.expires)
			}
			return d, err
		})
		select {
		case <-ctx.Done():
			return ctx.Err()
		case v := <-ch:
			if v.Err != nil {
				return v.Err
			}
			d = v.Val.(*decision)
		}
	}
	var r *dns.Msg
	switch question.Qtype {
	case dns.TypeA:
		r = d.a.Copy()
	case dns.TypeAAAA:
		r = d.aaaa.Copy()
	case dns.TypeANY:
		r = dnsutils.GenEmptyReply(q.Q(), d.a.Rcode)
	default:
		if err := d.source.Exec(ctx, q); err != nil {
			return err
		}
		r = q.R()
		if r == nil {
			return fmt.Errorf("upstream returned no message")
		}
		// 保留 ALPN、端口等服务参数；地址由同一策略下的 A/AAAA 提供。
		r.Extra = nil
		if question.Qtype == dns.TypeHTTPS || question.Qtype == dns.TypeSVCB {
			r.Answer = slices.DeleteFunc(r.Answer, stripHints)
			r.AuthenticatedData = false
		}
	}
	r.Id = q.Q().Id
	r.Question = []dns.Question{question}
	r.CheckingDisabled = q.Q().CheckingDisabled
	dnsutils.ApplyMaximumTTL(r, uint32(max(0, time.Until(d.expires).Seconds())))
	q.SetResponse(r)
	return nil
}

func stripHints(rr dns.RR) bool {
	var svc *dns.SVCB
	switch record := rr.(type) {
	case *dns.HTTPS:
		svc = &record.SVCB
	case *dns.SVCB:
		svc = record
	case *dns.RRSIG:
		return record.TypeCovered == dns.TypeSVCB || record.TypeCovered == dns.TypeHTTPS
	default:
		return false
	}
	for _, item := range svc.Value {
		if keys, ok := item.(*dns.SVCBMandatory); ok && (slices.Contains(keys.Code, dns.SVCB_IPV4HINT) || slices.Contains(keys.Code, dns.SVCB_IPV6HINT)) {
			return true
		}
	}
	svc.Value = slices.DeleteFunc(svc.Value, func(k dns.SVCBKeyValue) bool { return k.Key() == dns.SVCB_IPV4HINT || k.Key() == dns.SVCB_IPV6HINT })
	return false
}
