package controller

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/v2fly/v2ray-core/v5/app/router/routercommon"
	"github.com/v2rayA/v2rayA/common"
	"github.com/v2rayA/v2rayA/db/configure"
	"google.golang.org/protobuf/proto"
)

// An ext tag names a file inside the asset directory, and the asset lookup
// replaces the link at that path. A rule that points out of the directory must
// be refused before the text is stored.
func TestPutRoutingARejectsAnEscapingGeoFile(t *testing.T) {
	withSetupDatabase(t)
	body := `{"routingA":"domain(ext:\"../../etc/passwd:x\")->proxy"}`
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodPut, "/routingA", strings.NewReader(body))
	ctx.Request.Header.Set("Content-Type", "application/json")
	PutRoutingA(ctx)

	if code, errorCode := codeOf(t, recorder); code != common.FAIL || errorCode != "INVALID_GEO_FILE" {
		t.Fatalf("code=%v errorCode=%v (%s)", code, errorCode, recorder.Body.String())
	}
	var response struct {
		Params map[string]interface{} `json:"params"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode %q: %v", recorder.Body.String(), err)
	}
	if file, _ := response.Params["file"].(string); file != "../../etc/passwd" {
		t.Fatalf("params.file = %v, want ../../etc/passwd; body=%s", response.Params["file"], recorder.Body.String())
	}
	var stored string
	configure.GetRoutingARaw(&stored)
	if stored != "" {
		t.Fatalf("the escaping rule was stored: %q", stored)
	}
}

func TestPutRoutingASavesBangGeoTag(t *testing.T) {
	withSetupDatabase(t)
	dir := t.TempDir()
	sites := &routercommon.GeoSiteList{Entry: []*routercommon.GeoSite{{CountryCode: "CATEGORY-AI-!CN"}}}
	b, err := proto.Marshal(sites)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "geosite.dat"), b, 0644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("XRAY_LOCATION_ASSET", dir)
	rules := "default: direct\ndomain(geosite:category-ai-!cn)->direct"
	recorder := putRoutingA(t, rules)
	if code, errorCode := codeOf(t, recorder); code != common.SUCCESS || errorCode != "" {
		t.Fatalf("code=%v errorCode=%v (%s)", code, errorCode, recorder.Body.String())
	}
	var stored string
	configure.GetRoutingARaw(&stored)
	if stored != rules {
		t.Fatalf("stored rules = %q, want %q", stored, rules)
	}
}

func TestPutRoutingAValidatesMatchers(t *testing.T) {
	withSetupDatabase(t)
	for _, tt := range []struct {
		name, rules, errorCode string
	}{
		{"unknown key", "default: direct\ndomain(contans: example) -> direct", "INVALID_ROUTINGA_MATCHER"},
		{"invalid regexp", "default: direct\ndomain(regexp: '[a') -> direct", "INVALID_ROUTINGA_REGEXP"},
		{"malformed spacing", "default: direct\ndomain(contains : example) -> direct", "INVALID_ROUTINGA_SPACING"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			recorder := putRoutingA(t, tt.rules)
			if code, errorCode := codeOf(t, recorder); code != common.FAIL || errorCode != tt.errorCode {
				t.Fatalf("code=%v errorCode=%v (%s)", code, errorCode, recorder.Body.String())
			}
			message := responseMessage(t, recorder)
			rule := strings.Split(tt.rules, "\n")[1]
			if !strings.Contains(message, "line 2") || !strings.Contains(message, rule) {
				t.Fatalf("message lacks line/rule context: %s", recorder.Body.String())
			}
			var stored string
			configure.GetRoutingARaw(&stored)
			if stored != "" {
				t.Fatalf("rejected rules were stored: %q", stored)
			}
		})
	}

	rules := "default: direct\ndomain(contains: example) -> direct\ndomain(regexp: '.*\\.ifconfig\\.co') -> direct\ndomain(geosite: cn) -> direct\nip(geoip: private) -> direct\ndomain(domain: example.com) -> direct"
	recorder := putRoutingA(t, rules)
	if code, _ := codeOf(t, recorder); code != common.SUCCESS {
		t.Fatalf("valid rules rejected: %s", recorder.Body.String())
	}
	var stored string
	configure.GetRoutingARaw(&stored)
	if stored != rules {
		t.Fatalf("stored rules = %q, want %q", stored, rules)
	}
}

func TestPostCustomInboundValidatesRoutingAMatchers(t *testing.T) {
	withSetupDatabase(t)
	if err := configure.AddOutbound("cbgrp"); err != nil {
		t.Fatal(err)
	}
	body := `{"protocol":"socks","port":39001,"tag":"cb","outbound":"cbgrp","outboundType":"routingA","routingARules":"domain(regexp: '[a') -> direct"}`
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodPost, "/customInbound", strings.NewReader(body))
	ctx.Request.Header.Set("Content-Type", "application/json")
	PostCustomInbound(ctx)
	if code, errorCode := codeOf(t, recorder); code != common.FAIL || errorCode != "INVALID_ROUTINGA_REGEXP" {
		t.Fatalf("code=%v errorCode=%v (%s)", code, errorCode, recorder.Body.String())
	}
	if !strings.Contains(recorder.Body.String(), "invalid regexp") {
		t.Fatalf("custom inbound error lacks regexp detail: %s", recorder.Body.String())
	}
}
