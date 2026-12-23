package controller

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/v2fly/v2ray-core/v5/app/router/routercommon"
	"google.golang.org/protobuf/proto"

	"github.com/v2rayA/v2rayA/common"
)

func geoBoolAttrs(keys ...string) []*routercommon.Domain_Attribute {
	out := make([]*routercommon.Domain_Attribute, 0, len(keys))
	for _, key := range keys {
		out = append(out, &routercommon.Domain_Attribute{
			Key:        key,
			TypedValue: &routercommon.Domain_Attribute_BoolValue{BoolValue: true},
		})
	}
	return out
}

func geoTestSite() *routercommon.GeoSiteList {
	return &routercommon.GeoSiteList{Entry: []*routercommon.GeoSite{
		{CountryCode: "GOOGLE", Domain: []*routercommon.Domain{
			{Type: routercommon.Domain_Plain, Value: "accounts.google.com", Attribute: geoBoolAttrs("cn")},
			{Type: routercommon.Domain_RootDomain, Value: "google.com", Attribute: geoBoolAttrs("cn", "ads")},
			{Type: routercommon.Domain_Full, Value: "mail.google.com"},
			{Type: routercommon.Domain_Regex, Value: `^chatgpt-async-webps-prod-\S+-\d+\.webpubsub\.azure\.com$`, Attribute: geoBoolAttrs("!cn")},
		}},
		{CountryCode: "CATEGORY-ADS-ALL", Domain: []*routercommon.Domain{
			{Type: routercommon.Domain_RootDomain, Value: "google.com", Attribute: geoBoolAttrs("ads")},
		}},
		{CountryCode: "GEOLOCATION-!CN", Domain: []*routercommon.Domain{
			{Type: routercommon.Domain_RootDomain, Value: "google.com"},
		}},
		{CountryCode: "PRIVATE", Domain: []*routercommon.Domain{
			{Type: routercommon.Domain_Plain, Value: "example"},
		}},
	}}
}

func geoTestIP() *routercommon.GeoIPList {
	return &routercommon.GeoIPList{Entry: []*routercommon.GeoIP{
		{CountryCode: "PRIVATE", Cidr: []*routercommon.CIDR{
			{Ip: []byte{10, 0, 0, 0}, Prefix: 8},
			{Ip: []byte{192, 168, 0, 0}, Prefix: 16},
			{Ip: []byte{0xfd, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}, Prefix: 8},
		}},
		{CountryCode: "AQ", Cidr: []*routercommon.CIDR{
			{Ip: []byte{203, 0, 113, 0}, Prefix: 24},
		}},
		{CountryCode: "CN", Cidr: []*routercommon.CIDR{
			{Ip: []byte{198, 51, 100, 0}, Prefix: 24},
		}},
	}}
}

func writeGeoTestFile(t *testing.T, dir, name string, msg proto.Message) {
	t.Helper()
	b, err := proto.Marshal(msg)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), b, 0644); err != nil {
		t.Fatal(err)
	}
}

func geoFixtures(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	writeGeoTestFile(t, dir, "geosite.dat", geoTestSite())
	writeGeoTestFile(t, dir, "geoip.dat", geoTestIP())
	writeGeoTestFile(t, dir, "LoyalsoldierSite.dat", &routercommon.GeoSiteList{Entry: []*routercommon.GeoSite{
		{CountryCode: "APPLE", Domain: []*routercommon.Domain{
			{Type: routercommon.Domain_RootDomain, Value: "apple.com", Attribute: geoBoolAttrs("cn")},
		}},
		{CountryCode: "GFW", Domain: []*routercommon.Domain{
			{Type: routercommon.Domain_RootDomain, Value: "gfw.example"},
		}},
	}})
	t.Setenv("XRAY_LOCATION_ASSET", dir)
	return dir
}

