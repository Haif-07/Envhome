package desktop

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestReferenceSidebarSelectionAndKeyboardNavigation(t *testing.T) {
	a := testApp(t)
	a.Page.Set("tools")
	tt := ui.NewTester(a.View, 1100, 680)
	defer tt.Close()
	checkSelection := func(label string) {
		t.Helper()
		row, ok := tt.Find(label)
		if !ok || row.X >= sidebarWidth {
			t.Fatalf("missing navigation row: %s %+v", label, row)
		}
		pixel := tt.Image().RGBAAt(int(sidebarWidth-20), int(row.Y+row.H/2))
		if pixel.R != 55 || pixel.G != 127 || pixel.B != 243 {
			t.Fatalf("selected navigation must stay blue: %s %+v", label, pixel)
		}
	}
	for _, dark := range []bool{false, true} {
		tt.SetDark(dark)
		if err := tt.Click("搜索"); err != nil {
			t.Fatal(err)
		}
		checkSelection("开发工具")
		if err := tt.Click("开发工具"); err != nil {
			t.Fatal(err)
		}
		tt.Key(0, ui.KeyDown)
		if a.Page.Peek() != "environment" {
			t.Fatal("custom icon tiles broke keyboard navigation")
		}
		checkSelection("环境变量")
		a.Page.Set("tools")
		tt.Frame()
	}
	settings, ok := tt.Find("设置")
	if !ok || settings.X >= sidebarWidth || settings.Y < 600 || settings.Y+settings.H > 680 {
		t.Fatalf("settings must stay in the sidebar footer: %+v", settings)
	}
	assertGraph(t, tt)
}

func TestSidebarGroupOrderAndFooterUtilities(t *testing.T) {
	a := testApp(t)
	a.Modules.Set(append(a.Modules.Peek(), "clash"))
	tt := ui.NewTester(a.View, 1100, 680)
	defer tt.Close()
	var previousY float32
	for _, group := range []struct{ title, first string }{
		{"使用统计", "软件耗电"}, {"开发工作", "本地项目"}, {"开发环境", "开发工具"}, {"系统管理", "系统状态"},
	} {
		header, ok := tt.Find(group.title + "分组标题")
		if !ok || header.Y <= previousY {
			t.Fatal("group is missing or out of order", group.title, header)
		}
		first, ok := tt.Find(group.first)
		if !ok || first.Y < header.Y+header.H {
			t.Fatal("item is outside its group", group.first, first)
		}
		previousY = first.Y
	}
	for _, label := range []string{"变更记录", "设置"} {
		bounds, ok := tt.Find(label)
		if !ok || bounds.Y < 600 || bounds.Y+bounds.H > 680 {
			t.Fatal("footer utility is not visible", label, bounds)
		}
	}
	assertGraph(t, tt)
}

