package controller

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestGetHttpSpeedRejectsMaxMBSuffix(t *testing.T) {
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodGet, "/httpSpeed?whiches=%5B%5D&testUrl=http%3A%2F%2F127.0.0.1%2F&maxMB=5x", nil)
	GetHttpSpeed(ctx)
	if !strings.Contains(recorder.Body.String(), "maxMB") {
		t.Fatalf("maxMB with a suffix was not rejected by the query parameter: %s", recorder.Body.String())
	}
}
