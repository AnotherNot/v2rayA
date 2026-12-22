package dat

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/v2fly/v2ray-core/v5/app/router/routercommon"
	"google.golang.org/protobuf/proto"
)

func writeFixture(t *testing.T, dir string) {
	t.Helper()
	sites := &routercommon.GeoSiteList{Entry: []*routercommon.GeoSite{
		{CountryCode: "PRIVATE", Domain: []*routercommon.Domain{{Type: routercommon.Domain_Plain, Value: "example"}}},
		{CountryCode: "RU-BLOCKED", Domain: []*routercommon.Domain{{Type: routercommon.Domain_Plain, Value: "example"}}},
		{CountryCode: "CN", Domain: []*routercommon.Domain{{Type: routercommon.Domain_Plain, Value: "example"}}},
		{CountryCode: "CATEGORY-AI-!CN", Domain: []*routercommon.Domain{{Type: routercommon.Domain_Plain, Value: "example"}}},
		{CountryCode: "GEOLOCATION-!CN", Domain: []*routercommon.Domain{{Type: routercommon.Domain_Plain, Value: "example"}}},
		{CountryCode: "CATEGORY-SOCIAL-MEDIA-!CN", Domain: []*routercommon.Domain{{Type: routercommon.Domain_Plain, Value: "example"}}},
	}}
	b, err := proto.Marshal(sites)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "geosite.dat"), b, 0644); err != nil {
		t.Fatal(err)
	}
	ips := &routercommon.GeoIPList{Entry: []*routercommon.GeoIP{
		{CountryCode: "PRIVATE"},
		{CountryCode: "RU"},
	}}
	b, err = proto.Marshal(ips)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "geoip.dat"), b, 0644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("XRAY_LOCATION_ASSET", dir)
}

func TestRoutingATagsExtracts(t *testing.T) {
	refs := RoutingATags(`# a comment naming geosite:commented
default: proxy
domain(geosite:ru-blocked)->proxy
domain(geosite:apple@cn)->direct
ip(geoip:private, geoip:ru)->direct
domain(ext:"LoyalsoldierSite.dat:gfw")->proxy
`)
	var got []string
	for _, r := range refs {
		got = append(got, r.String())
	}
	want := []string{
		`ext:"LoyalsoldierSite.dat:gfw"`,
		"geoip:private",
		"geoip:ru",
		"geosite:apple",
		"geosite:ru-blocked",
	}
	if len(got) != len(want) {
		t.Fatalf("refs = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("refs = %v, want %v", got, want)
		}
	}
}

func TestRoutingATagsBangTagsAndWhitespace(t *testing.T) {
	refs := RoutingATags(`domain(geosite:category-ai-!cn)->proxy
domain(geosite: geolocation-!cn)->proxy
domain(geosite:category-social-media-!cn)->proxy
domain(geosite: cn)->proxy
domain(geosite:category-ai-!cn@cn)->direct
ip(geoip: private)->direct
`)
	var got []string
	for _, r := range refs {
		got = append(got, r.String())
	}
	want := []string{
		"geoip:private",
		"geosite:category-ai-!cn",
		"geosite:category-social-media-!cn",
		"geosite:cn",
		"geosite:geolocation-!cn",
	}
	if len(got) != len(want) {
		t.Fatalf("refs = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("refs = %v, want %v", got, want)
		}
	}
}

func TestMissingBangTagsAndWhitespace(t *testing.T) {
	writeFixture(t, t.TempDir())
	refs := RoutingATags(`domain(geosite:category-ai-!cn)->proxy
domain(geosite:geolocation-!cn)->proxy
domain(geosite:category-social-media-!cn)->proxy
domain(geosite:category-ai-!cn@cn)->direct
domain(geosite: cn)->proxy
domain(geosite:Category-AI-!cn)->proxy
ip(geoip: private)->direct
`)
	missing, err := Missing(refs)
	if err != nil {
		t.Fatal(err)
	}
	if len(missing) != 0 {
		t.Fatalf("missing = %v, want none", missing)
	}

	unknown, err := Missing([]TagRef{
		{File: "geosite.dat", Tag: "category-ai-!zz"},
		{File: "geosite.dat", Tag: "geolocation-!zz"},
		{File: "geoip.dat", Tag: "zz"},
	})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, r := range unknown {
		got = append(got, r.String())
	}
	want := []string{"geoip:zz", "geosite:category-ai-!zz", "geosite:geolocation-!zz"}
	if len(got) != len(want) {
		t.Fatalf("missing = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("missing = %v, want %v", got, want)
		}
	}
}

func TestMissingNamesAbsentTags(t *testing.T) {
	writeFixture(t, t.TempDir())
	missing, err := Missing([]TagRef{
		{File: "geosite.dat", Tag: "ru-blocked"},
		{File: "geosite.dat", Tag: "ru"},         // absent, like the user's rule
		{File: "geosite.dat", Tag: "Ru-Blocked"}, // case does not matter
		{File: "geoip.dat", Tag: "ru"},
		{File: "geoip.dat", Tag: "cn"}, // absent from this fixture
	})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, r := range missing {
		got = append(got, r.String())
	}
	want := []string{"geoip:cn", "geosite:ru"}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("missing = %v, want %v", got, want)
	}
}

