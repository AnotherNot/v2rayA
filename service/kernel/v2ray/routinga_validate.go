package v2ray

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/v2rayA/RoutingA"
	"github.com/v2rayA/v2rayA/common"
)

const (
	routingAMatcherErrorCode = "INVALID_ROUTINGA_MATCHER"
	routingASpacingErrorCode = "INVALID_ROUTINGA_SPACING"
	routingARegexpErrorCode  = "INVALID_ROUTINGA_REGEXP"
)

// Named matcher keys RoutingA renders for domain(...) and ip(...). The
// RoutingA parser accepts any name before a colon, and parseRoutingA passes it
// to Xray as "key:value" (contains is the exception: it becomes a bare value,
// which Xray matches as a substring). These are the prefixes Xray's geodata
// rule parser understands, plus RoutingA's contains alias. The ext-domain,
// ext-site and ext-ip aliases are deliberately not accepted: parseRoutingA and
// dat.RoutingATags only validate asset names for ext, so an alias would bypass
// the asset-directory check.
func routingAMatcherKeySupported(condition, key string) bool {
	switch condition {
	case "domain":
		switch key {
		case "contains", "domain", "dotless", "ext", "full", "geosite", "keyword", "regexp":
			return true
		}
	case "ip":
		// Xray's IP rule parser strips leading '!' before checking the prefix;
		// only geoip can be negated without bypassing the ext asset check.
		if strings.HasPrefix(key, "!") {
			return strings.TrimLeft(key, "!") == "geoip"
		}
		return key == "geoip" || key == "ext"
	}
	return false
}

func routingAMatcherKeyList(condition string) string {
	if condition == "ip" {
		return "ext, geoip"
	}
	return "contains, domain, dotless, ext, full, geosite, keyword, regexp"
}

type routingASourceLine struct {
	number int
	text   string
}

func routingASourceLines(text string) []routingASourceLine {
	lines := strings.Split(text, "\n")
	out := make([]routingASourceLine, 0, len(lines))
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		out = append(out, routingASourceLine{number: i + 1, text: trimmed})
	}
	return out
}

func routingARuleContext(index int, r RoutingA.Routing, source []routingASourceLine) (int, string) {
	if index < len(source) {
		return source[index].number, source[index].text
	}
	return 0, routingARoutingText(r)
}

func routingAValidationError(code, message string, line int, rule string, params map[string]interface{}) error {
	if line > 0 {
		message = fmt.Sprintf("line %d: %s", line, message)
	}
	if rule != "" {
		message += " in rule: " + rule
	}
	if params == nil {
		params = make(map[string]interface{})
	}
	if line > 0 {
		params["line"] = line
	}
	if rule != "" {
		params["rule"] = rule
	}
	return common.Coded(code, fmt.Errorf("%s", message), params)
}

func compileRoutingARegexp(pattern string, line int, ruleText string, key string) error {
	if _, err := regexp.Compile(pattern); err != nil {
		return routingAValidationError(routingARegexpErrorCode,
			fmt.Sprintf("invalid regexp %q: %v", pattern, err),
			line, ruleText, map[string]interface{}{"key": key, "pattern": pattern, "detail": err.Error()})
	}
	return nil
}

func validateRoutingAMatcherFunction(condition string, f RoutingA.Function, line int, ruleText string) error {
	keys := make([]string, 0, len(f.NamedParams))
	for k := range f.NamedParams {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	for _, k := range keys {
		if strings.TrimSpace(k) != k {
			return routingAValidationError(routingASpacingErrorCode,
				fmt.Sprintf("%s matcher key %q has leading or trailing whitespace; write the key immediately before ':'", condition, k),
				line, ruleText, map[string]interface{}{"condition": condition, "key": k})
		}
		for _, v := range f.NamedParams[k] {
			if strings.TrimSpace(v) != v {
				return routingAValidationError(routingASpacingErrorCode,
					fmt.Sprintf("%s matcher value %q has leading or trailing whitespace; write the value immediately after ':' or before ','", condition, v),
					line, ruleText, map[string]interface{}{"condition": condition, "key": k, "value": v})
			}
		}
	}
	for _, p := range f.Params {
		if strings.TrimSpace(p) != p {
			return routingAValidationError(routingASpacingErrorCode,
				fmt.Sprintf("%s matcher value %q has leading or trailing whitespace; remove the space before ',' or ')'", condition, p),
				line, ruleText, map[string]interface{}{"condition": condition, "value": p})
		}
	}

	for _, k := range keys {
		if !routingAMatcherKeySupported(condition, k) {
			return routingAValidationError(routingAMatcherErrorCode,
				fmt.Sprintf("unknown %s matcher key %q; supported keys: %s", condition, k, routingAMatcherKeyList(condition)),
				line, ruleText, map[string]interface{}{"condition": condition, "key": k})
		}
		if condition == "domain" && k == "regexp" {
			for _, v := range f.NamedParams[k] {
				if err := compileRoutingARegexp(v, line, ruleText, k); err != nil {
					return err
				}
			}
		}
	}
	if condition == "domain" {
		for _, p := range f.Params {
			// Quoting a prefix keeps it as a bare argument, which parseRoutingA
			// appends unchanged; Xray still sees the regexp: prefix.
			if strings.HasPrefix(p, "regexp:") {
				if err := compileRoutingARegexp(strings.TrimPrefix(p, "regexp:"), line, ruleText, p); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// ValidateRoutingAMatchers parses RoutingA text and rejects rules the parser
// accepts but the generated core config cannot match as written: unknown
// domain/ip matcher keys, regexp values that do not compile, and matcher
// arguments whose surrounding whitespace would become part of the key or
// value. Leading space after a colon is already dropped by the parser, so
// "geosite: private" is accepted; "contains : example" and "example " are not.
func ValidateRoutingAMatchers(text string) error {
	expanded := expandRoutingAEnv("RoutingA", text)
	parsed, err := RoutingA.Parse(expanded)
	if err != nil {
		return fmt.Errorf("invalid RoutingA rules: %w", err)
	}
	source := routingASourceLines(expanded)
	for i, rule := range parsed {
		routing, ok := rule.(RoutingA.Routing)
		if !ok {
			continue
		}
		line, ruleText := routingARuleContext(i, routing, source)
		for _, f := range routing.And {
			condition := ""
			switch f.Name {
			case "domain", "domains":
				condition = "domain"
			case "ip":
				condition = "ip"
			default:
				continue
			}
			if err := validateRoutingAMatcherFunction(condition, f, line, ruleText); err != nil {
				return err
			}
		}
	}
	return nil
}
