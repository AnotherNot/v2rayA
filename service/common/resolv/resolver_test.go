package resolv

import (
	"context"
	"net"
	"os"
	"reflect"
	"slices"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/miekg/dns"
)

func serveDNS(t *testing.T, answer string, rcode int) (string, *atomic.Int32) {
	t.Helper()
	packet, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	queries := new(atomic.Int32)
	server := &dns.Server{PacketConn: packet, Handler: dns.HandlerFunc(func(w dns.ResponseWriter, request *dns.Msg) {
		queries.Add(1)
		reply := new(dns.Msg).SetReply(request)
		reply.Rcode = rcode
		if answer != "" && request.Question[0].Qtype == dns.TypeA {
			reply.Answer = []dns.RR{&dns.A{Hdr: dns.RR_Header{Name: request.Question[0].Name, Rrtype: dns.TypeA, Class: dns.ClassINET, Ttl: 1}, A: net.ParseIP(answer)}}
		}
		_ = w.WriteMsg(reply)
	})}
	ready := make(chan struct{})
	server.NotifyStartedFunc = func() { close(ready) }
	go func() { _ = server.ActivateAndServe() }()
	<-ready
	t.Cleanup(func() { _ = server.Shutdown() })
	return packet.LocalAddr().String(), queries
}

func resolverAt(address string) *net.Resolver {
	return &net.Resolver{PreferGo: true, Dial: func(ctx context.Context, network, _ string) (net.Conn, error) {
		return (&net.Dialer{Timeout: time.Second}).DialContext(ctx, network, address)
	}}
}

func transportFailResolver() *net.Resolver {
	return &net.Resolver{PreferGo: true, Dial: func(_ context.Context, network, _ string) (net.Conn, error) {
		return nil, &net.OpError{Op: "dial", Net: network, Err: &os.SyscallError{Syscall: "connect", Err: syscall.ECONNREFUSED}}
	}}
}

func withFallbackConfig(t *testing.T, enabled bool, preferred func() []string) {
	t.Helper()
	oldEnabled, oldPreferred := PublicFallbackEnabled, PreferredServers
	PublicFallbackEnabled = func() bool { return enabled }
	PreferredServers = preferred
	t.Cleanup(func() { PublicFallbackEnabled, PreferredServers = oldEnabled, oldPreferred })
}

func TestPublicFallbackListIsCentralized(t *testing.T) {
	want := map[string]bool{
		"223.5.5.5:53":              true,
		"223.6.6.6:53":              true,
		"[2400:3200::1]:53":         true,
		"[2400:3200:baba::1]:53":    true,
		"119.29.29.29:53":           true,
		"8.8.8.8:53":                true,
		"8.8.4.4:53":                true,
		"[2001:4860:4860::8888]:53": true,
		"[2001:4860:4860::8844]:53": true,
		"1.1.1.1:53":                true,
		"1.0.0.1:53":                true,
		"[2606:4700:4700::1111]:53": true,
		"[2606:4700:4700::1001]:53": true,
		"9.9.9.9:53":                true,
		"208.67.222.222:53":         true,
	}
	got := PublicFallbackServers()
	if len(got) != len(want) {
		t.Fatalf("PublicFallbackServers() has %d entries, want %d: %v", len(got), len(want), got)
	}
	for _, addr := range got {
		if !want[addr] {
			t.Fatalf("unexpected public fallback %q", addr)
		}
		delete(want, addr)
	}
	if len(want) != 0 {
		t.Fatalf("missing public fallbacks %v", want)
	}
	if PrimaryPublicFallbackServer() != "1.0.0.1:53" || PrimaryPublicFallbackHost() != "1.0.0.1" {
		t.Fatalf("primary public fallback = %q/%q", PrimaryPublicFallbackServer(), PrimaryPublicFallbackHost())
	}

	servers := publicDNSServers()
	if len(servers) != len(got)*2 {
		t.Fatalf("resolver public servers = %d, want %d", len(servers), len(got)*2)
	}
	seen := make(map[string]bool, len(servers))
	for _, s := range servers {
		if s.network != "udp" && s.network != "tcp" {
			t.Fatalf("unexpected network %q", s.network)
		}
		seen[s.addr+"/"+s.network] = true
	}
	for _, addr := range got {
		if !seen[addr+"/udp"] || !seen[addr+"/tcp"] {
			t.Fatalf("resolver servers lack udp/tcp pair for %s", addr)
		}
	}

	got[0] = "203.0.113.1:53"
	if slices.Contains(PublicFallbackServers(), "203.0.113.1:53") {
		t.Fatal("PublicFallbackServers returned the internal slice")
	}
}

