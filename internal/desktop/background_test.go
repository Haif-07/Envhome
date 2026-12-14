package desktop

import (
	"context"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"envhome/internal/core"
	"envhome/internal/systemprobe"
	"github.com/egoist/mygo/ui"
)

func TestTraySkipsUnchangedTextAndUnselectedMetrics(t *testing.T) {
	a := testApp(t)
	calls := 0
	a.TrayUpdate = func(string, string) { calls++ }
	a.TrayMetric.Set("icon")
	tt := ui.NewTester(func() { a.startTray(ui.Current()) }, 100, 100)
	defer tt.Close()
	initial := calls
	a.Energy.Set(energyFixture())
	a.System.Set(dashboardFixture())
	tt.Frame()
	if calls != initial {
		t.Fatal("icon-only tray reacted to telemetry")
	}
	a.TrayMetric.Set("power")
	tt.Frame()
	if calls != initial+1 {
		t.Fatal("selected power metric was not displayed")
	}
	state := a.Energy.Peek()
	state.MachineWatts += .01
	a.Energy.Set(state)
	tt.Frame()
	if calls != initial+1 {
		t.Fatal("identical displayed power was sent to AppKit again")
	}
	state.MachineWatts++
	a.Energy.Set(state)
	tt.Frame()
	if calls != initial+2 {
		t.Fatal("changed displayed power was skipped")
	}
	assertGraph(t, tt)
}

func TestHiddenMenuReturnsToBackgroundSampling(t *testing.T) {
	a := testApp(t)
	tt := ui.NewTester(a.MenuView, 420, 650)
	defer tt.Close()
	if a.energyInterval() != 3*time.Second {
		t.Fatal("visible menu did not request responsive sampling")
	}
	tt.SetWindowHidden(true)
	tt.Frame()
	if a.energyInterval() != 10*time.Second {
		t.Fatal("hidden menu retained high-frequency sampling")
	}
	tt.SetWindowHidden(false)
	tt.Frame()
	if a.energyInterval() != 3*time.Second {
		t.Fatal("restored menu did not resume responsive sampling")
	}
	assertGraph(t, tt)
	tt.Close()
	if a.energyInterval() != 10*time.Second {
		t.Fatal("closed menu retained high-frequency sampling")
	}
}

type pausedEnergyProbe struct {
	started, canceled chan struct{}
	calls             atomic.Int32
}

func (p *pausedEnergyProbe) Read(ctx context.Context) (systemprobe.EnergySnapshot, error) {
	if p.calls.Add(1) == 1 {
		close(p.started)
		<-ctx.Done()
		close(p.canceled)
		return systemprobe.EnergySnapshot{PowerWatts: 999, PowerAvailable: true}, nil
	}
	return systemprobe.EnergySnapshot{PowerWatts: 8, PowerAvailable: true}, nil
}

func TestEnergyPauseCancelsReadAndResumesWithFreshBaseline(t *testing.T) {
	a := testApp(t)
	probe := &pausedEnergyProbe{started: make(chan struct{}), canceled: make(chan struct{})}
	a.energyProbeFactory = func() (systemprobe.EnergyTelemetry, error) { return probe, nil }
	workerDone := make(chan struct{})
	tt := ui.NewTester(func() {
		a.panelCtx, a.panelCancel = context.WithCancel(context.Background())
		a.startModules(ui.Current())
		c := ui.Current()
		go func() { defer close(workerDone); a.energyWorker(c) }()
		ui.OnCleanup(a.panelCancel)
	}, 100, 100)
	defer tt.Close()
	select {
	case <-probe.started:
	case <-time.After(time.Second):
		t.Fatal("energy worker did not start")
	}
	a.Modules.Set([]string{})
	tt.Frame()
	select {
	case <-probe.canceled:
	case <-time.After(time.Second):
		t.Fatal("paused energy read was not canceled")
	}
	for range 4 {
		tt.Frame()
	}
	if a.Energy.Peek().MachineWatts == 999 {
		t.Fatal("canceled energy read was published")
	}
	a.Modules.Set([]string{"energy"})
	tt.Frame()
	awaitUI(t, tt, func() bool { return a.Energy.Peek().MachineWatts == 8 })
	if a.Energy.Peek().Ready {
		t.Fatal("resuming charged the paused interval")
	}
	assertGraph(t, tt)
	tt.Close()
	select {
	case <-workerDone:
	case <-time.After(time.Second):
		t.Fatal("energy worker survived cleanup")
	}
}

