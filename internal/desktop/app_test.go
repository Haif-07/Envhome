package desktop

import (
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"envora/internal/core"
	"github.com/egoist/mygo/ui"
)

func testApp(t *testing.T) *App {
	t.Helper()
	home := t.TempDir()
	a := New(&core.Scanner{Home: home}, core.NewStore(home), false)
	a.Snapshot.Set(core.Snapshot{
		Tools:    []core.Tool{{ID: "go", Name: "Go", Version: "go version go1.27.3 darwin/arm64", Path: "/usr/local/go/bin/go", RealPath: "/usr/local/go/bin/go", Source: "本机安装"}, {ID: "node", Name: "Node.js", Version: "v24.0.0", Path: "/opt/homebrew/bin/node", RealPath: "/opt/homebrew/Cellar/node/bin/node", Source: "Homebrew"}},
		Startups: []core.Startup{{ID: "agent", Name: "com.example.sync", Label: "com.example.sync", Kind: "用户后台项", Path: "/Users/demo/Library/LaunchAgents/com.example.sync.plist", Executable: "/Applications/Sync.app/Contents/MacOS/Sync", Status: "运行中", Enabled: true, EnabledKnown: true, Editable: true, PID: 124}, {ID: "daemon", Name: "com.example.service", Kind: "系统守护进程", Status: "状态待确认", Enabled: true, EnabledKnown: true}},
		Variables: []core.Variable{
			{ID: "process:DIAGNOSTIC_ONLY", Name: "DIAGNOSTIC_ONLY", Value: "runtime-only", Source: "应用启动环境"},
			{ID: "secret", Name: "API_TOKEN", Value: "private-fixture-value", Source: "/Users/demo/.zshrc:8", Literal: true},
			{ID: "java", Name: "JAVA_HOME", Value: "/Library/Java/JavaVirtualMachines/jdk/Contents/Home", Source: "/Users/demo/.zshrc:12", Literal: true},
			{ID: "managed:GOPATH", Name: "GOPATH", Value: "/Users/demo/go", Source: "/Users/demo/.config/envora/env.zsh", Managed: true, Literal: true},
			{ID: "old-go", Name: "GOPATH", Value: "/Users/demo/old-go", Source: "/Users/demo/.zprofile:7", Literal: true},
			{ID: "node-home", Name: "NODE_HOME", Value: "\"$HOME/node\"", Source: "/Users/demo/.zshrc:15"},
		},
		Paths:  []core.PathEntry{{Index: 1, Path: "/opt/homebrew/bin", Exists: true}, {Index: 2, Path: "/usr/bin", Exists: true}},
		Issues: []core.Issue{{Title: "命令搜索目录不存在", Detail: "/Users/demo/old-tools/bin", Page: "environment"}}, Updated: time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC),
	})
	return a
}

func assertGraph(t *testing.T, tt *ui.Tester) {
	t.Helper()
	if u := tt.Untracked(); len(u) > 0 {
		t.Fatalf("untracked signal reads: %v", u)
	}
	if u := tt.OwnedWrites(); len(u) > 0 {
		t.Fatalf("invalid signal writes: %v", u)
	}
	if u := tt.DisposedMemos(); len(u) > 0 {
		t.Fatalf("disposed memos: %v", u)
	}
	if u := tt.StaticEffects(); len(u) > 0 {
		t.Fatalf("static effects: %v", u)
	}
}

