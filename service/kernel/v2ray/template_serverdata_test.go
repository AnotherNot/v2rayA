package v2ray

import (
	"testing"

	"github.com/v2rayA/v2rayA/db/configure"
	"github.com/v2rayA/v2rayA/kernel/serverObj"
)

// A node connected to two groups occurs twice in serverInfos. Its occurrences
// must stay one linked outbound so both groups get a balancer entry; otherwise
// resolveOutbounds silently drops one group and RoutingA rejects its rules.
func TestSharedNodeKeepsBalancersForEveryGroup(t *testing.T) {
	shared := &serverObj.V2Ray{
		Protocol:               "vless",
		Add:                    "example.com",
		Port:                   "443",
		ID:                     "b831381d-6324-4d53-ad4f-8cda48b30811",
		Net:                    "xhttp",
		TLS:                    "tls",
		XHTTPMode:              "packet-up",
		XHTTPHeaders:           `{"X-Own":"1","User-Agent":"agent"}`,
		XPaddingBytesFrom:      100,
		XPaddingBytesTo:        200,
		XPaddingKey:            "x_padding",
		XPaddingHeader:         "Referer",
		XPaddingPlacement:      "cookie",
		XPaddingMethod:         "tokenish",
		UplinkHTTPMethod:       "POST",
		ScMaxEachPostBytesFrom: 1000,
		ScMaxEachPostBytesTo:   2000,
		XmuxMaxConcurFrom:      4,
		XmuxMaxConcurTo:        8,
		NoGRPCHeader:           true,
		DownloadSettings:       `{"address":"dl.example.com","port":443,"network":"xhttp"}`,
	}
	other := &serverObj.SOCKS{Name: "other", Server: "192.0.2.2", Port: 1080, Protocol: "socks5"}
	infos := []serverInfo{
		{Info: shared, OutboundName: "proxy"},
		{Info: other, OutboundName: "proxy"},
		{Info: shared, OutboundName: "work"},
	}
	for i := range 50 {
		data := NewServerData(infos)
		if got := len(data.Link2ServerInfos); got != 2 {
			t.Fatalf("call %d: Link2ServerInfos has %d entries, want 2", i, got)
		}
		tmpl := NewEmptyTemplate(configure.NewSetting())
		if _, _, err := tmpl.resolveOutbounds(data); err != nil {
			t.Fatalf("call %d: resolveOutbounds: %v", i, err)
		}
		outbounds := tmpl.outNames()
		for _, group := range []string{"proxy", "work"} {
			if _, ok := outbounds[group]; !ok {
				t.Fatalf("call %d: outNames()=%v missing group %q", i, outbounds, group)
			}
		}
	}
}
