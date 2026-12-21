package controller

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/v2rayA/v2rayA/common"
	"github.com/v2rayA/v2rayA/db/configure"
	"github.com/v2rayA/v2rayA/kernel/v2ray"
)

func postOutbound(t *testing.T, name string) *httptest.ResponseRecorder {
	t.Helper()
	body := `{"outbound":"` + name + `"}`
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodPost, "/outbound", strings.NewReader(body))
	ctx.Request.Header.Set("Content-Type", "application/json")
	PostOutbound(ctx)
	return recorder
}

func deleteOutbound(t *testing.T, name string) *httptest.ResponseRecorder {
	t.Helper()
	body := `{"outbound":"` + name + `"}`
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodDelete, "/outbound", strings.NewReader(body))
	ctx.Request.Header.Set("Content-Type", "application/json")
	DeleteOutbound(ctx)
	return recorder
}

func putRoutingA(t *testing.T, rules string) *httptest.ResponseRecorder {
	t.Helper()
	body := `{"routingA":` + quoteJSON(rules) + `}`
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodPut, "/routingA", strings.NewReader(body))
	ctx.Request.Header.Set("Content-Type", "application/json")
	PutRoutingA(ctx)
	return recorder
}

func quoteJSON(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `"`, `\"`)
	s = strings.ReplaceAll(s, "\n", `\n`)
	return `"` + s + `"`
}

