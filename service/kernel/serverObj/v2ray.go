package serverObj

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	jsoniter "github.com/json-iterator/go"
	"github.com/tidwall/gjson"
	"github.com/v2rayA/v2rayA/common"
	"github.com/v2rayA/v2rayA/common/ntp"
	"github.com/v2rayA/v2rayA/kernel/coreObj"
	"github.com/v2rayA/v2rayA/pkg/util/log"
)

func init() {
	FromLinkRegister("vmess", NewV2Ray)
	FromLinkRegister("vless", NewV2Ray)
	EmptyRegister("vmess", func() (ServerObj, error) {
		return new(V2Ray), nil
	})
	EmptyRegister("vless", func() (ServerObj, error) {
		return new(V2Ray), nil
	})
}

type V2Ray struct {
	Ps                     string `json:"ps"`
	Add                    string `json:"add"`
	Port                   string `json:"port"`
	ID                     string `json:"id"`
	Aid                    string `json:"aid"`
	Security               string `json:"scy"`
	Net                    string `json:"net"`
	Type                   string `json:"type"`
	Host                   string `json:"host"`
	SNI                    string `json:"sni,omitempty"`
	Path                   string `json:"path"`
	TLS                    string `json:"tls"`
	Fingerprint            string `json:"fingerprint,omitempty"`
	PublicKey              string `json:"pbk,omitempty"`
	ShortId                string `json:"sid,omitempty"`
	SpiderX                string `json:"spx,omitempty"`
	Mldsa65Verify          string `json:"pqv,omitempty"`
	Encryption             string `json:"encryption,omitempty"`
	Flow                   string `json:"flow,omitempty"`
	Alpn                   string `json:"alpn,omitempty"`
	ECHConfigList          string `json:"echConfigList,omitempty"`
	PinnedPeerCertSha256   string `json:"pinnedPeerCertSha256,omitempty"`
	VerifyPeerCertByName   string `json:"verifyPeerCertByName,omitempty"`
	Key                    string `json:"key,omitempty"`
	QuicSecurity           string `json:"quicSecurity"`
	XHTTPMode              string `json:"xhttpMode,omitempty"`
	XHTTPHeaders           string `json:"xhttpHeaders,omitempty"` // JSON-encoded map[string]string
	NoGRPCHeader           bool   `json:"noGRPCHeader,omitempty"`
	NoSSEHeader            bool   `json:"noSSEHeader,omitempty"`
	UplinkHTTPMethod       string `json:"uplinkHTTPMethod,omitempty"`
	ScMaxEachPostBytesFrom int    `json:"scMaxEachPostBytesFrom,omitempty"`
	ScMaxEachPostBytesTo   int    `json:"scMaxEachPostBytesTo,omitempty"`
	ScMinPostsIntervalFrom int    `json:"scMinPostsIntervalFrom,omitempty"`
	ScMinPostsIntervalTo   int    `json:"scMinPostsIntervalTo,omitempty"`
	ScMaxBufferedPosts     int    `json:"scMaxBufferedPosts,omitempty"`
	ScStreamUpServerFrom   int    `json:"scStreamUpServerFrom,omitempty"`
	ScStreamUpServerTo     int    `json:"scStreamUpServerTo,omitempty"`
	XPaddingBytesFrom      int    `json:"xPaddingBytesFrom,omitempty"`
	XPaddingBytesTo        int    `json:"xPaddingBytesTo,omitempty"`
	XPaddingObfsMode       bool   `json:"xPaddingObfsMode,omitempty"`
	XPaddingKey            string `json:"xPaddingKey,omitempty"`
	XPaddingHeader         string `json:"xPaddingHeader,omitempty"`
	XPaddingPlacement      string `json:"xPaddingPlacement,omitempty"`
	XPaddingMethod         string `json:"xPaddingMethod,omitempty"`
	XmuxMaxConcurFrom      int    `json:"xmuxMaxConcurFrom,omitempty"`
	XmuxMaxConcurTo        int    `json:"xmuxMaxConcurTo,omitempty"`
	XmuxMaxConnFrom        int    `json:"xmuxMaxConnFrom,omitempty"`
	XmuxMaxConnTo          int    `json:"xmuxMaxConnTo,omitempty"`
	XmuxCMaxReuseFrom      int    `json:"xmuxCMaxReuseFrom,omitempty"`
	XmuxCMaxReuseTo        int    `json:"xmuxCMaxReuseTo,omitempty"`
	XmuxHMaxReqFrom        int    `json:"xmuxHMaxReqFrom,omitempty"`
	XmuxHMaxReqTo          int    `json:"xmuxHMaxReqTo,omitempty"`
	XmuxHMaxReusableFrom   int    `json:"xmuxHMaxReusableFrom,omitempty"`
	XmuxHMaxReusableTo     int    `json:"xmuxHMaxReusableTo,omitempty"`
	XmuxHKeepAlive         int64  `json:"xmuxHKeepAlive,omitempty"`
	SessionIDPlacement     string `json:"sessionIDPlacement,omitempty"`
	SessionIDKey           string `json:"sessionIDKey,omitempty"`
	SessionIDTable         string `json:"sessionIDTable,omitempty"`
	SessionIDLengthFrom    int    `json:"sessionIDLengthFrom,omitempty"`
	SessionIDLengthTo      int    `json:"sessionIDLengthTo,omitempty"`
	SeqPlacement           string `json:"seqPlacement,omitempty"`
	SeqKey                 string `json:"seqKey,omitempty"`
	UplinkDataPlacement    string `json:"uplinkDataPlacement,omitempty"`
	UplinkDataKey          string `json:"uplinkDataKey,omitempty"`
	UplinkChunkSizeFrom    int    `json:"uplinkChunkSizeFrom,omitempty"`
	UplinkChunkSizeTo      int    `json:"uplinkChunkSizeTo,omitempty"`
	DownloadSettings       string `json:"downloadSettings,omitempty"` // JSON-encoded XHTTPDownloadSettings
	SupportX25519MLKEM768  bool   `json:"supportX25519MLKEM768,omitempty"`
	MaxEarlyData           string `json:"maxEarlyData,omitempty"`        // WebSocket Early Data 最大字节数
	EarlyDataHeaderName    string `json:"earlyDataHeaderName,omitempty"` // WebSocket Early Data 头部名称
	MultiMode              string `json:"multiMode,omitempty"`           // gRPC MultiMode
	IdleTimeout            string `json:"idleTimeout,omitempty"`         // gRPC IdleTimeout (秒)
	HealthCheckTimeout     string `json:"healthCheckTimeout,omitempty"`  // gRPC HealthCheckTimeout (秒)
	PermitWithoutStream    string `json:"permitWithoutStream,omitempty"` // gRPC PermitWithoutStream
	InitialWindowsSize     string `json:"initialWindowsSize,omitempty"`  // gRPC InitialWindowsSize
	V                      string `json:"v"`
	Protocol               string `json:"protocol"`
}

// queryInt parses an integer query parameter; returns 0 if missing or invalid.
func queryInt(u *url.URL, key string) int {
	v := u.Query().Get(key)
	if v == "" {
		return 0
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return 0
	}
	return n
}

