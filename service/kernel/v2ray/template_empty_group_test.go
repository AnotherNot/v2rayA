package v2ray

import (
	"testing"

	"github.com/v2rayA/v2rayA/db/configure"
)

func TestTemplateWithEmptyProxyKeepsRulesNamingMissingProxy(t *testing.T) {
	tmpl, err := NewTemplate([]serverInfo{socksInfo("work", "a")}, configure.NewSetting())
	if err != nil {
		t.Fatal(err)
	}
	names := tmpl.outNames()
	if _, ok := names["proxy"]; ok {
		t.Fatalf("empty proxy group was generated as an outbound: %+v", tmpl.Outbounds)
	}
	foundRule := false
	for _, rule := range tmpl.Routing.Rules {
		if rule.OutboundTag == "proxy" {
			foundRule = true
		}
		if rule.Port == "0-65535" && rule.OutboundTag == "proxy" {
			t.Fatalf("spare route still names the missing proxy outbound: %+v", rule)
		}
	}
	if !foundRule {
		t.Fatal("expected the allowlist rules naming proxy to remain")
	}
}

func TestTemplateCustomInboundDirectToEmptyGroupNamesMissingOutbound(t *testing.T) {
	withPorts(t)
	previous := configure.GetCustomInbounds()
	t.Cleanup(func() { _ = configure.SetCustomInbounds(previous) })
	if err := configure.SetCustomInbounds([]configure.CustomInbound{{
		Tag: "work-in", Protocol: "socks", Port: 20250, Outbound: "work", OutboundType: "direct",
	}}); err != nil {
		t.Fatal(err)
	}
	tmpl, err := NewTemplate([]serverInfo{socksInfo("proxy", "a")}, configure.NewSetting())
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := tmpl.outNames()["work"]; ok {
		t.Fatalf("empty work group was generated: %+v", tmpl.Outbounds)
	}
	found := false
	for _, rule := range tmpl.Routing.Rules {
		if rule.OutboundTag == "work" {
			found = true
		}
		if rule.BalancerTag == "work" {
			t.Fatalf("direct inbound rule was converted to a missing balancer: %+v", rule)
		}
	}
	if !found {
		t.Fatal("custom inbound direct rule did not name the empty outbound group")
	}
}
