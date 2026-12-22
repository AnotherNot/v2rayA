package v2ray

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/v2rayA/v2rayA/common"
	"github.com/v2rayA/v2rayA/db/configure"
)

func routingAErrorCoded(t *testing.T, err error) *common.CodedError {
	t.Helper()
	var coded *common.CodedError
	if !errors.As(err, &coded) {
		t.Fatalf("error %v is not coded", err)
	}
	return coded
}

func readGUIPreset(t *testing.T, name string) string {
	t.Helper()
	path := filepath.Join("..", "..", "..", "gui", "src", "dialogs", "settings", "routingA", name+".ts")
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	start := strings.Index(s, "`")
	end := strings.LastIndex(s, "`")
	if start < 0 || end <= start {
		t.Fatalf("%s: no template literal found", path)
	}
	return s[start+1 : end]
}

func TestValidateRoutingAMatchersAcceptsValidRules(t *testing.T) {
	cases := []struct {
		name string
		text string
	}{
		{"user corrected cases", "default: direct\ndomain(contains: example) -> direct\ndomain(regexp: '.*\\.ifconfig\\.co') -> direct"},
		{"domain keys", `domain(domain: example.com) -> direct
domain(full: example.com, domain: example.org) -> direct
domain(contains: example, regexp: '.*\.example\.net') -> proxy
domain(keyword: example, dotless: intranet) -> direct`},
		{"geosite whitespace after colon", "domain(geosite: cn) -> direct\ndomain(geosite: private) -> direct\ndomain(geosite:  cn) -> direct"},
		{"hyphen category", "domain(geosite: category-ai-!cn) -> direct"},
		{"ip forms", `ip(geoip: private) -> direct
ip(geoip:private, geoip:cn) -> direct
ip(1.2.3.4, 10.0.0.0/8) -> direct
ip("2001:db8::/32") -> direct
ip(geoip: private, geoip: cn) && network(tcp, udp) -> direct`},
		{"quoted values and and", `domain(full: "example.com") -> direct
domain(contains: example) && ip(geoip: private) -> direct
domain('regexp:^example\.com$') -> direct
domain(ext:"LoyalsoldierSite.dat:gfw") -> proxy`},
		{"default first or last", "default: direct\ndomain(example.com) -> block\ndefault: direct"},
		{"leading space after key colon", "domain( contains: example) -> direct"},
		{"docs example", `default: proxy
domain(geosite:category-ads-all) -> block
domain(geosite:cn) -> direct
ip(geoip:private, geoip:cn) -> direct
outbound: office = socks(address: 192.168.1.10, port: 1080)
outbound: gateway = http(address: 10.0.0.1, port: 8080, user: 'name', pass: 'secret')
domain(domain: corp.example) -> office
domain(ifconfig.me)->direct
ip("2001:db8::/32") -> direct`},
		{"builtin template", configure.RoutingATemplate},
		{"iran preset", readGUIPreset(t, "iran")},
		{"russia preset", readGUIPreset(t, "russia")},
		{"gui template preset", readGUIPreset(t, "template")},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			if err := ValidateRoutingAMatchers(tt.text); err != nil {
				t.Fatalf("valid rules rejected: %v", err)
			}
		})
	}
}