// parse3XuiXHTTPRange parses a range the way the core does (a plain integer
// or an "a-b" string); ok is false for an empty or unparseable value.
func parse3XuiXHTTPRange(value string) (from, to int, ok bool) {
	if value == "" {
		return 0, 0, false
	}
	from, to, err := coreObj.ParseRangeString(value)
	if err != nil {
		return 0, 0, false
	}
	return from, to, true
}

// xhttpRangeValue formats a range the way xray-core accepts it in JSON and
// 3x-ui writes it in a share link: "a-b", or a plain number when both ends
// match.
func xhttpRangeValue(from, to int) string {
	if from == to {
		return strconv.Itoa(from)
	}
	return fmt.Sprintf("%d-%d", from, to)
}

// parseXHTTPDownloadSettings decodes the JSON-encoded downloadSettings block
// stored on V2Ray. Empty, malformed or empty-object input yields nil.
func parseXHTTPDownloadSettings(raw string) *coreObj.XHTTPDownloadSettings {
	if raw == "" {
		return nil
	}
	var ds coreObj.XHTTPDownloadSettings
	if err := jsoniter.UnmarshalFromString(raw, &ds); err != nil {
		return nil
	}
	b, err := jsoniter.Marshal(ds)
	if err != nil || string(b) == "{}" {
		return nil
	}
	return &ds
}

// build3XuiXHTTPExtra builds the "extra" JSON blob 3x-ui puts into an XHTTP
// share link: the xray-core field names of the settings that are not already
// top-level query parameters. It mirrors 3x-ui's buildXhttpExtra, including
// the legacy sessionPlacement/sessionKey aliases and dropping a "host" entry
// from headers (host is a top-level parameter).
func build3XuiXHTTPExtra(v *V2Ray) map[string]interface{} {
	extra := map[string]interface{}{}
	if v.XHTTPMode != "" {
		extra["mode"] = v.XHTTPMode
	}
	if v.XPaddingBytesFrom != 0 || v.XPaddingBytesTo != 0 {
		extra["xPaddingBytes"] = xhttpRangeValue(v.XPaddingBytesFrom, v.XPaddingBytesTo)
	}
	if v.XPaddingObfsMode {
		extra["xPaddingObfsMode"] = true
		if v.XPaddingKey != "" {
			extra["xPaddingKey"] = v.XPaddingKey
		}
		if v.XPaddingHeader != "" {
			extra["xPaddingHeader"] = v.XPaddingHeader
		}
		if v.XPaddingPlacement != "" {
			extra["xPaddingPlacement"] = v.XPaddingPlacement
		}
		if v.XPaddingMethod != "" {
			extra["xPaddingMethod"] = v.XPaddingMethod
		}
	}
	if v.UplinkHTTPMethod != "" {
		extra["uplinkHTTPMethod"] = v.UplinkHTTPMethod
	}
	if v.SessionIDPlacement != "" {
		extra["sessionIDPlacement"] = v.SessionIDPlacement
		extra["sessionPlacement"] = v.SessionIDPlacement
	}
	if v.SessionIDKey != "" {
		extra["sessionIDKey"] = v.SessionIDKey
		extra["sessionKey"] = v.SessionIDKey
	}
	if v.SessionIDTable != "" {
		extra["sessionIDTable"] = v.SessionIDTable
	}
	if v.SessionIDLengthFrom != 0 || v.SessionIDLengthTo != 0 {
		extra["sessionIDLength"] = xhttpRangeValue(v.SessionIDLengthFrom, v.SessionIDLengthTo)
	}
	if v.SeqPlacement != "" {
		extra["seqPlacement"] = v.SeqPlacement
	}
	if v.SeqKey != "" {
		extra["seqKey"] = v.SeqKey
	}
	if v.UplinkDataPlacement != "" {
		extra["uplinkDataPlacement"] = v.UplinkDataPlacement
	}
	if v.UplinkDataKey != "" {
		extra["uplinkDataKey"] = v.UplinkDataKey
	}
	if v.UplinkChunkSizeFrom != 0 || v.UplinkChunkSizeTo != 0 {
		extra["uplinkChunkSize"] = xhttpRangeValue(v.UplinkChunkSizeFrom, v.UplinkChunkSizeTo)
	}
	// xray-core's own defaults are redundant on the wire; 3x-ui filters them
	// so old panels do not reintroduce a known DPI fingerprint.
	if v.ScMaxEachPostBytesFrom != 0 || v.ScMaxEachPostBytesTo != 0 {
		if value := xhttpRangeValue(v.ScMaxEachPostBytesFrom, v.ScMaxEachPostBytesTo); value != "1000000" {
			extra["scMaxEachPostBytes"] = value
		}
	}
	if v.ScMinPostsIntervalFrom != 0 || v.ScMinPostsIntervalTo != 0 {
		if value := xhttpRangeValue(v.ScMinPostsIntervalFrom, v.ScMinPostsIntervalTo); value != "30" {
			extra["scMinPostsIntervalMs"] = value
		}
	}
	if v.ScMaxBufferedPosts > 0 {
		extra["scMaxBufferedPosts"] = v.ScMaxBufferedPosts
	}
	if v.ScStreamUpServerFrom != 0 || v.ScStreamUpServerTo != 0 {
		extra["scStreamUpServerSecs"] = xhttpRangeValue(v.ScStreamUpServerFrom, v.ScStreamUpServerTo)
	}
	if v.NoGRPCHeader {
		extra["noGRPCHeader"] = true
	}
	if v.NoSSEHeader {
		extra["noSSEHeader"] = true
	}
	xmux := map[string]interface{}{}
	if v.XmuxMaxConcurFrom != 0 || v.XmuxMaxConcurTo != 0 {
		xmux["maxConcurrency"] = xhttpRangeValue(v.XmuxMaxConcurFrom, v.XmuxMaxConcurTo)
	}
	if v.XmuxMaxConnFrom != 0 || v.XmuxMaxConnTo != 0 {
		xmux["maxConnections"] = xhttpRangeValue(v.XmuxMaxConnFrom, v.XmuxMaxConnTo)
	}
	if v.XmuxCMaxReuseFrom != 0 || v.XmuxCMaxReuseTo != 0 {
		xmux["cMaxReuseTimes"] = xhttpRangeValue(v.XmuxCMaxReuseFrom, v.XmuxCMaxReuseTo)
	}
	if v.XmuxHMaxReqFrom != 0 || v.XmuxHMaxReqTo != 0 {
		xmux["hMaxRequestTimes"] = xhttpRangeValue(v.XmuxHMaxReqFrom, v.XmuxHMaxReqTo)
	}
	if v.XmuxHMaxReusableFrom != 0 || v.XmuxHMaxReusableTo != 0 {
		xmux["hMaxReusableSecs"] = xhttpRangeValue(v.XmuxHMaxReusableFrom, v.XmuxHMaxReusableTo)
	}
	if v.XmuxHKeepAlive != 0 {
		xmux["hKeepAlivePeriod"] = v.XmuxHKeepAlive
	}
	if len(xmux) > 0 {
		extra["xmux"] = xmux
	}
	if v.XHTTPHeaders != "" {
		var headers map[string]string
		if err := jsoniter.UnmarshalFromString(v.XHTTPHeaders, &headers); err == nil {
			out := map[string]string{}
			for k, val := range headers {
				if strings.EqualFold(k, "host") {
					continue
				}
				out[k] = val
			}
			if len(out) > 0 {
				extra["headers"] = out
			}
		}
	}
	if !strings.EqualFold(v.XHTTPMode, "stream-one") {
		if ds := parseXHTTPDownloadSettings(v.DownloadSettings); ds != nil {
			extra["downloadSettings"] = ds
		}
	}
	return extra
}

