package core

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestClashControllerAndClient(t *testing.T) {
	for _, url := range []string{"https://example.com:9090", "http://127.0.0.1:9090@evil.example", "file:///tmp/a", "http://localhost:9090/a", "http://localhost:9090?secret=x", "http://localhost:9090#fragment", "http://192.168.1.1:9090"} {
		if _, err := ValidateClashController(url); err == nil {
			t.Fatalf("accepted %q", url)
		}
	}
	for _, url := range []string{"http://127.0.0.1:9090", "http://[::1]:9090", "http://localhost:9090/"} {
		if _, err := ValidateClashController(url); err != nil {
			t.Fatal(err)
		}
	}
	response := `{"uploadTotal":1024,"downloadTotal":4096,"connections":[{"metadata":{"host":"private.example"}}]}`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/connections" || r.Header.Get("Authorization") != "Bearer local-secret" {
			t.Error("wrong request")
		}
		w.Write([]byte(response))
	}))
	defer server.Close()
	client := ClashClient{Controller: server.URL, Token: "local-secret"}
	totals, err := client.Read(context.Background())
	if err != nil || totals.Upload != 1024 || totals.Download != 4096 {
		t.Fatalf("%+v %v", totals, err)
	}
	for _, bad := range []string{`{}`, `{"uploadTotal":-1,"downloadTotal":0}`, `{"uploadTotal":0}`, `{"uploadTotal":"100","downloadTotal":0}`} {
		response = bad
		if _, err := client.Read(context.Background()); err == nil {
			t.Fatalf("accepted %s", bad)
		}
	}
	redirect := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "https://example.com", http.StatusFound)
	}))
	defer redirect.Close()
	if _, err := (&ClashClient{Controller: redirect.URL, Token: "local-secret"}).Read(context.Background()); err == nil || strings.Contains(err.Error(), "local-secret") {
		t.Fatal("redirect followed or credential exposed")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := client.Read(ctx); err == nil {
		t.Fatal("cancellation ignored")
	}
}
func TestClashRecordsIncrementResetGapAndController(t *testing.T) {
	now := time.Date(2026, 12, 14, 10, 0, 0, 0, time.Local)
	acc := NewClashAccumulator(ClashHistory{})
	if state := acc.Add(now, "local-a", ClashTotals{100, 500}); state.Ready || len(state.History.Records) != 0 {
		t.Fatal("existing traffic charged")
	}
	state := acc.Add(now.Add(3*time.Second), "local-a", ClashTotals{160, 800})
	if !state.Ready || state.UploadPerSecond != 20 || state.DownloadPerSecond != 100 {
		t.Fatal(state)
	}
	up, down := ClashUsage(state.History, now.Add(time.Minute), 1)
	if up != 60 || down != 300 {
		t.Fatal(up, down)
	}
	state = acc.Add(now.Add(6*time.Second), "local-a", ClashTotals{10, 20})
	if state.Ready {
		t.Fatal("reset charged")
	}
	state = acc.Add(now.Add(time.Hour), "local-a", ClashTotals{9999, 9999})
	if state.Ready {
		t.Fatal("gap charged")
	}
	state = acc.Add(now.Add(time.Hour+3*time.Second), "local-b", ClashTotals{12000, 13000})
	if state.Ready {
		t.Fatal("controller switch charged")
	}
	acc.Reset()
	state = acc.Add(now.Add(time.Hour+6*time.Second), "local-b", ClashTotals{15000, 16000})
	if state.Ready {
		t.Fatal("disabled period charged")
	}
	up, down = ClashUsage(state.History, now.Add(2*time.Hour), 1)
	if up != 60 || down != 300 {
		t.Fatal("history lost", up, down)
	}
}
func TestClashHistoryPersistenceAndRetention(t *testing.T) {
	store := NewStore(t.TempDir())
	now := time.Now()
	h := ClashHistory{[]ClashRecord{{now.Add(-31 * 24 * time.Hour), "local", 1, 1}, {now.Truncate(time.Hour), "local", 20, 80}}}
	if err := store.SaveClashHistory(h); err != nil {
		t.Fatal(err)
	}
	got, err := store.LoadClashHistory()
	if err != nil || len(got.Records) != 1 {
		t.Fatal(got, err)
	}
	info, err := os.Stat(filepath.Join(store.Root(), "clash-traffic.json"))
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatal("permissions", err)
	}
}
func TestModulesPreferenceMigrationAndAllDisabled(t *testing.T) {
	store := NewStore(t.TempDir())
	os.MkdirAll(store.Root(), 0700)
	path := filepath.Join(store.Root(), "panel.json")
	os.WriteFile(path, []byte(`{"editor":"Zed"}`), 0600)
	prefs, err := store.LoadPanelPreferences()
	if err != nil || len(prefs.Modules) != 9 || prefs.Lightweight {
		t.Fatal(prefs, err)
	}
	prefs.Modules = []string{}
	prefs.Lightweight = true
	if err := store.SavePanelPreferences(prefs); err != nil {
		t.Fatal(err)
	}
	prefs, err = store.LoadPanelPreferences()
	if err != nil || prefs.Modules == nil || len(prefs.Modules) != 0 || !prefs.Lightweight {
		t.Fatal("empty modules not preserved", prefs, err)
	}
	prefs.Modules = []string{"unknown"}
	if err := store.SavePanelPreferences(prefs); err == nil {
		t.Fatal("invalid module accepted")
	}
}
