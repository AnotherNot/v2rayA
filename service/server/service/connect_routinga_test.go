package service

import (
	"strings"
	"testing"

	"github.com/v2rayA/v2rayA/conf"
	"github.com/v2rayA/v2rayA/db/configure"
)

func TestDisconnectDefaultProxyRefusesBuiltInRoutingATemplateInRoutingMode(t *testing.T) {
	useTestDB(t)
	setting := configure.NewSetting()
	setting.RulePortMode = configure.RoutingAMode
	if err := configure.SetSetting(setting); err != nil {
		t.Fatal(err)
	}
	if err := configure.AddOutbound("keep"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = configure.ClearConnects("keep")
		_ = configure.RemoveOutbound("keep")
	})
	member := configure.NodeRef{TYPE: configure.ServerType, ID: 1}
	for _, ref := range []configure.NodeRef{
		member,
		{TYPE: configure.ServerType, ID: 2, Outbound: "keep"},
	} {
		if err := configure.AddConnect(ref); err != nil {
			t.Fatal(err)
		}
	}
	err := Disconnect(member, false)
	if err == nil || !strings.Contains(err.Error(), "proxy") || !strings.Contains(err.Error(), "default: proxy") {
		t.Fatalf("disconnect error = %v, want built-in default: proxy reference", err)
	}
	if got := configure.GetConnectedServersByOutbound("proxy"); got == nil || got.Len() != 1 {
		t.Fatalf("default proxy member was removed after rejected disconnect: %+v", got)
	}
	for _, mode := range []configure.RulePortMode{configure.AllowlistMode, configure.BlocklistMode} {
		setting.RulePortMode = mode
		if err := configure.SetSetting(setting); err != nil {
			t.Fatal(err)
		}
		err := Disconnect(member, false)
		if err == nil || !strings.Contains(err.Error(), "proxy") || !strings.Contains(err.Error(), string(mode)) {
			t.Fatalf("%s disconnect error = %v, want active mode refusal", mode, err)
		}
		if got := configure.GetConnectedServersByOutbound("proxy"); got == nil || got.Len() != 1 {
			t.Fatalf("%s removed default proxy member after rejection: %+v", mode, got)
		}
	}
	// Even with no other connected group, an explicit disconnect of the last
	// member is refused while allowlist mode requires proxy.
	if err := configure.ClearConnects("keep"); err != nil {
		t.Fatal(err)
	}
	setting.RulePortMode = configure.AllowlistMode
	if err := configure.SetSetting(setting); err != nil {
		t.Fatal(err)
	}
	if err := Disconnect(member, false); err == nil || !strings.Contains(err.Error(), "proxy") {
		t.Fatalf("disconnect of the last connected node error = %v, want active mode refusal", err)
	}
}

func TestDisconnectLastMemberUsedByRoutingA(t *testing.T) {
	const outbound = "guardgrp"
	if err := configure.AddOutbound(outbound); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = configure.ClearConnects(outbound)
		_ = configure.RemoveOutbound(outbound)
	})
	member := configure.NodeRef{TYPE: configure.ServerType, ID: 1, Outbound: outbound}
	if err := configure.AddConnect(member); err != nil {
		t.Fatal(err)
	}
	var previous string
	configure.GetRoutingARaw(&previous)
	t.Cleanup(func() { _ = configure.SetRoutingA(&previous) })

	rules := "default: direct\ndomain(example.com) -> " + outbound
	if err := configure.SetRoutingA(&rules); err != nil {
		t.Fatal(err)
	}
	err := Disconnect(member, false)
	if err == nil || !strings.Contains(err.Error(), outbound) || !strings.Contains(err.Error(), "domain(example.com) -> "+outbound) {
		t.Fatalf("disconnect error = %v", err)
	}
	if got := configure.GetConnectedServersByOutbound(outbound); got == nil || got.Len() != 1 {
		t.Fatalf("member was removed after rejected disconnect: %+v", got)
	}
	err = Disconnect(configure.NodeRef{Outbound: outbound}, true)
	if err == nil || !strings.Contains(err.Error(), outbound) {
		t.Fatalf("clear error = %v", err)
	}
	if got := configure.GetConnectedServersByOutbound(outbound); got == nil || got.Len() != 1 {
		t.Fatalf("group was cleared after rejected disconnect: %+v", got)
	}

	unused := "default: direct"
	if err := configure.SetRoutingA(&unused); err != nil {
		t.Fatal(err)
	}
	if err := Disconnect(member, false); err != nil {
		t.Fatalf("disconnect after rules stopped referencing the group: %v", err)
	}
}