// apply3XuiXHTTPParams fills the XHTTP fields from the parameter scheme
// 3x-ui uses for its share links: a top-level "mode" instead of "xhttpMode",
// a snake_case "x_padding_bytes", and the remaining settings packed into an
// "extra" JSON blob that carries the core's own field names — the ranges,
// the xmux settings, and the headers, padding, noGRPCHeader, noSSEHeader and
// uplinkHTTPMethod scalars. Each field is filled only when v2rayA's own
// parameters (read first) left it unset, so a link carrying both styles
// keeps the v2rayA values.
func apply3XuiXHTTPParams(data *V2Ray, q url.Values) {
	if data.XHTTPMode == "auto" {
		if mode := q.Get("mode"); mode != "" {
			data.XHTTPMode = mode
		}
	}
	if data.XPaddingBytesFrom == 0 && data.XPaddingBytesTo == 0 {
		if from, to, ok := parse3XuiXHTTPRange(q.Get("x_padding_bytes")); ok {
			data.XPaddingBytesFrom, data.XPaddingBytesTo = from, to
		}
	}
	// 3x-ui accepts these as flat query parameters too; the extra blob
	// fills whatever the link did not carry directly.
	flatSessionPlacement := q.Get("sessionIDPlacement")
	if flatSessionPlacement == "" {
		flatSessionPlacement = q.Get("sessionPlacement")
	}
	if data.SessionIDPlacement == "" {
		data.SessionIDPlacement = flatSessionPlacement
	}
	flatSessionKey := q.Get("sessionIDKey")
	if flatSessionKey == "" {
		flatSessionKey = q.Get("sessionKey")
	}
	if data.SessionIDKey == "" {
		data.SessionIDKey = flatSessionKey
	}
	if data.SessionIDTable == "" {
		data.SessionIDTable = q.Get("sessionIDTable")
	}
	if data.SessionIDLengthFrom == 0 && data.SessionIDLengthTo == 0 {
		if from, to, ok := parse3XuiXHTTPRange(q.Get("sessionIDLength")); ok {
			data.SessionIDLengthFrom, data.SessionIDLengthTo = from, to
		}
	}
	if data.SeqPlacement == "" {
		data.SeqPlacement = q.Get("seqPlacement")
	}
	if data.SeqKey == "" {
		data.SeqKey = q.Get("seqKey")
	}
	if data.UplinkDataPlacement == "" {
		data.UplinkDataPlacement = q.Get("uplinkDataPlacement")
	}
	if data.UplinkDataKey == "" {
		data.UplinkDataKey = q.Get("uplinkDataKey")
	}
	if data.UplinkChunkSizeFrom == 0 && data.UplinkChunkSizeTo == 0 {
		if from, to, ok := parse3XuiXHTTPRange(q.Get("uplinkChunkSize")); ok {
			data.UplinkChunkSizeFrom, data.UplinkChunkSizeTo = from, to
		}
	}
	extra := q.Get("extra")
	if extra == "" {
		return
	}
	get := func(path string) string { return gjson.Get(extra, path).String() }
	if data.ScMaxEachPostBytesFrom == 0 && data.ScMaxEachPostBytesTo == 0 {
		if from, to, ok := parse3XuiXHTTPRange(get("scMaxEachPostBytes")); ok {
			data.ScMaxEachPostBytesFrom, data.ScMaxEachPostBytesTo = from, to
		}
	}
	if data.ScMinPostsIntervalFrom == 0 && data.ScMinPostsIntervalTo == 0 {
		if from, to, ok := parse3XuiXHTTPRange(get("scMinPostsIntervalMs")); ok {
			data.ScMinPostsIntervalFrom, data.ScMinPostsIntervalTo = from, to
		}
	}
	if data.ScMaxBufferedPosts == 0 {
		if v, _, ok := parse3XuiXHTTPRange(get("scMaxBufferedPosts")); ok && v > 0 {
			data.ScMaxBufferedPosts = v
		}
	}
	if data.ScStreamUpServerFrom == 0 && data.ScStreamUpServerTo == 0 {
		if from, to, ok := parse3XuiXHTTPRange(get("scStreamUpServerSecs")); ok {
			data.ScStreamUpServerFrom, data.ScStreamUpServerTo = from, to
		}
	}
	if data.XPaddingBytesFrom == 0 && data.XPaddingBytesTo == 0 {
		if from, to, ok := parse3XuiXHTTPRange(get("xPaddingBytes")); ok {
			data.XPaddingBytesFrom, data.XPaddingBytesTo = from, to
		}
	}
	if !q.Has("xPaddingObfsMode") {
		data.XPaddingObfsMode = gjson.Get(extra, "xPaddingObfsMode").Bool()
	}
	if data.XPaddingKey == "" {
		data.XPaddingKey = get("xPaddingKey")
	}
	if data.XPaddingHeader == "" {
		data.XPaddingHeader = get("xPaddingHeader")
	}
	if data.XPaddingPlacement == "" {
		data.XPaddingPlacement = get("xPaddingPlacement")
	}
	if data.XPaddingMethod == "" {
		data.XPaddingMethod = get("xPaddingMethod")
	}
	if data.XmuxMaxConcurFrom == 0 && data.XmuxMaxConcurTo == 0 {
		if from, to, ok := parse3XuiXHTTPRange(get("xmux.maxConcurrency")); ok {
			data.XmuxMaxConcurFrom, data.XmuxMaxConcurTo = from, to
		}
	}
	if data.XmuxMaxConnFrom == 0 && data.XmuxMaxConnTo == 0 {
		if from, to, ok := parse3XuiXHTTPRange(get("xmux.maxConnections")); ok {
			data.XmuxMaxConnFrom, data.XmuxMaxConnTo = from, to
		}
	}
	if data.XmuxCMaxReuseFrom == 0 && data.XmuxCMaxReuseTo == 0 {
		if from, to, ok := parse3XuiXHTTPRange(get("xmux.cMaxReuseTimes")); ok {
			data.XmuxCMaxReuseFrom, data.XmuxCMaxReuseTo = from, to
		}
	}
	if data.XmuxHMaxReqFrom == 0 && data.XmuxHMaxReqTo == 0 {
		if from, to, ok := parse3XuiXHTTPRange(get("xmux.hMaxRequestTimes")); ok {
			data.XmuxHMaxReqFrom, data.XmuxHMaxReqTo = from, to
		}
	}
	if data.XmuxHMaxReusableFrom == 0 && data.XmuxHMaxReusableTo == 0 {
		if from, to, ok := parse3XuiXHTTPRange(get("xmux.hMaxReusableSecs")); ok {
			data.XmuxHMaxReusableFrom, data.XmuxHMaxReusableTo = from, to
		}
	}
	if data.XmuxHKeepAlive == 0 {
		if v, _, ok := parse3XuiXHTTPRange(get("xmux.hKeepAlivePeriod")); ok && v > 0 {
			data.XmuxHKeepAlive = int64(v)
		}
	}
	if data.XHTTPHeaders == "" {
		if h := gjson.Get(extra, "headers"); len(h.Map()) > 0 {
			data.XHTTPHeaders = h.Raw
		}
	}
	if !q.Has("noGRPCHeader") {
		data.NoGRPCHeader = gjson.Get(extra, "noGRPCHeader").Bool()
	}
	if !q.Has("noSSEHeader") {
		data.NoSSEHeader = gjson.Get(extra, "noSSEHeader").Bool()
	}
	if data.UplinkHTTPMethod == "" {
		data.UplinkHTTPMethod = get("uplinkHTTPMethod")
	}
	if data.SessionIDPlacement == "" {
		data.SessionIDPlacement = get("sessionIDPlacement")
		if data.SessionIDPlacement == "" {
			data.SessionIDPlacement = get("sessionPlacement")
		}
	}
	if data.SessionIDKey == "" {
		data.SessionIDKey = get("sessionIDKey")
		if data.SessionIDKey == "" {
			data.SessionIDKey = get("sessionKey")
		}
	}
	if data.SessionIDTable == "" {
		data.SessionIDTable = get("sessionIDTable")
	}
	if data.SessionIDLengthFrom == 0 && data.SessionIDLengthTo == 0 {
		if from, to, ok := parse3XuiXHTTPRange(get("sessionIDLength")); ok {
			data.SessionIDLengthFrom, data.SessionIDLengthTo = from, to
		}
	}
	if data.SeqPlacement == "" {
		data.SeqPlacement = get("seqPlacement")
	}
	if data.SeqKey == "" {
		data.SeqKey = get("seqKey")
	}
	if data.UplinkDataPlacement == "" {
		data.UplinkDataPlacement = get("uplinkDataPlacement")
	}
	if data.UplinkDataKey == "" {
		data.UplinkDataKey = get("uplinkDataKey")
	}
	if data.UplinkChunkSizeFrom == 0 && data.UplinkChunkSizeTo == 0 {
		if from, to, ok := parse3XuiXHTTPRange(get("uplinkChunkSize")); ok {
			data.UplinkChunkSizeFrom, data.UplinkChunkSizeTo = from, to
		}
	}
	if data.DownloadSettings == "" {
		if ds := gjson.Get(extra, "downloadSettings"); ds.IsObject() {
			data.DownloadSettings = ds.Raw
		}
	}
}

