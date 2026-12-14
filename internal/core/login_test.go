package core

import "testing"

func TestStartupDirectoriesExcludeAppleSystemServices(t *testing.T) {
	roots := startupRoots("/Users/fixture", "gui/501")
	want := []string{"/Users/fixture/Library/LaunchAgents", "/Library/LaunchAgents", "/Library/LaunchDaemons"}
	if len(roots) != len(want) {
		t.Fatal("unexpected scan roots", roots)
	}
	for i, root := range roots {
		if root.path != want[i] {
			t.Fatal("scan root changed", root)
		}
	}
}

func TestEverydayStartupAppsExcludeHelpersAndDeduplicateMechanisms(t *testing.T) {
	main := Startup{ID: "main", Executable: "/Applications/Editor.app/Contents/MacOS/Editor", RunAtLoad: true, Domain: "gui/501"}
	login := Startup{ID: "login", Kind: "登录应用", Path: "/Applications/Editor.app"}
	other := main
	other.ID, other.Executable = "other", "/Users/fixture/Applications/Other.app/Contents/MacOS/Other"
	items := []Startup{main, login, other}
	for _, executable := range []string{
		"/Applications/Editor.app/Contents/Library/LoginItems/Helper.app/Contents/MacOS/Helper",
		"/Applications/Editor.app/Contents/Frameworks/Updater",
		"/Users/fixture/Library/Application Support/Updater.app/Contents/MacOS/Updater",
	} {
		item := main
		item.ID, item.Executable = executable, executable
		items = append(items, item)
	}
	notAtLogin, daemon := main, main
	notAtLogin.RunAtLoad = false
	daemon.Domain = "system"
	items = append(items, notAtLogin, daemon)
	got := StartupApplications(items, "/Users/fixture")
	if len(got) != 2 || got[0].ID != "login" || got[1].ID != "other" {
		t.Fatal("incorrect everyday apps", got)
	}
	if len(items) != 8 {
		t.Fatal("classification mutated inventory")
	}
}
