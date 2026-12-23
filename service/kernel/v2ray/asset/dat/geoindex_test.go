package dat

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/v2fly/v2ray-core/v5/app/router/routercommon"
	"google.golang.org/protobuf/proto"
)

func boolAttrs(keys ...string) []*routercommon.Domain_Attribute {
	out := make([]*routercommon.Domain_Attribute, 0, len(keys))
	for _, key := range keys {
		out = append(out, &routercommon.Domain_Attribute{
			Key:        key,
			TypedValue: &routercommon.Domain_Attribute_BoolValue{BoolValue: true},
		})
	}
	return out
}

func writeSiteFileAs(t *testing.T, dir, name string, list *routercommon.GeoSiteList) string {
	t.Helper()
	b, err := proto.Marshal(list)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, b, 0644); err != nil {
		t.Fatal(err)
	}
	return path
}

func writeGeoIPFileAs(t *testing.T, dir, name string, list *routercommon.GeoIPList) string {
	t.Helper()
	b, err := proto.Marshal(list)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, b, 0644); err != nil {
		t.Fatal(err)
	}
	return path
}

func siteFixture() *routercommon.GeoSiteList {
	big := make([]*routercommon.Domain, 0, 250)
	for i := range 250 {
		big = append(big, &routercommon.Domain{
			Type:  routercommon.Domain_Plain,
			Value: fmt.Sprintf("b%03d.example", i),
		})
	}
	return &routercommon.GeoSiteList{Entry: []*routercommon.GeoSite{
		{CountryCode: "GOOGLE", Domain: []*routercommon.Domain{
			{Type: routercommon.Domain_Plain, Value: "accounts.google.com", Attribute: boolAttrs("cn")},
			{Type: routercommon.Domain_RootDomain, Value: "google.com", Attribute: boolAttrs("cn", "ads")},
			{Type: routercommon.Domain_Full, Value: "mail.google.com"},
			{Type: routercommon.Domain_Regex, Value: `^chatgpt-async-webps-prod-\S+-\d+\.webpubsub\.azure\.com$`, Attribute: boolAttrs("!cn")},
		}},
		{CountryCode: "CATEGORY-ADS-ALL", Domain: []*routercommon.Domain{
			{Type: routercommon.Domain_RootDomain, Value: "google.com", Attribute: boolAttrs("ads")},
		}},
		{CountryCode: "GEOLOCATION-!CN", Domain: []*routercommon.Domain{
			{Type: routercommon.Domain_RootDomain, Value: "google.com"},
		}},
		{CountryCode: "PRIVATE", Domain: []*routercommon.Domain{
			{Type: routercommon.Domain_Plain, Value: "example"},
		}},
		{CountryCode: "CN", Domain: []*routercommon.Domain{
			{Type: routercommon.Domain_Plain, Value: "cn.example"},
		}},
		{CountryCode: "CN-ADS", Domain: []*routercommon.Domain{
			{Type: routercommon.Domain_Plain, Value: "cn-ads.example"},
		}},
		{CountryCode: "XCN", Domain: []*routercommon.Domain{
			{Type: routercommon.Domain_Plain, Value: "xcn.example"},
		}},
		{CountryCode: "BIG", Domain: big},
	}}
}

func geoIPFixture() *routercommon.GeoIPList {
	us := make([]*routercommon.CIDR, 0, 250)
	for i := range 250 {
		us = append(us, &routercommon.CIDR{
			Ip:     []byte{10, 1, byte(i), 0},
			Prefix: 24,
		})
	}
	return &routercommon.GeoIPList{Entry: []*routercommon.GeoIP{
		{CountryCode: "PRIVATE", Cidr: []*routercommon.CIDR{
			{Ip: []byte{10, 0, 0, 0}, Prefix: 8},
			{Ip: []byte{192, 168, 0, 0}, Prefix: 16},
			{Ip: []byte{0xfd, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}, Prefix: 8},
		}},
		{CountryCode: "AQ", Cidr: []*routercommon.CIDR{
			{Ip: []byte{203, 0, 113, 0}, Prefix: 24},
			{Ip: []byte{0x20, 0x01, 0x0d, 0xb8, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}, Prefix: 32},
		}},
		{CountryCode: "US", Cidr: us},
		{CountryCode: "EMPTY"},
	}}
}