func TestNativeNavigationSearchAndSensitiveValues(t *testing.T) {
	a := testApp(t)
	tt := ui.NewTester(a.View, 1280, 820)
	t.Cleanup(tt.Close)
	if !tt.HasText("需要关注") {
		t.Fatalf("overview missing: %q", tt.Texts())
	}
	if err := tt.Click("开发环境"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("1.27.3") {
		t.Fatal("tools did not mount")
	}
	if err := tt.Click("搜索"); err != nil {
		t.Fatal(err)
	}
	tt.Type("Node.js")
	if !tt.HasText("发现 1 个工具安装") {
		t.Fatalf("search not applied: %q", tt.Texts())
	}
	a.Query.Set("")
	tt.Frame()
	if err := tt.Click("环境变量"); err != nil {
		t.Fatal(err)
	}
	if tt.HasText("private-fixture-value") {
		t.Fatal("sensitive value shown by default")
	}
	if err := tt.Click("显示敏感值"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("private-fixture-value") {
		t.Fatal("explicit reveal did not update")
	}
	assertGraph(t, tt)
}

func TestEnvironmentUnifiedListAndEditing(t *testing.T) {
	a := testApp(t)
	a.Page.Set("environment")
	tt := ui.NewTester(a.View, 1280, 820)
	t.Cleanup(tt.Close)
	for _, word := range []string{"JAVA_HOME", "GOPATH", "API_TOKEN", "NODE_HOME", "4 条变量设置"} {
		if !tt.HasText(word) {
			t.Fatalf("missing configured variable %s: %q", word, tt.Texts())
		}
	}
	for _, word := range []string{"我的配置", "高级诊断", "应用启动环境", "DIAGNOSTIC_ONLY", "runtime-only", "/Users/demo/old-go", "当前应用 PATH"} {
		if tt.HasText(word) {
			t.Fatalf("unwanted concept still visible: %s", word)
		}
	}
	if err := tt.Click("JAVA_HOME"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("编辑变量…"); err != nil {
		t.Fatal(err)
	}
	if a.EditName.Peek() != "JAVA_HOME" || a.EditValue.Peek() != "/Library/Java/JavaVirtualMachines/jdk/Contents/Home" {
		t.Fatal("literal file setting not prefilled")
	}
	if err := tt.Click("取消"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("NODE_HOME"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("文件中的表达式") {
		t.Fatal("expression explanation missing")
	}
	if err := tt.Click("编辑变量…"); err != nil {
		t.Fatal(err)
	}
	if a.EditValue.Peek() != "" || !tt.HasText("请填写实际值") {
		t.Fatal("unevaluated expression copied into edit")
	}
	if err := tt.Click("取消"); err != nil {
		t.Fatal(err)
	}
	a.Query.Set("GOPATH")
	tt.Frame()
	if !tt.HasText("1 条变量设置") || tt.HasText("NODE_HOME") || tt.HasText("文件中的表达式") {
		t.Fatal("search or selected detail not updated")
	}
	if err := tt.Click("GOPATH"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("撤销此设置…") {
		t.Fatal("saved setting rollback missing")
	}
	tt.SetDark(true)
	tt.Resize(1100, 680)
	assertGraph(t, tt)
}

func TestToolLocationsReplaceDiscoveryLabels(t *testing.T) {
	a := testApp(t)
	a.Page.Set("tools")
	tt := ui.NewTester(a.View, 1280, 820)
	t.Cleanup(tt.Close)
	if !tt.HasText("/usr/local/go/bin") || !tt.HasText("/opt/homebrew/bin") {
		t.Fatal("install directories missing")
	}
	if err := tt.Click("Go"); err != nil {
		t.Fatal(err)
	}
	for _, word := range []string{"当前应用 PATH", "已知安装目录", "命令解析", "发现来源"} {
		if tt.HasText(word) {
			t.Fatalf("confusing label retained: %s", word)
		}
	}
	if !tt.HasText("命令文件") {
		t.Fatal("tool details missing executable")
	}
	if err := tt.Click("查看相关变量"); err != nil {
		t.Fatal(err)
	}
	if a.Page.Peek() != "environment" || !tt.HasText("GOPATH") {
		t.Fatal("related variables missing from unified list")
	}
	assertGraph(t, tt)
}

func TestEmptyConfigurationAndPathHelp(t *testing.T) {
	a := testApp(t)
	snap := a.Snapshot.Peek()
	snap.Variables = snap.Variables[:1]
	a.Snapshot.Set(snap)
	a.Page.Set("environment")
	tt := ui.NewTester(a.View, 1100, 680)
	t.Cleanup(tt.Close)
	if !tt.HasText("还没有发现变量设置") || tt.HasText("DIAGNOSTIC_ONLY") {
		t.Fatal("empty list incorrect")
	}
	if err := tt.Click("管理 PATH…"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("命令搜索目录（PATH）") || !tt.HasText("PATH 告诉终端去哪些目录查找命令") {
		t.Fatal("PATH explanation missing")
	}
	for _, word := range []string{"诊断参考", "Envora 启动", "我添加的目录", "1. /opt/homebrew/bin"} {
		if tt.HasText(word) {
			t.Fatalf("removed PATH concept retained: %s", word)
		}
	}
	if err := tt.Click("取消"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(a.Store.Root()); !os.IsNotExist(err) {
		t.Fatal("browsing wrote files")
	}
	assertGraph(t, tt)
}

func TestVariablePreviewDoesNotWriteFiles(t *testing.T) {
	a := testApp(t)
	a.Page.Set("environment")
	tt := ui.NewTester(a.View, 1280, 820)
	t.Cleanup(tt.Close)
	if err := tt.Click("添加变量…"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("变量名"); err != nil {
		t.Fatal(err)
	}
	tt.Type("JAVA_HOME")
	if err := tt.Click("变量值"); err != nil {
		t.Fatal(err)
	}
	tt.Type("/test/jdk")
	if err := tt.Click("预览变化"); err != nil {
		t.Fatal(err)
	}
	if a.Pending.Peek() == nil || !tt.HasText("设置变量 JAVA_HOME") {
		t.Fatalf("preview missing: %q", tt.Texts())
	}
	if _, err := os.Stat(a.Store.Root()); !os.IsNotExist(err) {
		t.Fatal("opening preview wrote files")
	}
	assertGraph(t, tt)
}

func TestChineseCompositionAndDarkTheme(t *testing.T) {
	a := testApp(t)
	tt := ui.NewTester(a.View, 1280, 820)
	t.Cleanup(tt.Close)
	if err := tt.Click("搜索"); err != nil {
		t.Fatal(err)
	}
	tt.Compose("环境", 2)
	tt.Type("环境")
	if a.Query.Peek() != "环境" {
		t.Fatalf("IME commit: %q", a.Query.Peek())
	}
	tt.SetDark(true)
	tt.Resize(1100, 680)
	if !tt.HasText("Envora") {
		t.Fatal("window content lost on theme/resize")
	}
	assertGraph(t, tt)
}

func TestRenderNativePages(t *testing.T) {
	dir := os.Getenv("ENVORA_SCREENSHOTS")
	if dir == "" {
		t.Skip("set ENVORA_SCREENSHOTS to export native UI previews")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	for _, page := range []string{"overview", "tools", "startup", "environment", "environment-empty", "environment-paths", "environment-small", "history", "settings"} {
		a := testApp(t)
		width, height := float32(1280), float32(820)
		a.Page.Set(page)
		if strings.HasPrefix(page, "environment-") {
			a.Page.Set("environment")
		}
		switch page {
		case "environment-empty":
			snap := a.Snapshot.Peek()
			snap.Variables = snap.Variables[:1]
			a.Snapshot.Set(snap)
		case "environment-paths":
			a.EditingPaths.Set(true)
		case "environment-small":
			width, height = 1100, 680
		}
		tt := ui.NewTester(a.View, width, height)
		if page == "environment-small" {
			tt.SetDark(true)
		}

		f, err := os.Create(filepath.Join(dir, page+".png"))
		if err != nil {
			t.Fatal(err)
		}
		err = png.Encode(f, tt.Image())
		_ = f.Close()
		tt.Close()
		if err != nil {
			t.Fatal(err)
		}
	}
}
