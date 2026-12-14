package core

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestProxyConnectionsExcludeDirectAndUnknownRoutes(t *testing.T) {
	body := `{"connections":[{"id":"proxy","upload":100,"download":200,"chains":["HK","Proxy"],"metadata":{"host":"API.Example.COM","processPath":"/Applications/Editor.app/Contents/MacOS/Editor"}},{"id":"direct","upload":9000,"download":9000,"chains":["DIRECT","Proxy"],"metadata":{"process":"curl"}},{"id":"unknown","upload":1,"download":1,"metadata":{}}]}`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/connections" || r.Header.Get("Authorization") != "Bearer fixture" {
			t.Error("wrong request")
		}
		w.Write([]byte(body))
	}))
	defer server.Close()
	client := ClashClient{Controller: server.URL, Token: "fixture"}
	s, err := client.ReadProxy(context.Background())
	if err != nil || len(s.Connections) != 3 || !s.Connections[0].Proxy || s.Connections[1].Proxy || s.Connections[2].Proxy || s.Unknown != 1 || s.Connections[0].App != "Editor" || s.Connections[0].Domain != "api.example.com" {
		t.Fatal(s, err)
	}
	for _, bad := range []string{`{}`, `{"connections":null}`, `{"connections":[{"id":"a","upload":-1,"download":0}]}`, `{"connections":[{"id":"a","download":0}]}`} {
		body = bad
		if _, err = client.ReadProxy(context.Background()); err == nil {
			t.Fatal("accepted invalid connection data", bad)
		}
	}
	body = `{"connections":[]}`
	if _, err = client.ReadProxy(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func TestProxyReaderResolvesMissingProcessFromSourceMetadata(t *testing.T) {
	body := `{"connections":[{"id":"one","upload":10,"download":20,"chains":["Proxy"],"metadata":{"network":"tcp","sourceIP":"127.0.0.1","sourcePort":"44001","host":"example.com"}},{"id":"two","upload":10,"download":20,"chains":["Proxy"],"metadata":{"network":"tcp","sourceIP":"127.0.0.1","sourcePort":44002,"host":"example.com"}},{"id":"known","upload":10,"download":20,"chains":["Proxy"],"metadata":{"process":"curl"}}]}`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte(body)) }))
	defer server.Close()
	resolver := &ClashProcessResolver{command: func(_ context.Context, name string, _ ...string) ([]byte, error) {
		if name == "/usr/sbin/lsof" {
			return []byte("p500\nf8\nPTCP\nn127.0.0.1:44001->127.0.0.1:7897\nf9\nPTCP\nn127.0.0.1:44002->127.0.0.1:7897\n"), nil
		}
		return []byte("500 /Applications/Editor.app/Contents/MacOS/Editor\n"), nil
	}}
	state, err := (&ClashClient{Controller: server.URL, Processes: resolver}).ReadProxy(context.Background())
	if err != nil || len(state.Connections) != 3 || state.Connections[0].App != "Editor" || state.Connections[1].App != "Editor" || state.Connections[2].App != "curl" {
		t.Fatal("source metadata was not passed to the resolver", state, err)
	}
}
func TestProxyAccumulatorRanksThreeDaysAndDoesNotBackfill(t *testing.T) {
	now := time.Date(2026, 12, 14, 10, 0, 0, 0, time.FixedZone("CST", 8*3600))
	acc := NewClashProxyAccumulator(ClashProxyHistory{})
	proxy := ClashConnection{ID: "p", App: "Editor", Domain: "api.example.com", Proxy: true, Start: now.Add(-time.Hour), Upload: 100, Download: 500}
	direct := ClashConnection{ID: "d", App: "curl", Proxy: false, Upload: 100000, Download: 500000}
	acc.Add(now, "local", ClashProxySnapshot{Connections: []ClashConnection{proxy, direct}})
	proxy.Upload += 60
	proxy.Download += 300
	direct.Upload += 90000
	direct.Download += 90000
	state := acc.Add(now.Add(3*time.Second), "local", ClashProxySnapshot{Connections: []ClashConnection{proxy, direct}})
	if !state.Ready || state.UploadPerSecond != 20 || state.DownloadPerSecond != 100 {
		t.Fatal(state)
	}
	up, down := ClashProxyUsage(state.ProxyHistory, now.Add(time.Minute), "local")
	if up != 60 || down != 300 {
		t.Fatal("direct traffic counted", up, down)
	}
	newConnection := ClashConnection{ID: "new", App: "Browser", Domain: "docs.example.com", Proxy: true, Start: now.Add(4 * time.Second), Upload: 40, Download: 1000}
	state = acc.Add(now.Add(6*time.Second), "local", ClashProxySnapshot{Connections: []ClashConnection{proxy, newConnection}})
	ranks := ClashProxyRanking(state.ProxyHistory, now.Add(time.Minute), "local", "app")
	if len(ranks) != 2 || ranks[0].Name != "Browser" || ranks[0].Download != 1000 {
		t.Fatal(ranks)
	}
	proxy.Upload = 1
	proxy.Download = 1
	acc.Add(now.Add(9*time.Second), "local", ClashProxySnapshot{Connections: []ClashConnection{proxy}})
	proxy.Upload = 9000
	proxy.Download = 9000
	state = acc.Add(now.Add(time.Hour), "local", ClashProxySnapshot{Connections: []ClashConnection{proxy}})
	if state.Ready {
		t.Fatal("gap charged")
	}
	acc.Reset()
	acc.Add(now.Add(time.Hour+3*time.Second), "local", ClashProxySnapshot{Connections: []ClashConnection{proxy}})
	up, down = ClashProxyUsage(acc.History(), now.Add(2*time.Hour), "local")
	if up != 100 || down != 1300 {
		t.Fatal("reset backfilled", up, down)
	}
	h := acc.History()
	h.Records = append(h.Records, ClashProxyRecord{Hour: now.AddDate(0, 0, -3), Controller: "local", App: "old", Upload: 9000}, ClashProxyRecord{Hour: now, Controller: "other", App: "other", Upload: 9000})
	ranks = ClashProxyRanking(h, now.Add(time.Minute), "local", "domain")
	if len(ranks) != 2 || ranks[0].Name != "docs.example.com" {
		t.Fatal("window or source filter failed", ranks)
	}
	hours := ClashProxyHours(h, now, "local")
	if len(hours) != 59 {
		t.Fatal("local calendar hours wrong", len(hours))
	}
}
func TestProxyHistoryDoesNotReuseLegacyTotals(t *testing.T) {
	store := NewStore(t.TempDir())
	now := time.Now().Truncate(time.Hour)
	if err := store.SaveClashHistory(ClashHistory{[]ClashRecord{{now, "local", 100000, 100000}}}); err != nil {
		t.Fatal(err)
	}
	h, err := store.LoadClashProxyHistory()
	if err != nil || len(h.Records) != 0 {
		t.Fatal("legacy mixed totals reused")
	}
	h.Records = []ClashProxyRecord{{Hour: now, Controller: "local", App: "Editor", Domain: "example.com", Upload: 20, Download: 80}}
	if err = store.SaveClashProxyHistory(h); err != nil {
		t.Fatal(err)
	}
	got, err := store.LoadClashProxyHistory()
	if err != nil || len(got.Records) != 1 || got.Records[0].App != "Editor" {
		t.Fatal(got, err)
	}
	info, err := os.Stat(filepath.Join(store.Root(), "clash-proxy-traffic.json"))
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatal("wrong history permissions", err)
	}
}

