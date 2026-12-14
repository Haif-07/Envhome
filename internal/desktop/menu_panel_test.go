package desktop

import (
	"bytes"
	"context"
	"envhome/internal/core"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestMenuTextContrastWithoutNativeVibrancy(t *testing.T) {
	l, d := menuThemes()
	luminance := func(c s.Color) float64 {
		linear := func(v uint8) float64 {
			x := float64(v) / 255
			if x <= .04045 {
				return x / 12.92
			}
			return math.Pow((x+.055)/1.055, 2.4)
		}
		return .2126*linear(c.R) + .7152*linear(c.G) + .0722*linear(c.B)
	}
	for _, theme := range []*ui.Theme{l, d} {
		// The headless renderer has no AppKit material. Check its opaque
		// fallback here; native frosted backgrounds need composited captures.
		for _, text := range []s.Color{theme.Text, theme.TextMuted, theme.Accent} {
			x, y := luminance(text), luminance(theme.Background)
			contrast := (max(x, y) + .05) / (min(x, y) + .05)
			if contrast < 4.5 {
				t.Fatalf("menu fallback text contrast %.2f is too low (dark=%v)", contrast, theme.Dark)
			}
		}
	}
}

func TestMenuDisabledModuleAndFooterNavigation(t *testing.T) {
	a := testApp(t)
	a.Energy.Set(energyFixture())
	opened := 0
	a.ShowDashboard = func() { opened++ }
	tt := ui.NewTester(a.MenuView, 420, 650)
	defer tt.Close()
	if err := tt.Click("菜单栏Clash"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("模块已关闭") || tt.HasText("软件流量排行") {
		t.Fatal("disabled module displayed data")
	}
	if err := tt.Click("打开模块设置"); err != nil {
		t.Fatal(err)
	}
	if a.Page.Peek() != "settings" || opened != 1 {
		t.Fatal("settings did not open")
	}
	if err := tt.Click("菜单栏GitHub"); err != nil {
		t.Fatal(err)
	}
	a.Query.Set("old-search")
	if err := tt.Click("打开完整面板"); err != nil {
		t.Fatal(err)
	}
	if a.Page.Peek() != "github" || a.Query.Peek() != "" || opened != 2 {
		t.Fatal("footer did not open selected page")
	}
	footer, _ := tt.Find("菜单栏设置")
	if footer.Y+footer.H > 650 || footer.Y < 550 {
		t.Fatal("footer overlapped scrolling content", footer)
	}
	assertGraph(t, tt)
}

func TestSoftwareIconCachesAcrossRemovalAndRecreation(t *testing.T) {
	a := testApp(t)
	a.Live = true
	var calls atomic.Int32
	var data bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, 64, 64))
	img.SetRGBA(32, 32, color.RGBA{R: 255, A: 255})
	if err := png.Encode(&data, img); err != nil {
		t.Fatal(err)
	}
	a.iconRead = func(context.Context, string, string) ([]byte, error) { calls.Add(1); return data.Bytes(), nil }
	shown := ui.NewSignal(true)
	tt := ui.NewTester(func() {
		a.panelCtx, a.panelCancel = context.WithCancel(context.Background())
		ui.OnCleanup(a.panelCancel)
		a.startSoftwareIcons(ui.Current())
		ui.Show(shown.Get, func() { a.softwareIcon("/Applications/Fixture.app", "Fixture", 24) })
	}, 100, 100)
	defer tt.Close()
	key := "/Applications/Fixture.app\x00fixture"
	awaitUI(t, tt, func() bool { return a.icons[key].Peek() != nil })
	shown.Set(false)
	tt.Frame()
	shown.Set(true)
	tt.Frame()
	if calls.Load() != 1 || a.icons[key].Peek() == nil {
		t.Fatal("recreated row reloaded its icon")
	}
	assertGraph(t, tt)
}

func TestMenuViewsStayFixedWhenWheeled(t *testing.T) {
	a := testApp(t)
	a.Modules.Set(append(a.Modules.Peek(), "clash"))
	a.Clash.Set(clashRankFixture())
	a.Energy.Set(energyFixture())
	a.MenuPanel.Set("clash")
	tt := ui.NewTester(a.MenuView, 420, 650)
	defer tt.Close()
	before, _ := tt.Find("菜单栏标题")
	tt.Scroll(ui.Point{X: 210, Y: 300}, 0, 350)
	after, _ := tt.Find("菜单栏标题")
	if before != after {
		t.Fatal("scroll moved the menu heading", before, after)
	}
	if err := tt.Click("菜单栏耗电"); err != nil {
		t.Fatal(err)
	}
	note, ok := tt.Find("整机功率 · 最近 5 分钟")
	if !ok || note.Y < after.Y+after.H || note.Y > 170 {
		t.Fatal("new view inherited the previous scroll offset", note)
	}
	assertGraph(t, tt)
}

