package core

import (
	"context"
	"net"
	"net/netip"
	"os"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestClashProcessResolverMatchesLocalEndpointAndCachesConnection(t *testing.T) {
	now := time.Now()
	calls := 0
	r := &ClashProcessResolver{now: func() time.Time { return now }}
	r.command = func(_ context.Context, name string, args ...string) ([]byte, error) {
		calls++
		if name == "/usr/sbin/lsof" {
			return []byte("p100\nf8\nPTCP\nn127.0.0.1:50100->127.0.0.1:7897\np200\nf9\nPTCP\nn127.0.0.1:7897->127.0.0.1:50100\np300\nf10\nPTCP\nn[::1]:50101->[::1]:7897\n"), nil
		}
		if strings.Join(args, " ") != "-p 100,300 -o pid= -o comm=" {
			t.Fatal("unexpected process selection", args)
		}
		return []byte("100 /Applications/Google Chrome.app/Contents/Frameworks/Google Chrome Helper.app/Contents/MacOS/Google Chrome Helper\n300 /usr/bin/curl\n"), nil
	}
	connections := []ClashConnection{
		{ID: "browser", Start: now, App: ClashUnidentifiedApp, Proxy: true, Network: "tcp", SourceIP: "127.0.0.1", SourcePort: 50100},
		{ID: "curl", Start: now, App: ClashUnidentifiedApp, Proxy: true, Network: "tcp", SourceIP: "::1", SourcePort: 50101},
		{ID: "lan", Start: now, App: ClashUnidentifiedApp, Proxy: true, Network: "tcp", SourceIP: "203.0.113.1", SourcePort: 50100},
		{ID: "direct", Start: now, App: ClashUnidentifiedApp, Network: "tcp", SourceIP: "127.0.0.1", SourcePort: 50100},
	}
	snapshot := ClashProxySnapshot{Connections: append([]ClashConnection(nil), connections...)}
	r.Resolve(context.Background(), &snapshot)
	if snapshot.Connections[0].App != "Google Chrome" || snapshot.Connections[1].App != "curl" || snapshot.Connections[2].App != ClashUnidentifiedApp || snapshot.Connections[3].App != ClashUnidentifiedApp || calls != 2 {
		t.Fatal("wrong socket attribution", snapshot, calls)
	}
	snapshot.Connections = append([]ClashConnection(nil), connections...)
	now = now.Add(5 * time.Second)
	r.Resolve(context.Background(), &snapshot)
	if snapshot.Connections[0].App != "Google Chrome" || calls != 2 {
		t.Fatal("existing connection was rescanned", snapshot, calls)
	}
	snapshot.Connections[0].Start = now
	snapshot.Connections[0].App = ClashUnidentifiedApp
	r.Resolve(context.Background(), &snapshot)
	if snapshot.Connections[0].App != ClashUnidentifiedApp || calls != 2 {
		t.Fatal("reused socket inherited old identity or bypassed throttle")
	}
}

func TestClashSocketOwnersRejectAmbiguousOwnersAndListeners(t *testing.T) {
	owners := clashSocketOwners([]byte("p100\nf1\nPTCP\nn127.0.0.1:4000->127.0.0.1:7897\np101\nf2\nPTCP\nn127.0.0.1:4000->127.0.0.1:7897\nf3\nPTCP\nn127.0.0.1:5000\nf4\nPUDP\nn[::1]:6000\n"))
	key := clashSocket{"TCP", netip.MustParseAddr("127.0.0.1"), 4000}
	if owners[key] != -1 || len(owners) != 2 || owners[clashSocket{"UDP", netip.MustParseAddr("::1"), 6000}] != 101 {
		t.Fatal("ambiguous or listening socket was accepted", owners)
	}
	for _, raw := range []string{"\"50100\"", "50100"} {
		if clashSourcePort([]byte(raw)) != 50100 {
			t.Fatal("source port compatibility failed")
		}
	}
	for _, raw := range []string{"null", "0", "-1", "65536", "\"bad\""} {
		if clashSourcePort([]byte(raw)) != 0 {
			t.Fatal("invalid source port accepted")
		}
	}
}

func TestClashProcessResolverLocalSocket(t *testing.T) {
	if runtime.GOOS != "darwin" || os.Getenv("ENVHOME_CHECK_LOCAL_PROCESS") != "1" {
		t.Skip("opt-in native process lookup")
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	client, err := net.Dial("tcp", listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	server, err := listener.Accept()
	if err != nil {
		t.Fatal(err)
	}
	defer server.Close()
	address := client.LocalAddr().(*net.TCPAddr)
	snapshot := ClashProxySnapshot{Connections: []ClashConnection{{ID: "live", Start: time.Now(), App: ClashUnidentifiedApp, Proxy: true, Network: "tcp", SourceIP: address.IP.String(), SourcePort: address.Port}}}
	NewClashProcessResolver().Resolve(context.Background(), &snapshot)
	if unidentifiedClashApp(snapshot.Connections[0].App) {
		t.Fatal("native socket owner was not resolved")
	}
}