func writeFixtures(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	writeSiteFileAs(t, dir, "geosite.dat", siteFixture())
	writeSiteFileAs(t, dir, "LoyalsoldierSite.dat", &routercommon.GeoSiteList{Entry: []*routercommon.GeoSite{
		{CountryCode: "APPLE", Domain: []*routercommon.Domain{{Type: routercommon.Domain_RootDomain, Value: "apple.com", Attribute: boolAttrs("cn")}}},
	}})
	writeGeoIPFileAs(t, dir, "geoip.dat", geoIPFixture())
	t.Setenv("XRAY_LOCATION_ASSET", dir)
	return dir
}

func slotByName(t *testing.T, c *GeoCache, name string) *geoCacheSlot {
	t.Helper()
	for _, key := range c.lru.Keys() {
		slot, ok := c.lru.Peek(key)
		if ok && slot.name == name {
			return slot
		}
	}
	t.Fatalf("no cache slot for %s", name)
	return nil
}

func TestSiteMetadataAndTagList(t *testing.T) {
	writeFixtures(t)
	c := NewGeoCache()

	all, err := c.ListTags("geosite.dat", "", 0, 100)
	if err != nil {
		t.Fatal(err)
	}
	if all.Total != 8 || len(all.Tags) != 8 || all.Kind != GeoKindSite {
		t.Fatalf("all tags = %+v", all)
	}
	var names []string
	for _, tag := range all.Tags {
		names = append(names, tag.Name)
	}
	wantOrder := []string{"BIG", "CATEGORY-ADS-ALL", "CN", "CN-ADS", "GEOLOCATION-!CN", "GOOGLE", "PRIVATE", "XCN"}
	if strings.Join(names, ",") != strings.Join(wantOrder, ",") {
		t.Fatalf("tag order = %v, want %v", names, wantOrder)
	}
	var google *GeoTag
	for i := range all.Tags {
		if all.Tags[i].Name == "GOOGLE" {
			google = &all.Tags[i]
		}
	}
	if google == nil || google.Count != 4 {
		t.Fatalf("GOOGLE = %+v", google)
	}
	if got := strings.Join(google.Attrs, ","); got != "!cn,ads,cn" {
		t.Fatalf("GOOGLE attrs = %q", got)
	}
	if google.AttrCounts["cn"] != 2 || google.AttrCounts["ads"] != 1 || google.AttrCounts["!cn"] != 1 {
		t.Fatalf("GOOGLE attrCounts = %v", google.AttrCounts)
	}
	if slot := slotByName(t, c, "geosite.dat"); slot.index != nil {
		t.Fatal("listing tags built the full site index")
	}

	found, err := c.ListTags("geosite.dat", "GoOgL", 0, 100)
	if err != nil || found.Total != 1 || found.Tags[0].Name != "GOOGLE" {
		t.Fatalf("search google = %+v, %v", found, err)
	}
	ranked, err := c.ListTags("geosite.dat", "cn", 0, 100)
	if err != nil {
		t.Fatal(err)
	}
	var rankedNames []string
	for _, tag := range ranked.Tags {
		rankedNames = append(rankedNames, tag.Name)
	}
	if got := strings.Join(rankedNames, ","); got != "CN,CN-ADS,GEOLOCATION-!CN,XCN" {
		t.Fatalf("ranked cn = %q", got)
	}
	paged, err := c.ListTags("geosite.dat", "", 1, 2)
	if err != nil || paged.Total != 8 || len(paged.Tags) != 2 || paged.Tags[0].Name != "CATEGORY-ADS-ALL" {
		t.Fatalf("paged tags = %+v, %v", paged, err)
	}
	beyond, err := c.ListTags("geosite.dat", "", 100, 10)
	if err != nil || beyond.Total != 8 || len(beyond.Tags) != 0 || beyond.Tags == nil {
		t.Fatalf("beyond page = %+v, %v", beyond, err)
	}
}