func TestClashLateProcessIdentityPreservesDeltasAndUnattributedHistory(t *testing.T) {
	now := time.Now().Truncate(time.Second)
	acc := NewClashProxyAccumulator(ClashProxyHistory{})
	c := ClashConnection{ID: "a", Start: now.Add(-time.Second), App: "未知软件", Domain: "example.com", Proxy: true, Download: 100}
	acc.Add(now, "local", ClashProxySnapshot{Connections: []ClashConnection{c}})
	c.Download += 20
	acc.Add(now.Add(3*time.Second), "local", ClashProxySnapshot{Connections: []ClashConnection{c}})
	c.App, c.Download = "Browser", c.Download+30
	acc.Add(now.Add(6*time.Second), "local", ClashProxySnapshot{Connections: []ClashConnection{c}})
	c.App, c.Download = ClashUnidentifiedApp, c.Download+40
	state := acc.Add(now.Add(9*time.Second), "local", ClashProxySnapshot{Connections: []ClashConnection{c}})
	ranks := ClashProxyRanking(state.ProxyHistory, now.Add(time.Minute), "local", "app")
	if len(ranks) != 1 || ranks[0].Name != "Browser" || ranks[0].Download != 70 {
		t.Fatal("late or missing identity lost traffic", ranks)
	}
	_, missing := ClashUnattributedUsage(state.ProxyHistory, now.Add(time.Minute), "local")
	_, total := ClashProxyUsage(state.ProxyHistory, now.Add(time.Minute), "local")
	domains := ClashProxyRanking(state.ProxyHistory, now.Add(time.Minute), "local", "domain")
	if missing != 20 || total != 90 || len(domains) != 1 || domains[0].Download != 90 {
		t.Fatal("unattributed history was discarded or invented", missing, total, domains)
	}
}

func TestProxyDailyChartUsesLocalDaysAndCurrentController(t *testing.T) {
	now := time.Date(2026, 12, 14, 10, 0, 0, 0, time.FixedZone("CST", 8*3600))
	h := ClashProxyHistory{Records: []ClashProxyRecord{
		{Hour: time.Date(2026, 12, 11, 16, 0, 0, 0, time.UTC), Controller: "local", Upload: 10, Download: 20},
		{Hour: time.Date(2026, 12, 12, 17, 0, 0, 0, time.UTC), Controller: "local", Upload: 30, Download: 40},
		{Hour: now.Truncate(time.Hour), Controller: "local", Upload: 50, Download: 60},
		{Hour: now.Truncate(time.Hour), Controller: "other", Upload: 9000},
		{Hour: now.AddDate(0, 0, -3), Controller: "local", Upload: 9000},
	}}
	days := ClashProxyDays(h, now, "local")
	if len(days) != 3 || days[0].Day.Day() != 12 || days[0].Upload != 10 || days[1].Download != 40 || days[2].Upload != 50 {
		t.Fatal("incorrect local daily totals", days)
	}
	var up, down int64
	for _, d := range days {
		up += d.Upload
		down += d.Download
	}
	wantUp, wantDown := ClashProxyUsage(h, now, "local")
	if up != wantUp || down != wantDown {
		t.Fatal("chart and ranking totals disagree")
	}
}