func TestMenuFullListsFitAboveFooter(t *testing.T) {
	for _, panel := range []string{"energy", "github", "clash"} {
		t.Run(panel, func(t *testing.T) {
			a := testApp(t)
			a.Modules.Set(append(a.Modules.Peek(), "clash"))
			energy := energyFixture()
			for i := 0; i < 8; i++ {
				name := fmt.Sprintf("软件 %d · %s", i, strings.Repeat("长名称", 10))
				energy.Apps = append(energy.Apps, core.EnergyApp{ID: name, Name: name, WattHours: float64(i + 1)})
				energy.History.Records = append(energy.History.Records, core.EnergyRecord{Hour: energy.At.Truncate(time.Hour), ID: name, Name: name, WattHours: float64(i + 1)})
			}
			a.Energy.Set(energy)
			github := a.GitHub.Peek()
			for i := 0; i < 8; i++ {
				item := core.GitHubItem{URL: fmt.Sprintf("https://github.com/fixture/%d", i), Title: fmt.Sprintf("PR %d %s", i, strings.Repeat("Long title ", 12)), Repo: strings.Repeat("repository/", 12)}
				github.PRs = append(github.PRs, item)
				github.Actions = append(github.Actions, item)
			}
			a.GitHub.Set(github)
			clash := clashRankFixture()
			for i := 0; i < 8; i++ {
				clash.ProxyHistory.Records = append(clash.ProxyHistory.Records, core.ClashProxyRecord{Hour: time.Now().Truncate(time.Hour), Controller: clash.Controller, App: fmt.Sprintf("应用 %d %s", i, strings.Repeat("长名称", 10)), Domain: fmt.Sprintf("%d.%s.com", i, strings.Repeat("long-domain", 8)), Download: int64(i+1) * 1_000_000})
			}
			a.Clash.Set(clash)
			a.MenuPanel.Set(panel)
			tt := ui.NewTester(a.MenuView, 420, 650)
			defer tt.Close()
			footer, _ := tt.Find("打开完整面板")
			button, _ := tt.Find("菜单栏设置")
			icon, _ := tt.Find("菜单栏设置图标")
			if icon.X+icon.W/2 != button.X+button.W/2 || icon.Y+icon.H/2 != button.Y+button.H/2 {
				t.Fatal("settings icon is not centered", button, icon)
			}
			before := tt.AccessAll()
			counts := map[string]int{}
			for _, item := range before {
				if item.Role == ui.RoleScroll {
					t.Fatal("menu still has a scroll container")
				}
				if strings.HasPrefix(item.Name, "耗电排行 ") || strings.HasPrefix(item.Name, "流量排行 ") || item.Role == ui.RoleButton && strings.HasPrefix(item.Name, "PR ") {
					if item.Bounds.Y+item.Bounds.H >= footer.Y || item.Bounds.H == 0 {
						t.Fatal("ranking clipped or overlaps footer", item)
					}
					counts[panel]++
				}
			}
			if panel == "energy" && counts[panel] != 5 || panel == "clash" && counts[panel] != 3 {
				t.Fatal("ranking does not respect fixed capacity", counts)
			}
			tt.Scroll(ui.Point{X: 200, Y: 400}, 0, 600)
			after := tt.AccessAll()
			if len(before) != len(after) {
				t.Fatal("wheel changed fixed content")
			}
			for i := range before {
				if before[i].Bounds != after[i].Bounds {
					t.Fatal("wheel moved fixed content", before[i], after[i])
				}
			}
			assertGraph(t, tt)
		})
	}
}

func TestRenderMenuPanels(t *testing.T) {
	dir := os.Getenv("ENVHOME_SCREENSHOTS")
	if dir == "" {
		t.Skip("set ENVHOME_SCREENSHOTS")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	for _, panel := range []string{"energy", "github", "clash"} {
		for _, dark := range []bool{true, false} {
			a := testApp(t)
			a.Energy.Set(energyFixture())
			a.Modules.Set(append(a.Modules.Peek(), "clash"))
			a.Clash.Set(clashRankFixture())
			if fixtures := os.Getenv("ENVHOME_APP_ICON_FIXTURES"); fixtures != "" {
				state := a.Energy.Peek()
				for i, item := range []struct{ name, path, file string }{{"Safari", "/Applications/Safari.app", "safari.png"}, {"Terminal", "/System/Applications/Utilities/Terminal.app", "terminal.png"}} {
					data, err := os.ReadFile(filepath.Join(fixtures, item.file))
					if err != nil {
						t.Fatal(err)
					}
					icon, err := ui.DecodeBitmap(data)
					if err != nil {
						t.Fatal(err)
					}
					state.Apps[i].ID, state.Apps[i].Name = item.path, item.name
					state.History.Records[i].ID, state.History.Records[i].Name = item.path, item.name
					a.icons[item.path+"\x00"+strings.ToLower(item.name)] = ui.NewSignal[ui.ImageSource](icon)
					a.icons["\x00"+strings.ToLower(item.name)] = ui.NewSignal[ui.ImageSource](icon)
				}
				a.Energy.Set(state)
				clash := a.Clash.Peek()
				for i := range clash.ProxyHistory.Records {
					if clash.ProxyHistory.Records[i].App == "Editor" {
						clash.ProxyHistory.Records[i].App = "Safari"
					}
				}
				a.Clash.Set(clash)
			}
			a.MenuPanel.Set(panel)
			tt := ui.NewTester(a.MenuView, 420, 650)
			tt.SetDark(dark)
			suffix := "light"
			if dark {
				suffix = "dark"
			}
			file, err := os.Create(filepath.Join(dir, "menu-"+panel+"-"+suffix+".png"))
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
}
