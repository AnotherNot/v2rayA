package v2ray

import (
	"encoding/json"
	"os"
	"reflect"
	"slices"
	"testing"

	"github.com/v2rayA/v2rayA/common/resolv"
	"github.com/v2rayA/v2rayA/db/configure"
	"github.com/v2rayA/v2rayA/kernel/serverObj"
)

type generatedDnsConfig struct {
	BootstrapDns         []string `json:"bootstrap_dns"`
	BootstrapFallbackDns []string `json:"bootstrap_fallback_dns"`
	Upstreams            []struct {
		ID       string `json:"id"`
		Addr     string `json:"addr"`
		Protocol string `json:"protocol"`
		ProxyTag string `json:"proxy_tag"`
	} `json:"upstreams"`
	Rules []struct {
		ID           string   `json:"id"`
		Upstream     string   `json:"upstream"`
		Domain       []string `json:"domain"`
		DomainSuffix []string `json:"domain_suffix"`
	} `json:"rules"`
}

func decodeGeneratedDnsConfig(t *testing.T, tmpl *Template) generatedDnsConfig {
	t.Helper()
	var cfg generatedDnsConfig
	if err := json.Unmarshal(tmpl.DnsModuleConfig, &cfg); err != nil {
		t.Fatalf("decode dns module config: %v (%s)", err, tmpl.DnsModuleConfig)
	}
	return cfg
}

func withDnsRules(t *testing.T, rules []configure.DnsRule) {
	t.Helper()
	previous := configure.GetDnsRulesNotNil()
	if err := configure.SetDnsRules(rules); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := configure.SetDnsRules(previous); err != nil {
			t.Error(err)
		}
	})
}

func findGeneratedUpstream(cfg generatedDnsConfig, id string) (string, bool) {
	for _, u := range cfg.Upstreams {
		if u.ID == id {
			return u.Addr, true
		}
	}
	return "", false
}

func hasGeneratedRule(cfg generatedDnsConfig, id string) bool {
	for _, r := range cfg.Rules {
		if r.ID == id {
			return true
		}
	}
	return false
}

func TestGeneratedDnsModuleFallbackGroupFollowsMode(t *testing.T) {
	withDnsRules(t, []configure.DnsRule{})
	for _, tc := range []struct {
		name         string
		mode         configure.DnsFallbackMode
		wantFallback bool
	}{
		{"legacy empty defaults to system+public", "", true},
		{"system+public", configure.DnsFallbackSystemPublic, true},
		{"system", configure.DnsFallbackSystem, false},
		{"unknown fails closed to system", "future", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			resetSystemResolvers(t)
			if err := os.WriteFile(resolvPath, []byte("nameserver 192.0.2.53\n"), 0644); err != nil {
				t.Fatal(err)
			}
			setting := dnsModeSetting(configure.DnsModeService)
			setting.DnsFallbackMode = tc.mode
			tmpl := baseTemplate(t, setting)
			if err := tmpl.setDNS(nil); err != nil {
				t.Fatal(err)
			}
			cfg := decodeGeneratedDnsConfig(t, tmpl)
			if tc.wantFallback {
				if !reflect.DeepEqual(cfg.BootstrapFallbackDns, resolv.PublicFallbackServers()) {
					t.Fatalf("bootstrap_fallback_dns = %v, want the central public list", cfg.BootstrapFallbackDns)
				}
			} else if len(cfg.BootstrapFallbackDns) != 0 {
				t.Fatalf("bootstrap_fallback_dns = %v, want omitted/empty", cfg.BootstrapFallbackDns)
			}
			if !slices.Contains(cfg.BootstrapDns, "192.0.2.53:53") {
				t.Fatalf("bootstrap_dns = %v, want the system DNS server", cfg.BootstrapDns)
			}
			for _, public := range resolv.PublicFallbackServers() {
				if slices.Contains(cfg.BootstrapDns, public) {
					t.Fatalf("bootstrap_dns leaked public server %s: %v", public, cfg.BootstrapDns)
				}
			}
		})
	}
}

