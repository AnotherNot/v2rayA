package configure

import "fmt"

// DnsFallbackMode chooses whether bootstrap and runtime resolution may use the
// built-in public DNS providers when every system DNS attempt fails at the
// transport level.
type DnsFallbackMode string

const (
	// DnsFallbackSystem uses system DNS only and never queries public DNS.
	DnsFallbackSystem = DnsFallbackMode("system")
	// DnsFallbackSystemPublic tries system DNS first and allows public DNS
	// only when no system DNS server produced a response.
	DnsFallbackSystemPublic = DnsFallbackMode("system+public")
)

// ResolveDnsFallbackMode maps a stored setting onto the fallback mode in force.
// Empty and legacy settings keep the historical system+public availability;
// unknown values fail closed to system so a typo cannot leak queries to a
// public resolver.
func ResolveDnsFallbackMode(setting *Setting) DnsFallbackMode {
	if setting == nil {
		return DnsFallbackSystemPublic
	}
	switch setting.DnsFallbackMode {
	case "", DnsFallbackSystemPublic:
		return DnsFallbackSystemPublic
	case DnsFallbackSystem:
		return DnsFallbackSystem
	default:
		return DnsFallbackSystem
	}
}

// ValidateDnsFallbackMode rejects a mode this build cannot honour. An empty
// mode is accepted and migrated to the default.
func ValidateDnsFallbackMode(mode DnsFallbackMode) error {
	switch mode {
	case "", DnsFallbackSystem, DnsFallbackSystemPublic:
		return nil
	}
	return fmt.Errorf("unknown dnsFallbackMode %q; use system or system+public", string(mode))
}
