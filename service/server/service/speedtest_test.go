package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/v2rayA/v2rayA/common/netguard"
)

func TestHttpSpeedRejectsUnsafeTestURLs(t *testing.T) {
	previous := netguard.AllowPrivate()
	netguard.SetAllowPrivate(false)
	t.Cleanup(func() { netguard.SetAllowPrivate(previous) })
	ctx := context.Background()
	for _, raw := range []string{
		"ftp://example.com/file",
		"https://user:pass@example.com/",
		"http://127.0.0.1:1/",
	} {
		if _, err := TestHttpSpeed(ctx, nil, time.Second, 1, raw, 1024); err == nil {
			t.Errorf("TestHttpSpeed accepted %q", raw)
		}
	}
}

func TestHttpSpeedHonorsCanceledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := TestHttpSpeed(ctx, nil, time.Second, 1, "https://1.1.1.1/", 1024); !errors.Is(err, context.Canceled) {
		t.Fatalf("TestHttpSpeed error = %v, want context.Canceled", err)
	}
}