func NewV2Ray(link string) (ServerObj, error) {
	if strings.HasPrefix(link, "vmess://") {
		return ParseVmessURL(link)
	} else if strings.HasPrefix(link, "vless://") {
		return ParseVlessURL(link)
	}
	return nil, fmt.Errorf("%w: expected a link starting with vmess:// or vless://", ErrInvalidParameter)
}

// rawQueryValue returns the first value of key with a literal "+" kept.
// An ECH config list is standard base64, and share links often carry it
// unescaped; Query() would turn each "+" into a space.
func rawQueryValue(rawQuery, key string) string {
	for _, pair := range strings.Split(rawQuery, "&") {
		k, v, _ := strings.Cut(pair, "=")
		if k != key {
			continue
		}
		if unescaped, err := url.PathUnescape(v); err == nil {
			return unescaped
		}
		return v
	}
	return ""
}

func ParseVlessURL(vless string) (data *V2Ray, err error) {
	u, err := url.Parse(vless)
	if err != nil {
		return nil, fmt.Errorf("%w: vless link is not a valid URL; expected vless://uuid@host:port: %v", ErrInvalidParameter, err)
	}
	if _, err := strconv.Atoi(u.Port()); err != nil {
		return nil, fmt.Errorf("%w: vless link for %q has a missing or invalid port; expected vless://uuid@host:port", ErrInvalidParameter, u.Hostname())
	}
	data = &V2Ray{
		Ps:            u.Fragment,
		Add:           u.Hostname(),
		Port:          u.Port(),
		ID:            u.User.Username(),
		Aid:           u.Query().Get("aid"),
		Net:           u.Query().Get("type"),
		Type:          u.Query().Get("headerType"),
		Host:          u.Query().Get("host"),
		SNI:           u.Query().Get("sni"),
		Path:          u.Query().Get("path"),
		TLS:           u.Query().Get("security"),
		Fingerprint:   u.Query().Get("fp"),
		PublicKey:     u.Query().Get("pbk"),
		ShortId:       u.Query().Get("sid"),
		SpiderX:       u.Query().Get("spx"),
		Mldsa65Verify: u.Query().Get("pqv"),
		// VLESS encryption ("none" or the key material of the new format).
		// Absent in links written before the format existed, so empty stays
		// empty here and the configuration defaults it.
		Encryption:           u.Query().Get("encryption"),
		Flow:                 u.Query().Get("flow"),
		Alpn:                 u.Query().Get("alpn"),
		ECHConfigList:        rawQueryValue(u.RawQuery, "ech"),
		PinnedPeerCertSha256: u.Query().Get("pinnedPeerCertSha256"),
		VerifyPeerCertByName: u.Query().Get("verifyPeerCertByName"),
		Key:                  u.Query().Get("key"),
		V:                    vless,
		Protocol:             "vless",
	}
	if supportMLKEM, err := strconv.ParseBool(u.Query().Get("support-x25519mlkem768")); err == nil {
		data.SupportX25519MLKEM768 = supportMLKEM
	}
	if data.Net == "" {
		data.Net = "tcp"
	}
	if data.Net == "grpc" {
		data.Path = u.Query().Get("serviceName")
	}
	if data.Type == "" {
		data.Type = "none"
	}
	if data.Host == "" {
		data.Host = u.Query().Get("host")
	}
	if data.TLS == "" {
		data.TLS = "none"
	}
	if data.Net == "mkcp" || data.Net == "kcp" {
		data.Path = u.Query().Get("seed")
	}
	if data.Net == "quic" {
		data.QuicSecurity = u.Query().Get("quicSecurity")
	}
	if data.Net == "xhttp" {
		data.XHTTPMode = u.Query().Get("xhttpMode")
		if data.XHTTPMode == "" {
			data.XHTTPMode = "auto"
		}
		data.XHTTPHeaders = u.Query().Get("xhttpHeaders")
		data.NoGRPCHeader = u.Query().Get("noGRPCHeader") == "true"
		data.NoSSEHeader = u.Query().Get("noSSEHeader") == "true"
		data.UplinkHTTPMethod = u.Query().Get("uplinkHTTPMethod")
		data.ScMaxEachPostBytesFrom = queryInt(u, "scMaxEachPostBytesFrom")
		data.ScMaxEachPostBytesTo = queryInt(u, "scMaxEachPostBytesTo")
		data.ScMinPostsIntervalFrom = queryInt(u, "scMinPostsIntervalFrom")
		data.ScMinPostsIntervalTo = queryInt(u, "scMinPostsIntervalTo")
		data.ScMaxBufferedPosts = queryInt(u, "scMaxBufferedPosts")
		data.ScStreamUpServerFrom = queryInt(u, "scStreamUpServerFrom")
		data.ScStreamUpServerTo = queryInt(u, "scStreamUpServerTo")
		data.XPaddingBytesFrom = queryInt(u, "xPaddingBytesFrom")
		data.XPaddingBytesTo = queryInt(u, "xPaddingBytesTo")
		data.XPaddingObfsMode = u.Query().Get("xPaddingObfsMode") == "true"
		data.XPaddingKey = u.Query().Get("xPaddingKey")
		data.XPaddingHeader = u.Query().Get("xPaddingHeader")
		data.XPaddingPlacement = u.Query().Get("xPaddingPlacement")
		data.XPaddingMethod = u.Query().Get("xPaddingMethod")
		data.XmuxMaxConcurFrom = queryInt(u, "xmuxMaxConcurFrom")
		data.XmuxMaxConcurTo = queryInt(u, "xmuxMaxConcurTo")
		data.XmuxMaxConnFrom = queryInt(u, "xmuxMaxConnFrom")
		data.XmuxMaxConnTo = queryInt(u, "xmuxMaxConnTo")
		data.XmuxCMaxReuseFrom = queryInt(u, "xmuxCMaxReuseFrom")
		data.XmuxCMaxReuseTo = queryInt(u, "xmuxCMaxReuseTo")
		data.XmuxHMaxReqFrom = queryInt(u, "xmuxHMaxReqFrom")
		data.XmuxHMaxReqTo = queryInt(u, "xmuxHMaxReqTo")
		data.XmuxHMaxReusableFrom = queryInt(u, "xmuxHMaxReusableFrom")
		data.XmuxHMaxReusableTo = queryInt(u, "xmuxHMaxReusableTo")
		data.XmuxHKeepAlive = int64(queryInt(u, "xmuxHKeepAlive"))
		apply3XuiXHTTPParams(data, u.Query())
	}
	data.MaxEarlyData = u.Query().Get("maxEarlyData")
	data.EarlyDataHeaderName = u.Query().Get("earlyDataHeaderName")
	data.MultiMode = u.Query().Get("multiMode")
	data.IdleTimeout = u.Query().Get("idleTimeout")
	data.HealthCheckTimeout = u.Query().Get("healthCheckTimeout")
	data.PermitWithoutStream = u.Query().Get("permitWithoutStream")
	data.InitialWindowsSize = u.Query().Get("initialWindowsSize")
	return data, nil
}