func TestGetTagSiteFilteringPagingAndRegexCase(t *testing.T) {
	writeFixtures(t)
	c := NewGeoCache()

	page, err := c.GetTag("geosite.dat", "google", "", "", 0, 100)
	if err != nil {
		t.Fatal(err)
	}
	if page.Tag != "GOOGLE" || page.Count != 4 || page.FilteredCount != 4 || len(page.Entries) != 4 {
		t.Fatalf("GOOGLE page = %+v", page)
	}
	var regexValue string
	for _, entry := range page.Entries {
		if entry.Type == "regex" {
			regexValue = entry.Value
		}
	}
	wantRegex := `^chatgpt-async-webps-prod-\S+-\d+\.webpubsub\.azure\.com$`
	if regexValue != wantRegex {
		t.Fatalf("regex value = %q, want %q", regexValue, wantRegex)
	}

	cn, err := c.GetTag("geosite.dat", "GoOgLe", "", "", 0, 100)
	if err != nil || cn.Tag != "GOOGLE" || cn.Count != 4 {
		t.Fatalf("case-insensitive tag = %+v, %v", cn, err)
	}
	cnOnly, err := c.GetTag("geosite.dat", "GOOGLE", "cn", "", 0, 100)
	if err != nil || cnOnly.FilteredCount != 2 || len(cnOnly.Entries) != 2 {
		t.Fatalf("GOOGLE@cn = %+v, %v", cnOnly, err)
	}
	and, err := c.GetTag("geosite.dat", "GOOGLE", "cn@ads", "", 0, 100)
	if err != nil || and.FilteredCount != 1 || and.Entries[0].Value != "google.com" {
		t.Fatalf("GOOGLE@cn@ads = %+v, %v", and, err)
	}
	if got := strings.Join(and.Entries[0].Attrs, ","); got != "ads,cn" {
		t.Fatalf("entry attrs = %q", got)
	}
	zero, err := c.GetTag("geosite.dat", "GOOGLE", "ads@!cn", "", 0, 100)
	if err != nil || zero.FilteredCount != 0 || len(zero.Entries) != 0 {
		t.Fatalf("GOOGLE@ads@!cn = %+v, %v", zero, err)
	}
	q, err := c.GetTag("geosite.dat", "GOOGLE", "", "Google", 0, 100)
	if err != nil || q.FilteredCount != 3 {
		t.Fatalf("GOOGLE q=Google = %+v, %v", q, err)
	}
	chat, err := c.GetTag("geosite.dat", "GOOGLE", "", "CHATGPT", 0, 100)
	if err != nil || chat.FilteredCount != 1 || chat.Entries[0].Value != wantRegex || chat.Entries[0].Type != "regex" {
		t.Fatalf("GOOGLE q=CHATGPT = %+v, %v", chat, err)
	}

	var attrErr *GeoAttrNotFoundError
	if _, err := c.GetTag("geosite.dat", "GOOGLE", "nope", "", 0, 100); !errors.Is(err, ErrGeoAttrNotFound) || !errors.As(err, &attrErr) || attrErr.Tag != "GOOGLE" || attrErr.Attr != "nope" {
		t.Fatalf("unknown attr error = %v", err)
	}
	for _, bad := range []string{"@cn", "cn@", "cn@@ads"} {
		if _, err := c.GetTag("geosite.dat", "GOOGLE", bad, "", 0, 100); !errors.Is(err, ErrGeoAttrInvalid) {
			t.Fatalf("attr %q error = %v, want ErrGeoAttrInvalid", bad, err)
		}
	}
	if _, err := c.GetTag("geosite.dat", "NOSUCH", "", "", 0, 100); !errors.Is(err, ErrGeoTagNotFound) {
		t.Fatalf("unknown tag error = %v", err)
	}

	first, err := c.GetTag("geosite.dat", "BIG", "", "", 0, 100)
	if err != nil || first.Count != 250 || first.FilteredCount != 250 || len(first.Entries) != 100 || first.Entries[0].Value != "b000.example" {
		t.Fatalf("BIG first page = %+v, %v", first, err)
	}
	last, err := c.GetTag("geosite.dat", "BIG", "", "", 200, 100)
	if err != nil || last.FilteredCount != 250 || len(last.Entries) != 50 || last.Entries[0].Value != "b200.example" {
		t.Fatalf("BIG last page = %+v, %v", last, err)
	}
	if slot := slotByName(t, c, "geosite.dat"); slot.indexBuilds != 1 {
		t.Fatalf("index builds = %d, want 1", slot.indexBuilds)
	}
}

