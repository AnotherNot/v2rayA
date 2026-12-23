package router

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
	"github.com/v2rayA/v2rayA/conf"
	"github.com/v2rayA/v2rayA/db"
	"github.com/v2rayA/v2rayA/db/configure"
	"github.com/v2rayA/v2rayA/pkg/server/jwt"
)

func writeRouterGeoAsset(t *testing.T, dir, name string, msg proto.Message) {
	t.Helper()
	b, err := proto.Marshal(msg)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), b, 0644); err != nil {
		t.Fatal(err)
	}
}

func doRouterGeoRequest(t *testing.T, engine *gin.Engine, method, path, token string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, nil)
	req.Host = "127.0.0.1:2017"
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	recorder := httptest.NewRecorder()
	engine.ServeHTTP(recorder, req)
	return recorder
}

// The geo API is read-only and sits in the authenticated API group: without a
// session its routes answer 401 rather than 404, and with one they return the
// standard success envelope against the assets found on disk.
func TestGeoRoutesAreRegisteredInTheAuthenticatedAPI(t *testing.T) {
	gin.SetMode(gin.TestMode)
	configDir := t.TempDir()
	t.Setenv("V2RAYA_CONFIG", configDir)
	app := conf.GetEnvironmentConfig()
	previous := *app
	app.Config = configDir
	app.BaseUrl = "/"
	app.Address = "127.0.0.1:2017"
	app.WebDir = ""
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	if err := configure.ResetAccounts(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = configure.ResetAccounts()
		_ = db.Close()
		conf.SetConfig(previous)
	})

	assetsDir := t.TempDir()
	writeRouterGeoAsset(t, assetsDir, "geosite.dat", &routercommon.GeoSiteList{Entry: []*routercommon.GeoSite{
		{CountryCode: "GOOGLE", Domain: []*routercommon.Domain{
			{Type: routercommon.Domain_RootDomain, Value: "google.com"},
		}},
	}})
	t.Setenv("XRAY_LOCATION_ASSET", assetsDir)

	engine := newEngine(app, newSecurityConfig(app))

	hash, err := common.CryptoPwd("test-password-123")
	if err != nil {
		t.Fatal(err)
	}
	if err := configure.SetAccount("admin", hash); err != nil {
		t.Fatal(err)
	}
	sessionID, _, err := jwt.CreateSession("admin")
	if err != nil {
		t.Fatal(err)
	}
	ttl := time.Minute
	token, err := jwt.MakeJWT(map[string]string{"uname": "admin", "jti": sessionID}, &ttl)
	if err != nil {
		t.Fatal(err)
	}

	unauthorized := doRouterGeoRequest(t, engine, http.MethodGet, "/api/geo/assets", "")
	if unauthorized.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated status = %d, want 401 (%s)", unauthorized.Code, unauthorized.Body.String())
	}
	if code := routerErrorCode(t, unauthorized); code != "SESSION_INVALID" {
		t.Fatalf("unauthenticated errorCode = %q, want SESSION_INVALID", code)
	}

	assets := doRouterGeoRequest(t, engine, http.MethodGet, "/api/geo/assets", token)
	if assets.Code != http.StatusOK {
		t.Fatalf("assets status = %d (%s)", assets.Code, assets.Body.String())
	}
	var assetsEnvelope struct {
		Code    string          `json:"code"`
		Message json.RawMessage `json:"message"`
		Data    struct {
			Assets []struct {
				Name      string `json:"name"`
				Kind      string `json:"kind"`
				Available bool   `json:"available"`
				Tags      int    `json:"tags"`
			} `json:"assets"`
		} `json:"data"`
	}
	if err := json.Unmarshal(assets.Body.Bytes(), &assetsEnvelope); err != nil {
		t.Fatalf("decode assets %q: %v", assets.Body.String(), err)
	}
	if assetsEnvelope.Code != common.SUCCESS || string(assetsEnvelope.Message) != "null" {
		t.Fatalf("assets envelope = %s", assets.Body.String())
	}
	if len(assetsEnvelope.Data.Assets) != 3 {
		t.Fatalf("assets = %+v, want the three fixed files", assetsEnvelope.Data.Assets)
	}
	if got := assetsEnvelope.Data.Assets[0]; got.Name != "geosite.dat" || got.Kind != "site" || !got.Available || got.Tags != 1 {
		t.Fatalf("geosite status = %+v", got)
	}

	tags := doRouterGeoRequest(t, engine, http.MethodGet, "/api/geo/tags?file=geosite.dat&q=googl", token)
	if tags.Code != http.StatusOK {
		t.Fatalf("tags status = %d (%s)", tags.Code, tags.Body.String())
	}
	var tagsEnvelope struct {
		Code string `json:"code"`
		Data struct {
			Total int `json:"total"`
			Tags  []struct {
				Name string `json:"name"`
			} `json:"tags"`
		} `json:"data"`
	}
	if err := json.Unmarshal(tags.Body.Bytes(), &tagsEnvelope); err != nil {
		t.Fatalf("decode tags %q: %v", tags.Body.String(), err)
	}
	if tagsEnvelope.Code != common.SUCCESS || tagsEnvelope.Data.Total != 1 ||
		len(tagsEnvelope.Data.Tags) != 1 || tagsEnvelope.Data.Tags[0].Name != "GOOGLE" {
		t.Fatalf("tags envelope = %s", tags.Body.String())
	}

	for _, path := range []string{
		"/api/geo/tag?file=geosite.dat&name=google",
		"/api/geo/domains?file=geosite.dat&q=google",
	} {
		recorder := doRouterGeoRequest(t, engine, http.MethodGet, path, token)
		if recorder.Code != http.StatusOK || !strings.Contains(recorder.Body.String(), `"code":"SUCCESS"`) {
			t.Fatalf("%s = %d %s", path, recorder.Code, recorder.Body.String())
		}
	}
}

func routerErrorCode(t *testing.T, recorder *httptest.ResponseRecorder) string {
	t.Helper()
	var body struct {
		ErrorCode string `json:"errorCode"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode %q: %v", recorder.Body.String(), err)
	}
	return body.ErrorCode
}
