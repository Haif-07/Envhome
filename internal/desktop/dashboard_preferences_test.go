package desktop

import (
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestDashboardEditorCancelAndPersistentCardOrder(t *testing.T) {
	a := testApp(t)
	a.DashboardCards.Set([]string{"energy", "github", "startup", "projects"})
	original := slices.Clone(a.DashboardCards.Peek())
	tt := ui.NewTester(a.View, 1280, 860)
	defer tt.Close()
	customize := func() {
		t.Helper()
		for _, label := range []string{"自定义总览", "显示GitHub卡片", "上移本地项目", "两列"} {
			if err := tt.Click(label); err != nil {
				t.Fatal(err)
			}
		}
	}
	customize()
	if err := tt.Click("取消"); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(a.DashboardCards.Peek(), original) || a.DashboardColumns.Peek() != 0 {
		t.Fatal("cancel changed dashboard")
	}
	if _, err := os.Stat(a.Store.Root()); !os.IsNotExist(err) {
		t.Fatal("cancel persisted drafts")
	}
	customize()
	if err := tt.Click("完成"); err != nil {
		t.Fatal(err)
	}
	if tt.HasText("查看 GitHub") || !a.enabledPeek("github") || a.moduleContext("github") == nil {
		t.Fatal("hiding a card disabled its feature")
	}
	awaitUI(t, tt, func() bool {
		p, err := a.Store.LoadPanelPreferences()
		return err == nil && !slices.Contains(p.DashboardCards, "github") && p.DashboardColumns == 2
	})
	prefs, err := a.Store.LoadPanelPreferences()
	if err != nil {
		t.Fatal(err)
	}
	if slices.Index(prefs.DashboardCards, "projects") >= slices.Index(prefs.DashboardCards, "startup") {
		t.Fatal("reordered card not saved")
	}
	reopened := New(a.Scanner, a.Store, false)
	if !slices.Equal(reopened.DashboardCards.Peek(), prefs.DashboardCards) || reopened.DashboardColumns.Peek() != 2 {
		t.Fatal("app restart lost customization")
	}
	cards := slices.Clone(a.DashboardCards.Peek())
	a.Modules.Set([]string{})
	tt.Frame()
	if !slices.Equal(a.DashboardCards.Peek(), cards) {
		t.Fatal("disabled modules erased layout")
	}
	assertGraph(t, tt)
}

func TestDeveloperPagesKeepPrimaryActionsAndMoreMenu(t *testing.T) {
	a := testApp(t)
	a.Page.Set("tools")
	executable := filepath.Join(t.TempDir(), "go")
	if err := os.WriteFile(executable, []byte("#!/bin/sh\nexit 0\n"), 0755); err != nil {
		t.Fatal(err)
	}
	snapshot := a.Snapshot.Peek()
	snapshot.Tools[0].Path, snapshot.Tools[0].RealPath = executable, executable
	a.Snapshot.Set(snapshot)
	tt := ui.NewTester(a.View, 1100, 680)
	defer tt.Close()
	if err := tt.Click("Go"); err != nil {
		t.Fatal(err)
	}
	for _, label := range []string{"在 Finder 中查看 Go", "复制 Go 安装路径", "查看 Go 相关变量"} {
		bounds, ok := tt.Find(label)
		if !ok || bounds.Y+bounds.H > 680 {
			t.Fatalf("tool action outside compact window: %s %+v", label, bounds)
		}
	}
	for _, label := range []string{"切换到此版本…", "检查工具新版", "最新参考版本"} {
		if tt.HasText(label) {
			t.Fatal("version management returned", label)
		}
	}
	if !tt.HasText("1.27.3") || !tt.HasText("本机安装") {
		t.Fatal("missing installation information")
	}
	if err := tt.Click("复制 Go 安装路径"); err != nil {
		t.Fatal(err)
	}
	if a.Pending.Peek() != nil {
		t.Fatal("read-only installation page created a write plan")
	}

	a.Page.Set("startup")
	tt.Frame()
	if err := tt.Click("com.example.sync"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("禁用 com.example.sync"); err != nil {
		t.Fatal(err)
	}
	if a.StartupPending.Peek() == nil || a.RemovingStartup.Peek() {
		t.Fatal("startup primary action no longer confirms disabling")
	}
	if err := tt.Click("取消"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("更多操作 com.example.sync"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("移除并备份…"); err != nil {
		t.Fatal(err)
	}
	if !a.RemovingStartup.Peek() || a.StartupPending.Peek() == nil {
		t.Fatal("more menu bypassed removal confirmation")
	}
	if err := tt.Click("取消"); err != nil {
		t.Fatal(err)
	}
	a.Page.Set("environment")
	tt.Frame()
	if err := tt.Click("PATH 检查"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("终端命令搜索路径") {
		t.Fatal("PATH did not stay within environment module")
	}
	if err := tt.Click("变量"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("JAVA_HOME") {
		t.Fatal("variables did not return")
	}
	assertGraph(t, tt)
}

func TestRenderDeveloperDetailPages(t *testing.T) {
	dir := os.Getenv("ENVHOME_SCREENSHOTS")
	if dir == "" {
		t.Skip("set ENVHOME_SCREENSHOTS")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	for _, page := range []string{"tools-detail", "environment-detail", "environment-path-visible", "startup-detail", "environment-path-tab", "dashboard-customize"} {
		a := testApp(t)
		switch page {
		case "tools-detail":
			a.Page.Set("tools")
			a.SelectedTool.Set("go")
		case "environment-detail":
			a.Page.Set("environment")
			a.SelectedVariable.Set("java")
		case "environment-path-visible":
			a.Page.Set("environment")
			a.SelectedVariable.Set("terminal:PATH")
		case "startup-detail":
			a.Page.Set("startup")
			a.SelectedStartup.Set("agent")
		case "environment-path-tab":
			a.Page.Set("path")
		}
		tt := ui.NewTester(a.View, 1100, 680)
		tt.SetDark(true)
		if page == "dashboard-customize" {
			if err := tt.Click("自定义总览"); err != nil {
				t.Fatal(err)
			}
		}
		file, err := os.Create(filepath.Join(dir, page+".png"))
		if err != nil {
			t.Fatal(err)
		}
		if err := png.Encode(file, tt.Image()); err != nil {
			t.Fatal(err)
		}
		file.Close()
		tt.Close()
	}
}

func TestDashboardDragReordersDraftAndKeepsCancel(t *testing.T) {
	a := testApp(t)
	a.DashboardCards.Set([]string{"system-cpu", "system-memory", "system-disk"})
	tt := ui.NewTester(a.View, 1100, 774)
	defer tt.Close()
	if err := tt.Click("自定义总览"); err != nil {
		t.Fatal(err)
	}
	from, ok := tt.Find("拖动磁盘占用")
	if !ok {
		t.Fatal("missing drag handle")
	}
	target, ok := tt.Find("总览模块 · CPU")
	if !ok {
		t.Fatal("missing drop target")
	}
	tt.Drag(from.Center(), ui.Point{X: target.X + 10, Y: target.Y + 2})
	if !slices.Equal(a.DashboardDraft.Peek(), []string{"system-disk", "system-cpu", "system-memory"}) {
		t.Fatal("drag did not reorder", a.DashboardDraft.Peek())
	}
	if err := tt.Click("显示内存卡片"); err != nil {
		t.Fatal(err)
	}
	if slices.Contains(a.DashboardDraft.Peek(), "system-memory") {
		t.Fatal("independent metric toggle failed")
	}
	if err := tt.Click("取消"); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(a.DashboardCards.Peek(), []string{"system-cpu", "system-memory", "system-disk"}) {
		t.Fatal("cancel committed draft")
	}
	if err := tt.Click("自定义总览"); err != nil {
		t.Fatal(err)
	}
	from, _ = tt.Find("拖动磁盘占用")
	target, _ = tt.Find("总览模块 · CPU")
	tt.Drag(from.Center(), ui.Point{X: target.X + 10, Y: target.Y + 2})
	if err := tt.Click("完成"); err != nil {
		t.Fatal(err)
	}
	awaitUI(t, tt, func() bool {
		p, e := a.Store.LoadPanelPreferences()
		return e == nil && slices.Equal(p.DashboardCards, []string{"system-disk", "system-cpu", "system-memory"})
	})
	reopened := New(a.Scanner, a.Store, false)
	if !slices.Equal(reopened.DashboardCards.Peek(), a.DashboardCards.Peek()) {
		t.Fatal("drag order lost after restart")
	}
	if tt.HasText("系统状态卡") || tt.HasText("电池总览模块") {
		t.Fatal("unselected metrics displayed")
	}
	assertGraph(t, tt)
}
