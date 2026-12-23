package v2ray

import (
	"fmt"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/v2rayA/RoutingA"
	"github.com/v2rayA/v2rayA/db/configure"
	"github.com/v2rayA/v2rayA/pkg/util/log"
)

var routingAHardcodeReplacement = regexp.MustCompile(`\$\$.+?\$\$`)

// ExpandRoutingAEnv substitutes $$NAME$$ placeholders in RoutingA text the same
// way the config generator does. A missing variable keeps its placeholder so
// parsing reports the broken rule instead of silently dropping it.
func ExpandRoutingAEnv(text string) string {
	return expandRoutingAEnv("RoutingA", text)
}

// expandRoutingAEnv substitutes $$NAME$$ placeholders the same way the config
// generator does; a missing variable keeps its placeholder so parsing reports
// the broken rule instead of silently dropping it.
func expandRoutingAEnv(prefix, text string) string {
	lines := strings.Split(text, "\n")
	for i := range lines {
		hardcodes := routingAHardcodeReplacement.FindAllString(lines[i], -1)
		for _, hardcode := range hardcodes {
			env := strings.TrimSuffix(strings.TrimPrefix(hardcode, "$$"), "$$")
			val, ok := os.LookupEnv(env)
			if !ok {
				log.Error("%s: Environment variable \"%v\" is not found", prefix, env)
			} else {
				log.Info("%s: Environment variable %v=%v", prefix, env, strconv.Quote(val))
				lines[i] = strings.Replace(lines[i], hardcode, val, 1)
			}
		}
	}
	return strings.Join(lines, "\n")
}

// RoutingAOutboundReference is an outbound named by RoutingA text together
// with the rule lines that refer to it.
type RoutingAOutboundReference struct {
	Outbound string
	Rules    []string
}

// ParseRoutingAOutboundReferences returns every outbound an explicit default
// or routing rule points at, grouped by outbound in first-appearance order,
// and the tags defined by outbound(...) lines in the same text. Definitions
// mirror parseRoutingA: only the protocols it can materialise make a tag
// available.
func ParseRoutingAOutboundReferences(text string) (refs []RoutingAOutboundReference, defined map[string]bool, err error) {
	expanded := expandRoutingAEnv("RoutingA", text)
	lines := strings.Split(expanded, "\n")
	sourceLines := make([]string, 0, len(lines))
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		sourceLines = append(sourceLines, trimmed)
	}
	parsed, err := RoutingA.Parse(expanded)
	if err != nil {
		return nil, nil, err
	}
	defined = make(map[string]bool)
	for _, rule := range parsed {
		d, ok := rule.(RoutingA.Define)
		if !ok || d.Name != "outbound" {
			continue
		}
		bound, ok := d.Value.(RoutingA.Bound)
		if !ok {
			continue
		}
		switch bound.Value.Name {
		case "http", "socks":
			if len(bound.Value.NamedParams["address"]) < 1 || len(bound.Value.NamedParams["port"]) < 1 {
				continue
			}
			if _, err := strconv.Atoi(bound.Value.NamedParams["port"][0]); err != nil {
				continue
			}
			defined[bound.Name] = true
		case "freedom":
			defined[bound.Name] = true
		}
	}

	indexByOutbound := make(map[string]int)
	addRef := func(outbound, rule string) {
		if idx, ok := indexByOutbound[outbound]; ok {
			for _, existing := range refs[idx].Rules {
				if existing == rule {
					return
				}
			}
			refs[idx].Rules = append(refs[idx].Rules, rule)
			return
		}
		indexByOutbound[outbound] = len(refs)
		refs = append(refs, RoutingAOutboundReference{Outbound: outbound, Rules: []string{rule}})
	}

	for i, rule := range parsed {
		ruleText := ""
		if i < len(sourceLines) {
			ruleText = sourceLines[i]
		}
		switch r := rule.(type) {
		case RoutingA.Define:
			if r.Name != "default" {
				continue
			}
			out, ok := r.Value.(string)
			if !ok || out == "" {
				continue
			}
			if ruleText == "" {
				ruleText = "default: " + out
			}
			addRef(out, ruleText)
		case RoutingA.Routing:
			if r.Out == "" {
				continue
			}
			if ruleText == "" {
				ruleText = routingARoutingText(r)
			}
			addRef(r.Out, ruleText)
		}
	}
	return refs, defined, nil
}

func routingARoutingText(r RoutingA.Routing) string {
	parts := make([]string, 0, len(r.And))
	for _, f := range r.And {
		params := append([]string(nil), f.Params...)
		keys := make([]string, 0, len(f.NamedParams))
		for k := range f.NamedParams {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			for _, v := range f.NamedParams[k] {
				params = append(params, k+": "+v)
			}
		}
		parts = append(parts, fmt.Sprintf("%s(%s)", f.Name, strings.Join(params, ", ")))
	}
	return fmt.Sprintf("%s -> %s", strings.Join(parts, " && "), r.Out)
}

func routingAOutboundAvailable(name string, defined map[string]bool, groups map[string]bool) bool {
	if name == "direct" || name == "block" {
		return true
	}
	if defined[name] {
		return true
	}
	if !groups[name] {
		return false
	}
	members := configure.GetConnectedServersByOutbound(name)
	return members != nil && members.Len() > 0
}

// ValidateRoutingAReferences rejects rules that name an outbound the generated
// config cannot resolve: direct and block always exist, outbounds defined in
// the rules exist, and a group (including proxy) exists only while it has at
// least one connected server.
func ValidateRoutingAReferences(text string) error {
	refs, defined, err := ParseRoutingAOutboundReferences(text)
	if err != nil {
		return fmt.Errorf("invalid RoutingA rules: %w", err)
	}
	groups := make(map[string]bool)
	for _, group := range configure.GetOutbounds() {
		groups[group] = true
	}
	for _, ref := range refs {
		if routingAOutboundAvailable(ref.Outbound, defined, groups) {
			continue
		}
		rules := strings.Join(ref.Rules, "; ")
		if groups[ref.Outbound] {
			return fmt.Errorf(`your RoutingA rules depend on the outbound %q, which has no connected servers; rule: %s`, ref.Outbound, rules)
		}
		return fmt.Errorf(`your RoutingA rules depend on the outbound %q, which does not exist; rule: %s`, ref.Outbound, rules)
	}
	return nil
}

// RoutingAOutboundRuleLines returns the rule lines in text that reference
// outbound, or nil if none do.
func RoutingAOutboundRuleLines(text, outbound string) ([]string, error) {
	refs, _, err := ParseRoutingAOutboundReferences(text)
	if err != nil {
		return nil, err
	}
	for _, ref := range refs {
		if ref.Outbound == outbound {
			return ref.Rules, nil
		}
	}
	return nil, nil
}
