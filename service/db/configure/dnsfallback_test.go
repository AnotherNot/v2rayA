package configure

import (
	"testing"

	"github.com/v2rayA/v2rayA/db"
)

func TestDnsFallbackModeDefaultAndResolution(t *testing.T) {
	if got := NewSetting().DnsFallbackMode; got != DnsFallbackSystemPublic {
		t.Fatalf("NewSetting dnsFallbackMode = %q, want %q", got, DnsFallbackSystemPublic)
	}
	for _, tc := range []struct {
		name    string
		setting *Setting
		want    DnsFallbackMode
	}{
		{"nil", nil, DnsFallbackSystemPublic},
		{"empty legacy", &Setting{}, DnsFallbackSystemPublic},
		{"system+public", &Setting{DnsFallbackMode: DnsFallbackSystemPublic}, DnsFallbackSystemPublic},
		{"system", &Setting{DnsFallbackMode: DnsFallbackSystem}, DnsFallbackSystem},
		{"unknown fails closed", &Setting{DnsFallbackMode: "future"}, DnsFallbackSystem},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := ResolveDnsFallbackMode(tc.setting); got != tc.want {
				t.Fatalf("ResolveDnsFallbackMode = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestValidateDnsFallbackMode(t *testing.T) {
	for _, mode := range []DnsFallbackMode{"", DnsFallbackSystem, DnsFallbackSystemPublic} {
		if err := ValidateDnsFallbackMode(mode); err != nil {
			t.Errorf("ValidateDnsFallbackMode(%q) = %v, want nil", mode, err)
		}
	}
	for _, mode := range []DnsFallbackMode{"public", "SYSTEM", "system+public+extra", " system"} {
		if err := ValidateDnsFallbackMode(mode); err == nil {
			t.Errorf("ValidateDnsFallbackMode(%q) = nil, want an error", mode)
		}
	}
}

func TestMigrateSettingDnsFallbackMode(t *testing.T) {
	old := &Setting{}
	MigrateSetting(old)
	if old.DnsFallbackMode != DnsFallbackSystemPublic {
		t.Fatalf("MigrateSetting empty dnsFallbackMode = %q, want %q", old.DnsFallbackMode, DnsFallbackSystemPublic)
	}
	explicit := &Setting{DnsFallbackMode: DnsFallbackSystem}
	MigrateSetting(explicit)
	if explicit.DnsFallbackMode != DnsFallbackSystem {
		t.Fatalf("MigrateSetting overrode explicit system mode: %q", explicit.DnsFallbackMode)
	}
	unknown := &Setting{DnsFallbackMode: "future"}
	MigrateSetting(unknown)
	if unknown.DnsFallbackMode != "future" {
		t.Fatalf("MigrateSetting rewrote unknown mode to %q", unknown.DnsFallbackMode)
	}
	if got := ResolveDnsFallbackMode(unknown); got != DnsFallbackSystem {
		t.Fatalf("unknown stored mode resolved to %q, want fail-closed system", got)
	}
}

func TestDnsFallbackModeAbsentFromOlderConfigDefaultsToSystemPublic(t *testing.T) {
	t.Cleanup(func() { _ = SetSetting(NewSetting()) })
	if err := db.Set("system", "setting", map[string]interface{}{"logLevel": "info"}); err != nil {
		t.Fatal(err)
	}
	got := GetSettingNotNil()
	if got.DnsFallbackMode != DnsFallbackSystemPublic {
		t.Fatalf("migrated dnsFallbackMode = %q, want %q", got.DnsFallbackMode, DnsFallbackSystemPublic)
	}
}

func TestUnknownStoredDnsFallbackModeFailsClosed(t *testing.T) {
	t.Cleanup(func() { _ = SetSetting(NewSetting()) })
	if err := db.Set("system", "setting", map[string]interface{}{"dnsFallbackMode": "future"}); err != nil {
		t.Fatal(err)
	}
	got := GetSettingNotNil()
	if mode := ResolveDnsFallbackMode(got); mode != DnsFallbackSystem {
		t.Fatalf("ResolveDnsFallbackMode(unknown stored) = %q, want %q", mode, DnsFallbackSystem)
	}
}
