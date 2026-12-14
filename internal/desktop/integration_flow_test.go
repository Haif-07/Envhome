package desktop

import (
	"context"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"envhome/internal/core"
	"envhome/internal/systemprobe"
	"github.com/egoist/mygo/ui"
)

type githubTestSecrets struct {
	mu    sync.Mutex
	token string
	loads atomic.Int32
}

func (s *githubTestSecrets) Load(context.Context, string, string) (string, error) {
	s.loads.Add(1)
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.token, nil
}
func (s *githubTestSecrets) Save(_ context.Context, _, _, value string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.token = value
	return nil
}
func (s *githubTestSecrets) Delete(context.Context, string, string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.token = ""
	return nil
}

type githubRestoreTestSecrets struct {
	githubTestSecrets
	started, canceled chan struct{}
}

func (s *githubRestoreTestSecrets) Load(ctx context.Context, _, _ string) (string, error) {
	if s.loads.Add(1) == 1 {
		close(s.started)
		<-ctx.Done()
		close(s.canceled)
		return "canceled-account", ctx.Err()
	}
	return "saved-account", nil
}

func TestGitHubRestoreRetriesAfterModuleCancellation(t *testing.T) {
	a := testApp(t)
	a.githubRestore = true
	secrets := &githubRestoreTestSecrets{started: make(chan struct{}), canceled: make(chan struct{})}
	a.githubSecretsFactory = func() (systemprobe.Secrets, error) { return secrets, nil }
	a.githubRead = func(_ context.Context, token string) core.GitHubState {
		return core.GitHubState{Connected: true, Login: token, Updated: time.Now()}
	}
	tt := ui.NewTester(func() {
		a.panelCtx, a.panelCancel = context.WithCancel(context.Background())
		a.startModules(ui.Current())
		go a.githubWorker(ui.Current())
		ui.OnCleanup(a.panelCancel)
	}, 500, 300)
	defer tt.Close()
	select {
	case <-secrets.started:
	case <-time.After(time.Second):
		t.Fatal("saved connection restore did not start")
	}
	a.toggleModule("github", false)
	tt.Frame()
	select {
	case <-secrets.canceled:
	case <-time.After(time.Second):
		t.Fatal("module disable did not cancel credential restore")
	}
	a.toggleModule("github", true)
	tt.Frame()
	awaitUI(t, tt, func() bool { return a.GitHub.Peek().Connected })
	if a.GitHub.Peek().Login != "saved-account" || secrets.loads.Load() != 2 {
		t.Fatal("credential restore was skipped or used the canceled result")
	}
	assertGraph(t, tt)
}

