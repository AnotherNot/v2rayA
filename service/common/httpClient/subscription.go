package httpClient

import (
	"net"
	"net/http"
	"time"

	"github.com/v2rayA/v2rayA/common/netguard"
)

func DirectSubscriptionClient(mark bool) *http.Client {
	return directSubscriptionClientWithDialer(DirectDialer(10*time.Second, mark))
}

// directSubscriptionClientWithDialer guards the direct client with the same
// resolver the dialer uses, so a marked bypass dialer keeps DNS on its bypass
// path instead of falling back to the system resolver.
func directSubscriptionClientWithDialer(dialer *net.Dialer) *http.Client {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil
	transport.DialContext = dialer.DialContext
	transport.DisableKeepAlives = true
	var lookup netguard.LookupNetIP
	if dialer.Resolver != nil {
		lookup = dialer.Resolver.LookupNetIP
	}
	return netguard.WrapClientWithLookup(&http.Client{Transport: transport, Timeout: 30 * time.Second}, lookup)
}
