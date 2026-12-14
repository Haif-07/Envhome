package desktop

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"envhome/internal/core"
	"github.com/egoist/mygo/ui"
)

func TestSystemPresetsApplyToPagesOverviewAndRestart(t *testing.T) {
	a := testApp(t)
	a.System.Set(dashboardFixture())
	a.Page.Set("settings")
	tt := ui.NewTester(a.View, 1280, 1800)
	defer tt.Close()
	if err := tt.Click("只看 CPU"); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(a.SystemMetrics.Peek(), []string{"cpu"}) || !slices.Equal(a.systemReadMetrics(), []string{"cpu"}) {
		t.Fatal("CPU preset did not restrict sampling")
	}
	a.Page.Set("system")
	tt.Frame()
	if !tt.HasText("CPU系统指标") || tt.HasText("内存系统指标") || tt.HasText("进程占用排行") || tt.HasText("开发文件磁盘占用") || tt.HasText("网络与运行时间系统指标") {
		t.Fatal("disabled system content remains")
	}
	a.Page.Set("overview")
	tt.Frame()
	if !tt.HasText("CPU总览模块") || tt.HasText("内存总览模块") || tt.HasText("磁盘占用总览模块") {
		t.Fatal("overview ignored system preferences")
	}
	a.Page.Set("settings")
	tt.Frame()
	if err := tt.Click("只看内存"); err != nil {
		t.Fatal(err)
	}
	a.Page.Set("system")
	tt.Frame()
	if !tt.HasText("内存系统指标") || tt.HasText("CPU系统指标") {
		t.Fatal("memory preset not applied")
	}
	awaitUI(t, tt, func() bool {
		p, e := a.Store.LoadPanelPreferences()
		return e == nil && slices.Equal(p.SystemMetrics, []string{"memory"})
	})
	reopened := New(a.Scanner, a.Store, false)
	if !slices.Equal(reopened.SystemMetrics.Peek(), []string{"memory"}) {
		t.Fatal("selection lost after restart")
	}
	a.Page.Set("settings")
	tt.Frame()
	if err := tt.Click("内存指标开关"); err != nil {
		t.Fatal(err)
	}
	if len(a.SystemMetrics.Peek()) != 0 || a.moduleContext("system") != nil {
		t.Fatal("last metric did not stop system collection")
	}
	tt.SetDark(true)
	assertGraph(t, tt)
}

func TestEnergyRankingKeepsFiveAndSearchFindsOthers(t *testing.T) {
	a := testApp(t)
	state := energyFixture()
	state.Apps = nil
	// The live accumulator supplies apps in descending power order.
	for i := 12; i >= 1; i-- {
		state.Apps = append(state.Apps, core.EnergyApp{ID: fmt.Sprintf("/tmp/app-%02d", i), Name: fmt.Sprintf("app-%02d", i), Watts: float64(i), Available: true})
	}
	a.Energy.Set(state)
	a.Page.Set("energy")
	tt := ui.NewTester(a.View, 1280, 1100)
	defer tt.Close()
	if !tt.HasText("app-12") || !tt.HasText("app-08") || tt.HasText("app-07") {
		t.Fatal("energy ranking exceeds five or has wrong order")
	}
	if err := tt.Click("搜索"); err != nil {
		t.Fatal(err)
	}
	tt.Type("app-01")
	if !tt.HasText("app-01") || tt.HasText("app-12") {
		t.Fatal("search only searched the visible five")
	}
	assertGraph(t, tt)
}

func TestClashSavesConnectionEvenWhenControllerRejectsIt(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusUnauthorized) }))
	defer server.Close()
	a := testApp(t)
	a.Live = true
	a.Modules.Set(append(slices.Clone(a.Modules.Peek()), "clash"))
	p := core.DefaultPanelPreferences()
	p.ClashController, p.ClashSecret, p.ClashConfigured = server.URL, "old-fixture", true
	a.initClash(p)
	tt := ui.NewTester(func() {
		a.panelCtx, a.panelCancel = context.WithCancel(context.Background())
		a.startModules(ui.Current())
		a.startClash(ui.Current())
		ui.OnCleanup(a.panelCancel)
		ui.Button("save").OnClick(a.connectClash)
	}, 500, 300)
	defer tt.Close()
	a.ClashToken.Set("new-fixture")
	if err := tt.Click("save"); err != nil {
		t.Fatal(err)
	}
	awaitUI(t, tt, func() bool {
		p, err := a.Store.LoadPanelPreferences()
		return err == nil && p.ClashSecret == "new-fixture" && p.ClashController == server.URL && p.ClashConfigured
	})
	reopened := New(a.Scanner, a.Store, false)
	if reopened.ClashToken.Peek() != "new-fixture" || reopened.ClashDraft.Peek() != server.URL {
		t.Fatal("connection fields were empty on restart")
	}
	awaitUI(t, tt, func() bool { return !a.Clash.Peek().Loading && a.Clash.Peek().Message != "" })
	assertGraph(t, tt)
}