func TestSearchDomainsGroupingPagingAndLimits(t *testing.T) {
	writeFixtures(t)
	c := NewGeoCache()

	result, err := c.SearchDomains("geosite.dat", "GOOGLE", 0, 50)
	if err != nil {
		t.Fatal(err)
	}
	if result.Q != "google" || result.Total != 3 || len(result.Matches) != 3 {
		t.Fatalf("search result = %+v", result)
	}
	if result.Matches[0].Domain != "accounts.google.com" || result.Matches[1].Domain != "google.com" || result.Matches[2].Domain != "mail.google.com" {
		t.Fatalf("ordered domains = %+v", result.Matches)
	}
	googleCom := result.Matches[1]
	if len(googleCom.Occurrences) != 3 {
		t.Fatalf("google.com occurrences = %+v", googleCom.Occurrences)
	}
	var tags []string
	for _, occ := range googleCom.Occurrences {
		tags = append(tags, occ.Tag)
	}
	if got := strings.Join(tags, ","); got != "CATEGORY-ADS-ALL,GEOLOCATION-!CN,GOOGLE" {
		t.Fatalf("occurrence tags = %q", got)
	}
	for _, occ := range googleCom.Occurrences {
		if occ.Tag == "GOOGLE" && (occ.Type != "domain" || strings.Join(occ.Attrs, ",") != "ads,cn") {
			t.Fatalf("GOOGLE occurrence = %+v", occ)
		}
	}

	regex, err := c.SearchDomains("geosite.dat", "chatgpt", 0, 50)
	if err != nil || regex.Total != 1 {
		t.Fatalf("regex search = %+v, %v", regex, err)
	}
	if regex.Matches[0].Domain != `^chatgpt-async-webps-prod-\S+-\d+\.webpubsub\.azure\.com$` {
		t.Fatalf("regex display = %q", regex.Matches[0].Domain)
	}
	short, err := c.SearchDomains("geosite.dat", "g", 0, 50)
	if err != nil || short.Total != 0 || len(short.Matches) != 0 || short.Matches == nil {
		t.Fatalf("short query = %+v, %v", short, err)
	}
	paged, err := c.SearchDomains("geosite.dat", "google", 1, 1)
	if err != nil || paged.Total != 3 || len(paged.Matches) != 1 || paged.Matches[0].Domain != "google.com" {
		t.Fatalf("paged domain search = %+v, %v", paged, err)
	}
	if _, err := c.SearchDomains("geoip.dat", "google", 0, 50); !errors.Is(err, ErrGeoFileInvalid) {
		t.Fatalf("ip domain search error = %v", err)
	}
}