func ParseVmessURL(vmess string) (data *V2Ray, err error) {
	var info V2Ray
	if len(vmess) <= len("vmess://") {
		return nil, fmt.Errorf("%w: vmess link too short", ErrInvalidParameter)
	}
	// perform base64 decoding and unmarshal to VmessInfo
	raw, err := common.Base64StdDecode(vmess[8:])
	if err != nil {
		raw, err = common.Base64URLDecode(vmess[8:])
	}
	if err != nil {
		// not in json format, try to resolve as vmess://BASE64(Security:ID@Add:Port)?remarks=Ps&obfsParam=Host&Path=Path&obfs=Net&tls=TLS
		var u *url.URL
		u, err = url.Parse(vmess)
		if err != nil {
			err = fmt.Errorf("%w: vmess link is not a valid URL; expected vmess://BASE64(JSON) or vmess://BASE64(security:id@host:port)", ErrInvalidParameter)
			return
		}
		re := regexp.MustCompile(`.*:(.+)@(.+):(\d+)`)
		s := strings.Split(vmess[8:], "?")[0]
		s, err = common.Base64StdDecode(s)
		if err != nil {
			s, _ = common.Base64URLDecode(s)
		}
		subMatch := re.FindStringSubmatch(s)
		if subMatch == nil {
			err = fmt.Errorf("%w: vmess link is neither base64 JSON nor vmess://BASE64(security:id@host:port); check that the whole link was copied", ErrInvalidParameter)
			return
		}
		q := u.Query()
		ps := q.Get("remarks")
		if ps == "" {
			ps = q.Get("remark")
		}
		obfs := q.Get("obfs")
		obfsParam := q.Get("obfsParam")
		path := q.Get("path")
		if obfs == "kcp" || obfs == "mkcp" {
			m := make(map[string]string)
			//cater to v2rayN definition
			_ = jsoniter.Unmarshal([]byte(obfsParam), &m)
			path = m["seed"]
			obfsParam = ""
		}
		aid := q.Get("alterId")
		if aid == "" {
			aid = q.Get("aid")
		}
		security := q.Get("scy")
		if security == "" {
			security = q.Get("security")
		}
		sni := q.Get("sni")
		info = V2Ray{
			ID:       subMatch[1],
			Add:      subMatch[2],
			Port:     subMatch[3],
			Ps:       ps,
			Host:     obfsParam,
			Path:     path,
			SNI:      sni,
			Net:      obfs,
			Aid:      aid,
			Security: security,
			TLS:      map[string]string{"1": "tls"}[q.Get("tls")],
		}
		if info.Net == "websocket" {
			info.Net = "ws"
		}
	} else {
		// fuzzily handle legacy allowInsecure (ignore for backward compatibility)
		if allowInsecure := gjson.Get(raw, "allowInsecure"); allowInsecure.Exists() {
			// allowInsecure is deprecated, silently ignore
		}
		// Older v2rayA releases exported a few fields with the wrong JSON type
		// (xhttpHeaders as array, multiMode/permitWithoutStream as boolean).
		// Normalize them into the string form the struct expects.
		var m map[string]interface{}
		if e := jsoniter.Unmarshal([]byte(raw), &m); e == nil {
			normalizeVmessFields(m)
			if b, e := jsoniter.Marshal(m); e == nil {
				raw = string(b)
			}
		}
		err = jsoniter.Unmarshal([]byte(raw), &info)
		if err != nil {
			err = fmt.Errorf("%w: vmess link payload is not a JSON object; expected vmess://BASE64(JSON)", ErrInvalidParameter)
			return
		}
	}
	// correct the wrong vmess as much as possible
	if strings.HasPrefix(info.Host, "/") && info.Path == "" {
		info.Path = info.Host
		info.Host = ""
	}
	if info.Aid == "" {
		info.Aid = "0"
	}
	info.Protocol = "vmess"
	if _, err := strconv.Atoi(info.Port); err != nil {
		return nil, fmt.Errorf("%w: vmess link for %q has a missing or invalid port", ErrInvalidParameter, info.Add)
	}
	return &info, nil
}

// normalizeVmessFields coerces legacy JSON values that leaked into string fields
// of V2Ray back into the JSON-encoded string form the struct expects.
func normalizeVmessFields(m map[string]interface{}) {
	coerceStringField := func(key string) {
		v, ok := m[key]
		if !ok {
			return
		}
		switch val := v.(type) {
		case bool:
			m[key] = strconv.FormatBool(val)
		case []interface{}:
			// legacy array-of-{key,value} form for xhttpHeaders
			hdrs := make(map[string]string)
			for _, e := range val {
				if obj, ok := e.(map[string]interface{}); ok {
					if k, _ := obj["key"].(string); k != "" {
						hdrs[k], _ = obj["value"].(string)
					}
				}
			}
			m[key] = ""
			if len(hdrs) > 0 {
				b, _ := jsoniter.Marshal(hdrs)
				m[key] = string(b)
			}
		case map[string]interface{}:
			m[key] = ""
			if len(val) > 0 {
				b, _ := jsoniter.Marshal(val)
				m[key] = string(b)
			}
		}
	}
	coerceStringField("xhttpHeaders")
	coerceStringField("downloadSettings")
	coerceStringField("multiMode")
	coerceStringField("permitWithoutStream")
	// v2rayN writes port and aid as strings; many other exporters write
	// numbers, and a whole subscription's vmess nodes were dropped for it
	for _, key := range []string{"port", "aid", "v"} {
		if f, ok := m[key].(float64); ok {
			m[key] = strconv.FormatInt(int64(f), 10)
		}
	}
}

