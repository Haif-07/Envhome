package desktop

import (
	"envhome/internal/core"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestClashOverviewHistoryAndNavigation(t *testing.T) {
	a := testApp(t)
	state := clashRankFixture()
	state.ProxyHistory.Records = append(state.ProxyHistory.Records,
		core.ClashProxyRecord{Hour: time.Now(), Controller: "other-controller", App: "Wrong app", Domain: "wrong.example.com", Download: 1 << 40},
		core.ClashProxyRecord{Hour: time.Now(), Controller: state.Controller, App: core.ClashUnidentifiedApp, Domain: "unidentified.example.com", Download: 1 << 20},
	)
	a.Clash.Set(state)
	tt := ui.NewTester(a.clashCard, 300, 620)
	defer tt.Close()
	for _, label := range []string{"总览三天代理用量", "总览 Clash 软件排行", "总览 Clash 网址排行", "总览 app Editor", "总览 domain service-1.example.com"} {
		if _, ok := tt.Find(label); !ok {
			t.Fatal("missing overview content", label)
		}
	}
	if tt.HasText("Wrong app") || tt.HasText("wrong.example.com") || !tt.HasText("未识别来源 · 1.0 MB") {
		t.Fatal("overview mixed controllers or dropped unidentified traffic")
	}
	a.Query.Set("old search")
	if err := tt.Click("总览 domain service-1.example.com"); err != nil {
		t.Fatal(err)
	}
	if a.Page.Peek() != "clash" || a.ClashGroup.Peek() != "domain" || a.Query.Peek() != "" {
		t.Fatal("domain row did not navigate to the correct ranking")
	}
	state.Connected = false
	state.Message = "控制器连接失败"
	a.Clash.Set(state)
	tt.Frame()
	if !tt.HasText("连接中断 · 保留记录") || !tt.HasText("Editor") {
		t.Fatal("disconnect lost history or was not explained")
	}
	state.Controller = "empty-controller"
	a.Clash.Set(state)
	tt.Frame()
	if !tt.HasText("—") || !tt.HasText("连接设置") || tt.HasText("Editor") {
		t.Fatal("controller change left another controller's records visible")
	}
	state.Connected, state.Ready = true, true
	a.Clash.Set(state)
	tt.Frame()
	if !tt.HasText("暂无代理流量") || !tt.HasText("0 B") || tt.HasText("连接设置") {
		t.Fatal("empty connected state should not request a connection")
	}
	assertGraph(t, tt)
}

func TestClashOverviewLongNamesFitNarrowCard(t *testing.T) {
	a := testApp(t)
	state := clashRankFixture()
	for i := range state.ProxyHistory.Records {
		state.ProxyHistory.Records[i].App += strings.Repeat("长软件名", 20)
		state.ProxyHistory.Records[i].Domain += strings.Repeat(".long-domain", 20)
	}
	a.Clash.Set(state)
	tt := ui.NewTester(a.clashCard, 258, 620)
	defer tt.Close()
	card, _ := tt.Find("总览 Clash 卡片")
	counts := map[string]int{}
	for _, item := range tt.AccessAll() {
		if strings.HasPrefix(item.Name, "总览 app ") || strings.HasPrefix(item.Name, "总览 domain ") {
			if item.Bounds.X < card.X || item.Bounds.X+item.Bounds.W > card.X+card.W || item.Bounds.Y+item.Bounds.H > card.Y+card.H || item.Bounds.H <= 0 {
				t.Fatal("rank row exceeds narrow card", item, card)
			}
			counts[strings.Fields(item.Name)[1]]++
		}
	}
	if counts["app"] != 2 || counts["domain"] != 2 {
		t.Fatal("overview must remain compact", counts)
	}
	assertGraph(t, tt)
}

func TestRenderClashOverview(t *testing.T) {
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
		a.DashboardCards.Set([]string{"clash", "energy", "github"})
		a.Clash.Set(clashRankFixture())
		a.Energy.Set(energyFixture())
		tt := ui.NewTester(a.View, 1280, 860)
		tt.SetDark(dark)
		suffix := "light"
		if dark {
			suffix = "dark"
		}
		file, err := os.Create(filepath.Join(dir, "overview-clash-"+suffix+".png"))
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