func TestGeoIPMetadataAndPaging(t *testing.T) {
	writeFixtures(t)
	c := NewGeoCache()

	tags, err := c.ListTags("geoip.dat", "", 0, 100)
	if err != nil {
		t.Fatal(err)
	}
	if tags.Total != 4 || tags.Kind != GeoKindIP {
		t.Fatalf("geoip tags = %+v", tags)
	}
	counts := map[string]int{}
	for _, tag := range tags.Tags {
		counts[tag.Name] = tag.Count
		if tag.Attrs != nil || tag.AttrCounts != nil {
			t.Fatalf("ip tag carries attrs: %+v", tag)
		}
	}
	if counts["PRIVATE"] != 3 || counts["AQ"] != 2 || counts["US"] != 250 || counts["EMPTY"] != 0 {
		t.Fatalf("geoip counts = %v", counts)
	}
	found, err := c.ListTags("geoip.dat", "priv", 0, 100)
	if err != nil || found.Total != 1 || found.Tags[0].Name != "PRIVATE" {
		t.Fatalf("geoip tag search = %+v, %v", found, err)
	}

	page, err := c.GetTag("geoip.dat", "private", "", "", 0, 10)
	if err != nil {
		t.Fatal(err)
	}
	if page.Tag != "PRIVATE" || page.Count != 3 || page.FilteredCount != 3 || len(page.Entries) != 3 || page.Attrs == nil || len(page.Attrs) != 0 {
		t.Fatalf("PRIVATE page = %+v", page)
	}
	var values []string
	for _, entry := range page.Entries {
		values = append(values, entry.Value)
		if entry.Type != "" || entry.Attrs != nil {
			t.Fatalf("ip entry carries site fields: %+v", entry)
		}
	}
	if got := strings.Join(values, ","); got != "10.0.0.0/8,192.168.0.0/16,fd00::/8" {
		t.Fatalf("PRIVATE entries = %q", got)
	}
	aq, err := c.GetTag("geoip.dat", "AQ", "", "", 0, 10)
	if err != nil || len(aq.Entries) != 2 {
		t.Fatalf("AQ page = %+v, %v", aq, err)
	}
	if aq.Entries[0].Value != "203.0.113.0/24" || aq.Entries[1].Value != "2001:db8::/32" {
		t.Fatalf("AQ values = %+v", aq.Entries)
	}
	for _, tc := range []struct {
		offset, limit int
		want          int
		first         string
	}{
		{0, 100, 100, "10.1.0.0/24"},
		{100, 100, 100, "10.1.100.0/24"},
		{200, 100, 50, "10.1.200.0/24"},
		{250, 100, 0, ""},
	} {
		us, err := c.GetTag("geoip.dat", "uS", "", "", tc.offset, tc.limit)
		if err != nil {
			t.Fatal(err)
		}
		if us.Tag != "US" || us.Count != 250 || us.FilteredCount != 250 || len(us.Entries) != tc.want {
			t.Fatalf("US %d/%d = %+v", tc.offset, tc.limit, us)
		}
		if tc.want > 0 && us.Entries[0].Value != tc.first {
			t.Fatalf("US %d first = %q, want %q", tc.offset, us.Entries[0].Value, tc.first)
		}
	}
	if _, err := c.GetTag("geoip.dat", "PRIVATE", "cn", "", 0, 10); !errors.Is(err, ErrGeoAttrInvalid) {
		t.Fatalf("ip attr error = %v", err)
	}
	if _, err := c.GetTag("geoip.dat", "NOPE", "", "", 0, 10); !errors.Is(err, ErrGeoTagNotFound) {
		t.Fatalf("ip unknown tag error = %v", err)
	}
}