type geoEnvelope struct {
	Code      string                 `json:"code"`
	Message   string                 `json:"message"`
	Data      json.RawMessage        `json:"data"`
	ErrorCode string                 `json:"errorCode"`
	Params    map[string]interface{} `json:"params"`
}

func geoCall(t *testing.T, handler gin.HandlerFunc, target string) (geoEnvelope, string) {
	t.Helper()
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodGet, target, nil)
	handler(ctx)
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
	var env geoEnvelope
	if err := json.Unmarshal(recorder.Body.Bytes(), &env); err != nil {
		t.Fatalf("decode %q: %v", recorder.Body.String(), err)
	}
	return env, recorder.Body.String()
}

func geoDecode(t *testing.T, env geoEnvelope, out interface{}) {
	t.Helper()
	if env.Code != common.SUCCESS {
		t.Fatalf("code = %s (%+v), body data = %s", env.Code, env, env.Data)
	}
	if err := json.Unmarshal(env.Data, out); err != nil {
		t.Fatalf("decode data %s: %v", env.Data, err)
	}
}

func geoWantError(t *testing.T, env geoEnvelope, body, code, field string) {
	t.Helper()
	if env.Code != common.FAIL || env.ErrorCode != code {
		t.Fatalf("code=%s errorCode=%s, want FAIL/%s; body=%s", env.Code, env.ErrorCode, code, body)
	}
	if field != "" {
		if got, _ := env.Params["field"].(string); got != field {
			t.Fatalf("params field = %v, want %s; body=%s", env.Params["field"], field, body)
		}
	}
}

func geoWantParam(t *testing.T, env geoEnvelope, key, want string) {
	t.Helper()
	if got, _ := env.Params[key].(string); got != want {
		t.Fatalf("params %s = %v, want %s", key, env.Params[key], want)
	}
}

func TestGetGeoAssets(t *testing.T) {
	dir := geoFixtures(t)
	if err := os.Remove(filepath.Join(dir, "LoyalsoldierSite.dat")); err != nil {
		t.Fatal(err)
	}
	env, body := geoCall(t, GetGeoAssets, "/geo/assets")
	var data struct {
		Assets []struct {
			Name      string `json:"name"`
			Kind      string `json:"kind"`
			Available bool   `json:"available"`
			Size      int64  `json:"size"`
			Mtime     string `json:"mtime"`
			Tags      int    `json:"tags"`
			Entries   int    `json:"entries"`
			ErrorCode string `json:"errorCode"`
		} `json:"assets"`
	}
	geoDecode(t, env, &data)
	if len(data.Assets) != 3 {
		t.Fatalf("assets = %+v (body %s)", data.Assets, body)
	}
	byName := map[string]int{}
	for i, asset := range data.Assets {
		byName[asset.Name] = i
	}
	site := data.Assets[byName["geosite.dat"]]
	if !site.Available || site.Kind != "site" || site.Tags != 4 || site.Entries != 7 || site.Size == 0 || site.ErrorCode != "" {
		t.Fatalf("geosite status = %+v", site)
	}
	if _, err := time.Parse(time.RFC3339, site.Mtime); err != nil {
		t.Fatalf("geosite mtime = %q: %v", site.Mtime, err)
	}
	missing := data.Assets[byName["LoyalsoldierSite.dat"]]
	if missing.Available || missing.ErrorCode != "GEO_ASSET_MISSING" || missing.Kind != "site" || missing.Mtime != "" {
		t.Fatalf("missing status = %+v", missing)
	}
	ip := data.Assets[byName["geoip.dat"]]
	if !ip.Available || ip.Kind != "ip" || ip.Tags != 3 || ip.Entries != 5 {
		t.Fatalf("geoip status = %+v", ip)
	}
}