func TestValidateRoutingAMatchersRejectsUnknownKeys(t *testing.T) {
	cases := []struct {
		name string
		text string
		line int
		rule string
		key  string
	}{
		{"domain typo", "domain(contans: example) -> direct", 1, "domain(contans: example) -> direct", "contans"},
		{"domain with ip key", "domain(geoip: private) -> direct", 1, "domain(geoip: private) -> direct", "geoip"},
		{"ip with domain key", "ip(contains: example) -> direct", 1, "ip(contains: example) -> direct", "contains"},
		{"unsupported ext alias", `domain(ext-domain: "x.dat:y") -> direct`, 1, `domain(ext-domain: "x.dat:y") -> direct`, "ext-domain"},
		{"later line", "default: direct\n# comment\ndomain(example.com) -> direct\nip(geoip: private, port: 80) -> direct", 4, "ip(geoip: private, port: 80) -> direct", "port"},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			err := ValidateRoutingAMatchers(tt.text)
			if err == nil {
				t.Fatalf("invalid matcher rejected: %q", tt.text)
			}
			coded := routingAErrorCoded(t, err)
			if coded.Code != routingAMatcherErrorCode {
				t.Fatalf("error code = %q, want %q", coded.Code, routingAMatcherErrorCode)
			}
			msg := err.Error()
			if !strings.Contains(msg, tt.key) || !strings.Contains(msg, tt.rule) || !strings.Contains(msg, "line "+strconv.Itoa(tt.line)) {
				t.Fatalf("error lacks key/line/rule context: %v", err)
			}
			if coded.Params["line"] != tt.line || coded.Params["rule"] != tt.rule {
				t.Fatalf("params = %v, want line %d rule %q", coded.Params, tt.line, tt.rule)
			}
		})
	}
}

func TestValidateRoutingAMatchersRejectsMalformedSpacing(t *testing.T) {
	cases := []struct {
		name string
		text string
	}{
		{"key trailing space", "domain(contains : example) -> direct"},
		{"value trailing space before paren", "domain(contains: example ) -> direct"},
		{"value trailing space before comma", "domain(contains: example , full: x) -> direct"},
		{"ip key trailing space", "ip(geoip : private) -> direct"},
		{"ip value trailing space", "ip(geoip:private ) -> direct"},
		{"unnamed trailing space", "domain( example ) -> direct"},
		{"unnamed trailing space before comma", "domain(example , full: x) -> direct"},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			err := ValidateRoutingAMatchers(tt.text)
			if err == nil {
				t.Fatalf("malformed spacing accepted: %q", tt.text)
			}
			coded := routingAErrorCoded(t, err)
			if coded.Code != routingASpacingErrorCode {
				t.Fatalf("error code = %q, want %q", coded.Code, routingASpacingErrorCode)
			}
			if !strings.Contains(err.Error(), tt.text) || !strings.Contains(err.Error(), "line 1") {
				t.Fatalf("error lacks line/rule context: %v", err)
			}
		})
	}
}

func TestValidateRoutingAMatchersRejectsInvalidRegexp(t *testing.T) {
	cases := []struct {
		name    string
		text    string
		line    int
		rule    string
		pattern string
	}{
		{"unclosed class", "domain(regexp: '[a') -> direct", 1, "domain(regexp: '[a') -> direct", "[a"},
		{"later line", "default: direct\ndomain(example.com) -> direct\ndomain(regexp: '(?P<bad') -> direct", 3, "domain(regexp: '(?P<bad') -> direct", "(?P<bad"},
		{"quoted unnamed prefix", `domain('regexp:["') -> direct`, 1, `domain('regexp:["') -> direct`, `["`},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			err := ValidateRoutingAMatchers(tt.text)
			if err == nil {
				t.Fatalf("invalid regexp accepted: %q", tt.text)
			}
			coded := routingAErrorCoded(t, err)
			if coded.Code != routingARegexpErrorCode {
				t.Fatalf("error code = %q, want %q", coded.Code, routingARegexpErrorCode)
			}
			msg := err.Error()
			if !strings.Contains(msg, tt.pattern) || !strings.Contains(msg, "regexp") || !strings.Contains(msg, tt.rule) || !strings.Contains(msg, "line "+strconv.Itoa(tt.line)) {
				t.Fatalf("error lacks regexp/line/rule context: %v", err)
			}
			if coded.Params["line"] != tt.line || coded.Params["rule"] != tt.rule {
				t.Fatalf("params = %v, want line %d rule %q", coded.Params, tt.line, tt.rule)
			}
		})
	}
}

func TestValidateRoutingAMatchersKeepsParseError(t *testing.T) {
	err := ValidateRoutingAMatchers("domain( -> direct")
	if err == nil || !strings.Contains(err.Error(), "invalid RoutingA rules") {
		t.Fatalf("parse error = %v", err)
	}
}
