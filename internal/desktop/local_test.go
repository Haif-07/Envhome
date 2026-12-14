package desktop

import (
	"context"
	"os"
	"runtime"
	"testing"
	"time"

	"envhome/internal/core"
	"github.com/egoist/mygo/ui"
)

func awaitUI(t *testing.T, tt *ui.Tester, done func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for !done() {
		if time.Now().After(deadline) {
			t.Fatalf("UI result did not arrive: %v", tt.Texts())
		}
		runtime.Gosched()
		tt.Frame()
	}
	tt.Frame()
}

func localFixture(a *App) {
	a.ProjectRoots.Set([]string{"/tmp/code"})
	a.Projects.Set(core.ProjectState{Items: []core.Project{{Name: "envhome", Path: "/tmp/code/envhome", Branch: "main", Changes: 2, Ahead: 1, Behind: 3, HasUpstream: true}, {Name: "api", Path: "/tmp/code/api", Branch: "feature/auth"}}, Updated: time.Now()})
	a.Ports.Set(core.PortState{Items: []core.Listener{{ID: "40:TCP:5173", PID: 40, Name: "node", Port: 5173, Address: "127.0.0.1", Common: true, CanEnd: true}, {ID: "41:TCP:7000", PID: 41, Name: "ControlCenter", Port: 7000, Address: "*"}}, Updated: time.Now()})
}

