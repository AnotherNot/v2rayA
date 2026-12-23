package controller

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/v2rayA/v2rayA/common"
	"github.com/v2rayA/v2rayA/db/configure"
	"github.com/v2rayA/v2rayA/kernel/v2ray"
)

func putOutboundConnections(t *testing.T, body string) *httptest.ResponseRecorder {
	t.Helper()
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodPut, "/outboundConnections", strings.NewReader(body))
	ctx.Request.Header.Set("Content-Type", "application/json")
	PutOutboundConnections(ctx)
	return recorder
}

func hasConnect(refs *configure.NodeRefs, want configure.NodeRef) bool {
	if refs == nil {
		return false
	}
	for _, ref := range refs.Get() {
		if ref.EqualTo(want) {
			return true
		}
	}
	return false
}

func TestPutOutboundConnectionsReplacesOnlyNamedGroupAndStampsOutbound(t *testing.T) {
	withSetupDatabase(t)
	for _, name := range []string{"groupA", "groupB"} {
		if err := configure.AddOutbound(name); err != nil {
			t.Fatal(err)
		}
	}
	for _, ref := range []configure.NodeRef{
		{TYPE: configure.ServerType, ID: 7, Outbound: "groupA"},
		{TYPE: configure.SubscriptionServerType, ID: 1, Sub: 0, Outbound: "groupA"},
		{TYPE: configure.ServerType, ID: 9, Outbound: "groupB"},
		{TYPE: configure.SubscriptionServerType, ID: 1, Sub: 1, Outbound: "groupB"},
	} {
		if err := configure.AddConnect(ref); err != nil {
			t.Fatal(err)
		}
	}

	recorder := putOutboundConnections(t, `{"outbound":"groupA","touches":[
		{"id":1,"_type":"server"},
		{"id":2,"_type":"server"},
		{"id":2,"_type":"server"},
		{"id":1,"_type":"subscriptionServer","sub":0},
		{"id":1,"_type":"subscriptionServer","sub":1}
	]}`)
	if code, _ := codeOf(t, recorder); code != common.SUCCESS {
		t.Fatalf("put connections: %s", recorder.Body.String())
	}

	gotA := configure.GetConnectedServersByOutbound("groupA")
	wantA := []configure.NodeRef{
		{TYPE: configure.ServerType, ID: 1, Sub: 0, Outbound: "groupA"},
		{TYPE: configure.ServerType, ID: 2, Sub: 0, Outbound: "groupA"},
		{TYPE: configure.SubscriptionServerType, ID: 1, Sub: 0, Outbound: "groupA"},
		{TYPE: configure.SubscriptionServerType, ID: 1, Sub: 1, Outbound: "groupA"},
	}
	if gotA == nil || gotA.Len() != len(wantA) {
		t.Fatalf("groupA = %+v, want %+v", gotA, wantA)
	}
	for _, want := range wantA {
		if !hasConnect(gotA, want) {
			t.Fatalf("groupA lacks %+v: %+v", want, gotA.Get())
		}
	}

	gotB := configure.GetConnectedServersByOutbound("groupB")
	if gotB == nil || gotB.Len() != 2 ||
		!hasConnect(gotB, configure.NodeRef{TYPE: configure.ServerType, ID: 9, Outbound: "groupB"}) ||
		!hasConnect(gotB, configure.NodeRef{TYPE: configure.SubscriptionServerType, ID: 1, Sub: 1, Outbound: "groupB"}) {
		t.Fatalf("groupB was changed: %+v", gotB)
	}
}

func TestPutOutboundConnectionsRefusesEmptyReferencedGroup(t *testing.T) {
	withSetupDatabase(t)
	const outbound = "used"
	if err := configure.AddOutbound(outbound); err != nil {
		t.Fatal(err)
	}
	member := configure.NodeRef{TYPE: configure.ServerType, ID: 1, Outbound: outbound}
	if err := configure.AddConnect(member); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		var previous string
		configure.GetRoutingARaw(&previous)
		_ = configure.SetRoutingA(&previous)
	})
	rules := "default: direct\ndomain(example.com) -> " + outbound
	if err := configure.SetRoutingA(&rules); err != nil {
		t.Fatal(err)
	}
	recorder := putOutboundConnections(t, `{"outbound":"`+outbound+`","touches":[]}`)
	message := responseMessage(t, recorder)
	if code, _ := codeOf(t, recorder); code != common.FAIL ||
		!strings.Contains(message, outbound) ||
		!strings.Contains(message, "domain(example.com) -> "+outbound) {
		t.Fatalf("empty referenced group: %s", recorder.Body.String())
	}
	if got := configure.GetConnectedServersByOutbound(outbound); got == nil || got.Len() != 1 || !hasConnect(got, member) {
		t.Fatalf("rejected removal changed membership: %+v", got)
	}
}

