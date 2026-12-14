package desktop

import (
	"os"
	"testing"
	"time"

	"envhome/internal/core"
	"envhome/internal/systemprobe"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Deliberately synthetic data, used only by tests and preview exports.
func dashboardFixture() core.SystemState {
	var accumulator core.SystemAccumulator
	now := time.Date(2026, 12, 14, 10, 32, 0, 0, time.FixedZone("CST", 8*3600))
	var state core.SystemState
	var received, sent, user, system, idle uint64
	for index := range 61 {
		busy := uint64(15 + (index*7)%60)
		if index == 60 {
			busy = 40
		}
		user += busy * 3 / 4
		system += busy - busy*3/4
		idle += 100 - busy
		received += uint64(1024 * (120 + (index*13)%220))
		sent += uint64(1024 * (10 + (index*7)%70))
		state = accumulator.Add(now.Add(time.Duration(index)*time.Second), systemprobe.Snapshot{
			CPUAvailable: true, CPUUser: user, CPUSystem: system, CPUIdle: idle,
			MemoryAvailable: true, MemoryTotal: 24 << 30, MemoryUsed: uint64(14<<30) + uint64(index)*(1<<20),
			DiskAvailable: true, DiskTotal: 460 << 30, DiskFree: 190 << 30,
			NetworkAvailable: true, Interfaces: []systemprobe.InterfaceCounters{{Name: "en0", Received: received, Sent: sent}},
			BatteryPresent: true, BatteryPercent: 89, ThermalState: "nominal",
		})
	}
	return state
}

func TestDashboardLiveUpdateDoesNotRecreateControls(t *testing.T) {
	a := testApp(t)
	a.System.Set(dashboardFixture())
	tt := ui.NewTester(a.View, 1280, 860)
	t.Cleanup(tt.Close)
	for _, text := range []string{"系统状态", "40.0%", "正常", "当前不显示摄氏度读数", "GitHub", "本地项目", "端口与进程", "Docker 状态", "5 条变量设置"} {
		if !tt.HasText(text) {
			t.Fatalf("dashboard missing %s", text)
		}
	}
	if err := tt.Focus("查看CPU详情"); err != nil {
		t.Fatal(err)
	}
	remakes := len(tt.Remakes())
	state := a.System.Peek()
	state.CPUPercent = 72.3
	state.Reading.BatteryPresent = false
	state.Reading.ThermalState = "serious"
	a.System.Set(state)
	tt.Frame()
	if !tt.HasText("72.3%") || !tt.HasText("较热") || !tt.HasText("无电池") {
		t.Fatal("real-time bindings did not update")
	}
	if len(tt.Remakes()) != remakes {
		t.Fatal("sampling recreated dynamic dashboard content")
	}
	if !tt.Focused("查看CPU详情") {
		t.Fatal("sampling lost dashboard control focus")
	}
	state.Error = "采集失败"
	a.System.Set(state)
	tt.Frame()
	if !tt.HasText("读取异常") || !tt.HasText("72.3%") || !tt.HasText("采集失败；保留 10:33:00 的数据。") {
		t.Fatal("failure must explain retained data")
	}
	tt.Resize(1100, 680)
	tt.SetDark(true)
	assertGraph(t, tt)
}

func TestNetworkGraphDrawsBothRatesWithInitialMissingSample(t *testing.T) {
	a := testApp(t)
	a.System.Set(dashboardFixture())
	tt := ui.NewTester(func() { a.sparkline("network", s.Palette.Accent) }, 240, 64)
	defer tt.Close()
	img := tt.Image()
	blue, purple := 0, 0
	for y := img.Bounds().Min.Y; y < img.Bounds().Max.Y; y++ {
		for x := img.Bounds().Min.X; x < img.Bounds().Max.X; x++ {
			r, g, b, _ := img.At(x, y).RGBA()
			if b > r+10000 && g > r {
				blue++
			}
			if b > r+10000 && r > g+1000 {
				purple++
			}
		}
	}
	if blue < 20 || purple < 20 {
		t.Fatalf("initial missing rate blanked the graph: download=%d upload=%d", blue, purple)
	}
	assertGraph(t, tt)
}

func TestDashboardNavigationRemountAndNoWrites(t *testing.T) {
	a := testApp(t)
	a.DashboardCards.Set([]string{"environment", "system-cpu"})
	a.System.Set(dashboardFixture())
	tt := ui.NewTester(a.View, 1280, 860)
	t.Cleanup(tt.Close)
	if err := tt.Click("管理变量与 PATH"); err != nil {
		t.Fatal(err)
	}
	if a.Page.Peek() != "environment" {
		t.Fatal("environment card did not navigate")
	}
	if err := tt.Click("总览"); err != nil {
		t.Fatal(err)
	}
	state := a.System.Peek()
	state.CPUPercent = 18.5
	a.System.Set(state)
	tt.Frame()
	if !tt.HasText("18.5%") {
		t.Fatal("remounted system card lost its bindings")
	}
	if _, err := os.Stat(a.Store.Root()); !os.IsNotExist(err) {
		t.Fatal("dashboard navigation wrote configuration files")
	}
	assertGraph(t, tt)
}

func TestDashboardActionsFitDefaultWindow(t *testing.T) {
	a := testApp(t)
	a.System.Set(dashboardFixture())
	localFixture(a)
	tt := ui.NewTester(a.View, 1280, 860)
	defer tt.Close()
	for _, label := range []string{"查看本地项目", "查看端口与进程", "查看 Docker", "查看耗电排行与历史"} {
		bounds, ok := tt.Find(label)
		if !ok || bounds.W <= 0 {
			t.Fatalf("dashboard action missing: %s %+v", label, bounds)
		}
	}

	assertGraph(t, tt)
}
