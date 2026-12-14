package desktop

import (
	"context"
	"envhome/internal/core"
	"github.com/egoist/mygo/ui"
	"slices"
	"testing"
	"time"
)

func TestModulesCancelReadsAndLightweightSelection(t *testing.T) {
	a := testApp(t)
	tt := ui.NewTester(a.View, 1280, 860)
	defer tt.Close()
	projects, energy, system := a.moduleContext("projects"), a.moduleContext("energy"), a.moduleContext("system")
	a.Lightweight.Set(true)
	tt.Frame()
	if projects.Err() == nil || system.Err() == nil || energy.Err() != nil || a.moduleContext("energy") == nil {
		t.Fatal("lightweight policy failed")
	}
	a.MenuSections.Set([]string{"energy", "projects"})
	tt.Frame()
	if a.moduleContext("projects") == nil {
		t.Fatal("selected menu collector did not resume")
	}
	a.Modules.Set([]string{"system", "projects"})
	tt.Frame()
	if energy.Err() == nil || a.moduleContext("energy") != nil {
		t.Fatal("disabled energy collector active")
	}
	a.Lightweight.Set(false)
	tt.Frame()
	if a.moduleContext("system") == nil {
		t.Fatal("normal mode did not resume")
	}
	assertGraph(t, tt)
}
func TestSettingsSwitchesAndDisabledCards(t *testing.T) {
	a := testApp(t)
	a.Page.Set("settings")
	tt := ui.NewTester(a.View, 1280, 860)
	defer tt.Close()
	if err := tt.Click("GitHub模块开关"); err != nil {
		t.Fatal(err)
	}
	if slices.Contains(a.Modules.Peek(), "github") || a.moduleContext("github") != nil {
		t.Fatal("switch did not disable")
	}
	a.Page.Set("overview")
	tt.Frame()
	if tt.HasText("查看 GitHub") {
		t.Fatal("disabled card visible")
	}
	a.Page.Set("settings")
	tt.Frame()
	if err := tt.Click("GitHub模块开关"); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(a.Modules.Peek(), "github") {
		t.Fatal("switch did not enable")
	}
	a.Modules.Set([]string{})
	a.Page.Set("overview")
	tt.Frame()
	if !tt.HasText("总览还没有卡片") {
		t.Fatal("empty dashboard missing")
	}
	assertGraph(t, tt)
}
func TestDisabledPortsStopsInFlightAndRejectsStaleResult(t *testing.T) {
	a := testApp(t)
	started, stopped := make(chan struct{}), make(chan struct{})
	a.portRead = func(ctx context.Context) ([]core.Listener, []string, error) {
		close(started)
		<-ctx.Done()
		close(stopped)
		return []core.Listener{{ID: "stale", Name: "stale"}}, nil, nil
	}
	tt := ui.NewTester(func() {
		a.panelCtx, a.panelCancel = context.WithCancel(context.Background())
		a.startModules(ui.Current())
		a.startLocalServices(ui.Current())
		ui.OnCleanup(a.panelCancel)
	}, 100, 100)
	defer tt.Close()
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("read not started")
	}
	a.Modules.Set([]string{"energy"})
	tt.Frame()
	select {
	case <-stopped:
	case <-time.After(time.Second):
		t.Fatal("disable did not cancel read")
	}
	for i := 0; i < 4; i++ {
		tt.Frame()
	}
	if len(a.Ports.Peek().Items) != 0 || a.Ports.Peek().Loading {
		t.Fatal("stale result published")
	}
	assertGraph(t, tt)
}
