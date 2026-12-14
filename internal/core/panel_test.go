package core

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestPanelPreferencesDefaultsValidationAndSave(t *testing.T) {
	store := NewStore(t.TempDir())
	prefs, err := store.LoadPanelPreferences()
	if err != nil || prefs.Editor != "Visual Studio Code" || len(prefs.ProjectRoots) != 0 {
		t.Fatalf("defaults: %+v %v", prefs, err)
	}
	if prefs.MenuPanel != "energy" {
		t.Fatal("default menu panel is not energy")
	}
	if _, err := os.Stat(store.Root()); !os.IsNotExist(err) {
		t.Fatal("reading preferences created files")
	}
	if err := store.SavePanelPreferences(PanelPreferences{ProjectRoots: []string{"relative"}, Editor: "Zed"}); err == nil {
		t.Fatal("relative path accepted")
	}
	if err := store.SavePanelPreferences(PanelPreferences{Editor: "unsupported"}); err == nil {
		t.Fatal("unknown editor accepted")
	}
	wanted := PanelPreferences{ProjectRoots: []string{t.TempDir()}, Editor: "Zed", MenuPanel: "github"}
	if err := store.SavePanelPreferences(wanted); err != nil {
		t.Fatal(err)
	}
	prefs, err = store.LoadPanelPreferences()
	if err != nil || prefs.Editor != wanted.Editor || prefs.MenuPanel != wanted.MenuPanel || len(prefs.ProjectRoots) != 1 || prefs.ProjectRoots[0] != wanted.ProjectRoots[0] {
		t.Fatalf("round trip: %+v %v", prefs, err)
	}
	info, err := os.Stat(filepath.Join(store.Root(), "panel.json"))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0600 {
		t.Fatalf("preferences permissions %v", info.Mode())
	}
	matches, _ := filepath.Glob(filepath.Join(store.Root(), ".panel-*"))
	if len(matches) != 0 {
		t.Fatal("temporary files leaked")
	}
}

func TestInvalidLoadedPreferencesDoNotScanRelativePaths(t *testing.T) {
	store := NewStore(t.TempDir())
	if err := os.MkdirAll(store.Root(), 0700); err != nil {
		t.Fatal(err)
	}
	for _, data := range []string{`{"projectRoots":["relative"],"editor":"Zed"}`, `{"editor":"unknown"}`, `invalid json`} {
		if err := os.WriteFile(filepath.Join(store.Root(), "panel.json"), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		prefs, err := store.LoadPanelPreferences()
		if err == nil || len(prefs.ProjectRoots) != 0 || prefs.Editor != "Visual Studio Code" {
			t.Fatalf("invalid preference used: %+v %v", prefs, err)
		}
	}
}

func TestDashboardPreferencesMigrationAndEmptyLayout(t *testing.T) {
	store := NewStore(t.TempDir())
	if err := os.MkdirAll(store.Root(), 0700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(store.Root(), "panel.json")
	for _, raw := range []string{`{"editor":"Zed"}`, `{"editor":"Zed","dashboardCards":["ports","energy"],"dashboardColumns":2}`, `{"editor":"Zed","dashboardCards":[],"dashboardColumns":3}`} {
		if err := os.WriteFile(path, []byte(raw), 0600); err != nil {
			t.Fatal(err)
		}
		p, err := store.LoadPanelPreferences()
		if err != nil {
			t.Fatal(err)
		}
		switch raw {
		case `{"editor":"Zed"}`:
			if len(p.DashboardCards) != len(DefaultDashboardCards()) || p.DashboardCards[0] != "energy" {
				t.Fatal("legacy preferences lost default cards")
			}
		case `{"editor":"Zed","dashboardCards":["ports","energy"],"dashboardColumns":2}`:
			if len(p.DashboardCards) != 2 || p.DashboardCards[0] != "ports" || p.DashboardColumns != 2 {
				t.Fatal("card order or columns lost")
			}
		default:
			if len(p.DashboardCards) != 0 || p.DashboardColumns != 3 {
				t.Fatal("explicit empty layout replaced by defaults")
			}
		}
		if err := store.SavePanelPreferences(p); err != nil {
			t.Fatal(err)
		}
		roundtrip, err := store.LoadPanelPreferences()
		if err != nil || len(roundtrip.DashboardCards) != len(p.DashboardCards) || roundtrip.DashboardColumns != p.DashboardColumns {
			t.Fatal("layout did not roundtrip")
		}
	}
	for _, bad := range []PanelPreferences{{Editor: "Zed", DashboardCards: []string{"unknown"}}, {Editor: "Zed", DashboardCards: []string{"energy", "energy"}}, {Editor: "Zed", DashboardColumns: 4}} {
		if err := store.SavePanelPreferences(bad); err == nil {
			t.Fatal("invalid layout accepted")
		}
	}
}

func TestCombinedSystemCardMigratesInPlace(t *testing.T) {
	store := NewStore(t.TempDir())
	p := DefaultPanelPreferences()
	p.DashboardCards = []string{"docker", "system", "energy"}
	if err := store.SavePanelPreferences(p); err != nil {
		t.Fatal(err)
	}
	loaded, err := store.LoadPanelPreferences()
	if err != nil {
		t.Fatal(err)
	}
	want := append([]string{"docker"}, SystemDashboardCards()...)
	want = append(want, "energy")
	if !slices.Equal(loaded.DashboardCards, want) {
		t.Fatal("migration changed order", loaded.DashboardCards)
	}
	p.DashboardCards = []string{"system-memory", "system-cpu"}
	if err := store.SavePanelPreferences(p); err != nil {
		t.Fatal(err)
	}
	loaded, err = store.LoadPanelPreferences()
	if err != nil || !slices.Equal(loaded.DashboardCards, p.DashboardCards) {
		t.Fatal("independent metrics not retained")
	}
}

func TestIndependentSystemMetricsAndClashSecretPersist(t *testing.T) {
	store := NewStore(t.TempDir())
	p := DefaultPanelPreferences()
	p.SystemMetrics = []string{"cpu"}
	p.ClashController, p.ClashSecret, p.ClashConfigured = "http://127.0.0.1:9091", "fixture-secret", true
	if err := store.SavePanelPreferences(p); err != nil {
		t.Fatal(err)
	}
	loaded, err := store.LoadPanelPreferences()
	if err != nil || !slices.Equal(loaded.SystemMetrics, []string{"cpu"}) || loaded.ClashSecret != p.ClashSecret || loaded.ClashController != p.ClashController || !loaded.ClashConfigured {
		t.Fatal("metric or connection preferences did not survive restart")
	}
	p.SystemMetrics = []string{}
	if err := store.SavePanelPreferences(p); err != nil {
		t.Fatal(err)
	}
	loaded, err = store.LoadPanelPreferences()
	if err != nil || len(loaded.SystemMetrics) != 0 {
		t.Fatal("explicitly disabled metrics restored defaults")
	}
	p.SystemMetrics = []string{"cpu", "cpu"}
	if err := store.SavePanelPreferences(p); err == nil {
		t.Fatal("duplicate metric accepted")
	}
}