func TestLookupHostStopsAfterSystemResponse(t *testing.T) {
	for _, tc := range []struct {
		name     string
		answer   string
		rcode    int
		want     string
		wantErr  bool
		unusable bool
	}{
		{"reachable", "192.0.2.1", dns.RcodeSuccess, "192.0.2.1", false, false},
		{"loopback", "127.0.0.1", dns.RcodeSuccess, "", true, true},
		{"unspecified", "0.0.0.0", dns.RcodeSuccess, "", true, true},
		{"empty", "", dns.RcodeSuccess, "", true, false},
		{"nxdomain", "", dns.RcodeNameError, "", true, false},
		{"servfail", "", dns.RcodeServerFailure, "", true, false},
		{"refused", "", dns.RcodeRefused, "", true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			withFallbackConfig(t, true, func() []string { return nil })
			system, systemQueries := serveDNS(t, tc.answer, tc.rcode)
			fallback, fallbackQueries := serveDNS(t, "198.51.100.2", dns.RcodeSuccess)
			got, err := lookupHost("node.test", resolverAt(system), resolverAt(fallback))
			if tc.wantErr {
				if err == nil {
					t.Fatalf("addresses=%v, err=nil, want an error", got)
				}
				if tc.unusable && !strings.Contains(err.Error(), "unusable address") {
					t.Fatalf("err = %v, want a clear unusable address error", err)
				}
			} else if err != nil || !reflect.DeepEqual(got, []string{tc.want}) {
				t.Fatalf("addresses=%v, err=%v, want %s", got, err, tc.want)
			}
			if systemQueries.Load() == 0 {
				t.Fatal("system resolver was not queried")
			}
			if fallbackQueries.Load() != 0 {
				t.Fatalf("fallback queried %d times after a system DNS response", fallbackQueries.Load())
			}
		})
	}
}

func TestLookupHostFallsBackOnlyOnTransportFailure(t *testing.T) {
	fallback, fallbackQueries := serveDNS(t, "198.51.100.2", dns.RcodeSuccess)
	for _, tc := range []struct {
		name         string
		enabled      bool
		preferred    []string
		wantFallback bool
	}{
		{"system+public enabled", true, nil, true},
		{"public disabled", false, nil, false},
		{"preferred server in system mode", false, []string{fallback}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			withFallbackConfig(t, tc.enabled, func() []string { return tc.preferred })
			fallbackQueries.Store(0)
			got, err := lookupHost("node.test", transportFailResolver(), resolverAt(fallback))
			if tc.wantFallback {
				if err != nil || !reflect.DeepEqual(got, []string{"198.51.100.2"}) {
					t.Fatalf("addresses=%v, err=%v, want fallback answer", got, err)
				}
				if fallbackQueries.Load() == 0 {
					t.Fatal("fallback was not queried after a transport failure")
				}
				return
			}
			if err == nil {
				t.Fatalf("addresses=%v, err=nil; want transport error without fallback", got)
			}
			if fallbackQueries.Load() != 0 {
				t.Fatalf("fallback queried %d times with public fallback disabled", fallbackQueries.Load())
			}
		})
	}
}

func TestResolversUseDialerForSystemPreferredAndPublicDNS(t *testing.T) {
	address, _ := serveDNS(t, "192.0.2.1", dns.RcodeSuccess)
	oldPreferred, oldServers, oldEnabled := PreferredServers, dnsServers, PublicFallbackEnabled
	t.Cleanup(func() { PreferredServers, dnsServers, PublicFallbackEnabled = oldPreferred, oldServers, oldEnabled })
	dnsServers = []dnsServer{{address, "udp"}}

	for _, mode := range []string{"system", "preferred", "public", "disabled"} {
		t.Run(mode, func(t *testing.T) {
			PreferredServers = func() []string { return nil }
			PublicFallbackEnabled = func() bool { return false }
			switch mode {
			case "preferred":
				PreferredServers = func() []string { return []string{address} }
			case "public":
				PublicFallbackEnabled = func() bool { return true }
			}
			var controlled atomic.Int32
			var dialed atomic.Value
			dialer := &net.Dialer{Timeout: time.Second, Control: func(_, got string, _ syscall.RawConn) error {
				dialed.Store(got)
				controlled.Add(1)
				if mode == "disabled" {
					return syscall.ECONNREFUSED
				}
				if got != address {
					t.Errorf("DNS dialled %s, want %s", got, address)
				}
				return nil
			}}
			fallback, system := newResolvers(dialer)
			resolver := fallback
			if mode == "system" {
				dial := system.Dial
				system.Dial = func(ctx context.Context, network, _ string) (net.Conn, error) { return dial(ctx, network, address) }
				resolver = system
			}
			got, err := resolver.LookupHost(context.Background(), "node.test")
			if mode == "disabled" {
				// Public fallback is off and no preferred upstream exists: the
				// fallback resolver must dial the system resolver, not public.
				if gotAddr, _ := dialed.Load().(string); gotAddr == address {
					t.Fatalf("disabled fallback dialled the public stub %s", gotAddr)
				}
				if controlled.Load() == 0 {
					t.Fatal("disabled fallback did not dial the system resolver")
				}
				if err == nil {
					t.Fatal("expected the injected dial failure")
				}
				return
			}
			if err != nil || !reflect.DeepEqual(got, []string{"192.0.2.1"}) || controlled.Load() == 0 {
				t.Fatalf("addresses=%v, err=%v, controlled=%d", got, err, controlled.Load())
			}
		})
	}
}
