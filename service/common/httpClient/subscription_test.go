package httpClient

import (
	"errors"
	"testing"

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
