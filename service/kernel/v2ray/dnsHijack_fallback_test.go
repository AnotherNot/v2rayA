package v2ray

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/v2rayA/v2rayA/common/resolv"
	"github.com/v2rayA/v2rayA/db/configure"
)

func withDnsFallbackMode(t *testing.T, mode configure.DnsFallbackMode) {
	t.Helper()
	previous := configure.GetSettingNotNil()
	setting := *previous
	setting.DnsFallbackMode = mode
	if err := configure.SetSetting(&setting); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = configure.SetSetting(previous) })
}

func TestFallbackResolverSelection(t *testing.T) {
	withDnsRules(t, []configure.DnsRule{})

	t.Run("saved system nameserver precedes public in both modes", func(t *testing.T) {
		for _, mode := range []configure.DnsFallbackMode{configure.DnsFallbackSystemPublic, configure.DnsFallbackSystem} {
			t.Run(string(mode), func(t *testing.T) {
				dir := t.TempDir()
				withPaths(t, filepath.Join(dir, "resolv.conf"), filepath.Join(dir, "backup"))
				if err := os.WriteFile(resolvBackupPath, []byte("nameserver 192.168.1.53\n"), 0644); err != nil {
					t.Fatal(err)
				}
				withDnsFallbackMode(t, mode)
				if got := fallbackResolver(); got != "192.168.1.53" {
					t.Fatalf("fallbackResolver() = %q, want saved system nameserver", got)
				}
			})
		}
	})

	t.Run("no backup", func(t *testing.T) {
		for _, tc := range []struct {
			mode configure.DnsFallbackMode
			want string
		}{
			{configure.DnsFallbackSystem, ""},
			{configure.DnsFallbackSystemPublic, resolv.PrimaryPublicFallbackHost()},
		} {
			t.Run(string(tc.mode), func(t *testing.T) {
				dir := t.TempDir()
				withPaths(t, filepath.Join(dir, "resolv.conf"), filepath.Join(dir, "backup"))
				withDnsFallbackMode(t, tc.mode)
				if got := fallbackResolver(); got != tc.want {
					t.Fatalf("fallbackResolver() = %q, want %q", got, tc.want)
				}
			})
		}
	})

	t.Run("saved symlink target is read", func(t *testing.T) {
		dir := t.TempDir()
		withPaths(t, filepath.Join(dir, "resolv.conf"), filepath.Join(dir, "backup"))
		stub := filepath.Join(dir, "stub-resolv.conf")
		if err := os.WriteFile(stub, []byte("nameserver 192.168.2.53\n"), 0644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(resolvBackupPath, []byte(symlinkMarker+stub+"\n"), 0644); err != nil {
			t.Fatal(err)
		}
		withDnsFallbackMode(t, configure.DnsFallbackSystemPublic)
		if got := fallbackResolver(); got != "192.168.2.53" {
			t.Fatalf("fallbackResolver() = %q, want symlink target nameserver", got)
		}
	})

	t.Run("direct upstream precedes saved system and public", func(t *testing.T) {
		for _, mode := range []configure.DnsFallbackMode{configure.DnsFallbackSystemPublic, configure.DnsFallbackSystem} {
			t.Run(string(mode), func(t *testing.T) {
				dir := t.TempDir()
				withPaths(t, filepath.Join(dir, "resolv.conf"), filepath.Join(dir, "backup"))
				if err := os.WriteFile(resolvBackupPath, []byte("nameserver 192.168.1.53\n"), 0644); err != nil {
					t.Fatal(err)
				}
				withDnsRules(t, []configure.DnsRule{{Upstream: "198.51.100.7", Outbound: "direct"}})
				withDnsFallbackMode(t, mode)
				if got := fallbackResolver(); got != "198.51.100.7" {
					t.Fatalf("fallbackResolver() = %q, want direct upstream host", got)
				}
			})
		}
	})
}

func TestHijackResolvWritesSecondNameserverOnlyWhenAvailable(t *testing.T) {
	for _, tc := range []struct {
		name          string
		mode          configure.DnsFallbackMode
		original      *string
		wantSecond    string
		wantForbidden []string
	}{
		{
			name:          "saved system nameserver in system+public",
			mode:          configure.DnsFallbackSystemPublic,
			original:      new("nameserver 192.168.1.53\n"),
			wantSecond:    "192.168.1.53",
			wantForbidden: []string{resolv.PrimaryPublicFallbackHost()},
		},
		{
			name:          "missing resolv.conf in system mode omits second nameserver",
			mode:          configure.DnsFallbackSystem,
			wantSecond:    "",
			wantForbidden: []string{resolv.PrimaryPublicFallbackHost()},
		},
		{
			name:       "missing resolv.conf in system+public uses primary public",
			mode:       configure.DnsFallbackSystemPublic,
			wantSecond: resolv.PrimaryPublicFallbackHost(),
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			withDnsRules(t, []configure.DnsRule{})
			dir := t.TempDir()
			resolvFile := filepath.Join(dir, "resolv.conf")
			withPaths(t, resolvFile, filepath.Join(dir, "backup"))
			if tc.original != nil {
				if err := os.WriteFile(resolvFile, []byte(*tc.original), 0644); err != nil {
					t.Fatal(err)
				}
			}
			withDnsFallbackMode(t, tc.mode)

			hij := &ResolvHijacker{}
			if err := hij.HijackResolv(); err != nil {
				t.Fatalf("HijackResolv: %v", err)
			}
			b, err := os.ReadFile(resolvFile)
			if err != nil {
				t.Fatal(err)
			}
			content := string(b)
			lines := strings.Split(strings.TrimSpace(content), "\n")
			var nameservers []string
			for _, line := range lines {
				if strings.HasPrefix(line, "nameserver ") {
					nameservers = append(nameservers, strings.TrimPrefix(line, "nameserver "))
				}
			}
			if len(nameservers) == 0 || nameservers[0] != "127.2.0.17" {
				t.Fatalf("nameservers = %v, want 127.2.0.17 first; content=%q", nameservers, content)
			}
			if tc.wantSecond == "" {
				if len(nameservers) != 1 {
					t.Fatalf("nameservers = %v, want only the hijack address", nameservers)
				}
			} else if len(nameservers) != 2 || nameservers[1] != tc.wantSecond {
				t.Fatalf("nameservers = %v, want second %s", nameservers, tc.wantSecond)
			}
			for _, forbidden := range tc.wantForbidden {
				if strings.Contains(content, forbidden) {
					t.Fatalf("content leaked %s: %q", forbidden, content)
				}
			}
		})
	}
}

