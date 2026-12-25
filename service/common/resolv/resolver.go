package resolv

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"net"
	"time"
)

var defaultResolver *net.Resolver
var systemResolver *net.Resolver

// PreferredServers lists the user's direct DNS upstreams (host:port), tried
// before the built-in public ones; the service sets it.
var PreferredServers = func() []string { return nil }

type dnsServer struct {
	addr    string
	network string
}

// dnsServers is derived from PublicFallbackServers so the public list lives in
// one place. Tests replace it with a local stub.
var dnsServers = publicDNSServers()

func publicDNSServers() []dnsServer {
	list := PublicFallbackServers()
	servers := make([]dnsServer, 0, len(list)*2)
	for _, addr := range list {
		servers = append(servers, dnsServer{addr, "udp"}, dnsServer{addr, "tcp"})
	}
	return servers
}

func init() {
	defaultResolver, systemResolver = newResolvers(&net.Dialer{Timeout: time.Second})
}

func newResolvers(dialer *net.Dialer) (fallback, system *net.Resolver) {
	// DNS upstream addresses must not recurse through the probe's resolver.
	dnsDialer := *dialer
	dnsDialer.Resolver = nil
	fallback = &net.Resolver{
		PreferGo:     true,
		StrictErrors: false,
		Dial: func(ctx context.Context, network, address string) (net.Conn, error) {
			if preferred := PreferredServers(); len(preferred) > 0 {
				return dnsDialer.DialContext(ctx, network, preferred[rand.IntN(len(preferred))])
			}
			if PublicFallbackEnabled() && len(dnsServers) > 0 {
				server := dnsServers[rand.IntN(len(dnsServers))]
				return dnsDialer.DialContext(ctx, server.network, server.addr)
			}
			// Public fallback is off and no direct upstream is configured:
			// stay on the system resolver instead of dialling a public server.
			return dnsDialer.DialContext(ctx, network, address)
		},
	}
	system = &net.Resolver{
		PreferGo:     true,
		StrictErrors: false,
		Dial: func(ctx context.Context, network, address string) (net.Conn, error) {
			return dnsDialer.DialContext(ctx, network, address)
		},
	}
	return fallback, system
}

func LookupHost(host string) (addrs []string, err error) {
	return lookupHost(host, systemResolver, defaultResolver)
}

// DirectResolver uses the configured direct upstreams, or the built-in
// public servers when enabled, with the caller's socket policy.
func DirectResolver(dialer *net.Dialer) *net.Resolver {
	fallback, _ := newResolvers(dialer)
	return fallback
}

// LookupHostWithDialer preserves the system-DNS recheck and fallback while
// applying the caller's socket policy to every DNS connection.
func LookupHostWithDialer(host string, dialer *net.Dialer) ([]string, error) {
	fallback, system := newResolvers(dialer)
	return lookupHost(host, system, fallback)
}

func fallbackAllowed() bool {
	return len(PreferredServers()) > 0 || PublicFallbackEnabled()
}

// isSystemDnsResponse reports whether err is a DNS answer from the system
// resolver rather than a transport failure. Any such answer, including
// NXDOMAIN, NODATA, SERVFAIL and REFUSED, is final and must not fall back.
func isSystemDnsResponse(err error) bool {
	var dnsErr *net.DNSError
	if !errors.As(err, &dnsErr) {
		return false
	}
	if dnsErr.IsNotFound {
		return true
	}
	switch dnsErr.Err {
	case "no such host", "server misbehaving", "lame referral",
		"invalid DNS response", "cannot unmarshal DNS message", "cannot marshal DNS message":
		return true
	}
	return false
}

// validateAddrs rejects answers that cannot be dialled. A loopback or
// unspecified answer is a resolver malfunction, not a reason to ask another
// resolver.
func validateAddrs(host, source string, addrs []string) ([]string, error) {
	if len(addrs) == 0 {
		return nil, &net.DNSError{Err: "no such host", Name: host, IsNotFound: true}
	}
	for _, addr := range addrs {
		ip := net.ParseIP(addr)
		if ip == nil || ip.IsLoopback() || ip.IsUnspecified() {
			return nil, fmt.Errorf("resolv: %s returned unusable address %q for %s", source, addr, host)
		}
	}
	return addrs, nil
}

func lookupHost(host string, system, fallback *net.Resolver) (addrs []string, err error) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	addrs, err = system.LookupHost(ctx, host)
	if err == nil {
		return validateAddrs(host, "system DNS", addrs)
	}
	if isSystemDnsResponse(err) {
		return nil, err
	}
	// Only a transport failure (or timeout) may try the fallback resolver.
	if !fallbackAllowed() {
		return nil, err
	}
	ctx, cancel = context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	addrs, err = fallback.LookupHost(ctx, host)
	if err != nil {
		return nil, err
	}
	return validateAddrs(host, "fallback DNS", addrs)
}