func TestRenderReferenceSidebar(t *testing.T) {
	dir := os.Getenv("ENVHOME_SCREENSHOTS")
	if dir == "" {
		t.Skip("set ENVHOME_SCREENSHOTS")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	for _, variant := range []struct {
		name            string
		dark, collapsed bool
		width, height   float32
	}{{"sidebar-light", false, false, 1280, 860}, {"sidebar-dark", true, false, 1280, 860}, {"sidebar-small", true, false, 1100, 680}, {"sidebar-collapsed", true, true, 1100, 680}} {
		a := testApp(t)
		a.System.Set(dashboardFixture())
		a.SidebarCollapsed.Set(variant.collapsed)
		tt := ui.NewTester(a.View, variant.width, variant.height)
		tt.SetTitleBar(ui.TitleBar{Bottom: 44, Left: 88, ControlsLeft: 20, Height: 52})
		tt.SetDark(variant.dark)
		file, err := os.Create(filepath.Join(dir, variant.name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		err = png.Encode(file, tt.Image())
		file.Close()
		tt.Close()
		if err != nil {
			t.Fatal(err)
		}
	}
}

func TestSidebarHidesCompletelyAndRestoresWithoutLosingPage(t *testing.T) {
	a := testApp(t)
	a.Page.Set("environment")
	tt := ui.NewTester(a.View, 1280, 860)
	defer tt.Close()
	tt.SetTitleBar(ui.TitleBar{Bottom: 44, Left: 88, ControlsLeft: 20, Height: 52})
	initial, ok := tt.Find("显示或隐藏侧栏")
	if !ok || initial.X < sidebarWidth-48 || initial.X+initial.W > sidebarWidth-8 {
		t.Fatalf("missing sidebar toolbar: %+v", initial)
	}
	heading, ok := tt.Find("页面标题区")
	if !ok || heading.X != sidebarWidth+26 {
		t.Fatalf("title must follow the sidebar divider: %+v", heading)
	}
	for range 4 {
		if err := tt.Click("显示或隐藏侧栏"); err != nil {
			t.Fatal(err)
		}
		collapsed, ok := tt.Find("显示或隐藏侧栏")
		if !ok || collapsed.X < 88 || collapsed.X >= initial.X || collapsed.Y != initial.Y {
			t.Fatalf("hidden sidebar or native controls overlap: %+v", collapsed)
		}
		if _, ok := tt.Find("主导航"); ok {
			t.Fatal("hidden sidebar still renders an icon rail")
		}
		if a.Page.Peek() != "environment" || !tt.HasText("JAVA_HOME") {
			t.Fatal("collapse replaced page content")
		}
		if err := tt.Click("搜索"); err != nil {
			t.Fatal(err)
		}
		tt.Type("JAVA_HOME")
		if !tt.HasText("1 条变量设置") {
			t.Fatal("search stopped working with hidden sidebar")
		}
		a.Query.Set("")
		tt.Frame()
		if err := tt.Click("显示或隐藏侧栏"); err != nil {
			t.Fatal(err)
		}
		restored, ok := tt.Find("显示或隐藏侧栏")
		if !ok || restored != initial {
			t.Fatalf("sidebar did not restore its width: %+v / %+v", restored, initial)
		}
	}
	assertGraph(t, tt)
}

func TestSearchOnlyAppearsOnFilterablePages(t *testing.T) {
	a := testApp(t)
	tt := ui.NewTester(a.View, 1280, 860)
	defer tt.Close()
	for _, page := range []string{"overview", "system", "settings", "clash", "environment", "tools", "startup", "projects", "ports", "docker", "github", "energy", "path", "history"} {
		a.Page.Set(page)
		tt.Frame()
		_, search := tt.Find("搜索")
		if search != (pageSearchPlaceholder(page) != "") {
			t.Fatalf("incorrect search visibility on %s", page)
		}
		if tt.HasText("工作台 / 总览") || tt.HasText("开发者面板") {
			t.Fatal("oversized global heading returned")
		}
		for _, label := range []string{"最小化窗口", "最大化 / 恢复窗口", "最小化", "最大化"} {
			if _, found := tt.Find(label); found {
				t.Fatalf("duplicate native window action: %s", label)
			}
		}
	}
	assertGraph(t, tt)
}

func TestScrollingCannotPaintOverCompactToolbar(t *testing.T) {
	a := testApp(t)
	a.System.Set(dashboardFixture())
	tt := ui.NewTester(a.View, 1100, 680)
	defer tt.Close()
	tt.SetDark(true)
	point := ui.Point{X: 750, Y: 550}
	tt.Scroll(point, 0, 0)
	before := tt.Image()
	actionBefore, ok := tt.Find("查看 Docker")
	if !ok {
		t.Fatal("missing dashboard content")
	}
	tt.Scroll(point, 0, 600)
	actionAfter, ok := tt.Find("查看 Docker")
	if !ok || actionAfter.Y == actionBefore.Y {
		t.Fatal("dashboard did not scroll")
	}
	after := tt.Image()
	for y := 0; y < 60; y++ {
		for x := int(sidebarWidth); x < 1100; x++ {
			if before.RGBAAt(x, y) != after.RGBAAt(x, y) {
				t.Fatalf("scroll painted over toolbar at %d,%d", x, y)
			}
		}
	}
	if err := tt.Click("显示或隐藏侧栏"); err != nil {
		t.Fatal("toolbar became covered after scrolling:", err)
	}
	assertGraph(t, tt)
}

func TestOfflinePreviewRefreshCannotStart(t *testing.T) {
	a := testApp(t)
	a.Page.Set("startup")
	tt := ui.NewTester(a.View, 1280, 860)
	defer tt.Close()
	if _, found := tt.Find("刷新登录应用"); found {
		t.Fatal("offline preview exposes live login scan")
	}
	if err := tt.Click("刷新"); err != nil {
		t.Fatal(err)
	}
	if a.Busy.Peek() || a.Error.Peek() != "" {
		t.Fatal("offline preview scan started")
	}
	if !tt.HasText("com.example.sync") {
		t.Fatal("launch agents must remain available")
	}
	assertGraph(t, tt)
}