func TestHistoryFlushSkipsCleanDataAndRetriesFailures(t *testing.T) {
	a := testApp(t)
	a.energyInitialized, a.energyVersion = true, 1
	a.energyHistory = core.EnergyHistory{Records: []core.EnergyRecord{{Hour: time.Now().Truncate(time.Hour), ID: "editor", WattHours: 1.25}}}
	if err := a.FlushEnergy(); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(a.Store.Root(), "energy.json")
	stamp := time.Unix(1_000_000, 0)
	if err := os.Chtimes(path, stamp, stamp); err != nil {
		t.Fatal(err)
	}
	if err := a.FlushEnergy(); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil || !info.ModTime().Equal(stamp) || a.energySaved != 1 {
		t.Fatal("clean history was rewritten", err)
	}
	b := testApp(t)
	b.clashInitialized, b.clashVersion = true, 1
	if err := os.MkdirAll(filepath.Dir(b.Store.Root()), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(b.Store.Root(), []byte("not a directory"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := b.FlushClash(); err == nil || b.clashSaved != 0 {
		t.Fatal("failed persistence was marked clean")
	}
	if err := os.Remove(b.Store.Root()); err != nil {
		t.Fatal(err)
	}
	if err := b.FlushClash(); err != nil || b.clashSaved != 1 {
		t.Fatal("failed persistence was not retried", err)
	}
}

func TestClashFullRequestQueueDoesNotLeaveLoading(t *testing.T) {
	a := testApp(t)
	a.Live = true
	a.Modules.Set(append(a.Modules.Peek(), "clash"))
	a.clashRequests <- clashRequest{controller: "http://127.0.0.1:9090", save: true}
	tt := ui.NewTester(func() {
		ui.Button("连接").OnClick(a.connectClash)
	}, 100, 100)
	defer tt.Close()
	if err := tt.Click("连接"); err != nil {
		t.Fatal(err)
	}
	if a.Clash.Peek().Loading {
		t.Fatal("full queue left the connection in loading state")
	}
	assertGraph(t, tt)
}

func TestGitHubEmptyCLIResultFinishesWithoutAPIRequest(t *testing.T) {
	a := testApp(t)
	a.Live = true
	secrets := &githubTestSecrets{}
	a.githubSecretsFactory = func() (systemprobe.Secrets, error) { return secrets, nil }
	a.githubCLI = func(context.Context) (string, error) { return "", nil }
	var calls atomic.Int32
	a.githubRead = func(context.Context, string) core.GitHubState {
		calls.Add(1)
		return core.GitHubState{}
	}
	tt := ui.NewTester(func() {
		a.panelCtx, a.panelCancel = context.WithCancel(context.Background())
		a.startModules(ui.Current())
		go a.githubWorker(ui.Current())
		ui.OnCleanup(a.panelCancel)
		ui.Button("连接").OnClick(func() { a.requestGitHub(githubRequest{useCLI: true, save: true}) })
	}, 100, 100)
	defer tt.Close()
	if err := tt.Click("连接"); err != nil {
		t.Fatal(err)
	}
	awaitUI(t, tt, func() bool { return !a.GitHub.Peek().Loading })
	if calls.Load() != 0 || !a.GitHub.Peek().Demo || a.GitHub.Peek().Message != "GitHub 凭据为空，请重新连接" {
		t.Fatal("empty credentials started an API request or left stale connection state")
	}
	assertGraph(t, tt)
}
