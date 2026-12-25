package dns

import (
	"errors"
	"net"
	"net/netip"
	"testing"

	"github.com/miekg/dns"
)

func bootstrapReply(domain string, rcode int, ip string) *dns.Msg {
	msg := new(dns.Msg)
	msg.SetQuestion(dns.Fqdn(domain), dns.TypeA)
	msg.Response = true
	msg.Rcode = rcode
	if ip != "" {
		msg.Answer = []dns.RR{&dns.A{
			Hdr: dns.RR_Header{Name: dns.Fqdn(domain), Rrtype: dns.TypeA, Class: dns.ClassINET, Ttl: 60},
			A:   net.ParseIP(ip),
		}}
	}
	return msg
}

func TestResolveBootstrapSuppressesFallbackAfterAnySystemResponse(t *testing.T) {
	const systemAddr = "192.0.2.53:53"
	const fallbackAddr = "198.51.100.53:53"
	for _, tc := range []struct {
		name  string
		rcode int
		ip    string
	}{
		{"nxdomain", dns.RcodeNameError, ""},
		{"nodata", dns.RcodeSuccess, ""},
		{"servfail", dns.RcodeServerFailure, ""},
		{"refused", dns.RcodeRefused, ""},
		{"loopback", dns.RcodeSuccess, "127.0.0.1"},
		{"unspecified", dns.RcodeSuccess, "0.0.0.0"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			module := NewDnsModule(&DnsModuleConfig{
				Listener:             *DefaultDnsListenerConfig(),
				BootstrapDns:         []string{systemAddr},
				BootstrapFallbackDns: []string{fallbackAddr},
			})
			var queried []string
			module.bootstrapExchange = func(addr, domain string) (*dns.Msg, error) {
				queried = append(queried, addr)
				switch addr {
				case systemAddr:
					return bootstrapReply(domain, tc.rcode, tc.ip), nil
				case fallbackAddr:
					return bootstrapReply(domain, dns.RcodeSuccess, "203.0.113.9"), nil
				default:
					return nil, errors.New("unexpected bootstrap server")
				}
			}

			resolved := module.resolveBootstrap([]string{"node.example"})
			if _, ok := resolved["node.example"]; ok {
				t.Fatalf("resolved=%v despite an unusable system DNS response", resolved)
			}
			for _, addr := range queried {
				if addr == fallbackAddr {
					t.Fatalf("public fallback was queried after a system DNS response: %v", queried)
				}
			}
			if len(queried) == 0 || queried[0] != systemAddr {
				t.Fatalf("queried = %v, want system DNS first", queried)
			}
		})
	}
}

func TestResolveBootstrapSystemResponseResolvesWithoutFallback(t *testing.T) {
	const systemAddr = "192.0.2.53:53"
	const fallbackAddr = "198.51.100.53:53"
	module := NewDnsModule(&DnsModuleConfig{
		Listener:             *DefaultDnsListenerConfig(),
		BootstrapDns:         []string{systemAddr},
		BootstrapFallbackDns: []string{fallbackAddr},
	})
	module.bootstrapExchange = func(addr, domain string) (*dns.Msg, error) {
		if addr == fallbackAddr {
			t.Fatal("public fallback queried for a successful system answer")
		}
		return bootstrapReply(domain, dns.RcodeSuccess, "192.0.2.10"), nil
	}
	resolved := module.resolveBootstrap([]string{"node.example"})
	if got := resolved["node.example"]; got != "192.0.2.10" {
		t.Fatalf("resolved = %v, want 192.0.2.10", resolved)
	}
}

func TestResolveBootstrapFallsBackOnlyOnTransportFailure(t *testing.T) {
	const systemAddr = "192.0.2.53:53"
	const fallbackAddr = "198.51.100.53:53"
	module := NewDnsModule(&DnsModuleConfig{
		Listener:             *DefaultDnsListenerConfig(),
		BootstrapDns:         []string{systemAddr},
		BootstrapFallbackDns: []string{fallbackAddr},
	})
	queried := map[string]int{}
	module.bootstrapExchange = func(addr, domain string) (*dns.Msg, error) {
		queried[addr]++
		if addr == fallbackAddr {
			return bootstrapReply(domain, dns.RcodeSuccess, "203.0.113.9"), nil
		}
		return nil, errors.New("connection refused")
	}

	resolved := module.resolveBootstrap([]string{"node.example"})
	if got := resolved["node.example"]; got != "203.0.113.9" {
		t.Fatalf("resolved = %v, want the public fallback answer", resolved)
	}
	if queried[systemAddr] == 0 || queried[fallbackAddr] == 0 {
		t.Fatalf("queries = %v, want both system and fallback attempts", queried)
	}
}

func TestResolveBootstrapSystemModeNeverQueriesPublic(t *testing.T) {
	const systemAddr = "192.0.2.53:53"
	module := NewDnsModule(&DnsModuleConfig{
		Listener:     *DefaultDnsListenerConfig(),
		BootstrapDns: []string{systemAddr},
		// System mode: no fallback group.
	})
	system, fallback := module.collectBootstrapDns()
	if len(fallback) != 0 {
		t.Fatalf("empty fallback config produced %v", fallback)
	}
	allowed := make(map[string]bool, len(system))
	for _, ap := range system {
		allowed[ap.String()] = true
	}
	queried := map[string]int{}
	module.bootstrapExchange = func(addr, domain string) (*dns.Msg, error) {
		queried[addr]++
		return nil, errors.New("network unreachable")
	}

	resolved := module.resolveBootstrap([]string{"node.example"})
	if len(resolved) != 0 {
		t.Fatalf("resolved = %v, want no resolution", resolved)
	}
	if len(queried) == 0 {
		t.Fatal("system DNS servers were not tried")
	}
	for addr := range queried {
		if !allowed[addr] {
			t.Fatalf("system mode queried %s, outside the system bootstrap group %v", addr, allowed)
		}
	}
}

func TestCollectBootstrapDnsHasNoHardcodedPublicFallback(t *testing.T) {
	const configured = "192.0.2.53:53"
	module := NewDnsModule(&DnsModuleConfig{
		Listener:             *DefaultDnsListenerConfig(),
		BootstrapDns:         []string{configured},
		BootstrapFallbackDns: []string{"198.51.100.53:53", "198.51.100.54:53"},
	})
	system, fallback := module.collectBootstrapDns()

	live := make(map[netip.AddrPort]bool)
	for _, ap := range GetSystemDNS() {
		live[ap] = true
	}
	for _, ap := range system {
		if ap.String() == configured || live[ap] {
			continue
		}
		t.Fatalf("unexpected system bootstrap server %s; the core must not append a public list", ap)
	}
	if len(fallback) != 2 || fallback[0].String() != "198.51.100.53:53" || fallback[1].String() != "198.51.100.54:53" {
		t.Fatalf("fallback = %v, want only the configured fallback group", fallback)
	}

	empty := NewDnsModule(&DnsModuleConfig{Listener: *DefaultDnsListenerConfig()})
	_, emptyFallback := empty.collectBootstrapDns()
	if len(emptyFallback) != 0 {
		t.Fatalf("empty config produced a hardcoded fallback group: %v", emptyFallback)
	}
}