func TestGeoAssetStatusesErrorsAndValidation(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "geosite.dat"), []byte("not protobuf"), 0644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("XRAY_LOCATION_ASSET", dir)
	c := NewGeoCache()

	statuses := c.AssetStatuses()
	if len(statuses) != 3 {
		t.Fatalf("statuses = %+v", statuses)
	}
	byName := map[string]GeoAssetStatus{}
	for _, st := range statuses {
		byName[st.Name] = st
	}
	if byName["geosite.dat"].Available || byName["geosite.dat"].ErrorCode != "GEO_ASSET_UNREADABLE" {
		t.Fatalf("corrupt geosite status = %+v", byName["geosite.dat"])
	}
	if byName["geoip.dat"].Available || byName["geoip.dat"].ErrorCode != "GEO_ASSET_MISSING" {
		t.Fatalf("missing geoip status = %+v", byName["geoip.dat"])
	}
	if byName["LoyalsoldierSite.dat"].Available || byName["LoyalsoldierSite.dat"].ErrorCode != "GEO_ASSET_MISSING" {
		t.Fatalf("missing blocklist status = %+v", byName["LoyalsoldierSite.dat"])
	}
	if _, err := c.ListTags("geosite.dat", "", 0, 100); !errors.Is(err, ErrGeoAssetUnreadable) {
		t.Fatalf("corrupt ListTags error = %v", err)
	}
	if _, err := c.GetTag("geosite.dat", "GOOGLE", "", "", 0, 100); !errors.Is(err, ErrGeoAssetUnreadable) {
		t.Fatalf("corrupt GetTag error = %v", err)
	}
	if _, err := c.SearchDomains("geosite.dat", "google", 0, 50); !errors.Is(err, ErrGeoAssetUnreadable) {
		t.Fatalf("corrupt SearchDomains error = %v", err)
	}
	if short, err := c.SearchDomains("geosite.dat", "g", 0, 50); err != nil || short.Total != 0 {
		t.Fatalf("short search on corrupt file = %+v, %v", short, err)
	}
	if _, err := c.GetTag("geoip.dat", "PRIVATE", "", "", 0, 10); !errors.Is(err, ErrGeoAssetMissing) {
		t.Fatalf("missing geoip error = %v", err)
	}
	for _, bad := range []string{"", "other.dat", "geosite.txt", "../geosite.dat", "sub/geosite.dat", "/etc/passwd", `..\geosite.dat`} {
		if _, err := c.ListTags(bad, "", 0, 100); !errors.Is(err, ErrGeoFileInvalid) {
			t.Fatalf("ListTags(%q) error = %v, want ErrGeoFileInvalid", bad, err)
		}
		if _, err := c.GetTag(bad, "GOOGLE", "", "", 0, 100); !errors.Is(err, ErrGeoFileInvalid) {
			t.Fatalf("GetTag(%q) error = %v, want ErrGeoFileInvalid", bad, err)
		}
	}
}

