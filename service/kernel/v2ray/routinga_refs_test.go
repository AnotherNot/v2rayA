package v2ray

import (
	"strings"
	"testing"

	"github.com/v2rayA/v2rayA/db/configure"
	"github.com/v2rayA/v2rayA/kernel/coreObj"
)

func TestParseRoutingAOutboundReferences(t *testing.T) {
	text := `# comment
outbound: local = freedom()
default: local
domain(example.com) -> local
domain(geosite:cn) -> direct
ip(192.0.2.1) -> block
`
	refs, defined, err := ParseRoutingAOutboundReferences(text)
	if err != nil {
		t.Fatal(err)
	}
	if !defined["local"] {
		t.Fatalf("outbound definition was not recorded: %+v", defined)
	}
	want := map[string][]string{
		"local":  {"default: local", "domain(example.com) -> local"},
		"direct": {"domain(geosite:cn) -> direct"},
		"block":  {"ip(192.0.2.1) -> block"},
	}
	if len(refs) != len(want) {
		t.Fatalf("refs = %+v, want %v", refs, want)
	}
	for _, ref := range refs {
		if got := strings.Join(ref.Rules, " | "); got != strings.Join(want[ref.Outbound], " | ") {
			t.Errorf("outbound %q rules = %q, want %q", ref.Outbound, got, strings.Join(want[ref.Outbound], " | "))
		}
	}
	lines, err := RoutingAOutboundRuleLines(text, "local")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(lines, " | ") != strings.Join(want["local"], " | ") {
		t.Fatalf("RoutingAOutboundRuleLines = %v", lines)
	}
}

func TestValidateRoutingAReferences(t *testing.T) {
	if err := ValidateRoutingAReferences("default: direct\ndomain(example.com) -> block"); err != nil {
		t.Fatalf("built-in outbounds were rejected: %v", err)
	}
	if err := ValidateRoutingAReferences("outbound: local = freedom()\ndefault: local\ndomain(example.com) -> local"); err != nil {
		t.Fatalf("outbound defined in the rules was rejected: %v", err)
	}
	err := ValidateRoutingAReferences("domain(example.com) -> missing")
	if err == nil || !strings.Contains(err.Error(), "missing") || !strings.Contains(err.Error(), "domain(example.com) -> missing") {
		t.Fatalf("unknown outbound error = %v", err)
	}

	const outbound = "refempty"
	if err := configure.AddOutbound(outbound); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = configure.ClearConnects(outbound)
		_ = configure.RemoveOutbound(outbound)
	})
	err = ValidateRoutingAReferences("default: " + outbound)
	if err == nil || !strings.Contains(err.Error(), outbound) || !strings.Contains(err.Error(), "no connected servers") || !strings.Contains(err.Error(), "default: "+outbound) {
		t.Fatalf("empty group error = %v", err)
	}
	if err := configure.AddConnect(configure.NodeRef{TYPE: configure.ServerType, ID: 1, Outbound: outbound}); err != nil {
		t.Fatal(err)
	}
	if err := ValidateRoutingAReferences("default: " + outbound); err != nil {
		t.Fatalf("connected group was rejected: %v", err)
	}
}

func TestValidateRoutingAReferencesExpandsEnv(t *testing.T) {
	const outbound = "refenv"
	if err := configure.AddOutbound(outbound); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = configure.ClearConnects(outbound)
		_ = configure.RemoveOutbound(outbound)
	})
	if err := configure.AddConnect(configure.NodeRef{TYPE: configure.ServerType, ID: 1, Outbound: outbound}); err != nil {
		t.Fatal(err)
	}
	t.Setenv("V2RAYA_TEST_OUTBOUND", outbound)
	if err := ValidateRoutingAReferences("default: $$V2RAYA_TEST_OUTBOUND$$"); err != nil {
		t.Fatalf("env-expanded default was rejected: %v", err)
	}
	if err := configure.ClearConnects(outbound); err != nil {
		t.Fatal(err)
	}
	err := ValidateRoutingAReferences("default: $$V2RAYA_TEST_OUTBOUND$$")
	if err == nil || !strings.Contains(err.Error(), outbound) {
		t.Fatalf("empty env-expanded group error = %v", err)
	}
}

func TestSetSpareRoutingRuleRequiresProxyOutbound(t *testing.T) {
	tmpl := baseTemplate(t, configure.NewSetting())
	tmpl.Outbounds = []coreObj.OutboundObject{
		{Tag: "direct", Protocol: "freedom"},
		{Tag: "block", Protocol: "blackhole"},
		{Tag: GroupWrapper("node"), Balancers: []string{"work"}},
	}
	tmpl.setSpareRouting()
	for _, rule := range tmpl.Routing.Rules {
		if rule.OutboundTag == "proxy" {
			t.Fatalf("spare rule names a missing proxy outbound: %+v", rule)
		}
	}
	tmpl.Outbounds = append(tmpl.Outbounds, coreObj.OutboundObject{
		Tag:       GroupWrapper("proxy"),
		Balancers: []string{"proxy"},
	})
	tmpl.setSpareRouting()
	found := false
	for _, rule := range tmpl.Routing.Rules {
		if rule.Port == "0-65535" && rule.OutboundTag == "proxy" {
			found = true
		}
	}
	if !found {
		t.Fatalf("spare rule was not added with a generated proxy group: %+v", tmpl.Routing.Rules)
	}
}
