package v2ray

import (
	"fmt"
	"testing"

	"github.com/v2rayA/v2rayA/db/configure"
)

// assertRulesNameExistingOutbounds fails when a generated routing rule points
// at a group or balancer that is absent from the generated outbounds. The one
// legitimate exception is the core API outbound: SetAPI puts its tag on
// Template.API (not Outbounds) and routes it only from the api-in inbound.
// Accepting that tag for any other inbound, or any hardcoded tag not carried
// by Template.API, would hide an unexpected production outbound.
func assertRulesNameExistingOutbounds(t *testing.T, tmpl *Template) {
	t.Helper()
	outbounds := tmpl.outNames()
	apiTag := ""
	if tmpl.API != nil {
		apiTag = tmpl.API.Tag
	}
	for _, rule := range tmpl.Routing.Rules {
		target := rule.OutboundTag
		if target == "" {
			target = rule.BalancerTag
		}
		if target == "" {
			t.Fatalf("routing rule has no outbound target: %+v", rule)
		}
		if _, ok := outbounds[target]; ok {
			continue
		}
		if apiTag != "" && target == apiTag && onlyAPIInbound(rule.InboundTag) {
			continue
		}
		t.Fatalf("routing rule names absent outbound %q: %+v", target, rule)
	}
}

// onlyAPIInbound reports whether every inbound on the rule is the core API
// inbound, accounting for setDualStack's api-in_ipv4/api-in_ipv6 twins.
func onlyAPIInbound(tags []string) bool {
	if len(tags) == 0 {
		return false
	}
	for _, tag := range tags {
		switch tag {
		case "api-in", "api-in_ipv4", "api-in_ipv6":
		default:
			return false
		}
	}
	return true
}

func TestTemplateActiveModesWithEmptyProxyOmitRulesNamingIt(t *testing.T) {
	for _, tc := range []struct {
		name    string
		mode    configure.RulePortMode
		servers []serverInfo
	}{
		{"allowlist", configure.AllowlistMode, []serverInfo{socksInfo("work", "a")}},
		{"blocklist", configure.BlocklistMode, []serverInfo{socksInfo("work", "a")}},
		{"allowlist no servers", configure.AllowlistMode, nil},
		{"blocklist no servers", configure.BlocklistMode, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			setting := configure.NewSetting()
			setting.RulePortMode = tc.mode
			tmpl, err := NewTemplate(tc.servers, setting)
			if err != nil {
				t.Fatal(err)
			}
			if _, ok := tmpl.outNames()["proxy"]; ok {
				t.Fatalf("empty proxy group was generated as an outbound: %+v", tmpl.Outbounds)
			}
			assertRulesNameExistingOutbounds(t, tmpl)
			for _, rule := range tmpl.Routing.Rules {
				if rule.OutboundTag == "proxy" || rule.BalancerTag == "proxy" {
					t.Fatalf("%s template still routes to the missing proxy group: %+v", tc.mode, rule)
				}
				if rule.Port == "0-65535" && rule.OutboundTag == "proxy" {
					t.Fatalf("spare route still names the missing proxy outbound: %+v", rule)
				}
			}
			if tc.mode == configure.AllowlistMode {
				for _, rule := range tmpl.Routing.Rules {
					for _, domain := range rule.Domain {
						if domain == "geosite:google" {
							t.Fatalf("allowlist rule for %q survived without proxy: %+v", domain, rule)
						}
					}
				}
			}
		})
	}
}

func TestTemplateCustomInboundDirectToEmptyGroupOmitsMissingOutboundRule(t *testing.T) {
	withPorts(t)
	previous := configure.GetCustomInbounds()
	t.Cleanup(func() { _ = configure.SetCustomInbounds(previous) })
	if err := configure.SetCustomInbounds([]configure.CustomInbound{{
		Tag: "work-in", Protocol: "socks", Port: 20250, Outbound: "work", OutboundType: "direct",
	}}); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name    string
		servers []serverInfo
		want    bool
	}{
		{"empty group", []serverInfo{socksInfo("proxy", "a")}, false},
		{"populated group", []serverInfo{socksInfo("proxy", "a"), socksInfo("work", "b")}, true},
	} {
		t.Run(fmt.Sprintf("%s/want=%v", tc.name, tc.want), func(t *testing.T) {
			tmpl, err := NewTemplate(tc.servers, configure.NewSetting())
			if err != nil {
				t.Fatal(err)
			}
			if tc.want {
				if _, ok := tmpl.outNames()["work"]; !ok {
					t.Fatalf("populated work group was not generated: %+v", tmpl.Outbounds)
				}
			} else if _, ok := tmpl.outNames()["work"]; ok {
				t.Fatalf("empty work group was generated: %+v", tmpl.Outbounds)
			}
			assertRulesNameExistingOutbounds(t, tmpl)
			found := false
			for _, rule := range tmpl.Routing.Rules {
				if rule.OutboundTag == "work" || rule.BalancerTag == "work" {
					found = true
				}
			}
			if found != tc.want {
				t.Fatalf("custom inbound direct rule present = %v, want %v: %+v", found, tc.want, tmpl.Routing.Rules)
			}
		})
	}
}