func responseMessage(t *testing.T, recorder *httptest.ResponseRecorder) string {
	t.Helper()
	var response struct {
		Message string `json:"message"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode %q: %v", recorder.Body.String(), err)
	}
	return response.Message
}

func outboundsContain(name string) bool {
	for _, outbound := range configure.GetOutbounds() {
		if outbound == name {
			return true
		}
	}
	return false
}

func TestPostOutboundValidatesAndKeepsExistingSetting(t *testing.T) {
	withSetupDatabase(t)
	for _, reserved := range []string{"proxy", "PROXY", "Proxy", "direct", "block"} {
		recorder := postOutbound(t, reserved)
		if code, _ := codeOf(t, recorder); code != common.FAIL || !strings.Contains(recorder.Body.String(), "reserved") {
			t.Fatalf("%s: %s", reserved, recorder.Body.String())
		}
	}
	if recorder := postOutbound(t, "bad-name"); func() bool {
		code, _ := codeOf(t, recorder)
		return code != common.FAIL || !strings.Contains(recorder.Body.String(), "invalid")
	}() {
		t.Fatalf("invalid name: %s", recorder.Body.String())
	}

	const outbound = "validset"
	if recorder := postOutbound(t, outbound); func() bool {
		code, _ := codeOf(t, recorder)
		return code != common.SUCCESS
	}() {
		t.Fatalf("valid name: %s", recorder.Body.String())
	}
	want := configure.OutboundSetting{
		ProbeURL:      "https://example.test/probe",
		ProbeInterval: "33s",
		Type:          configure.LeastPing,
		Selected:      "socks5://user:pass@127.0.0.1:1080",
	}
	if err := configure.SetOutboundSetting(outbound, want); err != nil {
		t.Fatal(err)
	}
	if recorder := postOutbound(t, outbound); func() bool {
		code, _ := codeOf(t, recorder)
		return code != common.SUCCESS
	}() {
		t.Fatalf("re-post: %s", recorder.Body.String())
	}
	if got := configure.GetOutboundSetting(outbound); got != want {
		t.Fatalf("re-post reset setting: got %+v, want %+v", got, want)
	}
	recorder := postOutbound(t, strings.ToUpper(outbound))
	if code, _ := codeOf(t, recorder); code != common.FAIL || !strings.Contains(recorder.Body.String(), "already exists") {
		t.Fatalf("case-insensitive duplicate: %s", recorder.Body.String())
	}
	if outboundsContain("VALIDSET") {
		t.Fatal("case-insensitive duplicate was stored")
	}
}

func TestDeleteOutboundRejectsRoutingAReferenceWhenStopped(t *testing.T) {
	withSetupDatabase(t)
	if v2ray.ProcessManager.Running() {
		t.Fatal("core should be stopped in this test")
	}
	if err := configure.AddOutbound("usedgroup"); err != nil {
		t.Fatal(err)
	}
	rules := "default: usedgroup\ndomain(example.com) -> usedgroup"
	if err := configure.SetRoutingA(&rules); err != nil {
		t.Fatal(err)
	}
	recorder := deleteOutbound(t, "usedgroup")
	message := responseMessage(t, recorder)
	if code, _ := codeOf(t, recorder); code != common.FAIL ||
		!strings.Contains(message, "usedgroup") ||
		!strings.Contains(message, "default: usedgroup") ||
		!strings.Contains(message, "domain(example.com) -> usedgroup") {
		t.Fatalf("delete used group: %s", recorder.Body.String())
	}
	if !outboundsContain("usedgroup") {
		t.Fatal("used group was removed")
	}
}

func TestDeleteOutboundRejectsRoutingAReferenceWhenRunning(t *testing.T) {
	withSetupDatabase(t)
	runningCoreWithInvalidConnection(t)
	if err := configure.AddOutbound("usedrun"); err != nil {
		t.Fatal(err)
	}
	rules := "default: usedrun"
	if err := configure.SetRoutingA(&rules); err != nil {
		t.Fatal(err)
	}
	recorder := deleteOutbound(t, "usedrun")
	message := responseMessage(t, recorder)
	if code, _ := codeOf(t, recorder); code != common.FAIL ||
		!strings.Contains(message, "usedrun") ||
		!strings.Contains(message, "default: usedrun") {
		t.Fatalf("delete used group while running: %s", recorder.Body.String())
	}
	if !outboundsContain("usedrun") {
		t.Fatal("used group was removed while running")
	}
	if !v2ray.ProcessManager.Running() {
		t.Fatal("delete check stopped the running core")
	}
}

func TestPutRoutingARejectsUnavailableOutboundWhenStopped(t *testing.T) {
	withSetupDatabase(t)
	if v2ray.ProcessManager.Running() {
		t.Fatal("core should be stopped in this test")
	}
	if err := configure.AddOutbound("emptygrp"); err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		rules  string
		expect []string
	}{
		{"default: emptygrp", []string{"emptygrp", "default: emptygrp", "no connected servers"}},
		{"domain(example.com) -> missinggrp", []string{"missinggrp", "domain(example.com) -> missinggrp"}},
		{"default: proxy", []string{"proxy", "default: proxy", "no connected servers"}},
	} {
		recorder := putRoutingA(t, tt.rules)
		body := recorder.Body.String()
		message := responseMessage(t, recorder)
		if code, _ := codeOf(t, recorder); code != common.FAIL {
			t.Fatalf("%q accepted: %s", tt.rules, body)
		}
		for _, want := range tt.expect {
			if !strings.Contains(message, want) {
				t.Fatalf("%q error lacks %q: %s", tt.rules, want, body)
			}
		}
		var stored string
		configure.GetRoutingARaw(&stored)
		if stored != "" {
			t.Fatalf("rejected rules were stored: %q", stored)
		}
	}

	if err := configure.AddConnect(configure.NodeRef{TYPE: configure.ServerType, ID: 1, Outbound: "emptygrp"}); err != nil {
		t.Fatal(err)
	}
	recorder := putRoutingA(t, "default: emptygrp")
	if code, _ := codeOf(t, recorder); code != common.SUCCESS {
		t.Fatalf("connected group was rejected: %s", recorder.Body.String())
	}
	if got := configure.GetRoutingA(); got != "default: emptygrp" {
		t.Fatalf("stored rules = %q", got)
	}
}

func TestPutRoutingAExpandsEnvBeforeValidation(t *testing.T) {
	withSetupDatabase(t)
	if err := configure.AddOutbound("envgrp"); err != nil {
		t.Fatal(err)
	}
	if err := configure.AddConnect(configure.NodeRef{TYPE: configure.ServerType, ID: 1, Outbound: "envgrp"}); err != nil {
		t.Fatal(err)
	}
	t.Setenv("V2RAYA_TEST_ROUTINGA_GROUP", "envgrp")
	recorder := putRoutingA(t, "default: $$V2RAYA_TEST_ROUTINGA_GROUP$$")
	if code, _ := codeOf(t, recorder); code != common.SUCCESS {
		t.Fatalf("env-expanded rules were rejected: %s", recorder.Body.String())
	}
	if got := configure.GetRoutingA(); got != "default: $$V2RAYA_TEST_ROUTINGA_GROUP$$" {
		t.Fatalf("stored rules = %q", got)
	}
}
