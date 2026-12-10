package main

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/netip"
	"os/exec"
	"time"

	"github.com/miekg/dns"
)

// 单个事务同时刷新所有地址的过期时间。
func (d *decision) routes(batch *bytes.Buffer) {
	ttl := max(1, int(time.Until(d.expires).Seconds()))
	for _, r := range []*dns.Msg{d.a, d.aaaa} {
		for _, rr := range r.Answer {
			var ip netip.Addr
			set := "sysu_direct4"
			switch v := rr.(type) {
			case *dns.A:
				ip, _ = netip.AddrFromSlice(v.A.To4())
				if d.proxy {
					set = "sysu_proxy4"
				}
			case *dns.AAAA:
				ip, _ = netip.AddrFromSlice(v.AAAA)
				set = "sysu_direct6"
			default:
				continue
			}
			fmt.Fprintf(batch, "destroy element inet fw4 %s { %s }\nadd element inet fw4 %s { %s timeout %ds }\n", set, ip, set, ip, ttl+1)
		}
	}
}
func publish(ctx context.Context, batch *bytes.Buffer) error {
	if batch.Len() == 0 {
		return nil
	}
	cmd := exec.CommandContext(ctx, "nft", "-f", "-")
	cmd.Stdin = batch
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("publish routing decision: %w: %s", err, out)
	}
	return nil
}

func (p *policy) restoreRoutes(w http.ResponseWriter, r *http.Request) {
	var batch bytes.Buffer
	_ = p.entries.Range(func(_ key, d *decision, expires time.Time) error {
		if time.Now().Before(expires) {
			d.routes(&batch)
		}
		return nil
	})
	if err := publish(r.Context(), &batch); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
