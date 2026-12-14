package core

import (
	"context"
	"envhome/internal/systemprobe"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestProcessCPUUsesElapsedTimeAndSortSwitchDoesNotMutateSamples(t *testing.T) {
	var a ProcessAccumulator
	at := time.Now()
	sample := systemprobe.ProcessSnapshot{Processes: []systemprobe.ProcessCounters{{PID: 10, Start: 1, Name: "builder", Path: "/usr/local/bin/builder", CPUTime: 1000000000, Memory: 128 << 20}, {PID: 20, Start: 1, Name: "editor", CPUTime: 1000000000, Memory: 512 << 20}}}
	first := a.Add(at, sample)
	if first.Items[0].CPUReady {
		t.Fatal("CPU fabricated without a baseline")
	}
	sample.Processes[0].CPUTime += 3000000000
	sample.Processes[1].CPUTime += 200000000
	state := a.Add(at.Add(2*time.Second), sample)
	if state.Items[0].CPUPercent != 150 || !state.Items[0].CPUReady {
		t.Fatalf("incorrect multicore CPU: %+v", state)
	}
	cpu := ProcessRanking(state, "cpu", 1)
	memory := ProcessRanking(state, "memory", 1)
	if cpu[0].PID != 10 || memory[0].PID != 20 || state.Items[0].PID != 10 {
		t.Fatal("incorrect ranking or mutated sample")
	}
	sample.Processes[0].Start++
	recycled := a.Add(at.Add(3*time.Second), sample)
	if recycled.Items[0].CPUReady {
		t.Fatal("recycled PID retained CPU baseline")
	}
	gap := a.Add(at.Add(time.Minute), sample)
	if gap.Items[1].CPUReady {
		t.Fatal("sleep gap produced misleading CPU")
	}
}

func TestDeveloperDiskCountsCachesAndProjectBuildsWithoutFollowingSymlinks(t *testing.T) {
	home := t.TempDir()
	cache := filepath.Join(home, "cache")
	build := filepath.Join(home, "projects", "api", "build")
	outside := filepath.Join(home, "outside")
	for _, p := range []string{cache, build, outside} {
		if err := os.MkdirAll(p, 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(p, "artifact"), make([]byte, 16384), 0644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(outside, filepath.Join(build, "linked-dependencies")); err != nil {
		t.Fatal(err)
	}
	state := (DeveloperDiskScanner{Home: home, Env: []string{"GOCACHE=" + cache}}).Scan(context.Background(), []string{filepath.Join(home, "projects")})
	if len(state.Items) != 2 {
		t.Fatalf("missing or extra directories: %+v", state)
	}
	for _, item := range state.Items {
		if item.Files != 1 || item.Bytes == 0 || item.Partial {
			t.Fatalf("incorrect allocation: %+v", item)
		}
	}
	limited := (DeveloperDiskScanner{Home: home, Env: []string{"GOCACHE=" + cache}, MaxEntries: 1}).Scan(context.Background(), nil)
	if len(limited.Items) != 1 || !limited.Items[0].Partial || limited.Items[0].Note == "" {
		t.Fatalf("limit concealed partial result: %+v", limited)
	}
}