func TestGeoAssetTruncatedDirectoryOversizeAndAttrLimit(t *testing.T) {
	t.Run("truncated", func(t *testing.T) {
		dir := t.TempDir()
		path := writeSiteFileAs(t, dir, "geosite.dat", siteFixture())
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, raw[:len(raw)/2], 0644); err != nil {
			t.Fatal(err)
		}
		t.Setenv("XRAY_LOCATION_ASSET", dir)
		if _, err := NewGeoCache().ListTags("geosite.dat", "", 0, 100); !errors.Is(err, ErrGeoAssetUnreadable) {
			t.Fatalf("truncated error = %v", err)
		}
	})

	t.Run("directory", func(t *testing.T) {
		dir := t.TempDir()
		if err := os.Mkdir(filepath.Join(dir, "geoip.dat"), 0755); err != nil {
			t.Fatal(err)
		}
		t.Setenv("XRAY_LOCATION_ASSET", dir)
		if _, err := NewGeoCache().ListTags("geoip.dat", "", 0, 100); !errors.Is(err, ErrGeoAssetUnreadable) {
			t.Fatalf("directory error = %v", err)
		}
	})

	t.Run("oversize", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "geosite.dat")
		f, err := os.Create(path)
		if err != nil {
			t.Fatal(err)
		}
		if err := f.Truncate(maxGeoAssetSize + 1); err != nil {
			f.Close()
			t.Fatal(err)
		}
		f.Close()
		t.Setenv("XRAY_LOCATION_ASSET", dir)
		c := NewGeoCache()
		if _, err := c.ListTags("geosite.dat", "", 0, 100); !errors.Is(err, ErrGeoAssetUnreadable) {
			t.Fatalf("oversize ListTags error = %v", err)
		}
		statuses := c.AssetStatuses()
		if statuses[0].Available || statuses[0].ErrorCode != "GEO_ASSET_UNREADABLE" {
			t.Fatalf("oversize status = %+v", statuses[0])
		}
	})

	t.Run("invalid utf8", func(t *testing.T) {
		dir := t.TempDir()
		raw, err := proto.Marshal(&routercommon.GeoSiteList{Entry: []*routercommon.GeoSite{
			{CountryCode: "TAG", Domain: []*routercommon.Domain{{Type: routercommon.Domain_Plain, Value: "ok.example"}}},
		}})
		if err != nil {
			t.Fatal(err)
		}
		// Replace the valid domain value with an invalid UTF-8 byte sequence.
		idx := strings.Index(string(raw), "ok.example")
		if idx < 0 {
			t.Fatal("fixture domain not found")
		}
		raw[idx] = 0xff
		if err := os.WriteFile(filepath.Join(dir, "geosite.dat"), raw, 0644); err != nil {
			t.Fatal(err)
		}
		t.Setenv("XRAY_LOCATION_ASSET", dir)
		if _, err := NewGeoCache().ListTags("geosite.dat", "", 0, 100); !errors.Is(err, ErrGeoAssetUnreadable) {
			t.Fatalf("invalid UTF-8 error = %v", err)
		}
	})

	t.Run("too many attrs", func(t *testing.T) {
		dir := t.TempDir()
		keys := make([]string, maxGeoAttrs+1)
		for i := range keys {
			keys[i] = fmt.Sprintf("attr%d", i)
		}
		writeSiteFileAs(t, dir, "geosite.dat", &routercommon.GeoSiteList{Entry: []*routercommon.GeoSite{
			{CountryCode: "MANY", Domain: []*routercommon.Domain{
				{Type: routercommon.Domain_Plain, Value: "many.example", Attribute: boolAttrs(keys...)},
			}},
		}})
		t.Setenv("XRAY_LOCATION_ASSET", dir)
		if _, err := NewGeoCache().ListTags("geosite.dat", "", 0, 100); !errors.Is(err, ErrGeoAssetUnreadable) {
			t.Fatalf("attr limit error = %v", err)
		}
	})
}

