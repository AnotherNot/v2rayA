package configure

import (
	"github.com/v2rayA/v2rayA/common"
	"github.com/v2rayA/v2rayA/kernel/ipforward"
	"github.com/v2rayA/v2rayA/pkg/util/log"
	"strconv"
	"strings"
	"time"
)

type Setting struct {
	NodeProbeMode                      string          `json:"nodeProbeMode"`
	NodeProbeURL                       string          `json:"nodeProbeUrl"`
	LogLevel                           string          `json:"logLevel"`
	RulePortMode                       RulePortMode    `json:"pacMode"`
	ProxyModeWhenSubscribe             ProxyMode       `json:"proxyModeWhenSubscribe"`
	GFWListAutoUpdateMode              AutoUpdateMode  `json:"pacAutoUpdateMode"`
	GFWListAutoUpdateIntervalHour      int             `json:"pacAutoUpdateIntervalHour"`
	SubscriptionAutoUpdateMode         AutoUpdateMode  `json:"subscriptionAutoUpdateMode"`
	SubscriptionAutoUpdateIntervalHour int             `json:"subscriptionAutoUpdateIntervalHour"`
	TcpFastOpen                        DefaultYesNo    `json:"tcpFastOpen"`
	MuxOn                              DefaultYesNo    `json:"muxOn"`
	Mux                                int             `json:"mux"`
	InboundSniffing                    InboundSniffing `json:"inboundSniffing"`
	Transparent                        TransparentMode `json:"transparent"`
	DnsHijack                          DefaultYesNo    `json:"dnsHijack"`
	DnsMode                            DnsMode         `json:"dnsMode"`
	IpForward                          bool            `json:"ipforward"`
	RouteOnly                          bool            `json:"routeOnly"`
	PortSharing                        bool            `json:"portSharing"`
	PortSharingUsername                string          `json:"portSharingUsername"`
	PortSharingPassword                string          `json:"portSharingPassword"`
	TransparentType                    TransparentType `json:"transparentType"`
	TproxyExcludedInterfaces           string          `json:"tproxyExcludedInterfaces"`
	TunAutoRoute                       bool            `json:"tunAutoRoute"`
	TunRouteShellType                  string          `json:"tunRouteShellType"`
	TunRouteShellPath                  string          `json:"tunRouteShellPath"`
	TunSetupScript                     string          `json:"tunSetupScript"`
	TunTeardownScript                  string          `json:"tunTeardownScript"`
	TunExcludeProcesses                string          `json:"tunExcludeProcesses"`
	// AppRouterUnknownOwner is what happens to a connection whose owning
	// program cannot be identified. Two answers are safe: leave it alone, or
	// refuse it. Guessing would apply a rule to a program it does not name.
	AppRouterUnknownOwner AppRouterUnknownOwner `json:"appRouterUnknownOwner"`
	SsBackend                          string          `json:"ssBackend"`
	TrojanBackend                      string          `json:"trojanBackend"`
	// 新 DNS 模块监听配置
	DnsListenAddr string `json:"dnsListenAddr"` // 监听地址，默认 "0.0.0.0:52353"

	// DNS 缓存配置
	DnsCacheEnabled  bool `json:"dnsCacheEnabled"`  // 启用缓存，默认 true
	DnsCacheSize     int  `json:"dnsCacheSize"`     // 缓存大小，默认 4096
	DnsCacheMinTTL   int  `json:"dnsCacheMinTTL"`   // 最小 TTL，默认 60
	DnsCacheMaxTTL   int  `json:"dnsCacheMaxTTL"`   // 最大 TTL，默认 86400
	DnsPrefetch      bool `json:"dnsPrefetch"`      // 启用预取，默认 true
	DnsNegativeCache bool `json:"dnsNegativeCache"` // 启用负缓存，默认 true
}