func TestRemoveResolvHijackerNoBackupRespectsMode(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("the hijacker writes only on Linux")
	}
	for _, tc := range []struct {
		name           string
		mode           configure.DnsFallbackMode
		rules          []configure.DnsRule
		wantNameserver string
		wantForbidden  []string
	}{
		{
			name:           "system mode writes no public resolver",
			mode:           configure.DnsFallbackSystem,
			rules:          []configure.DnsRule{},
			wantNameserver: "",
			wantForbidden:  resolv.PublicFallbackServers(),
		},
		{
			name:           "system+public mode writes the primary public resolver",
			mode:           configure.DnsFallbackSystemPublic,
			rules:          []configure.DnsRule{},
			wantNameserver: resolv.PrimaryPublicFallbackHost(),
		},
		{
			name:           "system mode still writes a direct upstream",
			mode:           configure.DnsFallbackSystem,
			rules:          []configure.DnsRule{{Upstream: "198.51.100.7", Outbound: "direct"}},
			wantNameserver: "198.51.100.7",
			wantForbidden:  resolv.PublicFallbackServers(),
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			resolvFile := filepath.Join(dir, "resolv.conf")
			withPaths(t, resolvFile, filepath.Join(dir, "backup"))
			if err := os.WriteFile(resolvFile, []byte(HijackFlag+"\nnameserver 127.2.0.17\n"), 0644); err != nil {
				t.Fatal(err)
			}
			withDnsRules(t, tc.rules)
			withDnsFallbackMode(t, tc.mode)

			hijackerMu.Lock()
			previous := hijacker
			hijacker = &ResolvHijacker{
				ticker:   time.NewTicker(time.Hour),
				done:     make(chan struct{}),
				localDNS: true,
			}
			hijackerMu.Unlock()
			t.Cleanup(func() {
				hijackerMu.Lock()
				defer hijackerMu.Unlock()
				if hijacker != nil {
					hijacker.Close()
				}
				hijacker = previous
			})

			removeResolvHijacker()
			b, err := os.ReadFile(resolvFile)
			if err != nil {
				t.Fatal(err)
			}
			content := string(b)
			want := HijackFlag + "\n"
			if tc.wantNameserver != "" {
				want += "nameserver " + tc.wantNameserver + "\n"
			}
			if content != want {
				t.Fatalf("resolv.conf = %q, want %q", content, want)
			}
			for _, forbidden := range tc.wantForbidden {
				if strings.Contains(content, forbidden) {
					t.Fatalf("content leaked public resolver %s: %q", forbidden, content)
				}
			}
		})
	}
}
