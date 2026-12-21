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
