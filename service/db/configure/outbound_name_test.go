package configure

import (
	"strings"
	"testing"
)

func TestAddOutboundValidatesNames(t *testing.T) {
	invalid := []string{
		"",
		"   ",
		"proxy",
		"PROXY",
		"Proxy",
		"direct",
		"Direct",
		"block",
		"BLOCK",
		"1a",
		"a-b",
		"a.b",
		"a+b",
		"my group",
		"группа",
		"abcdefghijk",
	}
	for _, name := range invalid {
		if err := AddOutbound(name); err == nil {
			_ = RemoveOutbound(strings.TrimSpace(name))
			t.Errorf("AddOutbound(%q) succeeded", name)
		}
	}

	valid := []string{"a", "my_group", "A1_b", "abcdefghij"}
	for _, name := range valid {
		name := name
		if err := AddOutbound(name); err != nil {
			t.Fatalf("AddOutbound(%q): %v", name, err)
		}
		t.Cleanup(func() { _ = RemoveOutbound(name) })
		if got := GetOutbounds(); !containsString(got, name) {
			t.Fatalf("outbound %q was not stored: %v", name, got)
		}
	}
}

func TestAddOutboundTrimsTheName(t *testing.T) {
	if err := AddOutbound("  trimme  "); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = RemoveOutbound("trimme") })
	if got := GetOutbounds(); !containsString(got, "trimme") {
		t.Fatalf("trimmed name was not stored: %v", got)
	}
}

func TestAddOutboundIsCaseInsensitiveAndIdempotent(t *testing.T) {
	const outbound = "duptest"
	if err := AddOutbound(outbound); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = RemoveOutbound(outbound) })

	want := OutboundSetting{
		ProbeURL:      "https://example.test/probe",
		ProbeInterval: "33s",
		Type:          LeastPing,
		Selected:      "socks5://user:pass@127.0.0.1:1080",
	}
	if err := SetOutboundSetting(outbound, want); err != nil {
		t.Fatal(err)
	}
	if err := AddOutbound(outbound); err != nil {
		t.Fatalf("re-adding the same group failed: %v", err)
	}
	if got := GetOutboundSetting(outbound); got != want {
		t.Fatalf("re-adding reset the setting: got %+v, want %+v", got, want)
	}
	for _, variant := range []string{"DUPTEST", "DupTest"} {
		err := AddOutbound(variant)
		if err == nil {
			t.Fatalf("case-insensitive duplicate %q was accepted", variant)
		}
		if !strings.Contains(err.Error(), "already exists") {
			t.Fatalf("duplicate %q error = %v", variant, err)
		}
	}
}

func containsString(items []string, want string) bool {
	for _, item := range items {
		if item == want {
			return true
		}
	}
	return false
}
