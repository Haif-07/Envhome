package desktop

import (
	"envhome/internal/core"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestEnergyOverviewHistorySwitchAndNavigation(t *testing.T) {
	a := testApp(t)
	state := energyFixture()
	state.History.Records = append(state.History.Records, core.EnergyRecord{Hour: state.At, ID: "exited", Name: "已退出的软件", WattHours: 1.25})
	state.Apps[0].Available = false
	a.Energy.Set(state)
	tt := ui.NewTester(a.energyCard, 300, 650)
	defer tt.Close()
	if !tt.HasText("1.950 Wh") || !tt.HasText("已退出的软件") || tt.HasText("node") || !tt.HasText("12.4 W") {
		t.Fatal("today should include exited software and display the top three history records", tt.Texts())
	}
	if err := tt.Click("总览耗电实时"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("1.10 W") || tt.HasText("Editor") || tt.HasText("已退出的软件") || !tt.HasText("1.950 Wh") {
		t.Fatal("real-time mode must exclude unavailable readings and preserve the daily total")
	}
	if err := tt.Click("总览耗电软件 Browser"); err != nil {
		t.Fatal(err)
	}
	if a.Page.Peek() != "energy" || a.Query.Peek() != "Browser" || a.EnergyPeriod.Peek() != "live" {
		t.Fatal("software click did not open its record in the selected period")
	}
	if err := tt.Click("查看耗电排行与历史"); err != nil {
		t.Fatal(err)
	}
	if a.Query.Peek() != "" {
		t.Fatal("complete ranking retained the software filter")
	}
	state.Error = "暂不可读"
	a.Energy.Set(state)
	tt.Frame()
	if !tt.HasText("实时功率暂不可读") || !tt.HasText("读取异常 · 保留记录") || !tt.HasText("1.950 Wh") || tt.HasText("1.10 W") {
		t.Fatal("failed sampling must retain history and hide stale live readings")
	}
	if err := tt.Click("总览耗电今日"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("已退出的软件") {
		t.Fatal("history should remain accessible after a sampling failure")
	}
	a.Energy.Set(core.EnergyState{})
	tt.Frame()
	if !tt.HasText("暂无今日耗电记录") || !tt.HasText("— Wh") || !tt.HasText("正在读取") {
		t.Fatal("initial state displayed measured values")
	}
	assertGraph(t, tt)
}

func TestEnergyOverviewNarrowCardAlignment(t *testing.T) {
	a := testApp(t)
	state := energyFixture()
	for i := range state.History.Records {
		state.History.Records[i].Name += strings.Repeat("长软件名称", 20)
	}
	a.Energy.Set(state)
	tt := ui.NewTester(a.energyCard, 258, 650)
	defer tt.Close()
	card, _ := tt.Find("总览耗电卡片")
	footer, _ := tt.Find("查看耗电排行与历史")
	var previous ui.Rect
	count := 0
	for _, item := range tt.AccessAll() {
		if strings.HasPrefix(item.Name, "总览耗电软件 ") {
			r := item.Bounds
			if r.X < card.X || r.X+r.W > card.X+card.W || r.Y+r.H > footer.Y || r.H != 50 {
				t.Fatal("ranking row clipped or exceeded the card", r, card, footer)
			}
			if count > 0 && (r.X != previous.X || r.W != previous.W || r.H != previous.H) {
				t.Fatal("ranking rows are not aligned", r, previous)
			}
			previous = r
			count++
		}
	}
	if count != 3 {
		t.Fatal("overview must show three software records", count)
	}
	assertGraph(t, tt)
}

func TestRenderEnergyOverview(t *testing.T) {
	dir := os.Getenv("ENVHOME_SCREENSHOTS")
	if dir == "" {
		t.Skip("set ENVHOME_SCREENSHOTS")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	for _, dark := range []bool{false, true} {
		a := testApp(t)
		a.Modules.Set(append(a.Modules.Peek(), "clash"))
		a.DashboardCards.Set([]string{"energy", "clash", "github"})
		a.Energy.Set(energyFixture())
		a.Clash.Set(clashRankFixture())
		tt := ui.NewTester(a.View, 1280, 860)
		tt.SetDark(dark)
		suffix := "light"
		if dark {
			suffix = "dark"
		}
		file, err := os.Create(filepath.Join(dir, "overview-energy-"+suffix+".png"))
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
