package service

import (
	"fmt"
	"strings"

	"github.com/v2rayA/v2rayA/db/configure"
	"github.com/v2rayA/v2rayA/kernel/v2ray"
)

// storedRoutingARules returns the rules the user actually saved. The built-in
// template only stands in for an empty slot in the interface, so treating it
// as authored rules would block the default proxy group before RoutingA was
// ever touched.
func storedRoutingARules() string {
	var raw string
	configure.GetRoutingARaw(&raw)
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
