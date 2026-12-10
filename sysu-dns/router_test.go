package main

import (
	"os"
	"slices"
	"testing"
	"time"

	"github.com/miekg/dns"
)

// 在目标路由器直接测量 DNS 往返耗时，排除 SSH 和启动查询工具的时间。
func TestRouter(t *testing.T) {
	addr := os.Getenv("SYSU_DNS_TEST_ADDR")
	if addr == "" {
		t.Skip("set SYSU_DNS_TEST_ADDR to test the deployed instance")
	}
	client := dns.Client{Timeout: 6 * time.Second}
	for _, name := range []string{"www.edu.cn.", "qq.com.", "www.gov.cn.", "example.org."} {
		q := new(dns.Msg).SetQuestion(name, dns.TypeA)
		r, cold, err := client.Exchange(q, addr)
		if err != nil || r.Rcode != dns.RcodeSuccess || len(r.Answer) == 0 {
			t.Fatalf("%s: %v %v", name, r, err)
		}
		samples := make([]time.Duration, 100)
		for i := range samples {
			q.Id = dns.Id()
			q.Question[0].Qtype = []uint16{dns.TypeA, dns.TypeAAAA}[i%2]
			r, samples[i], err = client.Exchange(q, addr)
			if err != nil || r.Rcode != dns.RcodeSuccess {
				t.Fatalf("warm %s: %v %v", name, r, err)
			}
		}
		slices.Sort(samples)
		t.Logf("%s first=%v warm p50=%v p95=%v", name, cold, samples[49], samples[94])
	}
	client.Net = "tcp"
	if r, _, err := client.Exchange(new(dns.Msg).SetQuestion("www.edu.cn.", dns.TypeAAAA), addr); err != nil || r.Rcode != dns.RcodeSuccess {
		t.Fatalf("TCP: %v %v", r, err)
	}
}
