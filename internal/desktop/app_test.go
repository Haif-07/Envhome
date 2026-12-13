package desktop

import (
	"image/png"
	"os"
	"path/filepath"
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
		Tools:     []core.Tool{{ID: "go", Name: "Go", Version: "go version go1.27.3 darwin/arm64", Path: "/usr/local/go/bin/go", RealPath: "/usr/local/go/bin/go", Source: "当前应用 PATH", Current: true}, {ID: "node", Name: "Node.js", Version: "v24.0.0", Path: "/opt/homebrew/bin/node", RealPath: "/opt/homebrew/Cellar/node/bin/node", Source: "Homebrew"}},
		Startups:  []core.Startup{{ID: "agent", Name: "com.example.sync", Label: "com.example.sync", Kind: "用户后台项", Path: "/Users/demo/Library/LaunchAgents/com.example.sync.plist", Executable: "/Applications/Sync.app/Contents/MacOS/Sync", Status: "运行中", Enabled: true, EnabledKnown: true, Editable: true, PID: 124}, {ID: "daemon", Name: "com.example.service", Kind: "系统守护进程", Status: "状态待确认", Enabled: true, EnabledKnown: true}},
		Variables: []core.Variable{{ID: "path", Name: "PATH", Value: "/opt/homebrew/bin:/usr/bin:/bin", Source: "Envora 当前进程", Scope: "应用进程"}, {ID: "secret", Name: "API_TOKEN", Value: "private-fixture-value", Source: "Envora 当前进程", Scope: "应用进程"}, {ID: "java", Name: "JAVA_HOME", Value: "/Library/Java/JavaVirtualMachines/jdk/Contents/Home", Source: "/Users/demo/.zshrc:12", Scope: "Shell 配置（未执行）"}},
		Paths:     []core.PathEntry{{Index: 1, Path: "/opt/homebrew/bin", Exists: true}, {Index: 2, Path: "/usr/bin", Exists: true}},
		Issues:    []core.Issue{{Title: "PATH 目录不存在", Detail: "/Users/demo/old-tools/bin", Page: "environment"}}, Updated: time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC),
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
	if !tt.HasText("go version go1.27.3") {
		t.Fatal("tools did not mount")
	}
	if err := tt.Click("搜索"); err != nil {
		t.Fatal(err)
	}
	tt.Type("Node.js")
	if !tt.HasText("1 个安装位置") {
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
	for _, page := range []string{"overview", "tools", "startup", "environment", "history", "settings"} {
		a := testApp(t)
		a.Page.Set(page)
		tt := ui.NewTester(a.View, 1280, 820)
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