func TestPutOutboundConnectionsRefusesEmptyDefaultProxyWithBuiltInRoutingATemplate(t *testing.T) {
	withSetupDatabase(t)
	setting := configure.NewSetting()
	setting.RulePortMode = configure.RoutingAMode
	if err := configure.SetSetting(setting); err != nil {
		t.Fatal(err)
	}
	member := configure.NodeRef{TYPE: configure.ServerType, ID: 1, Outbound: "proxy"}
	if err := configure.AddConnect(member); err != nil {
		t.Fatal(err)
	}
	recorder := putOutboundConnections(t, `{"outbound":"proxy","touches":[]}`)
	message := responseMessage(t, recorder)
	if code, _ := codeOf(t, recorder); code != common.FAIL ||
		!strings.Contains(message, "proxy") ||
		!strings.Contains(message, "default: proxy") {
		t.Fatalf("empty proxy in RoutingA mode: %s", recorder.Body.String())
	}
	if got := configure.GetConnectedServersByOutbound("proxy"); got == nil || got.Len() != 1 {
		t.Fatalf("rejected removal changed proxy membership: %+v", got)
	}
}

func TestPutOutboundConnectionsEmptiesUnreferencedCustomGroupAndAllowsReAdd(t *testing.T) {
	withSetupDatabase(t)
	const outbound = "custom"
	if err := configure.AddOutbound(outbound); err != nil {
		t.Fatal(err)
	}
	member := configure.NodeRef{TYPE: configure.ServerType, ID: 1, Outbound: outbound}
	if err := configure.AddConnect(member); err != nil {
		t.Fatal(err)
	}
	recorder := putOutboundConnections(t, `{"outbound":"`+outbound+`","touches":[]}`)
	if code, _ := codeOf(t, recorder); code != common.SUCCESS {
		t.Fatalf("emptying unreferenced group: %s", recorder.Body.String())
	}
	if got := configure.GetConnectedServersByOutbound(outbound); got != nil && got.Len() != 0 {
		t.Fatalf("group was not emptied: %+v", got)
	}
	found := false
	for _, name := range configure.GetOutbounds() {
		if name == outbound {
			found = true
		}
	}
	if !found {
		t.Fatalf("emptied group disappeared from outbounds: %v", configure.GetOutbounds())
	}
	recorder = putOutboundConnections(t, `{"outbound":"`+outbound+`","touches":[{"id":1,"_type":"server"}]}`)
	if code, _ := codeOf(t, recorder); code != common.SUCCESS {
		t.Fatalf("re-adding to emptied group: %s", recorder.Body.String())
	}
	if got := configure.GetConnectedServersByOutbound(outbound); got == nil || got.Len() != 1 || !hasConnect(got, member) {
		t.Fatalf("re-added membership = %+v, want %+v", got, member)
	}
}

func TestPutOutboundConnectionsRefusesEmptyDefaultProxyOutsideRoutingAMode(t *testing.T) {
	for _, mode := range []configure.RulePortMode{configure.AllowlistMode, configure.BlocklistMode} {
		for _, running := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/running=%v", mode, running), func(t *testing.T) {
				withSetupDatabase(t)
				if running {
					runningCoreWithInvalidConnection(t)
				}
				if err := configure.AddOutbound("keep"); err != nil {
					t.Fatal(err)
				}
				member := configure.NodeRef{TYPE: configure.ServerType, ID: 1, Outbound: "proxy"}
				for _, ref := range []configure.NodeRef{
					member,
					{TYPE: configure.ServerType, ID: 2, Outbound: "keep"},
				} {
					if err := configure.AddConnect(ref); err != nil {
						t.Fatal(err)
					}
				}
				setting := configure.GetSettingNotNil()
				setting.RulePortMode = mode
				if err := configure.SetSetting(setting); err != nil {
					t.Fatal(err)
				}
				recorder := putOutboundConnections(t, `{"outbound":"proxy","touches":[]}`)
				message := responseMessage(t, recorder)
				if code, _ := codeOf(t, recorder); code != common.FAIL ||
					!strings.Contains(message, "proxy") ||
					!strings.Contains(message, string(mode)) ||
					!strings.Contains(message, "active") {
					t.Fatalf("last proxy member outside RoutingA: %s", recorder.Body.String())
				}
				if got := configure.GetConnectedServersByOutbound("proxy"); !hasConnect(got, member) {
					t.Fatalf("rejected removal changed proxy membership: %+v", got)
				}
				if got := configure.GetConnectedServersByOutbound("keep"); got == nil || got.Len() != 1 {
					t.Fatalf("other group changed: %+v", got)
				}
				if got := v2ray.ProcessManager.Running(); got != running {
					t.Fatalf("core running = %v after rejected PUT, want %v", got, running)
				}
			})
		}
	}
}

