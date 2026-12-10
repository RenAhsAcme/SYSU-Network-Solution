package main

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/IrineSistiana/mosdns/v5/pkg/cache"
	"github.com/IrineSistiana/mosdns/v5/pkg/matcher/domain"
	"github.com/IrineSistiana/mosdns/v5/pkg/matcher/netlist"
	qc "github.com/IrineSistiana/mosdns/v5/pkg/query_context"
	"github.com/IrineSistiana/mosdns/v5/plugin/data_provider/ip_set"
	"github.com/miekg/dns"
	"github.com/prometheus/client_golang/prometheus"
)

type resolver struct {
	calls atomic.Int32
	a, v6 []string
	fail6 bool
}

func (s *resolver) Exec(_ context.Context, q *qc.Context) error {
	s.calls.Add(1)
	r := new(dns.Msg).SetReply(q.Q())
	rows := s.a
	if q.QQuestion().Qtype == dns.TypeAAAA {
		if s.fail6 {
			return errors.New("timeout")
		}
		rows = s.v6
	}
	for _, row := range rows {
		rr, err := dns.NewRR("test.example. 60 IN " + row)
		if err != nil {
			return err
		}
		r.Answer = append(r.Answer, rr)
	}
	if len(rows) == 0 {
		rr, _ := dns.NewRR("example. 45 IN SOA ns.example. admin.example. 1 2 3 4 30")
		r.Ns = []dns.RR{rr}
	}
	q.SetResponse(r)
	return nil
}
func fixture(t *testing.T) (*policy, *resolver, *resolver, *resolver) {
	c := &resolver{a: []string{"A 192.0.2.1"}, v6: []string{"AAAA 2001:db8::1", "AAAA 2001:db8:1::1"}}
	d, o := &resolver{a: []string{"A 192.0.2.2"}}, &resolver{a: []string{"A 192.0.2.3"}}
	p := &policy{campus: c, domestic: d, overseas: o, prefixes: netlist.NewList(), company: domain.NewDomainMixMatcher(), cn: domain.NewDomainMixMatcher(), foreign: domain.NewDomainMixMatcher(), entries: cache.New[key, *decision](cache.Opts{}), rounds: prometheus.NewCounterVec(prometheus.CounterOpts{Name: "test_decisions"}, []string{"policy"})}
	t.Cleanup(func() { p.Close() })
	if err := ip_set.LoadFromIPs([]string{"2001:db8::/64"}, p.prefixes); err != nil {
		t.Fatal(err)
	}
	p.prefixes.Sort()
	return p, c, d, o
}
func TestDecisions(t *testing.T) {
	for _, kind := range []string{"cernet", "company", "domestic", "overseas", "failure"} {
		t.Run(kind, func(t *testing.T) {
			p, c, d, o := fixture(t)
			if kind != "cernet" {
				c.v6 = nil
			}
			if kind == "company" || kind == "cernet" {
				p.company.Add("domain:test.example", struct{}{})
			}
			if kind == "domestic" {
				p.cn.Add("domain:test.example", struct{}{})
			}
			if kind == "failure" {
				c.fail6 = true
			}
			var wg sync.WaitGroup
			for i := 0; i < 12; i++ {
				wg.Add(1)
				go func(i int) {
					defer wg.Done()
					typ := uint16(dns.TypeA)
					if i%2 != 0 {
						typ = dns.TypeAAAA
					}
					q := qc.NewContext(new(dns.Msg).SetQuestion("TEST.example.", typ))
					err := p.Exec(context.Background(), q)
					if kind == "failure" {
						if err == nil {
							t.Error("failed probe accepted")
						}
						return
					}
					if err != nil {
						t.Error(err)
						return
					}
					r := q.R()
					if r.Id != q.Q().Id || r.Question[0] != q.QQuestion() {
						t.Error("lost request identity")
					}
					if typ == dns.TypeAAAA {
						if kind == "cernet" {
							if len(r.Answer) != 1 || r.Answer[0].(*dns.AAAA).AAAA.String() != "2001:db8::1" {
								t.Errorf("AAAA = %v", r.Answer)
							}
						} else if r.Rcode != dns.RcodeSuccess || len(r.Answer) != 0 {
							t.Error("expected NODATA")
						}
						return
					}
					expected := map[string]string{"cernet": "192.0.2.1", "company": "192.0.2.1", "domestic": "192.0.2.2", "overseas": "192.0.2.3"}[kind]
					if len(r.Answer) != 1 || r.Answer[0].(*dns.A).A.String() != expected {
						t.Errorf("A = %v", r.Answer)
					}
				}(i)
			}
			wg.Wait()
			if kind == "failure" {
				if p.entries.Len() != 0 {
					t.Error("cached failure")
				}
				return
			}
			// 校园 A 对非亲和回退不构成等待条件。
			for until := time.Now().Add(time.Second); c.calls.Load() < 2 && time.Now().Before(until); {
				time.Sleep(time.Millisecond)
			}
			if c.calls.Load() != 2 || d.calls.Load()+o.calls.Load() > 1 {
				t.Errorf("unexpected round count %d/%d/%d", c.calls.Load(), d.calls.Load(), o.calls.Load())
			}
		})
	}
}
func TestServiceHints(t *testing.T) {
	rr, _ := dns.NewRR(`test.example. 30 IN HTTPS 1 . alpn="h2" ipv6hint=2001:db8::1`)
	if stripHints(rr) || len(rr.(*dns.HTTPS).Value) != 1 {
		t.Fatal("lost service metadata or retained hint")
	}
	rr, _ = dns.NewRR("test.example. 30 IN SVCB 1 . mandatory=ipv4hint ipv4hint=192.0.2.1")
	if !stripHints(rr) {
		t.Fatal("invalid mandatory parameter retained")
	}
}
