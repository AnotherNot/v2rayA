package service

import (
	"fmt"
	"strings"

	"github.com/v2rayA/v2rayA/db/configure"
	"github.com/v2rayA/v2rayA/kernel/v2ray"
)

// storedRoutingARules returns the rules the user actually saved. When none
// are saved, the built-in template is only in force while RoutingA is the
// active rule-port mode; other modes must not block changing the proxy group
// just because the interface falls back to the template for display.
func storedRoutingARules() string {
	var raw string
	configure.GetRoutingARaw(&raw)
	if raw != "" {
		return raw
	}
	if configure.GetSettingNotNil().RulePortMode == configure.RoutingAMode {
		return configure.GetRoutingA()
	}
	return raw
}

// CheckOutboundNotUsedByRoutingA returns an error naming the group and every
// saved RoutingA rule that points at it. Callers use it before deleting a
// group or removing its last member.
func CheckOutboundNotUsedByRoutingA(outbound string) error {
	if outbound == "" {
		outbound = configure.DefaultOutboundName
	}
	rules, err := v2ray.RoutingAOutboundRuleLines(storedRoutingARules(), outbound)
	if err != nil {
		return fmt.Errorf("cannot check RoutingA rules for outbound group %q: %w", outbound, err)
	}
	if len(rules) == 0 {
		return nil
	}
	return fmt.Errorf("outbound group %q is used by RoutingA rules:\n%s\nRemove or change these rules first", outbound, strings.Join(rules, "\n"))
}

// CheckOutboundRequiredByActiveRouting returns an error when the built-in
// template routes traffic to outbound in the active rule-port or transparent
// mode, so emptying it would leave routing rules naming a missing outbound.
// With no stored RoutingA rules, only the default proxy group is required:
// allowlist and blocklist modes route their lists to it, and transparent
// proxy/allowlist/blocklist modes route their own traffic through it.
// Transparent follow-rule reuses the rule-port rules, which the RoutingA
// guard or this check already covers.
func CheckOutboundRequiredByActiveRouting(outbound string) error {
	if outbound != configure.DefaultOutboundName {
		return nil
	}
	setting := configure.GetSettingNotNil()
	reason := ""
	switch setting.RulePortMode {
	case configure.AllowlistMode, configure.BlocklistMode:
		reason = fmt.Sprintf("rule-port mode %q", setting.RulePortMode)
	}
	if reason == "" && v2ray.IsTransparentOn(setting) {
		switch setting.Transparent {
		case configure.TransparentProxy, configure.TransparentAllowlist, configure.TransparentBlocklist:
			reason = fmt.Sprintf("transparent mode %q", setting.Transparent)
		}
	}
	if reason == "" {
		return nil
	}
	return fmt.Errorf("cannot empty outbound group %q: active %s routing sends matching traffic to it; keep at least one member or change the mode first", outbound, reason)
}

// hasConnectedMembersOutside reports whether removing outbound's members
// would still leave another group populated. When nothing remains, config
// generation stops the core instead of emitting a template with missing
// outbounds, so emptying the last connected group is allowed.
func hasConnectedMembersOutside(outbound string) bool {
	for _, name := range configure.GetOutbounds() {
		if name == outbound {
			continue
		}
		if members := configure.GetConnectedServersByOutbound(name); members != nil && members.Len() > 0 {
			return true
		}
	}
	return false
}

// BoundCustomInboundsError names the custom inbounds bound to outbound the
// way DeleteOutbound reports them. It returns nil when none are bound. action
// completes "cannot <action> outbound group ..." ("delete", "empty").
func BoundCustomInboundsError(outbound, action string) error {
	boundInbounds := configure.GetCustomInboundsByOutbound(outbound)
	if len(boundInbounds) == 0 {
		return nil
	}
	names := make([]string, len(boundInbounds))
	for i, ci := range boundInbounds {
		names[i] = fmt.Sprintf("%s (port %d, %s)", ci.Tag, ci.Port, ci.Protocol)
	}
	return fmt.Errorf("cannot %s outbound group '%s': the following custom inbounds are bound to it:\n%s\nPlease unbind them first", action, outbound, strings.Join(names, "\n"))
}