func TestPutOutboundConnectionsAllowsClearingFreshEmptyProxy(t *testing.T) {
	for _, mode := range []configure.RulePortMode{configure.AllowlistMode, configure.BlocklistMode} {
		t.Run(string(mode), func(t *testing.T) {
			withSetupDatabase(t)
			setting := configure.GetSettingNotNil()
			setting.RulePortMode = mode
			if err := configure.SetSetting(setting); err != nil {
				t.Fatal(err)
			}
			recorder := putOutboundConnections(t, `{"outbound":"proxy","touches":[]}`)
			if code, _ := codeOf(t, recorder); code != common.SUCCESS {
				t.Fatalf("fresh empty proxy: %s", recorder.Body.String())
			}
			if v2ray.ProcessManager.Running() {
				t.Fatal("fresh empty proxy started the core")
			}
		})
	}
}

func TestPutOutboundConnectionsRefusesEmptyGroupBoundToCustomInbound(t *testing.T) {
	for _, running := range []bool{false, true} {
		t.Run(fmt.Sprintf("running=%v", running), func(t *testing.T) {
			withSetupDatabase(t)
			if running {
				runningCoreWithInvalidConnection(t)
			}
			const outbound = "boundgrp"
			if err := configure.AddOutbound(outbound); err != nil {
				t.Fatal(err)
			}
			member := configure.NodeRef{TYPE: configure.ServerType, ID: 1, Outbound: outbound}
			if err := configure.AddConnect(member); err != nil {
				t.Fatal(err)
			}
			previous := configure.GetCustomInbounds()
			t.Cleanup(func() { _ = configure.SetCustomInbounds(previous) })
			if err := configure.SetCustomInbounds([]configure.CustomInbound{{
				Tag: "work-in", Protocol: "socks", Port: 20250, Outbound: outbound, OutboundType: "direct",
			}}); err != nil {
				t.Fatal(err)
			}
			recorder := putOutboundConnections(t, `{"outbound":"`+outbound+`","touches":[]}`)
			message := responseMessage(t, recorder)
			if code, _ := codeOf(t, recorder); code != common.FAIL ||
				!strings.Contains(message, outbound) ||
				!strings.Contains(message, "bound to it") ||
				!strings.Contains(message, "work-in") {
				t.Fatalf("empty group bound to custom inbound: %s", recorder.Body.String())
			}
			if got := configure.GetConnectedServersByOutbound(outbound); got == nil || got.Len() != 1 || !hasConnect(got, member) {
				t.Fatalf("rejected removal changed membership: %+v", got)
			}
			if got := v2ray.ProcessManager.Running(); got != running {
				t.Fatalf("core running = %v after rejected PUT, want %v", got, running)
			}
		})
	}
	// DeleteOutbound keeps refusing the same binding.
	withSetupDatabase(t)
	const outbound = "boundgrp"
	if err := configure.AddOutbound(outbound); err != nil {
		t.Fatal(err)
	}
	if err := configure.AddConnect(configure.NodeRef{TYPE: configure.ServerType, ID: 1, Outbound: outbound}); err != nil {
		t.Fatal(err)
	}
	previous := configure.GetCustomInbounds()
	t.Cleanup(func() { _ = configure.SetCustomInbounds(previous) })
	if err := configure.SetCustomInbounds([]configure.CustomInbound{{
		Tag: "work-in", Protocol: "socks", Port: 20250, Outbound: outbound, OutboundType: "direct",
	}}); err != nil {
		t.Fatal(err)
	}
	body := `{"outbound":"` + outbound + `"}`
	deleteRecorder := httptest.NewRecorder()
	deleteCtx, _ := gin.CreateTestContext(deleteRecorder)
	deleteCtx.Request = httptest.NewRequest(http.MethodDelete, "/outbound", strings.NewReader(body))
	deleteCtx.Request.Header.Set("Content-Type", "application/json")
	DeleteOutbound(deleteCtx)
	if code, _ := codeOf(t, deleteRecorder); code != common.FAIL {
		t.Fatalf("deleting bound group was allowed: %s", deleteRecorder.Body.String())
	}
}

