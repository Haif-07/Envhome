package core

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
)

func TestPortClassificationUsesProxyConfigurationAndExecutable(t *testing.T) {
	configured := ConfiguredProxyPorts([]byte("HTTPEnable : 1\nHTTPProxy : 127.0.0.1\nHTTPPort : 8123\nHTTPSEnable : 0\nHTTPSProxy : localhost\nHTTPSPort : 8080\nSOCKSEnable : 1\nSOCKSProxy : proxy.example\nSOCKSPort : 1080\n"))
	if !slices.Equal(configured, []int{8123}) {
		t.Fatal(configured)
	}
	for _, tc := range []struct {
		item Listener
		want string
	}{
		{Listener{Name: "node", Port: 8123}, PortProxy},
		{Listener{Name: "mihomo", Port: 9090, Common: true}, PortProxy},
		{Listener{Name: "ControlCenter", Port: 5000, Common: true, Executable: "/System/Library/CoreServices/ControlCenter.app/Contents/MacOS/ControlCenter"}, PortSystem},
		{Listener{Name: "node", Port: 12345}, PortDevelopment},
		{Listener{Name: "server", Port: 3000, Common: true}, PortDevelopment},
		{Listener{Name: "com.docker.backend", Port: 8080, Common: true}, PortOther},
		{Listener{Name: "unidentified", Port: 7890}, PortOther},
	} {
		if got := ListenerCategory(tc.item, configured); got != tc.want {
			t.Fatalf("%+v: %s != %s", tc.item, got, tc.want)
		}
	}
}

func TestSystemProxySupplementRequiresObservedListeningSocket(t *testing.T) {
	data := []byte("Proto Recv-Q Send-Q Local Address Foreign Address (state) rxbytes txbytes rhiwat shiwat pid epid\n" +
		"tcp4 0 0 127.0.0.1.7897 *.* LISTEN 0 0 131072 131072 44 0\n" +
		"tcp6 0 0 ::1.7897 *.* LISTEN 0 0 131072 131072 44 0\n" +
		"tcp4 0 0 127.0.0.1.7897 *.* LISTEN 0 0 131072 131072 44 0\n" +
		"tcp4 0 0 127.0.0.1.7898 *.* ESTABLISHED 0 0 131072 131072 45 0\n" +
		"tcp4 0 0 192.168.1.20.7898 *.* LISTEN 0 0 131072 131072 45 0\n" +
		"tcp4 0 0 127.0.0.1.9097 *.* LISTEN 0 0 131072 131072 44 0\n")
	got := withSystemProxyListeners(nil, data, []int{7897, 7898})
	if len(got) != 1 || got[0].Port != 7897 || got[0].PID != 44 || got[0].Address != "127.0.0.1 · ::1" || got[0].CanEnd || got[0].Category != PortProxy {
		t.Fatalf("incorrect observed proxy: %+v", got)
	}
	original := []Listener{{ID: "44:TCP:7897", PID: 44, Port: 7897, Address: "*", Name: "mihomo"}}
	if got := withSystemProxyListeners(original, data, []int{7897}); len(got) != 1 || got[0].Name != "mihomo" || original[0].Address != "*" {
		t.Fatalf("duplicated visible listener: %+v", got)
	}
}

func TestPortReadFindsPrivilegedSystemProxyWithoutLsofResults(t *testing.T) {
	scanner := NewPortScanner()
	scanner.command = func(_ context.Context, name string, _ ...string) ([]byte, error) {
		switch name {
		case "/usr/sbin/lsof":
			return nil, nil
		case "/usr/sbin/scutil":
			return []byte("HTTPEnable : 1\nHTTPProxy : 127.0.0.1\nHTTPPort : 7897\n"), nil
		case "/usr/sbin/netstat":
			return []byte("Proto Recv-Q Send-Q Local Address Foreign Address (state) rxbytes txbytes rhiwat shiwat pid epid\ntcp4 0 0 127.0.0.1.7897 *.* LISTEN 0 0 131072 131072 44 0\n"), nil
		case "/bin/ps":
			return []byte("44 0 Mon Dec 14 01:30:50 2026 /Library/Application Support/clash/verge-mihomo\n"), nil
		}
		t.Fatalf("unexpected command %s", name)
		return nil, nil
	}
	items, _, err := scanner.Read(context.Background())
	if err != nil || len(items) != 1 || items[0].Name != "verge-mihomo" || items[0].UID != 0 || items[0].CanEnd || items[0].Category != PortProxy || items[0].Identity == "" {
		t.Fatalf("proxy listener not safely enriched: %+v %v", items, err)
	}
}

func TestPublishedPortsJoinAddressAndKeepInvisibleMappings(t *testing.T) {
	original := []Listener{{ID: "node", Name: "node", Port: 8080, Address: "127.0.0.2", CanEnd: true}, {ID: "docker", Name: "com.docker.backend", Port: 8080, Address: "127.0.0.1", CanEnd: true}}
	mapped := WithPublishedPorts(original, []PublishedPort{{ContainerID: "api", Container: "api", HostIP: "127.0.0.1", HostPort: 8080, ContainerPort: 3000, Protocol: "tcp"}, {ContainerID: "db", Container: "db", HostIP: "0.0.0.0", HostPort: 5432, ContainerPort: 5432, Protocol: "tcp"}, {ContainerID: "dns", HostPort: 5353, ContainerPort: 53, Protocol: "udp"}})
	if len(mapped) != 3 || mapped[0].Mapping != "" || !mapped[0].CanEnd || mapped[1].Category != PortDocker || mapped[1].CanEnd || mapped[2].PID != 0 || mapped[2].CanEnd {
		t.Fatalf("incorrect mapping: %+v", mapped)
	}
	if original[1].Mapping != "" || !original[1].CanEnd {
		t.Fatal("mutated input sample")
	}
	if mapped[1].Mapping != "api · 8080 → 3000/tcp" {
		t.Fatal(mapped[1].Mapping)
	}
}

func TestDockerPublishedPortsOnlyRequestsRunningContainerBindings(t *testing.T) {
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.URL.RequestURI() != "/containers/json?all=0" {
			t.Errorf("unexpected endpoint %s", r.URL)
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`[{"Id":"abc","Names":["/api"],"Ports":[{"IP":"127.0.0.1","Type":"tcp","PublicPort":8080,"PrivatePort":3000},{"Type":"tcp","PrivatePort":4000}]}]`))
	}))
	defer server.Close()
	transport := &http.Transport{DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, network, server.Listener.Addr().String())
	}}
	defer transport.CloseIdleConnections()
	client := &DockerClient{Client: &http.Client{Transport: transport}}
	ports, err := client.PublishedPorts(context.Background())
	if err != nil || calls != 1 || len(ports) != 1 || ports[0].HostPort != 8080 || ports[0].Container != "api" {
		t.Fatalf("%+v %v", ports, err)
	}
}