func TestGitHubExplicitConnectionFailureDisconnectAndPersistence(t *testing.T) {
	a := testApp(t)
	a.Live = true
	secrets := &githubTestSecrets{token: "previous-unselected-account"}
	a.githubSecretsFactory = func() (systemprobe.Secrets, error) { return secrets, nil }
	var cliCalls, apiCalls atomic.Int32
	a.githubCLI = func(context.Context) (string, error) { cliCalls.Add(1); return "cli-fixture", nil }
	a.githubRead = func(_ context.Context, token string) core.GitHubState {
		apiCalls.Add(1)
		if token == "invalid-fixture" {
			return core.GitHubState{Message: "GitHub 凭据无效或已过期"}
		}
		return core.GitHubState{Connected: true, Login: "chosen-account", Name: "Chosen", Updated: time.Now()}
	}
	tt := ui.NewTester(func() {
		a.panelCtx, a.panelCancel = context.WithCancel(context.Background())
		a.startModules(ui.Current())
		go a.githubWorker(ui.Current())
		ui.OnCleanup(a.panelCancel)
		ui.Button("invalid").OnClick(func() {
			a.GitHubToken.Set("invalid-fixture")
			a.requestGitHub(githubRequest{token: a.GitHubToken.Peek(), save: true})
		})
		ui.Button("cli").OnClick(func() { a.requestGitHub(githubRequest{useCLI: true, save: true}) })
		ui.Button("disconnect").OnClick(func() { a.requestGitHub(githubRequest{disconnect: true}) })
	}, 500, 300)
	defer tt.Close()
	if !a.GitHub.Peek().Demo || a.GitHub.Peek().Connected || cliCalls.Load() != 0 || apiCalls.Load() != 0 || secrets.loads.Load() != 0 {
		t.Fatal("default demo accessed an existing account")
	}
	if err := tt.Click("invalid"); err != nil {
		t.Fatal(err)
	}
	awaitUI(t, tt, func() bool { return !a.GitHub.Peek().Loading })
	if !a.GitHub.Peek().Demo || a.GitHubToken.Peek() != "" || a.GitHub.Peek().Message != "GitHub 凭据无效或已过期" {
		t.Fatal("failed connection replaced demo or retained password")
	}
	if err := tt.Click("cli"); err != nil {
		t.Fatal(err)
	}
	awaitUI(t, tt, func() bool { return a.GitHub.Peek().Connected })
	awaitUI(t, tt, func() bool { p, err := a.Store.LoadPanelPreferences(); return err == nil && p.GitHubConnected })
	if a.GitHub.Peek().Demo || a.GitHub.Peek().Login != "chosen-account" || cliCalls.Load() != 1 || secrets.loads.Load() != 0 {
		t.Fatal("explicit CLI connection failed")
	}
	if err := tt.Click("disconnect"); err != nil {
		t.Fatal(err)
	}
	awaitUI(t, tt, func() bool { return a.GitHub.Peek().Demo && !a.GitHub.Peek().Loading })
	awaitUI(t, tt, func() bool { p, err := a.Store.LoadPanelPreferences(); return err == nil && !p.GitHubConnected })
	if a.GitHubAutoConnect.Peek() {
		t.Fatal("disconnect kept account restore enabled")
	}
	assertGraph(t, tt)
}
func TestEnergyEqualCardsAndSingleLineHeading(t *testing.T) {
	a := testApp(t)
	a.Page.Set("energy")
	a.Energy.Set(energyFixture())
	tt := ui.NewTester(a.View, 1100, 680)
	defer tt.Close()
	left, _ := tt.Find("整机功率卡")
	right, _ := tt.Find("耗电记录卡")
	if left.W != right.W || left.H != right.H || left.Y != right.Y {
		t.Fatalf("unequal energy cards: %+v %+v", left, right)
	}
	heading, _ := tt.Find("页面标题区")
	if heading.H > 24 {
		t.Fatal("device subtitle remained in page heading", heading)
	}
	assertGraph(t, tt)
}
func clashRankFixture() core.ClashState {
	now := time.Now()
	state := core.ClashState{Controller: "http://127.0.0.1:9090", Connected: true, Ready: true, At: now, Message: "记录中 · 已排除直连"}
	start := core.ClashWindowStart(now)
	for hour := start; !hour.After(now); hour = hour.Add(time.Hour) {
		for i, app := range []string{"Editor", "Browser", "Terminal", "Docker"} {
			factor := int64(5 - i)
			n := int64(hour.Hour()%6 + 1)
			state.ProxyHistory.Records = append(state.ProxyHistory.Records, core.ClashProxyRecord{Hour: hour, Controller: state.Controller, App: app, Domain: fmt.Sprintf("service-%d.example.com", i+1), Upload: factor * n * (1 << 17), Download: factor * n * (1 << 20)})
		}
	}
	return state
}
func TestClashRankingTabsSearchAndChart(t *testing.T) {
	a := testApp(t)
	a.Modules.Set(append(a.Modules.Peek(), "clash"))
	a.Page.Set("clash")
	a.Clash.Set(clashRankFixture())
	tt := ui.NewTester(a.View, 1280, 860)
	defer tt.Close()
	for _, label := range []string{"近 3 天流量排行", "代理流量图表", "Editor"} {
		if _, ok := tt.Find(label); !ok {
			t.Fatal("missing traffic UI", label)
		}
	}
	rank, _ := tt.Find("近 3 天流量排行")
	chart, _ := tt.Find("每日代理用量")
	if rank.Y >= chart.Y || rank.Y > 300 || tt.HasText("代理流量趋势 · 每小时") {
		t.Fatal("rankings should precede charts and fit the first screen")
	}
	if err := tt.Click("网址"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("service-1.example.com") || tt.HasText("Editor") {
		t.Fatal("domain ranking did not switch")
	}
	if err := tt.Click("搜索"); err != nil {
		t.Fatal(err)
	}
	tt.Type("service-2")
	if !tt.HasText("service-2.example.com") || tt.HasText("service-1.example.com") {
		t.Fatal("traffic ranking search failed")
	}
	assertGraph(t, tt)
}

func TestClashConnectionFormFollowsStatus(t *testing.T) {
	a := testApp(t)
	a.Modules.Set(append(a.Modules.Peek(), "clash"))
	a.Page.Set("clash")
	state := clashRankFixture()
	a.Clash.Set(state)
	tt := ui.NewTester(a.View, 1280, 860)
	defer tt.Close()
	if _, ok := tt.Find("控制器地址"); ok || !tt.HasText("连接设置") {
		t.Fatal("connected dashboard retained the form or lost settings access")
	}
	state.Connected = false
	a.Clash.Set(state)
	tt.Frame()
	if _, ok := tt.Find("控制器地址"); !ok || !tt.HasText("保存并连接") {
		t.Fatal("disconnection did not restore the connection form")
	}
	state.Connected = true
	a.Clash.Set(state)
	tt.Frame()
	if _, ok := tt.Find("控制器地址"); ok {
		t.Fatal("reconnection did not hide the form")
	}
	if err := tt.Click("连接设置"); err != nil {
		t.Fatal(err)
	}
	if _, ok := tt.Find("控制器地址"); !ok || a.Page.Peek() != "settings" {
		t.Fatal("saved connection could not be edited from settings")
	}
	assertGraph(t, tt)
}

func TestClashMinutePublicationAndImmediateStatusChanges(t *testing.T) {
	now := time.Now()
	previous := core.ClashState{Connected: true, Message: "记录中"}
	state := previous
	state.ProxyHistory = clashRankFixture().ProxyHistory
	if clashShouldPublish(now.Add(5*time.Second), now, state, previous, false) {
		t.Fatal("background sample refreshed the dashboard too soon")
	}
	if !clashShouldPublish(now.Add(time.Minute), now, state, previous, false) || !clashShouldPublish(now, now, state, previous, true) {
		t.Fatal("scheduled or manual refresh was skipped")
	}
	state.Connected = false
	state.Message = "连接失败"
	if !clashShouldPublish(now, now, state, previous, false) {
		t.Fatal("connection error was delayed")
	}
}

func TestClashUnidentifiedTrafficRemainsAvailableByWebsite(t *testing.T) {
	a := testApp(t)
	a.Modules.Set(append(a.Modules.Peek(), "clash"))
	a.Page.Set("clash")
	state := core.ClashState{Controller: "local", Message: "记录中"}
	state.ProxyHistory.Records = []core.ClashProxyRecord{{Hour: time.Now().Truncate(time.Hour), Controller: "local", App: "未知软件", Domain: "downloads.example.com", Download: 1 << 20}}
	a.Clash.Set(state)
	tt := ui.NewTester(a.View, 1100, 680)
	defer tt.Close()
	if !tt.HasText("未识别来源") || tt.HasText("未知软件") || !tt.HasText("缺少进程信息") {
		t.Fatal("missing source is presented as an application")
	}
	if err := tt.Click("查看网址排行"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("downloads.example.com") || tt.HasText("未识别来源") {
		t.Fatal("unidentified traffic is absent from website ranking")
	}
	assertGraph(t, tt)
}
func TestRenderUpdatedIntegrations(t *testing.T) {
	dir := os.Getenv("ENVHOME_SCREENSHOTS")
	if dir == "" {
		t.Skip("set ENVHOME_SCREENSHOTS")
	}
	os.MkdirAll(dir, 0755)
	for _, page := range []string{"energy-unified", "github-demo", "clash-ranking", "clash-domain", "clash-unidentified", "clash-disconnected", "ports", "ports-confirmation"} {
		a := testApp(t)
		a.Energy.Set(energyFixture())
		a.Modules.Set(append(a.Modules.Peek(), "clash"))
		a.Clash.Set(clashRankFixture())
		switch page {
		case "energy-unified":
			a.Page.Set("energy")
		case "github-demo":
			a.Page.Set("github")
		case "ports", "ports-confirmation":
			localFixture(a)
			a.Page.Set("ports")
		default:
			a.Page.Set("clash")
		}
		if page == "clash-unidentified" {
			state := a.Clash.Peek()
			state.ProxyHistory.Records = append(state.ProxyHistory.Records, core.ClashProxyRecord{Hour: time.Now().Truncate(time.Hour), Controller: state.Controller, App: "未知软件", Domain: "downloads.example.com", Download: 24 << 20})
			a.Clash.Set(state)
		}
		if page == "clash-disconnected" {
			state := a.Clash.Peek()
			state.Connected = false
			state.Message = "尚未连接控制器"
			a.Clash.Set(state)
		}
		tt := ui.NewTester(a.View, 1280, 1000)
		tt.SetDark(true)
		if page == "ports-confirmation" {
			if err := tt.Click("结束 node 进程 40"); err != nil {
				t.Fatal(err)
			}
		}
		if page == "clash-domain" {
			if err := tt.Click("网址"); err != nil {
				t.Fatal(err)
			}
		}
		f, err := os.Create(filepath.Join(dir, page+".png"))
		if err != nil {
			t.Fatal(err)
		}
		err = png.Encode(f, tt.Image())
		f.Close()
		assertGraph(t, tt)
		tt.Close()
		if err != nil {
			t.Fatal(err)
		}
	}
}
