package desktop

import (
	"envhome/internal/core"
	"github.com/egoist/mygo/ui"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func energyFixture() core.EnergyState {
	now := time.Date(2026, 12, 14, 10, 30, 0, 0, time.Local)
	state := core.EnergyState{At: now, MachineWatts: 12.4, MachineAvailable: true, Ready: true, Source: "系统功率读数", Readable: 280, Unreadable: 90, Apps: []core.EnergyApp{{ID: "/Applications/Editor.app", Name: "Editor", Watts: 2.4, WattHours: .4, Available: true}, {ID: "/Applications/Browser.app", Name: "Browser", Watts: 1.1, WattHours: .2, Available: true}, {ID: "/usr/local/bin/node", Name: "node", Watts: .6, WattHours: .1, Available: true}}}
	for i := 0; i < 61; i++ {
		state.Points = append(state.Points, core.EnergyPoint{At: now.Add(time.Duration(i-60) * time.Second), Watts: 8 + float64(i%10)*.7, Available: true})
	}
	for _, app := range state.Apps {
		state.History.Records = append(state.History.Records, core.EnergyRecord{Hour: now.Truncate(time.Hour), ID: app.ID, Name: app.Name, WattHours: app.WattHours})
	}
	return state
}
func TestEnergyMenuSharedStateAndThreePanels(t *testing.T) {
	a := testApp(t)
	a.Energy.Set(energyFixture())
	a.Modules.Set(append(a.Modules.Peek(), "clash"))
	a.Clash.Set(clashRankFixture())
	tt := ui.NewTester(a.MenuView, 420, 650)
	defer tt.Close()
	if !tt.HasText("12.4") || !tt.HasText("软件排行") || !tt.HasText("0.400 Wh") {
		t.Fatal("energy panel missing", tt.Texts())
	}
	state := a.Energy.Peek()
	state.MachineWatts = 9.8
	a.Energy.Set(state)
	tt.Frame()
	if !tt.HasText("9.8") {
		t.Fatal("menu did not follow shared power")
	}
	if err := tt.Click("菜单栏GitHub"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("@octo-demo") || !tt.HasText("演示数据") || !tt.HasText("Actions 构建") || tt.HasText("软件排行") {
		t.Fatal("GitHub view missing or energy retained", tt.Texts())
	}
	if err := tt.Click("菜单栏Clash"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("近 3 天 · 仅代理流量") || !tt.HasText("软件流量排行") || !tt.HasText("网址流量排行") || tt.HasText("@octo-demo") {
		t.Fatal("Clash view missing or wrong history", tt.Texts())
	}
	if err := tt.Click("菜单栏耗电"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("菜单栏耗电实时"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("2.40 W") || tt.HasText("0.400 Wh") {
		t.Fatal("real-time ranking did not switch")
	}
	assertGraph(t, tt)
}
func TestMonitorPagesAndDockerConfirmation(t *testing.T) {
	a := testApp(t)
	a.Energy.Set(energyFixture())
	a.Page.Set("energy")
	tt := ui.NewTester(a.View, 1280, 860)
	defer tt.Close()
	if !tt.HasText("12.4 W") {
		t.Fatal("energy missing")
	}
	if err := tt.Click("今日耗电"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("0.400 Wh") {
		t.Fatal("history ranking missing")
	}
	if err := tt.Click("搜索"); err != nil {
		t.Fatal(err)
	}
	tt.Type("Browser")
	if tt.HasText("Editor") {
		t.Fatal("energy search ignored")
	}
	a.Query.Set("")
	a.Page.Set("docker")
	a.Docker.Set(core.DockerState{Running: true, Version: "27.5", Containers: []core.Container{{ID: strings.Repeat("a", 64), Name: "api", Image: "node:22", State: "running", Status: "Up", Ports: "8080 → 3000"}}})
	tt.Frame()
	if err := tt.Click("停止容器"); err != nil {
		t.Fatal(err)
	}
	if a.DockerPending.Peek() == nil || !tt.HasText("停止这个容器？") {
		t.Fatal("missing confirmation")
	}
	if err := tt.Click("取消"); err != nil {
		t.Fatal(err)
	}
	if a.DockerPending.Peek() != nil {
		t.Fatal("cancel left pending")
	}
	a.Page.Set("path")
	tt.Frame()
	if !tt.HasText("终端命令搜索路径") {
		t.Fatal("PATH page missing")
	}
	a.Page.Set("github")
	tt.Frame()
	if !tt.HasText("验证并连接") {
		t.Fatal("GitHub connect missing")
	}
	assertGraph(t, tt)
}
func TestRenderMonitorScreens(t *testing.T) {
	dir := os.Getenv("ENVHOME_SCREENSHOTS")
	if dir == "" {
		t.Skip("set ENVHOME_SCREENSHOTS")
	}
	os.MkdirAll(dir, 0755)
	for _, page := range []string{"energy", "menu-energy", "github", "docker", "path", "overview-energy", "settings-menu"} {
		a := testApp(t)
		a.Energy.Set(energyFixture())
		a.System.Set(dashboardFixture())
		a.GitHub.Set(core.GitHubState{Connected: true, Login: "demo", Name: "Demo", Contributions: 260, PRCount: 2, IssueCount: 1, PRs: []core.GitHubItem{{Title: "Review API changes", URL: "https://github.com/demo/api/pull/8", Repo: "demo/api"}}, Actions: []core.GitHubItem{{Title: "CI build", Repo: "demo/api", Status: "success", URL: "https://github.com/demo/api/actions/runs/1"}}, Repos: []core.GitHubRepo{{Name: "demo/api", URL: "https://github.com/demo/api", Stars: 128, Delta: 3, DeltaKnown: true}}})
		for i := 0; i < 365; i++ {
			state := a.GitHub.Peek()
			state.Days = append(state.Days, core.ContributionDay{Date: "2026-12-14", Count: i % 9})
			a.GitHub.Set(state)
		}
		a.Docker.Set(core.DockerState{Running: true, Provider: "Docker Desktop", Context: "desktop-linux", Version: "27.5", DiskAvailable: true, ImagesCount: 2, VolumesCount: 1, CacheCount: 3, ImagesBytes: 2 << 30, VolumesBytes: 512 << 20, CacheBytes: 256 << 20, Containers: []core.Container{{ID: strings.Repeat("a", 64), Name: "api", Image: "node:22-alpine", State: "running", Status: "Up 2 hours", Ports: "127.0.0.1:8080 → 3000/tcp", StatsAvailable: true, CPUAvailable: true, CPUPercent: 2.3, Memory: 128 << 20, MemoryLimit: 2 << 30}, {ID: strings.Repeat("b", 64), Name: "postgres", Image: "postgres:17", State: "exited", Status: "Exited"}}})
		view := a.View
		width, height := float32(1280), float32(860)
		a.Page.Set(page)
		if page == "overview-energy" {
			a.Page.Set("overview")
		}
		if page == "settings-menu" {
			a.Page.Set("settings")
		}
		if page == "menu-energy" {
			view = a.MenuView
			width, height = 410, 580
		}
		tt := ui.NewTester(view, width, height)
		tt.SetDark(true)
		file, err := os.Create(filepath.Join(dir, page+".png"))
		if err != nil {
			t.Fatal(err)
		}
		err = png.Encode(file, tt.Image())
		file.Close()
		assertGraph(t, tt)
		tt.Close()
		if err != nil {
			t.Fatal(err)
		}
	}
}

func TestEnergyStateAcrossWindowEngines(t *testing.T) {
	a := testApp(t)
	a.Energy.Set(energyFixture())
	a.Page.Set("energy")
	panel := ui.NewTester(a.View, 1280, 860)
	defer panel.Close()
	menu := ui.NewTester(a.MenuView, 410, 580)
	defer menu.Close()
	state := a.Energy.Peek()
	state.MachineWatts = 9.8
	a.Energy.Set(state)
	panel.Frame()
	menu.Frame()
	if !panel.HasText("9.8 W") || !menu.HasText("9.8") {
		t.Fatal("windows did not share energy")
	}
	menu.Close()
	state.MachineWatts = 7.1
	a.Energy.Set(state)
	panel.Frame()
	if !panel.HasText("7.1 W") {
		t.Fatal("closing menu disposed panel state")
	}
	assertGraph(t, panel)
}