func TestMissingSkipsUnreadableFiles(t *testing.T) {
	writeFixture(t, t.TempDir())
	missing, err := Missing([]TagRef{{File: "nosuch.dat", Tag: "whatever"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(missing) != 0 {
		t.Fatalf("missing = %v, want none: an unreadable file is the core's call", missing)
	}
}

func TestMissingSkipsUnparseableFiles(t *testing.T) {
	dir := t.TempDir()
	writeFixture(t, dir)
	if err := os.WriteFile(filepath.Join(dir, "geosite.dat"), []byte("not protobuf"), 0644); err != nil {
		t.Fatal(err)
	}
	missing, err := Missing([]TagRef{{File: "geosite.dat", Tag: "ru"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(missing) != 0 {
		t.Fatalf("missing = %v, want none", missing)
	}
}

func TestMissingGeoIPReversePrefixAndExtAttributes(t *testing.T) {
	dir := t.TempDir()
	writeSiteFileAs(t, dir, "geosite.dat", &routercommon.GeoSiteList{Entry: []*routercommon.GeoSite{
		{CountryCode: "GEOLOCATION-!CN", Domain: []*routercommon.Domain{{Type: routercommon.Domain_Plain, Value: "example"}}},
	}})
	writeSiteFileAs(t, dir, "LoyalsoldierSite.dat", &routercommon.GeoSiteList{Entry: []*routercommon.GeoSite{
		{CountryCode: "APPLE", Domain: []*routercommon.Domain{{Type: routercommon.Domain_Plain, Value: "apple.com"}}},
	}})
	ips := &routercommon.GeoIPList{Entry: []*routercommon.GeoIP{
		{CountryCode: "CN", Cidr: []*routercommon.CIDR{{Ip: []byte{10, 0, 0, 0}, Prefix: 8}}},
	}}
	writeGeoIPFileAs(t, dir, "geoip.dat", ips)
	writeGeoIPFileAs(t, dir, "customGeoIP.dat", ips)
	t.Setenv("XRAY_LOCATION_ASSET", dir)

	refs := RoutingATags(`ip(geoip:!cn, geoip:!!cn, geoip:cn)->direct
domain(geosite:geolocation-!cn)->direct
domain(ext:"LoyalsoldierSite.dat:apple@cn")->direct
domain(ext:"customGeoIP.dat:!cn")->direct
`)
	var got []string
	for _, ref := range refs {
		got = append(got, ref.String())
	}
	want := []string{
		`ext:"LoyalsoldierSite.dat:apple"`,
		`ext:"customGeoIP.dat:cn"`,
		"geoip:cn",
		"geosite:geolocation-!cn",
	}
	if len(got) != len(want) {
		t.Fatalf("refs = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("refs = %v, want %v", got, want)
		}
	}
	missing, err := Missing(refs)
	if err != nil {
		t.Fatal(err)
	}
	if len(missing) != 0 {
		t.Fatalf("missing = %v, want none", missing)
	}

	unknown, err := Missing(RoutingATags(`ip(geoip:!nosuch, geoip:!!nosuch)->direct
domain(ext:"LoyalsoldierSite.dat:missing@cn")->direct
domain(ext:"customGeoIP.dat:!nosuch")->direct
`))
	if err != nil {
		t.Fatal(err)
	}
	var missingNames []string
	for _, ref := range unknown {
		missingNames = append(missingNames, ref.String())
	}
	wantMissing := []string{
		`ext:"LoyalsoldierSite.dat:missing"`,
		`ext:"customGeoIP.dat:nosuch"`,
		"geoip:nosuch",
	}
	if len(missingNames) != len(wantMissing) {
		t.Fatalf("missing = %v, want %v", missingNames, wantMissing)
	}
	for i := range wantMissing {
		if missingNames[i] != wantMissing[i] {
			t.Fatalf("missing = %v, want %v", missingNames, wantMissing)
		}
	}
}

// An ext tag is a file name the core opens inside the asset directory. A rule
// that points outside it must fail the rule, not resolve the file: the asset
// lookup removes and recreates a link at that path.
func TestMissingRejectsFileOutsideTheAssetDirectory(t *testing.T) {
	dir := t.TempDir()
	writeFixture(t, dir)
	victim := filepath.Join(filepath.Dir(dir), "victim")
	if err := os.WriteFile(victim, []byte("keep"), 0644); err != nil {
		t.Fatal(err)
	}
	refs := RoutingATags(`domain(ext:"../victim:x")->proxy`)
	if len(refs) != 1 {
		t.Fatalf("refs = %v, want the ext tag", refs)
	}
	_, err := Missing(refs)
	if err == nil {
		t.Fatal("an ext file outside the asset directory was accepted")
	}
	var invalidFile *InvalidGeoFileError
	if !errors.As(err, &invalidFile) || invalidFile.File != "../victim" {
		t.Fatalf("error = %v, want InvalidGeoFileError for ../victim", err)
	}
	if !errors.Is(err, ErrGeoFileInvalid) {
		t.Fatalf("error %v does not wrap ErrGeoFileInvalid", err)
	}
	if _, err := os.Stat(victim); err != nil {
		t.Fatalf("a file outside the asset directory was touched: %v", err)
	}
}