func TestGetGeoAssetsCorruptAndMissingDoNotLeakPaths(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "geosite.dat"), []byte("broken"), 0644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("XRAY_LOCATION_ASSET", dir)
	env, body := geoCall(t, GetGeoAssets, "/geo/assets")
	var data struct {
		Assets []struct {
			Name      string `json:"name"`
			Available bool   `json:"available"`
			ErrorCode string `json:"errorCode"`
		} `json:"assets"`
	}
	geoDecode(t, env, &data)
	if len(data.Assets) != 3 {
		t.Fatalf("assets body = %s", body)
	}
	if data.Assets[0].Name != "geosite.dat" || data.Assets[0].Available || data.Assets[0].ErrorCode != "GEO_ASSET_UNREADABLE" {
		t.Fatalf("corrupt status = %+v", data.Assets[0])
	}
	if data.Assets[1].Available || data.Assets[1].ErrorCode != "GEO_ASSET_MISSING" {
		t.Fatalf("missing status = %+v", data.Assets[1])
	}
	if strings.Contains(body, dir) {
		t.Fatalf("response leaked the asset path: %s", body)
	}
}

func TestGetGeoTags(t *testing.T) {
	geoFixtures(t)
	env, body := geoCall(t, GetGeoTags, "/geo/tags?file=geosite.dat&q=googl&limit=10&offset=0")
	var list struct {
		File   string `json:"file"`
		Kind   string `json:"kind"`
		Total  int    `json:"total"`
		Offset int    `json:"offset"`
		Limit  int    `json:"limit"`
		Tags   []struct {
			Name       string         `json:"name"`
			Count      int            `json:"count"`
			Attrs      []string       `json:"attrs"`
			AttrCounts map[string]int `json:"attrCounts"`
		} `json:"tags"`
	}
	geoDecode(t, env, &list)
	if list.File != "geosite.dat" || list.Kind != "site" || list.Total != 1 || len(list.Tags) != 1 || list.Tags[0].Name != "GOOGLE" || list.Tags[0].Count != 4 {
		t.Fatalf("tags = %+v (body %s)", list, body)
	}
	if list.Tags[0].AttrCounts["cn"] != 2 || list.Tags[0].AttrCounts["ads"] != 1 || list.Tags[0].AttrCounts["!cn"] != 1 {
		t.Fatalf("attrCounts = %v", list.Tags[0].AttrCounts)
	}
	env, body = geoCall(t, GetGeoTags, "/geo/tags?file=geosite.dat&limit=2&offset=1")
	var paged struct {
		Total  int `json:"total"`
		Offset int `json:"offset"`
		Limit  int `json:"limit"`
		Tags   []struct {
			Name string `json:"name"`
		} `json:"tags"`
	}
	geoDecode(t, env, &paged)
	if paged.Total != 4 || paged.Offset != 1 || paged.Limit != 2 || len(paged.Tags) != 2 {
		t.Fatalf("paging failed: %+v (body %s)", paged, body)
	}

	for _, tc := range []struct {
		target, code, field string
	}{
		{"/geo/tags", "BAD_REQUEST", "file"},
		{"/geo/tags?file=../geosite.dat", "INVALID_GEO_FILE", ""},
		{"/geo/tags?file=unknown.dat", "INVALID_GEO_FILE", ""},
		{"/geo/tags?file=geosite.dat&q=" + strings.Repeat("a", 129), "GEO_QUERY_TOO_LONG", ""},
		{"/geo/tags?file=geosite.dat&limit=0", "BAD_REQUEST", "limit"},
		{"/geo/tags?file=geosite.dat&limit=201", "BAD_REQUEST", "limit"},
		{"/geo/tags?file=geosite.dat&limit=x", "BAD_REQUEST", "limit"},
		{"/geo/tags?file=geosite.dat&offset=-1", "BAD_REQUEST", "offset"},
		{"/geo/tags?file=geosite.dat&offset=x", "BAD_REQUEST", "offset"},
	} {
		env, body := geoCall(t, GetGeoTags, tc.target)
		geoWantError(t, env, body, tc.code, tc.field)
		if tc.code == "GEO_QUERY_TOO_LONG" {
			if got, ok := env.Params["max"].(float64); !ok || got != 128 {
				t.Fatalf("max param = %v (%s)", env.Params["max"], body)
			}
		}
		if tc.code == "INVALID_GEO_FILE" {
			if _, ok := env.Params["file"].(string); !ok {
				t.Fatalf("file param missing: %s", body)
			}
		}
	}
}

