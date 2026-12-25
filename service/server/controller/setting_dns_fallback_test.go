package controller

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/v2rayA/v2rayA/common"
	"github.com/v2rayA/v2rayA/db/configure"
)

func TestPutSettingStoresDnsFallbackMode(t *testing.T) {
	resetSetting(t)
	for _, tc := range []struct {
		name string
		body string
		want configure.DnsFallbackMode
	}{
		{"system", `{"dnsFallbackMode":"system"}`, configure.DnsFallbackSystem},
		{"system+public", `{"dnsFallbackMode":"system+public"}`, configure.DnsFallbackSystemPublic},
		{"empty defaults", `{"dnsFallbackMode":""}`, configure.DnsFallbackSystemPublic},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := configure.SetSetting(configure.NewSetting()); err != nil {
				t.Fatal(err)
			}
			recorder := putSettingBody(t, tc.body)
			if code, errCode := codeOf(t, recorder); code != common.SUCCESS {
				t.Fatalf("request %s answered %s (errorCode %s)", tc.body, recorder.Body.String(), errCode)
			}
			if got := configure.GetSettingNotNil().DnsFallbackMode; got != tc.want {
				t.Fatalf("stored dnsFallbackMode = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestGetSettingRoundTripsDnsFallbackMode(t *testing.T) {
	resetSetting(t)
	seed := configure.NewSetting()
	seed.DnsFallbackMode = configure.DnsFallbackSystem
	if err := configure.SetSetting(seed); err != nil {
		t.Fatal(err)
	}
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodGet, "/setting", nil)
	GetSetting(ctx)
	var response struct {
		Code common.Code `json:"code"`
		Data struct {
			Setting struct {
				DnsFallbackMode configure.DnsFallbackMode `json:"dnsFallbackMode"`
			} `json:"setting"`
		} `json:"data"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if response.Code != common.SUCCESS {
		t.Fatalf("GetSetting answered %s", recorder.Body.String())
	}
	if response.Data.Setting.DnsFallbackMode != configure.DnsFallbackSystem {
		t.Fatalf("setting dnsFallbackMode = %q, want %q", response.Data.Setting.DnsFallbackMode, configure.DnsFallbackSystem)
	}
}

func TestPutSettingKeepsStoredDnsFallbackModeWhenOmitted(t *testing.T) {
	resetSetting(t)
	seed := configure.NewSetting()
	seed.DnsFallbackMode = configure.DnsFallbackSystem
	if err := configure.SetSetting(seed); err != nil {
		t.Fatal(err)
	}
	recorder := putSettingBody(t, `{"logLevel":"debug"}`)
	if code, errCode := codeOf(t, recorder); code != common.SUCCESS {
		t.Fatalf("unrelated save answered %s (errorCode %s)", recorder.Body.String(), errCode)
	}
	got := configure.GetSettingNotNil()
	if got.DnsFallbackMode != configure.DnsFallbackSystem {
		t.Fatalf("omitted dnsFallbackMode changed stored value to %q", got.DnsFallbackMode)
	}
	if got.LogLevel != "debug" {
		t.Fatalf("unrelated field was not applied: logLevel = %q", got.LogLevel)
	}
}

func TestPutSettingRejectsUnknownDnsFallbackMode(t *testing.T) {
	resetSetting(t)
	seed := configure.NewSetting()
	seed.DnsFallbackMode = configure.DnsFallbackSystemPublic
	if err := configure.SetSetting(seed); err != nil {
		t.Fatal(err)
	}
	recorder := putSettingBody(t, `{"dnsFallbackMode":"future"}`)
	code, errCode := codeOf(t, recorder)
	if code != common.FAIL || errCode != "BAD_REQUEST" {
		t.Fatalf("unknown dnsFallbackMode answered %s", recorder.Body.String())
	}
	var body struct {
		Params map[string]interface{} `json:"params"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if field, _ := body.Params["field"].(string); field != "dnsFallbackMode" {
		t.Fatalf("error params field = %q, want dnsFallbackMode; body=%s", field, recorder.Body.String())
	}
	if got := configure.GetSettingNotNil().DnsFallbackMode; got != configure.DnsFallbackSystemPublic {
		t.Fatalf("rejected request changed stored dnsFallbackMode to %q", got)
	}
}