func TestPutOutboundConnectionsAllowsNonEmptyUpdateOfGroupBoundToCustomInbound(t *testing.T) {
	withSetupDatabase(t)
	const outbound = "boundgrp"
	if err := configure.AddOutbound(outbound); err != nil {
		t.Fatal(err)
	}
	if err := configure.AddConnect(configure.NodeRef{TYPE: configure.ServerType, ID: 1, Outbound: outbound}); err != nil {
		t.Fatal(err)
	}
	previous := configure.GetCustomInbounds()
	t.Cleanup(func() { _ = configure.SetCustomInbounds(previous) })
	if err := configure.SetCustomInbounds([]configure.CustomInbound{{
		Tag: "work-in", Protocol: "socks", Port: 20250, Outbound: outbound, OutboundType: "direct",
	}}); err != nil {
		t.Fatal(err)
	}
	recorder := putOutboundConnections(t, `{"outbound":"`+outbound+`","touches":[{"id":2,"_type":"server"}]}`)
	if code, _ := codeOf(t, recorder); code != common.SUCCESS {
		t.Fatalf("non-empty update of bound group: %s", recorder.Body.String())
	}
	want := configure.NodeRef{TYPE: configure.ServerType, ID: 2, Outbound: outbound}
	if got := configure.GetConnectedServersByOutbound(outbound); got == nil || got.Len() != 1 || !hasConnect(got, want) {
		t.Fatalf("updated membership = %+v, want %+v", got, want)
	}
}

func TestPutOutboundConnectionsRollsBackWhenCoreReloadFails(t *testing.T) {
	withSetupDatabase(t)
	runningCoreWithInvalidConnection(t)
	const outbound = "grp"
	if err := configure.AddOutbound(outbound); err != nil {
		t.Fatal(err)
	}
	member := configure.NodeRef{TYPE: configure.ServerType, ID: 1, Outbound: outbound}
	if err := configure.AddConnect(member); err != nil {
		t.Fatal(err)
	}
	recorder := putOutboundConnections(t, `{"outbound":"`+outbound+`","touches":[]}`)
	if code, _ := codeOf(t, recorder); code != common.FAIL {
		t.Fatalf("reload failure answered: %s", recorder.Body.String())
	}
	if got := configure.GetConnectedServersByOutbound(outbound); got == nil || got.Len() != 1 || !hasConnect(got, member) {
		t.Fatalf("failed reload did not restore membership: %+v", got)
	}
}

func TestPutOutboundConnectionsRejectsInvalidTouches(t *testing.T) {
	withSetupDatabase(t)
	const outbound = "grp"
	if err := configure.AddOutbound(outbound); err != nil {
		t.Fatal(err)
	}
	member := configure.NodeRef{TYPE: configure.ServerType, ID: 1, Outbound: outbound}
	if err := configure.AddConnect(member); err != nil {
		t.Fatal(err)
	}
	for _, touches := range []string{
		`[{"id":1,"_type":"bogus"}]`,
		`[{"id":0,"_type":"server"}]`,
		`[{"id":1,"_type":"subscriptionServer","sub":-1}]`,
	} {
		body, err := json.Marshal(map[string]interface{}{
			"outbound": outbound,
			"touches":  json.RawMessage(touches),
		})
		if err != nil {
			t.Fatal(err)
		}
		recorder := putOutboundConnections(t, string(body))
		if code, _ := codeOf(t, recorder); code != common.FAIL {
			t.Fatalf("%s accepted: %s", touches, recorder.Body.String())
		}
		if got := configure.GetConnectedServersByOutbound(outbound); got == nil || got.Len() != 1 || !hasConnect(got, member) {
			t.Fatalf("%s changed membership: %+v", touches, got)
		}
	}
}