func TestGetGeoTag(t *testing.T) {
	dir := geoFixtures(t)
	env, body := geoCall(t, GetGeoTag, "/geo/tag?file=geosite.dat&name=google&attr=cn&q=&limit=100&offset=0")
	var page struct {
		File          string         `json:"file"`
		Kind          string         `json:"kind"`
		Tag           string         `json:"tag"`
		Count         int            `json:"count"`
		FilteredCount int            `json:"filteredCount"`
		Attrs         map[string]int `json:"attrs"`
		Entries       []struct {
			Value string   `json:"value"`
			Type  string   `json:"type"`
			Attrs []string `json:"attrs"`
		} `json:"entries"`
	}
	geoDecode(t, env, &page)
	if page.Tag != "GOOGLE" || page.Count != 4 || page.FilteredCount != 2 || len(page.Entries) != 2 {
		t.Fatalf("GOOGLE@cn = %+v (body %s)", page, body)
	}
	if page.Attrs["cn"] != 2 || page.Attrs["ads"] != 1 || page.Attrs["!cn"] != 1 {
		t.Fatalf("attrs = %v", page.Attrs)
	}
	env, body = geoCall(t, GetGeoTag, "/geo/tag?file=geosite.dat&name=GOOGLE&attr=cn@ads")
	var and struct {
		FilteredCount int `json:"filteredCount"`
		Entries       []struct {
			Value string   `json:"value"`
			Attrs []string `json:"attrs"`
		} `json:"entries"`
	}
	geoDecode(t, env, &and)
	if and.FilteredCount != 1 || and.Entries[0].Value != "google.com" || strings.Join(and.Entries[0].Attrs, ",") != "ads,cn" {
		t.Fatalf("AND filter = %+v (body %s)", and, body)
	}

	env, body = geoCall(t, GetGeoTag, "/geo/tag?file=geosite.dat&name=GOOGLE&q=chatgpt")
	var regexPage struct {
		Entries []struct {
			Value string `json:"value"`
			Type  string `json:"type"`
		} `json:"entries"`
	}
	geoDecode(t, env, &regexPage)
	if len(regexPage.Entries) != 1 || regexPage.Entries[0].Type != "regex" ||
		regexPage.Entries[0].Value != `^chatgpt-async-webps-prod-\S+-\d+\.webpubsub\.azure\.com$` {
		t.Fatalf("regex search = %+v (body %s)", regexPage, body)
	}

	env, body = geoCall(t, GetGeoTag, "/geo/tag?file=geoip.dat&name=private")
	var ipPage struct {
		Tag           string         `json:"tag"`
		Count         int            `json:"count"`
		FilteredCount int            `json:"filteredCount"`
		Attrs         map[string]int `json:"attrs"`
		Entries       []struct {
			Value string `json:"value"`
		} `json:"entries"`
	}
	geoDecode(t, env, &ipPage)
	if ipPage.Tag != "PRIVATE" || ipPage.Count != 3 || ipPage.FilteredCount != 3 ||
		len(ipPage.Entries) != 3 || ipPage.Entries[2].Value != "fd00::/8" ||
		ipPage.Attrs == nil || len(ipPage.Attrs) != 0 {
		t.Fatalf("geoip page = %+v (body %s)", ipPage, body)
	}

	env, body = geoCall(t, GetGeoTag, "/geo/tag?file=geosite.dat&name=NOPE")
	geoWantError(t, env, body, "GEO_TAG_NOT_FOUND", "")
	geoWantParam(t, env, "file", "geosite.dat")
	geoWantParam(t, env, "tag", "NOPE")

	env, body = geoCall(t, GetGeoTag, "/geo/tag?file=geosite.dat&name=GOOGLE&attr=nope")
	geoWantError(t, env, body, "GEO_ATTR_NOT_FOUND", "")
	geoWantParam(t, env, "file", "geosite.dat")
	geoWantParam(t, env, "tag", "GOOGLE")
	geoWantParam(t, env, "attr", "nope")

	for _, tc := range []struct {
		target, code, field string
	}{
		{"/geo/tag?file=geosite.dat", "BAD_REQUEST", "name"},
		{"/geo/tag?file=geosite.dat&name=" + strings.Repeat("A", 129), "GEO_QUERY_TOO_LONG", ""},
		{"/geo/tag?file=geosite.dat&name=GOOGLE&q=" + strings.Repeat("a", 129), "GEO_QUERY_TOO_LONG", ""},
		{"/geo/tag?file=geosite.dat&name=GOOGLE&attr=@cn", "BAD_REQUEST", "attr"},
		{"/geo/tag?file=geosite.dat&name=GOOGLE&attr=cn@", "BAD_REQUEST", "attr"},
		{"/geo/tag?file=geosite.dat&name=GOOGLE&attr=cn@@ads", "BAD_REQUEST", "attr"},
		{"/geo/tag?file=geosite.dat&name=GOOGLE&attr=", "BAD_REQUEST", "attr"},
		{"/geo/tag?file=geoip.dat&name=PRIVATE&attr=cn", "BAD_REQUEST", "attr"},
		{"/geo/tag?file=geoip.dat&name=PRIVATE&q=foo", "BAD_REQUEST", "q"},
	} {
		env, body := geoCall(t, GetGeoTag, tc.target)
		geoWantError(t, env, body, tc.code, tc.field)
	}

	if err := os.WriteFile(filepath.Join(dir, "geoip.dat"), []byte("broken"), 0644); err != nil {
		t.Fatal(err)
	}
	env, body = geoCall(t, GetGeoTag, "/geo/tag?file=geoip.dat&name=PRIVATE")
	geoWantError(t, env, body, "GEO_ASSET_UNREADABLE", "")
	geoWantParam(t, env, "file", "geoip.dat")
	if strings.Contains(body, dir) {
		t.Fatalf("error leaked path: %s", body)
	}
	if err := os.Remove(filepath.Join(dir, "geoip.dat")); err != nil {
		t.Fatal(err)
	}
	env, body = geoCall(t, GetGeoTag, "/geo/tag?file=geoip.dat&name=PRIVATE")
	geoWantError(t, env, body, "GEO_ASSET_MISSING", "")
}