func TestAutoSelectRefreshMayEmptyProxyReferencedByRoutingA(t *testing.T) {
	resetSubscription(t)
	var previous string
	configure.GetRoutingARaw(&previous)
	t.Cleanup(func() { _ = configure.SetRoutingA(&previous) })
	rules := "default: direct\ndomain(example.com) -> proxy"
	if err := configure.SetRoutingA(&rules); err != nil {
		t.Fatal(err)
	}
	if err := SelectServersFromSubscription(0, true); err != nil {
		t.Fatalf("auto-select refresh disconnect: %v", err)
	}
	if got := configure.GetConnectedServersByOutbound("proxy"); got != nil && got.Len() != 0 {
		t.Fatalf("proxy was not cleared for the refresh: %+v", got)
	}
	if err := ReplaceOutboundConnections("proxy", nil); err == nil {
		t.Fatal("public empty replace bypassed the RoutingA guard")
	}
}

func TestReplaceOutboundConnectionsRefusesEmptyProxyInActiveTransparentModes(t *testing.T) {
	useTestDB(t)
	env := conf.GetEnvironmentConfig()
	previousEnv := *env
	t.Cleanup(func() { *env = previousEnv })
	// Lite mode disables tproxy/redirect; force an active transparent-proxy
	// environment so the test exercises the same path on root and non-root.
	env.Lite = false
	setting := configure.NewSetting()
	setting.RulePortMode = configure.RoutingAMode
	if err := configure.SetSetting(setting); err != nil {
		t.Fatal(err)
	}
	var previous string
	configure.GetRoutingARaw(&previous)
	t.Cleanup(func() { _ = configure.SetRoutingA(&previous) })
	rules := "default: direct"
	if err := configure.SetRoutingA(&rules); err != nil {
		t.Fatal(err)
	}
	if err := configure.AddOutbound("keep"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = configure.ClearConnects("keep")
		_ = configure.RemoveOutbound("keep")
	})
	member := configure.NodeRef{TYPE: configure.ServerType, ID: 1, Outbound: "proxy"}
	for _, ref := range []configure.NodeRef{
		member,
		{TYPE: configure.ServerType, ID: 2, Outbound: "keep"},
	} {
		if err := configure.AddConnect(ref); err != nil {
			t.Fatal(err)
		}
	}
	for _, mode := range []configure.TransparentMode{
		configure.TransparentProxy,
		configure.TransparentAllowlist,
		configure.TransparentBlocklist,
	} {
		setting.Transparent = mode
		if err := configure.SetSetting(setting); err != nil {
			t.Fatal(err)
		}
		err := ReplaceOutboundConnections("proxy", nil)
		if err == nil || !strings.Contains(err.Error(), "proxy") || !strings.Contains(err.Error(), string(mode)) {
			t.Fatalf("%s replace error = %v, want active transparent mode refusal", mode, err)
		}
		if got := configure.GetConnectedServersByOutbound("proxy"); got == nil || got.Len() != 1 {
			t.Fatalf("%s emptied proxy after rejection: %+v", mode, got)
		}
	}
	// Follow-rule transparent mode adds no proxy rule of its own, and the
	// saved RoutingA rule names only direct, so an unreferenced proxy may go.
	setting.Transparent = configure.TransparentFollowRule
	if err := configure.SetSetting(setting); err != nil {
		t.Fatal(err)
	}
	if err := ReplaceOutboundConnections("proxy", nil); err != nil {
		t.Fatalf("follow-rule transparent mode refused unreferenced proxy: %v", err)
	}
}