func (v *V2Ray) Configuration(info PriorInfo) (c Configuration, err error) {
	core := coreObj.OutboundObject{
		Tag:      info.Tag,
		Protocol: v.Protocol,
	}
	port, _ := strconv.Atoi(v.Port)
	switch strings.ToLower(v.Protocol) {
	case "vmess", "vless":
		id := v.ID
		// xray renamed the tcp transport to raw; links from newer clients say type=raw
		if strings.EqualFold(v.Net, "raw") {
			v.Net = "tcp"
		}
		network := v.Net
		if l := len([]byte(id)); l < 32 || l > 36 {
			id = common.StringToUUID5(id)
		}
		core.StreamSettings = &coreObj.StreamSettings{
			Network: network,
		}
		switch strings.ToLower(v.Protocol) {
		case "vmess":
			if ok, t, err := ntp.IsDatetimeSynced(); err == nil && !ok {
				return Configuration{}, fmt.Errorf("please sync datetime first. Your datetime is %v, and the "+
					"correct datetime is %v", time.Now().Local().Format(ntp.DisplayFormat), t.Local().Format(ntp.DisplayFormat))
			}
			security := v.Security
			if security == "" {
				security = "auto"
			}
			var aid int
			if _aid, err := strconv.Atoi(v.Aid); err == nil {
				aid = _aid
			}
			core.Settings.Vnext = []coreObj.Vnext{
				{
					Address: v.Add,
					Port:    port,
					Users: []coreObj.User{
						{
							ID:       id,
							AlterID:  aid,
							Security: security,
						},
					},
				},
			}
		case "vless":
			security := v.Security
			if security == "" {
				security = "auto"
			}
			// An empty encryption is what links written before the VLESS
			// encryption format carry; dropping the parameter of a link that
			// has it builds a tunnel the server cannot read, so it is kept.
			encryption := v.Encryption
			if encryption == "" {
				encryption = "none"
			}
			core.Settings.Vnext = []coreObj.Vnext{
				{
					Address: v.Add,
					Port:    port,
					Users: []coreObj.User{
						{
							ID:         id,
							Encryption: encryption,
						},
					},
				},
			}
			// if network == "tcp" {
			// 	tcpSetting := coreObj.TCPSettings{
			// 		Header: coreObj.TCPHeader{
			// 			Type: "none",
			// 		},
			// 	}
			// 	core.StreamSettings.TCPSettings = &tcpSetting
			// }
		}
		// 根据传输协议(network)修改streamSettings
		//TODO: QUIC
		switch strings.ToLower(v.Net) {
		case "grpc":
			if v.Path == "" {
				v.Path = "GunService"
			}
			grpcSettings := coreObj.GrpcSettings{
				ServiceName: v.Path,
			}
			// 解析 gRPC MultiMode
			if v.MultiMode != "" {
				if mm, err := strconv.ParseBool(v.MultiMode); err == nil {
					grpcSettings.MultiMode = mm
				}
			}
			// 解析 gRPC IdleTimeout
			if v.IdleTimeout != "" {
				if it, err := strconv.Atoi(v.IdleTimeout); err == nil {
					grpcSettings.IdleTimeout = it
				}
			}
			// 解析 gRPC HealthCheckTimeout
			if v.HealthCheckTimeout != "" {
				if hct, err := strconv.Atoi(v.HealthCheckTimeout); err == nil {
					grpcSettings.HealthCheckTimeout = hct
				}
			}
			// 解析 gRPC PermitWithoutStream
			if v.PermitWithoutStream != "" {
				if pws, err := strconv.ParseBool(v.PermitWithoutStream); err == nil {
					grpcSettings.PermitWithoutStream = pws
				}
			}
			// 解析 gRPC InitialWindowsSize
			if v.InitialWindowsSize != "" {
				if iws, err := strconv.Atoi(v.InitialWindowsSize); err == nil {
					grpcSettings.InitialWindowsSize = iws
				}
			}
			core.StreamSettings.GrpcSettings = &grpcSettings
		case "ws":
			wsSettings := coreObj.WsSettings{
				Path: v.Path,
				Headers: coreObj.Headers{
					Host: v.Host,
				},
			}
			// 解析 WebSocket Early Data
			if v.MaxEarlyData != "" {
				if med, err := strconv.Atoi(v.MaxEarlyData); err == nil && med > 0 {
					wsSettings.MaxEarlyData = med
					if v.EarlyDataHeaderName != "" {
						wsSettings.EarlyDataHeaderName = v.EarlyDataHeaderName
					}
				}
			}
			core.StreamSettings.WsSettings = &wsSettings
		case "mkcp", "kcp":
			core.StreamSettings.KcpSettings = &coreObj.KcpSettings{
				Mtu:              1350,
				Tti:              50,
				UplinkCapacity:   12,
				DownlinkCapacity: 100,
				Congestion:       false,
				ReadBufferSize:   2,
				WriteBufferSize:  2,
				Header: coreObj.KcpHeader{
					Type: v.Type,
				},
				Seed: v.Path,
			}
		case "tcp":
			if strings.ToLower(v.Type) == "http" {
				tcpSetting := coreObj.TCPSettings{
					ConnectionReuse: true,
					Header: coreObj.TCPHeader{
						Type: "http",
						Request: coreObj.HTTPRequest{
							Version: "1.1",
							Method:  "GET",
							Path:    strings.Split(v.Path, ","),
							Headers: coreObj.HTTPReqHeader{
								Host: strings.Split(v.Host, ","),
								UserAgent: []string{
									"Mozilla/5.0 (Windows NT 10.0; WOW64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/55.0.2883.75 Safari/537.36",
									"Mozilla/5.0 (iPhone; CPU iPhone OS 10_0_2 like Mac OS X) AppleWebKit/601.1 (KHTML, like Gecko) CriOS/53.0.2785.109 Mobile/14A456 Safari/601.1.46",
								},
								AcceptEncoding: []string{"gzip, deflate"},
								Connection:     []string{"keep-alive"},
								Pragma:         "no-cache",
							},
						},
						Response: coreObj.HTTPResponse{
							Version: "1.1",
							Status:  "200",
							Reason:  "OK",
							Headers: coreObj.HTTPRespHeader{
								ContentType:      []string{"application/octet-stream", "video/mpeg"},
								TransferEncoding: []string{"chunked"},
								Connection:       []string{"keep-alive"},
								Pragma:           "no-cache",
							},
						},
					},
				}
				tcpSetting.Header.Request.Headers.Host = strings.Split(v.Host, ",")
				if v.Path != "" {
					tcpSetting.Header.Request.Path = strings.Split(v.Path, ",")
					for i := range tcpSetting.Header.Request.Path {
						if !strings.HasPrefix(tcpSetting.Header.Request.Path[i], "/") {
							tcpSetting.Header.Request.Path[i] = "/" + tcpSetting.Header.Request.Path[i]
						}
					}
				}
				core.StreamSettings.TCPSettings = &tcpSetting
			}
		case "h2", "http":
			if v.Host != "" {
				core.StreamSettings.HTTPSettings = &coreObj.HttpSettings{
					Path: v.Path,
					Host: strings.Split(v.Host, ","),
				}
			} else {
				core.StreamSettings.HTTPSettings = &coreObj.HttpSettings{
					Path: v.Path,
				}
			}
		case "quic":
			core.StreamSettings.QuicSettings = &coreObj.QuicSettings{
				Header: coreObj.KcpHeader{
					Type: v.Type,
				},
				Key:      v.Key,
				Security: v.QuicSecurity,
			}
		case "xhttp":
			xs := &coreObj.XHTTPSettings{
				Path:                v.Path,
				Host:                v.Host,
				Mode:                v.XHTTPMode,
				NoGRPCHeader:        v.NoGRPCHeader,
				NoSSEHeader:         v.NoSSEHeader,
				XPaddingObfsMode:    v.XPaddingObfsMode,
				XPaddingKey:         v.XPaddingKey,
				XPaddingHeader:      v.XPaddingHeader,
				XPaddingPlacement:   v.XPaddingPlacement,
				XPaddingMethod:      v.XPaddingMethod,
				UplinkHTTPMethod:    v.UplinkHTTPMethod,
				SessionIDPlacement:  v.SessionIDPlacement,
				SessionIDKey:        v.SessionIDKey,
				SessionIDTable:      v.SessionIDTable,
				SeqPlacement:        v.SeqPlacement,
				SeqKey:              v.SeqKey,
				UplinkDataPlacement: v.UplinkDataPlacement,
				UplinkDataKey:       v.UplinkDataKey,
			}
			// Parse custom headers
			if v.XHTTPHeaders != "" {
				var hdrs map[string]string
				if err := jsoniter.UnmarshalFromString(v.XHTTPHeaders, &hdrs); err == nil {
					xs.Headers = hdrs
				}
			}
			// Range configs. The core panics on a non-positive
			// scMaxEachPostBytes, a negative scMaxBufferedPosts (channel
			// size) and a negative xPaddingBytes (repeat count); emit those
			// only when the core accepts them, and let its defaults apply
			// otherwise. The bounds are checked on the int32 the core
			// receives, since the model keeps 64-bit values and a link value
			// out of int32 range would truncate negative. Negative values of
			// the other fields mean nothing to the core (a skipped sleep, a
			// disabled limit) and pass through.
			if from, to := int32(v.ScMaxEachPostBytesFrom), int32(v.ScMaxEachPostBytesTo); min(from, to) > 0 {
				xs.ScMaxEachPostBytes = &coreObj.XHTTPRangeConfig{From: from, To: to}
			}
			if v.ScMinPostsIntervalFrom != 0 || v.ScMinPostsIntervalTo != 0 {
				xs.ScMinPostsIntervalMs = &coreObj.XHTTPRangeConfig{From: int32(v.ScMinPostsIntervalFrom), To: int32(v.ScMinPostsIntervalTo)}
			}
			if v.ScMaxBufferedPosts > 0 {
				xs.ScMaxBufferedPosts = int64(v.ScMaxBufferedPosts)
			}
			if v.ScStreamUpServerFrom != 0 || v.ScStreamUpServerTo != 0 {
				xs.ScStreamUpServerSecs = &coreObj.XHTTPRangeConfig{From: int32(v.ScStreamUpServerFrom), To: int32(v.ScStreamUpServerTo)}
			}
			if from, to := int32(v.XPaddingBytesFrom), int32(v.XPaddingBytesTo); (from != 0 || to != 0) && min(from, to) >= 0 {
				xs.XPaddingBytes = &coreObj.XHTTPRangeConfig{From: from, To: to}
			}
			if from, to := int32(v.SessionIDLengthFrom), int32(v.SessionIDLengthTo); (from != 0 || to != 0) && min(from, to) > 0 {
				xs.SessionIDLength = &coreObj.XHTTPRangeConfig{From: from, To: to}
			}
			if from, to := int32(v.UplinkChunkSizeFrom), int32(v.UplinkChunkSizeTo); (from != 0 || to != 0) && min(from, to) >= 0 {
				xs.UplinkChunkSize = &coreObj.XHTTPRangeConfig{From: from, To: to}
			}
			// xray-core refuses downloadSettings together with stream-one.
			if !strings.EqualFold(v.XHTTPMode, "stream-one") {
				xs.DownloadSettings = parseXHTTPDownloadSettings(v.DownloadSettings)
			}
			// Xmux
			xmux := &coreObj.XHTTPXmux{HKeepAlivePeriod: v.XmuxHKeepAlive}
			if v.XmuxMaxConcurFrom != 0 || v.XmuxMaxConcurTo != 0 {
				xmux.MaxConcurrency = &coreObj.XHTTPRangeConfig{From: int32(v.XmuxMaxConcurFrom), To: int32(v.XmuxMaxConcurTo)}
			}
			if v.XmuxMaxConnFrom != 0 || v.XmuxMaxConnTo != 0 {
				xmux.MaxConnections = &coreObj.XHTTPRangeConfig{From: int32(v.XmuxMaxConnFrom), To: int32(v.XmuxMaxConnTo)}
			}
			if v.XmuxCMaxReuseFrom != 0 || v.XmuxCMaxReuseTo != 0 {
				xmux.CMaxReuseTimes = &coreObj.XHTTPRangeConfig{From: int32(v.XmuxCMaxReuseFrom), To: int32(v.XmuxCMaxReuseTo)}
			}
			if v.XmuxHMaxReqFrom != 0 || v.XmuxHMaxReqTo != 0 {
				xmux.HMaxRequestTimes = &coreObj.XHTTPRangeConfig{From: int32(v.XmuxHMaxReqFrom), To: int32(v.XmuxHMaxReqTo)}
			}
			if v.XmuxHMaxReusableFrom != 0 || v.XmuxHMaxReusableTo != 0 {
				xmux.HMaxReusableSecs = &coreObj.XHTTPRangeConfig{From: int32(v.XmuxHMaxReusableFrom), To: int32(v.XmuxHMaxReusableTo)}
			}
			// Only attach xmux if any field is set
			if xmux.MaxConcurrency != nil || xmux.MaxConnections != nil ||
				xmux.CMaxReuseTimes != nil || xmux.HMaxRequestTimes != nil ||
				xmux.HMaxReusableSecs != nil || xmux.HKeepAlivePeriod != 0 {
				xs.Xmux = xmux
			}
			core.StreamSettings.XHTTPSettings = xs
		default:
			return Configuration{}, fmt.Errorf("unexpected transport type: %v", v.Net)
		}
		if strings.ToLower(v.TLS) == "tls" {
			core.StreamSettings.Security = "tls"
			pins, err := coreObj.PinnedPeerCertSha256Hex(v.PinnedPeerCertSha256)
			if err != nil {
				return Configuration{}, err
			}
			core.StreamSettings.TLSSettings = &coreObj.TLSSettings{
				PinnedPeerCertSha256: pins,
				VerifyPeerCertByName: v.VerifyPeerCertByName,
				ECHConfigList:        v.ECHConfigList,
			}
			// SNI
			if v.SNI != "" {
				core.StreamSettings.TLSSettings.ServerName = v.SNI
			} else if v.Host != "" {
				core.StreamSettings.TLSSettings.ServerName = v.Host
			}
			// Alpn
			if v.Alpn != "" {
				alpn := strings.Split(v.Alpn, ",")
				for i := range alpn {
					alpn[i] = strings.TrimSpace(alpn[i])
				}
				core.StreamSettings.TLSSettings.Alpn = alpn
			}
			// uTLS fingerprint
			core.StreamSettings.TLSSettings.Fingerprint = v.Fingerprint
		} else if strings.ToLower(v.TLS) == "xtls" {
			core.StreamSettings.Security = "xtls"
			pins, err := coreObj.PinnedPeerCertSha256Hex(v.PinnedPeerCertSha256)
			if err != nil {
				return Configuration{}, err
			}
			core.StreamSettings.XTLSSettings = &coreObj.TLSSettings{
				PinnedPeerCertSha256: pins,
				VerifyPeerCertByName: v.VerifyPeerCertByName,
			}
			// SNI
			if v.SNI != "" {
				core.StreamSettings.XTLSSettings.ServerName = v.SNI
			} else if v.Host != "" {
				core.StreamSettings.XTLSSettings.ServerName = v.Host
			}
			if v.Alpn != "" {
				alpn := strings.Split(v.Alpn, ",")
				for i := range alpn {
					alpn[i] = strings.TrimSpace(alpn[i])
				}
				core.StreamSettings.XTLSSettings.Alpn = alpn
			}
		} else if strings.ToLower(v.TLS) == "reality" {
			core.StreamSettings.Security = "reality"
			core.StreamSettings.RealitySettings = &coreObj.RealitySettings{
				ServerName:    v.SNI,
				Fingerprint:   v.Fingerprint,
				Show:          false,
				PublicKey:     v.PublicKey,
				ShortID:       v.ShortId,
				SpiderX:       v.SpiderX,
				Mldsa65Verify: v.Mldsa65Verify,
			}
		}
		// Flow
		if v.Flow != "" {
			vnext := core.Settings.Vnext.([]coreObj.Vnext)
			vnext[0].Users[0].Flow = v.Flow
			core.Settings.Vnext = vnext
		}
	}
	return Configuration{
		CoreOutbound: core,
		PluginChain:  "",
		UDPSupport:   true,
	}, nil
}