func TestGetGeoDomains(t *testing.T) {
	geoFixtures(t)
	env, body := geoCall(t, GetGeoDomains, "/geo/domains?file=geosite.dat&q=google")
	var result struct {
		File    string `json:"file"`
		Kind    string `json:"kind"`
		Q       string `json:"q"`
		Total   int    `json:"total"`
		Matches []struct {
			Domain      string `json:"domain"`
			Occurrences []struct {
				Tag   string   `json:"tag"`
				Type  string   `json:"type"`
				Attrs []string `json:"attrs"`
			} `json:"occurrences"`
		} `json:"matches"`
	}
	geoDecode(t, env, &result)
	if result.File != "geosite.dat" || result.Kind != "site" || result.Q != "google" || result.Total != 3 || len(result.Matches) != 3 {
		t.Fatalf("domains = %+v (body %s)", result, body)
	}
	if result.Matches[1].Domain != "google.com" || len(result.Matches[1].Occurrences) != 3 {
		t.Fatalf("google.com match = %+v", result.Matches[1])
	}
	if result.Matches[1].Occurrences[2].Tag != "GOOGLE" ||
		strings.Join(result.Matches[1].Occurrences[2].Attrs, ",") != "ads,cn" ||
		result.Matches[1].Occurrences[2].Type != "domain" {
		t.Fatalf("GOOGLE occurrence = %+v", result.Matches[1].Occurrences[2])
	}

	env, body = geoCall(t, GetGeoDomains, "/geo/domains?file=geosite.dat&q=G")
	var short struct {
		Total   int              `json:"total"`
		Matches []map[string]any `json:"matches"`
	}
	geoDecode(t, env, &short)
	if short.Total != 0 || short.Matches == nil || len(short.Matches) != 0 {
		t.Fatalf("1-char query = %+v (body %s)", short, body)
	}

	env, body = geoCall(t, GetGeoDomains, "/geo/domains?file=geosite.dat&q=chatgpt")
	var regexResult struct {
		Total   int `json:"total"`
		Matches []struct {
			Domain string `json:"domain"`
		} `json:"matches"`
	}
	geoDecode(t, env, &regexResult)
	if regexResult.Total != 1 || regexResult.Matches[0].Domain != `^chatgpt-async-webps-prod-\S+-\d+\.webpubsub\.azure\.com$` {
		t.Fatalf("regex domain search = %+v (body %s)", regexResult, body)
	}

	env, body = geoCall(t, GetGeoDomains, "/geo/domains?file=geosite.dat&q=google&limit=1&offset=1")
	var domainPage struct {
		Total   int `json:"total"`
		Matches []struct {
			Domain string `json:"domain"`
		} `json:"matches"`
	}
	geoDecode(t, env, &domainPage)
	if domainPage.Total != 3 || len(domainPage.Matches) != 1 || domainPage.Matches[0].Domain != "google.com" {
		t.Fatalf("paging = %+v (body %s)", domainPage, body)
	}

	for _, tc := range []struct {
		target, code, field string
	}{
		{"/geo/domains", "BAD_REQUEST", "file"},
		{"/geo/domains?file=unknown.dat&q=google", "INVALID_GEO_FILE", ""},
		{"/geo/domains?file=geoip.dat&q=google", "INVALID_GEO_FILE", ""},
		{"/geo/domains?file=geosite.dat&q=" + strings.Repeat("a", 129), "GEO_QUERY_TOO_LONG", ""},
		{"/geo/domains?file=geosite.dat&q=google&limit=101", "BAD_REQUEST", "limit"},
		{"/geo/domains?file=geosite.dat&q=google&offset=-1", "BAD_REQUEST", "offset"},
	} {
		env, body := geoCall(t, GetGeoDomains, tc.target)
		geoWantError(t, env, body, tc.code, tc.field)
		if tc.code == "INVALID_GEO_FILE" {
			if _, ok := env.Params["file"].(string); !ok {
				t.Fatalf("file param missing: %s", body)
			}
		}
	}
}

func TestPutRoutingAValidatesGeoAttrsReversePrefixAndBangTags(t *testing.T) {
	withSetupDatabase(t)
	geoFixtures(t)
	rules := "default: direct\n" +
		"domain(geosite:geolocation-!cn) -> direct\n" +
		"domain(ext:\"LoyalsoldierSite.dat:apple@cn\") -> direct\n" +
		"ip(geoip:!cn) -> direct\n" +
		"ip(geoip:!!cn) -> direct\n"
	if recorder := putRoutingA(t, rules); func() bool {
		code, _ := codeOf(t, recorder)
		return code != common.SUCCESS
	}() {
		t.Fatalf("valid geo rules rejected: %s", recorder.Body.String())
	}
	recorder := putRoutingA(t, "domain(ext:\"LoyalsoldierSite.dat:missing@cn\") -> direct")
	if code, errorCode := codeOf(t, recorder); code != common.FAIL || errorCode != "UNKNOWN_GEO_TAGS" {
		t.Fatalf("code=%v errorCode=%v (%s)", code, errorCode, recorder.Body.String())
	}
	if !strings.Contains(recorder.Body.String(), "LoyalsoldierSite.dat:missing") {
		t.Fatalf("missing tag not named: %s", recorder.Body.String())
	}
}
