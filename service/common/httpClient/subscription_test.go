package httpClient

import (
	"context"
	"errors"
	"net"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/miekg/dns"
	"github.com/v2rayA/v2rayA/common/netguard"
)

func TestDirectSubscriptionClientRefusesLoopback(t *testing.T) {
	previous := netguard.AllowPrivate()
	netguard.SetAllowPrivate(false)
	t.Cleanup(func() { netguard.SetAllowPrivate(previous) })
	resp, err := DirectSubscriptionClient(false).Get("http://127.0.0.1:1/")
	if resp != nil {
		resp.Body.Close()
	}
	if !errors.Is(err, netguard.ErrPrivateAddress) {
		t.Fatalf("DirectSubscriptionClient loopback error = %v, want ErrPrivateAddress", err)
	}
}

func serveTestDNS(t *testing.T, answer net.IP) (string, *atomic.Int32) {
	t.Helper()
	packet, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	queries := new(atomic.Int32)
	server := &dns.Server{PacketConn: packet, Handler: dns.HandlerFunc(func(w dns.ResponseWriter, request *dns.Msg) {
		queries.Add(1)
		reply := new(dns.Msg).SetReply(request)
		if request.Question[0].Qtype == dns.TypeA {
			reply.Answer = []dns.RR{&dns.A{
				Hdr: dns.RR_Header{Name: request.Question[0].Name, Rrtype: dns.TypeA, Class: dns.ClassINET, Ttl: 1},
				A:   answer,
			}}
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

func testDNSResolver(address string) *net.Resolver {
	return &net.Resolver{PreferGo: true, Dial: func(ctx context.Context, network, _ string) (net.Conn, error) {
		return (&net.Dialer{Timeout: time.Second}).DialContext(ctx, network, address)
	}}
}

// The marked dialer resolves through its bypass resolver; the guard must check
// those answers and dial the checked address instead of resolving again.
func TestDirectSubscriptionClientUsesDialerResolver(t *testing.T) {
	previous := netguard.AllowPrivate()
	netguard.SetAllowPrivate(false)
	t.Cleanup(func() { netguard.SetAllowPrivate(previous) })

	t.Run("blocked answer is refused before dialing", func(t *testing.T) {
		dnsAddress, queries := serveTestDNS(t, net.ParseIP("198.18.0.5"))
		var dialed atomic.Int32
		dialer := &net.Dialer{Timeout: time.Second, Resolver: testDNSResolver(dnsAddress)}
		dialer.Control = func(_, _ string, _ syscall.RawConn) error {
			dialed.Add(1)
			return errors.New("unexpected dial")
		}
		resp, err := directSubscriptionClientWithDialer(dialer).Get("http://sub.test:4321/sub")
		if resp != nil {
			resp.Body.Close()
		}
		if !errors.Is(err, netguard.ErrPrivateAddress) {
			t.Fatalf("error = %v, want ErrPrivateAddress", err)
		}
		if queries.Load() == 0 {
			t.Fatal("the name was not resolved through the dialer's resolver")
		}
		if dialed.Load() != 0 {
			t.Fatal("a blocked address was dialed")
		}
	})

	t.Run("checked address is dialed", func(t *testing.T) {
		dnsAddress, queries := serveTestDNS(t, net.ParseIP("93.184.216.34"))
		stop := errors.New("stop before connecting")
		dialed := make(chan string, 1)
		dialer := &net.Dialer{Timeout: time.Second, Resolver: testDNSResolver(dnsAddress)}
		dialer.Control = func(_, address string, _ syscall.RawConn) error {
			dialed <- address
			return stop
		}
		resp, err := directSubscriptionClientWithDialer(dialer).Get("http://sub.test:4321/sub")
		if resp != nil {
			resp.Body.Close()
		}
		if !errors.Is(err, stop) {
			t.Fatalf("error = %v, want the dial stop", err)
		}
		if queries.Load() == 0 {
			t.Fatal("the name was not resolved through the dialer's resolver")
		}
		if address := <-dialed; address != "93.184.216.34:4321" {
			t.Fatalf("dialed %q, want the checked address", address)
		}
	})
}
