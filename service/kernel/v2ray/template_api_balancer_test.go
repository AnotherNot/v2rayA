package v2ray

import (
	"testing"
	"time"

	"github.com/v2rayA/v2rayA/db/configure"
	"github.com/v2rayA/v2rayA/kernel/coreObj"
)

// A random group reaches the core as a balancer with the random strategy. An
// explicit fallback enables health filtering, so the observer is expected.
func TestRandomGroupGeneratesBalancerWithFallbackObserver(t *testing.T) {
	tmpl := baseTemplate(t, configure.NewSetting())
	tmpl.Outbounds = []coreObj.OutboundObject{
		{Tag: "proxy", Protocol: "vless"},
		{Tag: "direct", Protocol: "freedom"},
		{Tag: "member", Protocol: "vless", Balancers: []string{"regional"}},
	}
	data := &ServerData{
		OutboundName2Setting: map[string]configure.OutboundSetting{
			"regional": {
				ProbeURL:      "",
				ProbeInterval: "",
				Type:          configure.Random,
			},
		},
	}
	if _, err := tmpl.SetAPI(data); err != nil {
		t.Fatal(err)
	}
	var balancer *coreObj.Balancer
	for i := range tmpl.Routing.Balancers {
		if tmpl.Routing.Balancers[i].Tag == "regional" {
			balancer = &tmpl.Routing.Balancers[i]
		}
	}
	if balancer == nil {
		t.Fatal("no balancer for the random group")
	}
	if balancer.Strategy.Type != "random" {
		t.Fatalf("balancer strategy = %q, want random", balancer.Strategy.Type)
	}
	found := false
	if tmpl.MultiObservatory != nil {
		for _, o := range tmpl.MultiObservatory.Observers {
			if o.Tag == "regional" {
				found = true
				interval, err := time.ParseDuration(o.Settings.ProbeInterval)
				wantInterval, _ := time.ParseDuration(configure.DefaultProbeInterval)
				if o.Settings.ProbeURL != configure.DefaultProbeURL || err != nil || interval != wantInterval {
					t.Fatalf("observer settings = %+v, want default probe URL and interval", o.Settings)
				}
			}
		}
	}
	if !found {
		t.Fatal("the random group has no observatory observer for its fallback")
	}
	if balancer.FallbackTag == "" {
		t.Fatal("the random group has no fallback tag")
	}
}
