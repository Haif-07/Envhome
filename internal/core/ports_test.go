package core

import (
	"context"
	"errors"
	"os/exec"
	"syscall"
	"testing"
)

func TestListenersAggregateIPv6AndSortDeveloperPorts(t *testing.T) {
	items := parseListeners([]byte("p40\ncnode\nu502\nf1\ntIPv4\nn127.0.0.1:5173\nf2\ntIPv6\nn[::1]:5173\nn[::1]:5173\nninvalid\nn*:70000\np41\nchelper\nu502\nn*:7000\np42\ncserver\nu502\nn*:3000\npbad\nu502\nn*:8000\n"))
	if len(items) != 3 || items[0].Port != 3000 || items[1].Port != 5173 || items[2].Port != 7000 {
		t.Fatalf("ports: %+v", items)
	}
	if items[1].Address != "127.0.0.1 · [::1]" || !items[1].Common || items[1].CanEnd {
		t.Fatalf("address: %+v", items[1])
	}
}

func TestPortReadVerifiesOwnerSystemAndSelf(t *testing.T) {
	scanner := NewPortScanner()
	scanner.userID, scanner.ownPID = 502, 44
	scanner.command = func(_ context.Context, name string, _ ...string) ([]byte, error) {
		if name == "/usr/sbin/lsof" {
			return []byte("p40\ncnode\nu502\nn*:3000\np41\ncSystem\nu502\nn*:7000\np42\ncOtherUser\nu0\nn*:8080\np43\ncUnverified\nu502\nn*:9000\np44\ncEnvhome\nu502\nn*:4000\n"), nil
		}
		return []byte("40 502 Mon Dec 14 01:30:50 2026 /opt/homebrew/bin/node\n41 502 Mon Dec 14 01:30:50 2026 /System/Library/ControlCenter\n42 0 Mon Dec 14 01:30:50 2026 /opt/homebrew/bin/node\n44 502 Mon Dec 14 01:30:50 2026 /Applications/Envhome\n"), nil
	}
	items, warnings, err := scanner.Read(context.Background())
	if err != nil || len(items) != 5 || len(warnings) == 0 {
		t.Fatalf("read: %+v %v %v", items, warnings, err)
	}
	for _, item := range items {
		if item.CanEnd != (item.PID == 40) {
			t.Fatalf("unsafe permission: %+v", item)
		}
	}
	scanner.command = func(_ context.Context, _ string, _ ...string) ([]byte, error) {
		return nil, errors.New("permission denied")
	}
	if _, _, err := scanner.Read(context.Background()); err == nil {
		t.Fatal("failure not reported")
	}
}

func TestNoListenersExitOneIsEmptyState(t *testing.T) {
	// lsof uses exit status 1 for an empty result. The helper only supplies that
	// status; no live listener or process is touched.
	cmd := exec.Command("/usr/bin/false")
	err := cmd.Run()
	scanner := NewPortScanner()
	scanner.command = func(context.Context, string, ...string) ([]byte, error) { return nil, err }
	items, _, err := scanner.Read(context.Background())
	if err != nil || len(items) != 0 {
		t.Fatalf("empty listeners: %v %v", items, err)
	}
}

func TestEndRechecksIdentityAndSendsOnlySIGTERM(t *testing.T) {
	original := []byte("40 502 Mon Dec 14 01:30:50 2026 /opt/homebrew/bin/node\n")
	detail := parseProcessDetails(original)[40]
	item := Listener{PID: 40, UID: 502, CanEnd: true, Identity: detail.identity, Executable: detail.executable}
	scanner := NewPortScanner()
	scanner.userID, scanner.ownPID = 502, 99
	calls := 0
	scanner.signal = func(pid int, sig syscall.Signal) error {
		calls++
		if pid != 40 || sig != syscall.SIGTERM {
			t.Fatalf("unexpected signal %d %v", pid, sig)
		}
		return nil
	}
	scanner.command = func(context.Context, string, ...string) ([]byte, error) {
		return []byte("40 502 Mon Dec 14 01:31:50 2026 /opt/homebrew/bin/node\n"), nil
	}
	if scanner.End(context.Background(), item) == nil || calls != 0 {
		t.Fatal("recycled PID was signaled")
	}
	scanner.command = func(context.Context, string, ...string) ([]byte, error) { return original, nil }
	if err := scanner.End(context.Background(), item); err != nil || calls != 1 {
		t.Fatalf("matching identity: %v calls=%d", err, calls)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if scanner.End(ctx, item) == nil || calls != 1 {
		t.Fatal("canceled action sent signal")
	}
	item.CanEnd = false
	if scanner.End(context.Background(), item) == nil || calls != 1 {
		t.Fatal("protected process sent signal")
	}
}