func TestLocalPagesSearchAndActions(t *testing.T) {
	a := testApp(t)
	localFixture(a)
	a.Page.Set("projects")
	opened := make(chan string, 2)
	a.projectOpener = func(_ context.Context, editor, path string) error { opened <- editor + ":" + path; return nil }
	tt := ui.NewTester(a.View, 1280, 860)
	defer tt.Close()
	if !tt.HasText("envhome") || !tt.HasText("落后远程 3 个提交 · 领先远程 1 个提交") || !tt.HasText("2 处未提交") || !tt.HasText("未设置跟踪分支") {
		t.Fatal(tt.Texts())
	}
	if err := tt.Click("用编辑器打开 envhome"); err != nil {
		t.Fatal(err)
	}
	select {
	case got := <-opened:
		if got != "Visual Studio Code:/tmp/code/envhome" {
			t.Fatal(got)
		}
	case <-time.After(time.Second):
		t.Fatal("editor action missing")
	}
	if err := tt.Click("用终端打开 envhome"); err != nil {
		t.Fatal(err)
	}
	select {
	case got := <-opened:
		if got != "Terminal:/tmp/code/envhome" {
			t.Fatal(got)
		}
	case <-time.After(time.Second):
		t.Fatal("terminal action missing")
	}
	a.Query.Set("feature/auth")
	tt.Frame()
	if tt.HasText("envhome") || !tt.HasText("api") {
		t.Fatal("project search failed")
	}
	a.Query.Set("")
	if err := tt.Click("端口与进程"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("5173") || !tt.HasText("只读 · 受保护") {
		t.Fatal(tt.Texts())
	}
	a.Query.Set("5173")
	tt.Frame()
	if tt.HasText("ControlCenter") || !tt.HasText("node") {
		t.Fatal("port search failed")
	}
	assertGraph(t, tt)
}

func TestPortsCountDistinctProcesses(t *testing.T) {
	a := testApp(t)
	localFixture(a)
	state := a.Ports.Peek()
	state.Items = append(state.Items, core.Listener{ID: "40:TCP:3000", PID: 40, Name: "node", Port: 3000, Address: "127.0.0.1", CanEnd: true})
	a.Ports.Set(state)
	a.Page.Set("ports")
	tt := ui.NewTester(a.View, 1280, 860)
	defer tt.Close()
	if !tt.HasText("3 个 TCP 监听端口 · 2 个进程") || !tt.HasText("结束进程") || tt.HasText("结束…") {
		t.Fatal("endpoint count or action label is ambiguous", tt.Texts())
	}
	a.Query.Set("node")
	tt.Frame()
	if !tt.HasText("2 个 TCP 监听端口 · 1 个进程") {
		t.Fatal("same PID counted as multiple processes")
	}
	assertGraph(t, tt)
}

func TestEndRequiresConfirmationAndCanCancel(t *testing.T) {
	a := testApp(t)
	localFixture(a)
	a.Page.Set("ports")
	ended := make(chan core.Listener, 1)
	a.portEnd = func(_ context.Context, item core.Listener) error { ended <- item; return nil }
	tt := ui.NewTester(a.View, 1280, 860)
	defer tt.Close()
	if err := tt.Click("结束 node 进程 40"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("结束这个进程？") || !tt.HasText("将向整个进程发送正常退出请求，影响它监听的所有端口和服务。请先保存工作。") || a.ProcessPending.Peek() == nil {
		t.Fatal("confirmation missing")
	}
	select {
	case <-ended:
		t.Fatal("action executed before confirmation")
	default:
	}
	if err := tt.Click("取消"); err != nil {
		t.Fatal(err)
	}
	if a.ProcessPending.Peek() != nil {
		t.Fatal("cancel failed")
	}
	if err := tt.Click("结束 node 进程 40"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("确认结束进程"); err != nil {
		t.Fatal(err)
	}
	select {
	case item := <-ended:
		if item.PID != 40 {
			t.Fatal("wrong target")
		}
	case <-time.After(time.Second):
		t.Fatal("confirmed action missing")
	}
	awaitUI(t, tt, func() bool { return !a.EndingProcess.Peek() && a.ProcessPending.Peek() == nil })
	assertGraph(t, tt)
}

func TestDirectoryPickerStoresDeduplicatedRootsAndRemovalKeepsFiles(t *testing.T) {
	a := testApp(t)
	a.Page.Set("projects")
	root := t.TempDir()
	a.directoryPicker = func() ([]string, error) { return []string{root, root}, nil }
	tt := ui.NewTester(a.View, 1280, 860)
	defer tt.Close()
	if err := tt.Click("管理目录…"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("添加目录…"); err != nil {
		t.Fatal(err)
	}
	awaitUI(t, tt, func() bool { return !a.ChoosingDirectories.Peek() })
	if roots := a.ProjectRoots.Peek(); len(roots) != 1 || roots[0] != root {
		t.Fatal(roots)
	}
	if err := tt.Click("移除目录 " + root); err != nil {
		t.Fatal(err)
	}
	if len(a.ProjectRoots.Peek()) != 0 {
		t.Fatal("root not removed")
	}
	if _, err := os.Stat(root); err != nil {
		t.Fatal("removal deleted project files")
	}
	// Await the latest save while the view still exists. Older queued saves
	// cannot overwrite the newer preferences.
	awaitUI(t, tt, func() bool {
		prefs, err := a.Store.LoadPanelPreferences()
		return err == nil && len(prefs.ProjectRoots) == 0 && a.preferenceRevision.Load() == 2 && fileExists(a.Store.Root()+"/panel.json")
	})
	assertGraph(t, tt)
}

func fileExists(path string) bool { _, err := os.Stat(path); return err == nil }

func TestImmersiveTitleBarLeavesNativeControlsAndInteractiveSearch(t *testing.T) {
	a := testApp(t)
	a.Page.Set("environment")
	tt := ui.NewTester(a.View, 1280, 860)
	defer tt.Close()
	tt.SetTitleBar(ui.TitleBar{Bottom: 44, Left: 88, ControlsLeft: 20, Height: 52})
	nav, ok := tt.Find("总览")
	if !ok || nav.Y < 60 {
		t.Fatalf("navigation overlaps native controls: %+v", nav)
	}
	tt.ClickAt(ui.Point{X: 400, Y: 10})
	if tt.WindowDrags() != 1 {
		t.Fatal("top area does not drag")
	}
	tt.ClickCount(ui.Point{X: 400, Y: 10}, 2)
	if tt.TitleBarDoubleClicks() != 1 {
		t.Fatal("native double click missing")
	}
	if err := tt.Click("搜索"); err != nil {
		t.Fatal(err)
	}
	tt.Type("仍可输入")
	if a.Query.Peek() != "仍可输入" || tt.WindowDrags() != 1 {
		t.Fatal("search was consumed by dragging")
	}
	tt.SetTitleBar(ui.TitleBar{})
	tt.Resize(1100, 680)
	tt.SetDark(true)
	assertGraph(t, tt)
}

func TestLocalServicesDiscardOldRootsAndStopOnCleanup(t *testing.T) {
	a := testApp(t)
	a.ProjectRoots.Set([]string{"old"})
	oldStarted, newStarted, portStarted, portStopped := make(chan struct{}), make(chan struct{}), make(chan struct{}), make(chan struct{})
	a.projectRead = func(ctx context.Context, roots []string) ([]core.Project, []string) {
		if roots[0] == "old" {
			close(oldStarted)
			<-ctx.Done()
			return []core.Project{{Name: "stale", Path: "old"}}, nil
		}
		close(newStarted)
		return []core.Project{{Name: "latest", Path: "new"}}, nil
	}
	a.portRead = func(ctx context.Context) ([]core.Listener, []string, error) {
		close(portStarted)
		<-ctx.Done()
		close(portStopped)
		return nil, nil, ctx.Err()
	}
	tt := ui.NewTester(func() {
		a.panelCtx, a.panelCancel = context.WithCancel(context.Background())
		a.startModules(ui.Current())
		a.startLocalServices(ui.Current())
		ui.OnCleanup(func() { a.panelCancel(); a.projectReadCancel() })
	}, 100, 100)
	select {
	case <-oldStarted:
	case <-time.After(time.Second):
		tt.Close()
		t.Fatal("project service not started")
	}
	select {
	case <-portStarted:
	case <-time.After(time.Second):
		tt.Close()
		t.Fatal("port service not started")
	}
	a.ProjectRoots.Set([]string{"new"})
	tt.Frame()
	select {
	case <-newStarted:
	case <-time.After(time.Second):
		tt.Close()
		t.Fatal("old scan was not canceled")
	}
	awaitUI(t, tt, func() bool { return len(a.Projects.Peek().Items) == 1 && a.Projects.Peek().Items[0].Name == "latest" })
	assertGraph(t, tt)
	tt.Close()
	select {
	case <-portStopped:
	case <-time.After(time.Second):
		t.Fatal("cleanup did not stop port service")
	}
	if a.Ports.Peek().Error != "" {
		t.Fatal("canceled service published error")
	}
}
