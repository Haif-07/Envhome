package desktop

import (
	"envhome/internal/core"
	"github.com/egoist/mygo/ui"
	"testing"
)

func TestShadowCommandsHaveSeparateTabBesidePATH(t *testing.T) {
	a := testApp(t)
	a.Page.Set("environment")
	snapshot := a.Snapshot.Peek()
	snapshot.Shadows = []core.ShadowCommand{{Name: "node", Active: "/opt/homebrew/bin/node", Hidden: []string{"/usr/local/bin/node"}}}
	a.Snapshot.Set(snapshot)
	tt := ui.NewTester(a.View, 1100, 774)
	defer tt.Close()
	path, _ := tt.Find("PATH 检查")
	shadow, ok := tt.Find("同名遮盖")
	if !ok || shadow.X < path.X+path.W {
		t.Fatal("shadow entry is not beside PATH")
	}
	if err := tt.Click("PATH 检查"); err != nil {
		t.Fatal(err)
	}
	if tt.HasText("/usr/local/bin/node") {
		t.Fatal("shadow detail still in PATH")
	}
	if err := tt.Click("同名遮盖"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("同名遮盖列表") || !tt.HasText("/opt/homebrew/bin/node") || !tt.HasText("/usr/local/bin/node") {
		t.Fatal("missing shadow detail")
	}
	a.Query.Set("missing")
	tt.Frame()
	if tt.HasText("/usr/local/bin/node") {
		t.Fatal("shadow search failed")
	}
	assertGraph(t, tt)
}
