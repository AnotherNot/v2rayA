package resolv

// The primary public fallback stays 1.0.0.1 for compatibility with the
// hijack fallback and generated node upstream defaults. Every other public
// fallback is taken from this file; the core carries no list of its own.
const (
	primaryPublicFallbackHost   = "1.0.0.1"
	primaryPublicFallbackServer = primaryPublicFallbackHost + ":53"
)

var publicFallbackServers = []string{
	// Alibaba DNS
	"223.5.5.5:53",
	"223.6.6.6:53",
	"[2400:3200::1]:53",
	"[2400:3200:baba::1]:53",
	// Tencent DNS
	"119.29.29.29:53",
	// Google DNS
	"8.8.8.8:53",
	"8.8.4.4:53",
	"[2001:4860:4860::8888]:53",
	"[2001:4860:4860::8844]:53",
	// Cloudflare DNS
	"1.1.1.1:53",
	"1.0.0.1:53",
	"[2606:4700:4700::1111]:53",
	"[2606:4700:4700::1001]:53",
	// Quad9 DNS
	"9.9.9.9:53",
	// OpenDNS
	"208.67.222.222:53",
}

// PublicFallbackServers returns the built-in public DNS fallback group as
// host:port strings. The returned slice is a copy.
func PublicFallbackServers() []string {
	return append([]string(nil), publicFallbackServers...)
}

// PrimaryPublicFallbackServer is the single public resolver used where only
// one address can be carried, such as the generated node upstream.
func PrimaryPublicFallbackServer() string {
	return primaryPublicFallbackServer
}

// PrimaryPublicFallbackHost is the host part of PrimaryPublicFallbackServer,
// for callers that carry a nameserver without a port.
func PrimaryPublicFallbackHost() string {
	return primaryPublicFallbackHost
}

// PublicFallbackEnabled reports whether the built-in public DNS list may be
// used for runtime lookups. It fails closed until the service wires it to the
// stored setting.
var PublicFallbackEnabled = func() bool { return false }