func NewSetting() (setting *Setting) {
	return &Setting{
		LogLevel:                           "info",
		RulePortMode:                       AllowlistMode,
		ProxyModeWhenSubscribe:             ProxyModeDirect,
		GFWListAutoUpdateMode:              NotAutoUpdate,
		GFWListAutoUpdateIntervalHour:      0,
		SubscriptionAutoUpdateMode:         NotAutoUpdate,
		SubscriptionAutoUpdateIntervalHour: 0,
		TcpFastOpen:                        Default,
		MuxOn:                              No,
		Mux:                                8,
		InboundSniffing:                    "http,tls,quic",
		Transparent:                        TransparentClose,
		DnsHijack:                          Yes,
		IpForward:                          ipforward.IsIpForwardOn(),
		PortSharing:                        false,
		TransparentType:                    TransparentRedirect,
		TproxyExcludedInterfaces:           defaultTproxyExcludedInterfaces(common.IsOpenWrt()),
		TunAutoRoute:                       true,
		AppRouterUnknownOwner:              AppRouterOwnerDirect,
		// 新 DNS 模块默认值
		DnsListenAddr:    "0.0.0.0:52353",
		DnsCacheEnabled:  true,
		DnsCacheSize:     4096,
		DnsCacheMinTTL:   60,
		DnsCacheMaxTTL:   86400,
		DnsPrefetch:      true,
		DnsNegativeCache: true,
	}
}

const legacyTproxyExcludedInterfaces = "docker*,veth*,wg*,ppp*,br-*"

func defaultTproxyExcludedInterfaces(openwrt bool) string {
	if openwrt {
		return "docker*,veth*,wg*,ppp*"
	}
	return legacyTproxyExcludedInterfaces
}

// MigrateOpenWrtBridgeExclusion updates only the exact historical default.
// Explicit custom interface lists are left untouched.
func MigrateOpenWrtBridgeExclusion(setting *Setting, openwrt bool) bool {
	if !openwrt || setting == nil || setting.TproxyExcludedInterfaces != legacyTproxyExcludedInterfaces {
		return false
	}
	setting.TproxyExcludedInterfaces = defaultTproxyExcludedInterfaces(true)
	return true
}

func (s *Setting) FillEmpty() {
	if err := common.FillEmpty(s, GetSettingNotNil()); err != nil {
		log.Warn("FillEmpty: %v:", err)
	}
}

type CustomPac struct {
	DefaultProxyMode RoutingDefaultProxyMode `json:"defaultProxyMode"` //默认路由规则, proxy还是direct
	RoutingRules     []RoutingRule           `json:"routingRules"`
}

// v2rayTmpl.RoutingRule的前端友好版本
type RoutingRule struct {
	Filename  string       `json:"filename"`  //SiteDAT文件名
	Tags      []string     `json:"tags"`      //SiteDAT文件的标签
	MatchType PacMatchType `json:"matchType"` //是domain匹配还是ip匹配
	RuleType  PacRuleType  `json:"ruleType"`  //在名单上的项进行直连、代理还是拦截
}

// IntervalHours converts a stored auto-update interval to a ticker period.
// time.Ticker.Reset panics on a non-positive duration, and a 0 or negative
// hour count can be stored by an old GUI or a hand-edited database; such a
// value falls back to one hour instead of crashing every start.
func IntervalHours(hours int) time.Duration {
	if hours <= 0 {
		hours = 1
	}
	return time.Duration(hours) * time.Hour
}

// DnsModulePort is the port of DnsListenAddr, 52353 when unset or unparsable.
// The DNS REDIRECT and TPROXY rules and the module's listeners all take it
// from here.
func (s *Setting) DnsModulePort() string {
	i := strings.LastIndexByte(s.DnsListenAddr, ':')
	if i < 0 || i+1 >= len(s.DnsListenAddr) {
		return "52353"
	}
	raw := s.DnsListenAddr[i+1:]
	// Atoi accepts "+1" and "-1"; the rule generator and the listener need
	// the canonical decimal form of a bindable port.
	for _, r := range raw {
		if r < '0' || r > '9' {
			return "52353"
		}
	}
	port, err := strconv.Atoi(raw)
	if err != nil || port < 1 || port > 65535 {
		return "52353"
	}
	return strconv.Itoa(port)
}
