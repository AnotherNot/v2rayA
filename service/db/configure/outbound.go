package configure

import (
	"net/url"
	"strings"
	"time"
)

type ObservatoryType string

func (t ObservatoryType) String() string {
	return string(t)
}

const (
	LeastPing  ObservatoryType = "leastping"
	LeastLoad  ObservatoryType = "leastload"
	RoundRobin ObservatoryType = "roundrobin"
	Random     ObservatoryType = "random"
)

type OutboundSetting struct {
	ProbeURL      string          `json:"probeURL"`
	ProbeInterval string          `json:"probeInterval"`
	Type          ObservatoryType `json:"type"`
	// Selected is the share link of the member the group routes through
	// alone; empty means every member, balanced by the observatory. A link
	// that matches no member is ignored, so a removed or renamed node
	// falls back to balancing instead of breaking the group.
	Selected string `json:"selected,omitempty"`
}

// DefaultOutboundSetting returns an OutboundSetting with default values.
func DefaultOutboundSetting() OutboundSetting {
	return OutboundSetting{
		ProbeURL:      DefaultProbeURL,
		ProbeInterval: DefaultProbeInterval,
		Type:          ObservatoryType(DefaultOutboundType),
	}
}

func validProbeURL(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && (strings.EqualFold(u.Scheme, "http") || strings.EqualFold(u.Scheme, "https")) && u.Hostname() != ""
}

// NormalizeOutboundSetting replaces empty or invalid probe fields left in
// stored settings by older clients with their defaults.
func NormalizeOutboundSetting(setting OutboundSetting) OutboundSetting {
	if !validProbeURL(setting.ProbeURL) {
		setting.ProbeURL = DefaultProbeURL
	}
	if interval, err := time.ParseDuration(setting.ProbeInterval); err != nil || interval <= 0 {
		setting.ProbeInterval = DefaultProbeInterval
	}
	return setting
}
