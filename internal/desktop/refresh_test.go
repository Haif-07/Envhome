package desktop

import (
	"context"
	"envhome/internal/core"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestEveryPageHasOneConsistentToolbarRefresh(t *testing.T) {
	a := testApp(t)
	a.Modules.Set(append(a.Modules.Peek(), "clash"))
	tt := ui.NewTester(a.View, 1280, 860)
	defer tt.Close()
	var position ui.Rect
	for _, page := range []string{"overview", "system", "energy", "github", "clash", "tools", "environment", "path", "startup", "projects", "ports", "docker", "history", "settings"} {
		a.Page.Set(page)
		tt.Frame()
		count := 0
		for _, item := range tt.AccessAll() {
			if item.Role == ui.RoleButton && (strings.HasPrefix(item.Name, "刷新") || item.Name == "更新排行") {
				count++
				if item.Name != "刷新" || item.Bounds.Y > 60 {
					t.Fatal("refresh is not confined to the toolbar", page, item)
				}
				if position.W != 0 && item.Bounds != position {
					t.Fatal("refresh moved between pages", page, item.Bounds, position)
				}
				position = item.Bounds
			}
		}
		want := 1
		if page == "settings" {
			want = 0
		}
		if count != want {
			t.Fatal("unexpected number of refresh controls", page, count)
		}
	}
	assertGraph(t, tt)
}

func TestToolbarRefreshRoutesOnlyCurrentService(t *testing.T) {
	a := testApp(t)
	a.Live = true
	a.panelCtx = context.Background()
	a.Modules.Set(append(a.Modules.Peek(), "clash"))
	a.moduleSessions["github"] = moduleSession{ctx: a.panelCtx}
	a.GitHub.Set(core.GitHubState{Connected: true})
	tt := ui.NewTester(a.toolbar, 1280, 60)
	defer tt.Close()
	wakes := map[string]chan struct{}{"system": a.systemWake, "energy": a.energyWake, "clash": a.clashWake, "docker": a.dockerWake, "ports": a.portsWake}
	for _, page := range []string{"system", "energy", "clash", "docker", "ports", "projects", "github"} {
		a.Page.Set(page)
		tt.Frame()
		if err := tt.Click("刷新"); err != nil {
			t.Fatal(err)
		}
		for id, wake := range wakes {
			want := 0
			if id == page {
				want = 1
			}
			if len(wake) != want {
				t.Fatal("refresh woke a different module", page, id, len(wake))
			}
			if want > 0 {
				<-wake
			}
		}
		if page == "projects" {
			if len(a.projectRequests) != 1 {
				t.Fatal("project refresh was not requested")
			}
			request := <-a.projectRequests
			request.cancel()
		}
		if page == "github" && len(a.githubRequests) != 1 {
			t.Fatal("GitHub refresh was not requested")
		}
		if a.Busy.Peek() {
			t.Fatal("service refresh started an unrelated environment scan")
		}
	}
	a.Page.Set("projects")
	a.Projects.Set(core.ProjectState{Loading: true})
	tt.Frame()
	button, _ := tt.AccessNamed("刷新")
	if !button.Disabled {
		t.Fatal("refresh should be disabled while a project scan is running")
	}
	a.Page.Set("github")
	a.GitHub.Set(core.GitHubState{Demo: true})
	tt.Frame()
	button, _ = tt.AccessNamed("刷新")
	if !button.Disabled {
		t.Fatal("demo GitHub data should not trigger an account request")
	}
	assertGraph(t, tt)
}