func TestReplaceOutboundConnectionsLiteModeMatchesTransparentAvailability(t *testing.T) {
	useTestDB(t)
	env := conf.GetEnvironmentConfig()
	previousEnv := *env
	t.Cleanup(func() { *env = previousEnv })
	env.Lite = true

	var previous string
	configure.GetRoutingARaw(&previous)
	t.Cleanup(func() { _ = configure.SetRoutingA(&previous) })
	rules := "default: direct"
	if err := configure.SetRoutingA(&rules); err != nil {
		t.Fatal(err)
	}
	setting := configure.NewSetting()
	setting.RulePortMode = configure.RoutingAMode
	setting.Transparent = configure.TransparentProxy
	if err := configure.SetSetting(setting); err != nil {
		t.Fatal(err)
	}
	member := configure.NodeRef{TYPE: configure.ServerType, ID: 1, Outbound: "proxy"}
	t.Cleanup(func() { _ = configure.ClearConnects("proxy") })

	for _, tc := range []struct {
		name        string
		typ         configure.TransparentType
		wantAllowed bool
	}{
		{"lite redirect disabled", configure.TransparentRedirect, true},
		{"lite tproxy disabled", configure.TransparentTproxy, true},
		{"lite system proxy active", configure.TransparentSystemProxy, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := configure.ClearConnects("proxy"); err != nil {
				t.Fatal(err)
			}
			if err := configure.AddConnect(member); err != nil {
				t.Fatal(err)
			}
			setting.TransparentType = tc.typ
			if err := configure.SetSetting(setting); err != nil {
				t.Fatal(err)
			}
			err := ReplaceOutboundConnections("proxy", nil)
			if tc.wantAllowed {
				if err != nil {
					t.Fatalf("lite mode refused proxy with disabled transparent type %s: %v", tc.typ, err)
				}
				if got := configure.GetConnectedServersByOutbound("proxy"); got != nil && got.Len() != 0 {
					t.Fatalf("proxy was not cleared with disabled transparent type %s: %+v", tc.typ, got)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), "proxy") || !strings.Contains(err.Error(), "transparent mode") {
				t.Fatalf("lite mode system proxy replace error = %v, want active transparent refusal", err)
			}
			if got := configure.GetConnectedServersByOutbound("proxy"); got == nil || got.Len() != 1 {
				t.Fatalf("proxy was emptied after system proxy rejection: %+v", got)
			}
		})
	}
}

func TestReplaceOutboundConnectionsRefusesEmptyReferencedGroup(t *testing.T) {
	const outbound = "guardrep"
	if err := configure.AddOutbound(outbound); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = configure.ClearConnects(outbound)
		_ = configure.RemoveOutbound(outbound)
	})
	var previous string
	configure.GetRoutingARaw(&previous)
	t.Cleanup(func() { _ = configure.SetRoutingA(&previous) })

	member := configure.NodeRef{TYPE: configure.ServerType, ID: 1, Outbound: outbound}
	rules := "domain(example.com) -> " + outbound
	if err := configure.SetRoutingA(&rules); err != nil {
		t.Fatal(err)
	}
	if err := ReplaceOutboundConnections(outbound, []configure.NodeRef{member}); err != nil {
		t.Fatal(err)
	}
	err := ReplaceOutboundConnections(outbound, nil)
	if err == nil || !strings.Contains(err.Error(), outbound) || !strings.Contains(err.Error(), "domain(example.com) -> "+outbound) {
		t.Fatalf("replace error = %v", err)
	}
	if got := configure.GetConnectedServersByOutbound(outbound); got == nil || got.Len() != 1 {
		t.Fatalf("group was emptied after rejected replace: %+v", got)
	}

	unused := "default: direct"
	if err := configure.SetRoutingA(&unused); err != nil {
		t.Fatal(err)
	}
	if err := ReplaceOutboundConnections(outbound, nil); err != nil {
		t.Fatalf("replace after rules stopped referencing the group: %v", err)
	}
}
