package core

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

func TestDockerUnixReadAndIdentityVerifiedMutation(t *testing.T) {
	id := strings.Repeat("a", 64)
	var starts atomic.Int32
	var wrong atomic.Bool
	socketDir, err := os.MkdirTemp("/tmp", "eh-docker-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(socketDir) })
	socket := filepath.Join(socketDir, "engine.sock")
	listener, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/version":
			w.Write([]byte(`{"Version":"27.5"}`))
		case "/containers/json":
			json.NewEncoder(w).Encode([]map[string]any{{"Id": id, "Names": []string{"/api"}, "Image": "node:22", "State": "running", "Status": "Up", "Ports": []map[string]any{{"PrivatePort": 3000, "PublicPort": 8080, "Type": "tcp", "IP": "127.0.0.1"}}}})
		case "/containers/" + id + "/stats":
			w.Write([]byte(`{"cpu_stats":{"cpu_usage":{"total_usage":200},"system_cpu_usage":1000,"online_cpus":2},"precpu_stats":{"cpu_usage":{"total_usage":100},"system_cpu_usage":500},"memory_stats":{"usage":1000,"limit":2000,"stats":{"inactive_file":100}}}`))
		case "/system/df":
			w.Write([]byte(`{"LayersSize":2000,"Volumes":[{"UsageData":{"Size":3000}}],"Containers":[{"SizeRw":500}]}`))
		case "/containers/" + id + "/json":
			name := "/api"
			if wrong.Load() {
				name = "/other"
			}
			json.NewEncoder(w).Encode(map[string]any{"Id": id, "Name": name, "State": map[string]bool{"Running": false}})
		case "/containers/" + id + "/start":
			if r.Method != "POST" {
				t.Error("mutation method")
			}
			starts.Add(1)
			w.WriteHeader(204)
		default:
			w.WriteHeader(404)
		}
	})}
	go server.Serve(listener)
	t.Cleanup(func() { server.Close() })
	client := &DockerClient{Socket: socket, Home: t.TempDir()}
	state := client.Read(context.Background())
	if !state.Running || len(state.Containers) != 1 || state.ImagesBytes != 2000 || state.VolumesBytes != 3000 {
		t.Fatalf("Docker state: %+v", state)
	}
	item := state.Containers[0]
	if item.CPUPercent != 40 || item.Memory != 900 || !strings.Contains(item.Ports, "8080") {
		t.Fatalf("stats: %+v", item)
	}
	wrong.Store(true)
	if client.Change(context.Background(), item, true) == nil || starts.Load() != 0 {
		t.Fatal("changed identity mutated")
	}
	wrong.Store(false)
	if err := client.Change(context.Background(), item, true); err != nil || starts.Load() != 1 {
		t.Fatalf("start: %v", err)
	}
}
func TestGitHubAccountSearchContributionsActionsAndStars(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test-only" {
			t.Error("missing authorization")
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/user":
			w.Write([]byte(`{"login":"demo","name":"Demo","html_url":"https://github.com/demo"}`))
		case "/search/issues":
			w.Write([]byte(`{"total_count":4,"items":[{"title":"Review","number":8,"html_url":"https://github.com/demo/api/pull/8","repository_url":"https://api.github.com/repos/demo/api"}]}`))
		case "/graphql":
			w.Write([]byte(`{"data":{"viewer":{"contributionsCollection":{"contributionCalendar":{"totalContributions":20,"weeks":[{"contributionDays":[{"date":"2026-12-14","contributionCount":3}]}]}},"repositories":{"nodes":[{"nameWithOwner":"demo/api","url":"https://github.com/demo/api","stargazerCount":12}]}}}}`))
		case "/repos/demo/api/actions/runs":
			w.Write([]byte(`{"workflow_runs":[{"name":"CI","status":"completed","conclusion":"success","html_url":"https://github.com/demo/api/actions/runs/1"}]}`))
		default:
			w.WriteHeader(404)
		}
	}))
	defer server.Close()
	state := (&GitHubClient{Base: server.URL, Token: "test-only"}).Read(context.Background())
	if !state.Connected || state.PRCount != 4 || state.Contributions != 20 || len(state.Days) != 1 || len(state.Actions) != 1 || state.Actions[0].Status != "success" {
		t.Fatalf("GitHub: %+v", state)
	}
	store := NewStore(t.TempDir())
	if err := store.RecordStars(&state); err != nil {
		t.Fatal(err)
	}
	state.Repos[0].Stars = 15
	store.RecordStars(&state)
	if !state.Repos[0].DeltaKnown || state.Repos[0].Delta != 3 {
		t.Fatal("star delta missing")
	}
	if SafeGitHubURL("https://github.com.evil.test/") || SafeGitHubURL("javascript:alert(1)") {
		t.Fatal("unsafe URL accepted")
	}
}
func TestTerminalCommandShadowingAndVersionSwitch(t *testing.T) {
	root := t.TempDir()
	a, b := filepath.Join(root, "a"), filepath.Join(root, "b")
	os.MkdirAll(a, 0700)
	os.MkdirAll(b, 0700)
	for _, dir := range []string{a, b} {
		os.WriteFile(filepath.Join(dir, "node"), []byte("#!/bin/sh\n"), 0700)
	}
	paths := CheckPaths(a + ":" + b + ":" + a + ":" + filepath.Join(root, "missing"))
	shadows, truncated := DiagnoseCommands(paths)
	if truncated || len(shadows) != 1 || shadows[0].Active != filepath.Join(a, "node") || len(shadows[0].Hidden) != 1 || !paths[2].Duplicate || paths[3].Exists {
		t.Fatal("PATH diagnostic incorrect")
	}
	cfg := ManagedConfig{Variables: map[string]string{"KEEP": "yes"}, Paths: []string{a, b}}
	changed, err := SwitchConfig(cfg, Tool{Name: "Node.js", Path: filepath.Join(b, "node")})
	if err != nil || changed.Paths[0] != b || changed.Variables["KEEP"] != "yes" {
		t.Fatal("switch incorrect")
	}
	if !NewerVersion("22.12.1", "v22.9.9") || NewerVersion("22.1.0", "v22.1.0") {
		t.Fatal("version comparison")
	}
	vars := TerminalVariables([]string{"NODE_ENV=development", "PATH=" + a}, []Variable{{Name: "NODE_ENV", Value: "old", Managed: true}})
	if len(vars) != 2 || vars[0].Value != "development" || !vars[0].Managed {
		t.Fatal("effective terminal value lost")
	}
}
func TestLoginInventoryScopesAndProvenance(t *testing.T) {
	text := `Records for UID 501
UUID: 123
Name: Editor
Type: app (0x2)
Disposition: [enabled, allowed]
Identifier: app.editor
URL: file:///Applications/My%20Editor.app/
Developer Name: Example
Records for UID 999
UUID: other
Name: Other
Type: app (0x2)
Disposition: [enabled, allowed]
URL: file:///Applications/Other.app/
`
	items := ParseLoginItems(text, 501)
	if len(items) != 1 || items[0].Path != "/Applications/My Editor.app/" || !items[0].Enabled || items[0].Editable {
		t.Fatalf("login inventory: %+v", items)
	}
}