func TestNodeUpstreamFollowsDnsFallbackMode(t *testing.T) {
	infos := []serverInfo{{Info: &serverObj.V2Ray{Add: "node.example"}}}

	t.Run("system+public uses primary public when nothing else is usable", func(t *testing.T) {
		resetSystemResolvers(t)
		withDnsRules(t, []configure.DnsRule{})
		setting := dnsModeSetting(configure.DnsModeService)
		setting.DnsFallbackMode = configure.DnsFallbackSystemPublic
		tmpl := baseTemplate(t, setting)
		if err := tmpl.setDNS(infos); err != nil {
			t.Fatal(err)
		}
		cfg := decodeGeneratedDnsConfig(t, tmpl)
		addr, ok := findGeneratedUpstream(cfg, "upstream-node")
		if !ok || addr != resolv.PrimaryPublicFallbackServer() {
			t.Fatalf("upstream-node = %q (present=%v), want %q", addr, ok, resolv.PrimaryPublicFallbackServer())
		}
		if !hasGeneratedRule(cfg, "rule-node") {
			t.Fatal("rule-node missing in system+public mode")
		}
	})

	t.Run("system omits auto node rule rather than leaking public DNS", func(t *testing.T) {
		resetSystemResolvers(t)
		withDnsRules(t, []configure.DnsRule{})
		setting := dnsModeSetting(configure.DnsModeService)
		setting.DnsFallbackMode = configure.DnsFallbackSystem
		tmpl := baseTemplate(t, setting)
		if err := tmpl.setDNS(infos); err != nil {
			t.Fatal(err)
		}
		cfg := decodeGeneratedDnsConfig(t, tmpl)
		if addr, ok := findGeneratedUpstream(cfg, "upstream-node"); ok {
			t.Fatalf("system mode injected upstream-node %q", addr)
		}
		if hasGeneratedRule(cfg, "rule-node") {
			t.Fatal("system mode injected rule-node")
		}
		if len(cfg.Upstreams) == 0 {
			t.Fatal("system mode broke the rest of the generated config")
		}
		if len(cfg.BootstrapFallbackDns) != 0 {
			t.Fatalf("system mode configured public bootstrap fallback: %v", cfg.BootstrapFallbackDns)
		}
	})

	for _, mode := range []configure.DnsFallbackMode{configure.DnsFallbackSystem, configure.DnsFallbackSystemPublic} {
		t.Run("usable system DNS preferred in "+string(mode), func(t *testing.T) {
			resetSystemResolvers(t)
			if err := os.WriteFile(resolvPath, []byte("nameserver 192.0.2.53\n"), 0644); err != nil {
				t.Fatal(err)
			}
			withDnsRules(t, []configure.DnsRule{})
			setting := dnsModeSetting(configure.DnsModeService)
			setting.DnsFallbackMode = mode
			tmpl := baseTemplate(t, setting)
			if err := tmpl.setDNS(infos); err != nil {
				t.Fatal(err)
			}
			cfg := decodeGeneratedDnsConfig(t, tmpl)
			addr, ok := findGeneratedUpstream(cfg, "upstream-node")
			if !ok || addr != "192.0.2.53:53" {
				t.Fatalf("upstream-node = %q (present=%v), want system DNS 192.0.2.53:53", addr, ok)
			}
		})
	}

	t.Run("system mode uses a direct upstream", func(t *testing.T) {
		resetSystemResolvers(t)
		withDnsRules(t, []configure.DnsRule{{Upstream: "198.51.100.5", Outbound: "direct"}})
		setting := dnsModeSetting(configure.DnsModeService)
		setting.DnsFallbackMode = configure.DnsFallbackSystem
		tmpl := baseTemplate(t, setting)
		if err := tmpl.setDNS(infos); err != nil {
			t.Fatal(err)
		}
		cfg := decodeGeneratedDnsConfig(t, tmpl)
		addr, ok := findGeneratedUpstream(cfg, "upstream-node")
		if !ok || addr != "198.51.100.5:53" {
			t.Fatalf("upstream-node = %q (present=%v), want direct upstream 198.51.100.5:53", addr, ok)
		}
	})
}

func TestResolvPublicFallbackCallbackFollowsSetting(t *testing.T) {
	previous := configure.GetSettingNotNil()
	t.Cleanup(func() { _ = configure.SetSetting(previous) })
	setting := *previous
	setting.DnsFallbackMode = configure.DnsFallbackSystem
	if err := configure.SetSetting(&setting); err != nil {
		t.Fatal(err)
	}
	if resolv.PublicFallbackEnabled() {
		t.Fatal("resolv public fallback enabled in system mode")
	}
	setting.DnsFallbackMode = configure.DnsFallbackSystemPublic
	if err := configure.SetSetting(&setting); err != nil {
		t.Fatal(err)
	}
	if !resolv.PublicFallbackEnabled() {
		t.Fatal("resolv public fallback disabled in system+public mode")
	}
}