func (v *V2Ray) ExportToURL() string {
	switch v.Protocol {
	case "vless":
		// https://github.com/XTLS/Xray-core/issues/91
		var query = make(url.Values)
		setValue(&query, "type", v.Net)
		setValue(&query, "security", v.TLS)
		switch strings.ToLower(v.Net) {
		case "websocket", "ws", "http", "h2":
			setValue(&query, "path", v.Path)
			setValue(&query, "host", v.Host)
			if v.MaxEarlyData != "" {
				setValue(&query, "maxEarlyData", v.MaxEarlyData)
			}
			if v.EarlyDataHeaderName != "" {
				setValue(&query, "earlyDataHeaderName", v.EarlyDataHeaderName)
			}
		case "mkcp", "kcp":
			setValue(&query, "headerType", v.Type)
			setValue(&query, "seed", v.Path)
		case "tcp", "raw":
			setValue(&query, "headerType", v.Type)
			setValue(&query, "host", v.Host)
			setValue(&query, "path", v.Path)
		case "grpc":
			setValue(&query, "serviceName", v.Path)
			if v.MultiMode != "" {
				setValue(&query, "multiMode", v.MultiMode)
			}
			setValue(&query, "idleTimeout", v.IdleTimeout)
			setValue(&query, "healthCheckTimeout", v.HealthCheckTimeout)
			setValue(&query, "permitWithoutStream", v.PermitWithoutStream)
			setValue(&query, "initialWindowsSize", v.InitialWindowsSize)
		case "quic":
			setValue(&query, "headerType", v.Type)
			setValue(&query, "key", v.Key)
			setValue(&query, "quicSecurity", v.QuicSecurity)
		case "xhttp":
			setValue(&query, "path", v.Path)
			setValue(&query, "host", v.Host)
			setValue(&query, "mode", v.XHTTPMode)
			if v.XPaddingBytesFrom != 0 || v.XPaddingBytesTo != 0 {
				setValue(&query, "x_padding_bytes", xhttpRangeValue(v.XPaddingBytesFrom, v.XPaddingBytesTo))
			}
			if extra := build3XuiXHTTPExtra(v); len(extra) > 0 {
				// Use the standard encoder so map keys are sorted and the
				// exported link stays identical across calls; NewServerData
				// uses ExportToURL as the identity of a node.
				if b, err := json.Marshal(extra); err == nil {
					setValue(&query, "extra", string(b))
				}
			}
		}
		// A shared link that drops the encryption builds a tunnel the server
		// cannot read. 3x-ui always writes encryption for XHTTP links (as
		// "none" when the tunnel is unencrypted); other transports keep the
		// default omitted and only carry a real value.
		if strings.EqualFold(v.Net, "xhttp") {
			encryption := v.Encryption
			if encryption == "" {
				encryption = "none"
			}
			setValue(&query, "encryption", encryption)
		} else if v.Encryption != "" && v.Encryption != "none" {
			setValue(&query, "encryption", v.Encryption)
		}
		if v.SupportX25519MLKEM768 {
			setValue(&query, "support-x25519mlkem768", "true")
		}
		if v.TLS != "none" {
			setValue(&query, "flow", v.Flow)
			setValue(&query, "sni", v.SNI)
			setValue(&query, "alpn", v.Alpn)
			setValue(&query, "pinnedPeerCertSha256", v.PinnedPeerCertSha256)
			setValue(&query, "verifyPeerCertByName", v.VerifyPeerCertByName)
			setValue(&query, "fp", v.Fingerprint)
			if strings.EqualFold(v.TLS, "tls") {
				setValue(&query, "ech", v.ECHConfigList)
			}
			if v.TLS == "reality" {
				setValue(&query, "pbk", v.PublicKey)
				setValue(&query, "sid", v.ShortId)
				setValue(&query, "spx", v.SpiderX)
				setValue(&query, "pqv", v.Mldsa65Verify)
			}
		}

		U := url.URL{
			Scheme:   "vless",
			User:     url.User(v.ID),
			Host:     net.JoinHostPort(v.Add, v.Port),
			RawQuery: query.Encode(),
			Fragment: v.Ps,
		}
		return U.String()
	case "vmess":
		v.V = "2"
		b, _ := jsoniter.Marshal(v)
		return "vmess://" + base64.RawStdEncoding.EncodeToString(b)
	}
	log.Warn("unexpected protocol: %v", v.Protocol)
	return ""
}

func (v *V2Ray) NeedPluginPort() bool {
	return false
}

func (v *V2Ray) ProtoToShow() string {
	if v.TLS != "" && v.TLS != "none" {
		return fmt.Sprintf("%v(%v+%v)", v.Protocol, v.Net, v.TLS)
	}
	return fmt.Sprintf("%v(%v)", v.Protocol, v.Net)
}

func (v *V2Ray) GetProtocol() string {
	return v.Protocol
}

func (v *V2Ray) GetHostname() string {
	return v.Add
}

func (v *V2Ray) GetPort() int {
	p, _ := strconv.Atoi(v.Port)
	return p
}

func (v *V2Ray) GetName() string {
	return v.Ps
}

func (v *V2Ray) SetName(name string) {
	v.Ps = name
}