func TestGeoCacheInvalidationLazyIndexAndBounds(t *testing.T) {
	dir := t.TempDir()
	writeSiteFileAs(t, dir, "geosite.dat", &routercommon.GeoSiteList{Entry: []*routercommon.GeoSite{
		{CountryCode: "OLD", Domain: []*routercommon.Domain{{Type: routercommon.Domain_Plain, Value: "old.example"}}},
	}})
	writeSiteFileAs(t, dir, "LoyalsoldierSite.dat", &routercommon.GeoSiteList{Entry: []*routercommon.GeoSite{
		{CountryCode: "APPLE", Domain: []*routercommon.Domain{{Type: routercommon.Domain_RootDomain, Value: "apple.com"}}},
	}})
	writeGeoIPFileAs(t, dir, "geoip.dat", geoIPFixture())
	t.Setenv("XRAY_LOCATION_ASSET", dir)
	c := NewGeoCache()

	if st := c.AssetStatuses(); len(st) != 3 || !st[0].Available || !st[1].Available || !st[2].Available {
		t.Fatalf("statuses = %+v", st)
	}
	if slot := slotByName(t, c, "LoyalsoldierSite.dat"); slot.index != nil {
		t.Fatal("AssetStatuses built the blocklist index")
	}
	if tags, err := c.ListTags("LoyalsoldierSite.dat", "", 0, 100); err != nil || tags.Total != 1 {
		t.Fatalf("blocklist tags = %+v, %v", tags, err)
	}
	if slot := slotByName(t, c, "LoyalsoldierSite.dat"); slot.index != nil {
		t.Fatal("ListTags built the blocklist index")
	}
	if _, err := c.GetTag("LoyalsoldierSite.dat", "APPLE", "", "", 0, 100); err != nil {
		t.Fatal(err)
	}
	if slot := slotByName(t, c, "LoyalsoldierSite.dat"); slot.index == nil || slot.indexBuilds != 1 {
		t.Fatalf("blocklist index not built once: %+v", slot)
	}

	first, err := c.ListTags("geosite.dat", "", 0, 100)
	if err != nil || first.Total != 1 || first.Tags[0].Name != "OLD" {
		t.Fatalf("first tags = %+v, %v", first, err)
	}
	time.Sleep(2 * time.Millisecond)
	writeSiteFileAs(t, dir, "geosite.dat", &routercommon.GeoSiteList{Entry: []*routercommon.GeoSite{
		{CountryCode: "NEW-TAG", Domain: []*routercommon.Domain{{Type: routercommon.Domain_Plain, Value: "new.example"}}},
	}})
	second, err := c.ListTags("geosite.dat", "", 0, 100)
	if err != nil || second.Total != 1 || second.Tags[0].Name != "NEW-TAG" {
		t.Fatalf("rewritten tags = %+v, %v", second, err)
	}
	var newSlot *geoCacheSlot
	for _, key := range c.lru.Keys() {
		slot, ok := c.lru.Peek(key)
		if ok && slot.name == "geosite.dat" && slot.meta != nil && slot.meta.tags[0].Name == "NEW-TAG" {
			newSlot = slot
		}
	}
	if newSlot == nil || newSlot.metaBuilds != 1 || newSlot.index != nil {
		t.Fatalf("new slot = %+v", newSlot)
	}

	for i := range 12 {
		entries := []*routercommon.GeoSite{{
			CountryCode: "GEN",
			Domain:      []*routercommon.Domain{{Type: routercommon.Domain_Plain, Value: fmt.Sprintf("v%d-%s", i, strings.Repeat("x", i))}},
		}}
		writeSiteFileAs(t, dir, "geosite.dat", &routercommon.GeoSiteList{Entry: entries})
		time.Sleep(time.Millisecond)
		if _, err := c.ListTags("geosite.dat", "", 0, 100); err != nil {
			t.Fatal(err)
		}
	}
	if c.lru.Len() > 8 {
		t.Fatalf("cache holds %d slots, want at most 8", c.lru.Len())
	}
	c.Invalidate()
	if c.lru.Len() != 0 {
		t.Fatalf("after Invalidate cache holds %d slots", c.lru.Len())
	}
	if _, err := c.ListTags("geosite.dat", "", 0, 100); err != nil {
		t.Fatalf("after Invalidate: %v", err)
	}
}

func TestGeoCacheConcurrentBuildAndRead(t *testing.T) {
	writeFixtures(t)
	c := NewGeoCache()
	const workers = 16
	var wg sync.WaitGroup
	errs := make(chan error, workers*4)
	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if tags, err := c.ListTags("geosite.dat", "", 0, 100); err != nil || tags.Total != 8 {
				errs <- fmt.Errorf("ListTags: %+v, %v", tags, err)
			}
			if page, err := c.GetTag("geosite.dat", "GOOGLE", "cn@ads", "", 0, 100); err != nil || page.FilteredCount != 1 {
				errs <- fmt.Errorf("GetTag: %+v, %v", page, err)
			}
			if search, err := c.SearchDomains("geosite.dat", "google", 0, 50); err != nil || search.Total != 3 {
				errs <- fmt.Errorf("SearchDomains: %+v, %v", search, err)
			}
			if ip, err := c.GetTag("geoip.dat", "PRIVATE", "", "", 0, 10); err != nil || len(ip.Entries) != 3 {
				errs <- fmt.Errorf("GetTag ip: %+v, %v", ip, err)
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Error(err)
	}
	if slot := slotByName(t, c, "geosite.dat"); slot.metaBuilds != 1 || slot.indexBuilds != 1 {
		t.Fatalf("site slot builds meta=%d index=%d, want 1/1", slot.metaBuilds, slot.indexBuilds)
	}
	if slot := slotByName(t, c, "geoip.dat"); slot.metaBuilds != 1 {
		t.Fatalf("ip slot meta builds = %d, want 1", slot.metaBuilds)
	}
}