func TestDockerDiskAvoidsDoubleCountingAndPruneKeepsData(t *testing.T) {
	var mutations []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method == "POST" {
			mutations = append(mutations, r.URL.Path)
		}
		switch r.URL.Path {
		case "/version":
			w.Write([]byte(`{"Version":"28.0"}`))
		case "/info":
			w.Write([]byte(`{"Name":"orbstack","OperatingSystem":"OrbStack"}`))
		case "/containers/json":
			w.Write([]byte(`[]`))
		case "/system/df":
			w.Write([]byte(`{"LayersSize":1000,"Images":[{"Id":"one","RepoTags":["node:22"],"Size":800,"SharedSize":500,"Containers":0},{"Id":"two","Size":700,"SharedSize":500,"Containers":1}],"Volumes":[{"UsageData":{"Size":400,"RefCount":1}},{"UsageData":{"Size":100,"RefCount":0}}],"Containers":[{"SizeRw":50,"State":"exited"}],"BuildCache":[{"Size":500,"Shared":true,"InUse":false},{"Size":200,"Shared":false,"InUse":false},{"Size":100,"Shared":false,"InUse":true}]}`))
		case "/build/prune":
			w.Write([]byte(`{"SpaceReclaimed":120}`))
		case "/images/prune":
			if r.URL.Query().Get("filters") != `{"dangling":["true"]}` {
				t.Error("prune filter changed")
			}
			w.Write([]byte(`{"SpaceReclaimed":30}`))
		default:
			w.WriteHeader(404)
		}
	}))
	defer server.Close()
	client := &DockerClient{Home: t.TempDir(), Client: server.Client()}
	client.Client = &http.Client{Transport: dockerTestTransport{base: server.URL}}
	v := client.Read(context.Background())
	if !v.DiskAvailable || v.DiskTotal() != 1850 || v.CacheBytes != 300 || v.ImagesReclaimBytes != 300 || v.DiskReclaimable() != 650 || v.Provider != "OrbStack" {
		t.Fatal("incorrect disk accounting", v)
	}
	released, err := client.PruneCaches(context.Background())
	if err != nil || released != 150 {
		t.Fatal("prune", released, err)
	}
	if strings.Join(mutations, ",") != "/build/prune,/images/prune" {
		t.Fatal("prune touched containers or volumes", mutations)
	}
}

type dockerTestTransport struct{ base string }

func (d dockerTestTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	copy := r.Clone(r.Context())
	u := *r.URL
	copy.URL = &u
	base, err := url.Parse(d.base)
	if err != nil {
		return nil, err
	}
	copy.URL.Scheme, copy.URL.Host = base.Scheme, base.Host
	return http.DefaultTransport.RoundTrip(copy)
}
