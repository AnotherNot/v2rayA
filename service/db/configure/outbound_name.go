package configure

import (
	"fmt"
	"regexp"
	"strings"
)

// MaxOutboundNameLength matches the limit the interface applies to a new
// group name; the backend keeps the same rule so a name that RoutingA can
// read is the only one that can be announced as a tag.
const MaxOutboundNameLength = 10

var outboundNamePattern = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]*$`)

var reservedOutboundNames = map[string]struct{}{
	"proxy":  {},
	"direct": {},
	"block":  {},
}

// ValidateOutboundName trims and checks a name for a newly created outbound
// group. Groups saved by older releases keep their names; this only gates new
// ones.
func ValidateOutboundName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", fmt.Errorf("outbound name must not be empty")
	}
	if len(name) > MaxOutboundNameLength {
		return "", fmt.Errorf("outbound name %q is too long (%d characters); use at most %d", name, len(name), MaxOutboundNameLength)
	}
	if !outboundNamePattern.MatchString(name) {
		return "", fmt.Errorf("outbound name %q is invalid; start with a Latin letter and use only Latin letters, digits and underscores", name)
	}
	if _, reserved := reservedOutboundNames[strings.ToLower(name)]; reserved {
		return "", fmt.Errorf("outbound name %q is reserved (proxy, direct, block); choose another", name)
	}
	return name, nil
}
