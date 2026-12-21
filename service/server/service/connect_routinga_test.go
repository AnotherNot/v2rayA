package service

import (
	"strings"
	"testing"

	"github.com/v2rayA/v2rayA/db/configure"
)

func TestDisconnectDefaultProxyRefusesBuiltInRoutingATemplateInRoutingMode(t *testing.T) {
	useTestDB(t)
	setting := configure.NewSetting()
	setting.RulePortMode = configure.RoutingAMode
	if err := configure.SetSetting(setting); err != nil {
		t.Fatal(err)
	}
	member := configure.NodeRef{TYPE: configure.ServerType, ID: 1}
	if err := configure.AddConnect(member); err != nil {
		t.Fatal(err)
	}
	err := Disconnect(member, false)
	if err == nil || !strings.Contains(err.Error(), "proxy") || !strings.Contains(err.Error(), "default: proxy") {
		t.Fatalf("disconnect error = %v, want built-in default: proxy reference", err)
	}
	if got := configure.GetConnectedServersByOutbound("proxy"); got == nil || got.Len() != 1 {
		t.Fatalf("default proxy member was removed after rejected disconnect: %+v", got)
	}
	setting.RulePortMode = configure.AllowlistMode
	if err := configure.SetSetting(setting); err != nil {
		t.Fatal(err)
	}
	if err := Disconnect(member, false); err != nil {
		t.Fatalf("disconnect outside RoutingA mode: %v", err)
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
