package core

import (
	"math"
	"testing"
	"time"

	"envhome/internal/systemprobe"
)

func TestSystemRatesUseCounterDeltasAndElapsedTime(t *testing.T) {
	var accumulator SystemAccumulator
	now := time.Date(2026, 12, 14, 1, 0, 0, 0, time.UTC)
	reading := systemprobe.Snapshot{CPUAvailable: true, CPUUser: 100, CPUSystem: 50, CPUIdle: 850, MemoryAvailable: true, MemoryUsed: 4 << 30, MemoryTotal: 8 << 30, NetworkAvailable: true, Interfaces: []systemprobe.InterfaceCounters{{Name: "en0", Received: 1000, Sent: 500}}}
	first := accumulator.Add(now, reading)
	if first.CPUReady || first.NetworkReady || !math.IsNaN(first.Samples[0].CPU) || first.Samples[0].Memory != 50 {
		t.Fatal("first reading must not invent rates; available memory can be shown immediately")
	}
	reading.CPUUser, reading.CPUSystem, reading.CPUIdle = 130, 60, 910
	reading.Interfaces = []systemprobe.InterfaceCounters{{Name: "en0", Received: 5096, Sent: 1524}}
	second := accumulator.Add(now.Add(2*time.Second), reading)
	if !second.CPUReady || second.CPUPercent != 40 || !second.NetworkReady || second.ReceivedPerSecond != 2048 || second.SentPerSecond != 512 {
		t.Fatalf("incorrect deltas: %+v", second)
	}
	second.Samples[0].Memory = 999
	third := accumulator.Add(now.Add(3*time.Second), reading)
	if third.Samples[0].Memory != 50 {
		t.Fatal("published samples alias the accumulator history")
	}
}

func TestSystemCounterResetsAndNetworkInterfaceChanges(t *testing.T) {
	var accumulator SystemAccumulator
	now := time.Now()
	reading := systemprobe.Snapshot{CPUAvailable: true, CPUUser: 1000, CPUIdle: 1000, NetworkAvailable: true, Interfaces: []systemprobe.InterfaceCounters{{Name: "en0", Received: 10000, Sent: 5000}, {Name: "en1", Received: 100, Sent: 100}}}
	accumulator.Add(now, reading)
	reading.CPUUser, reading.CPUIdle = 10, 20
	reading.Interfaces = []systemprobe.InterfaceCounters{{Name: "en0", Received: 10, Sent: 5}, {Name: "en2", Received: 999999, Sent: 999999}}
	state := accumulator.Add(now.Add(time.Second), reading)
	if state.CPUReady || state.ReceivedPerSecond != 0 || state.SentPerSecond != 0 {
		t.Fatal("resets and new interfaces must not produce spikes")
	}
	reading.CPUUser, reading.CPUIdle = 20, 50
	reading.Interfaces = []systemprobe.InterfaceCounters{{Name: "en0", Received: 110, Sent: 55}, {Name: "en2", Received: 1000199, Sent: 1000099}}
	state = accumulator.Add(now.Add(2*time.Second), reading)
	if !state.CPUReady || state.CPUPercent != 25 || !state.NetworkReady || state.ReceivedPerSecond != 300 || state.SentPerSecond != 150 {
		t.Fatalf("rates did not recover after reset: %+v", state)
	}
}

func TestSystemSleepGapsAndUnavailableData(t *testing.T) {
	for _, interval := range []time.Duration{0, -time.Second, time.Minute} {
		t.Run(interval.String(), func(t *testing.T) {
			var accumulator SystemAccumulator
			now := time.Now()
			reading := systemprobe.Snapshot{CPUAvailable: true, CPUUser: 100, CPUIdle: 900, NetworkAvailable: true}
			accumulator.Add(now, reading)
			reading.CPUUser += 100
			state := accumulator.Add(now.Add(interval), reading)
			if state.CPUReady || state.NetworkReady {
				t.Fatal("invalid intervals must reset rate calculations")
			}
		})
	}
	var accumulator SystemAccumulator
	state := accumulator.Add(time.Now(), systemprobe.Snapshot{})
	for _, value := range []float64{state.Samples[0].CPU, state.Samples[0].Memory, state.Samples[0].Received, state.Samples[0].Sent, state.Samples[0].DiskFree, state.Samples[0].Battery} {
		if !math.IsNaN(value) {
			t.Fatal("unavailable values must leave gaps in graphs")
		}
	}
}

func TestSystemHistoryHasTimeAndCountBounds(t *testing.T) {
	var accumulator SystemAccumulator
	now := time.Now()
	var state SystemState
	for index := range 300 {
		state = accumulator.Add(now.Add(time.Duration(index)*time.Millisecond), systemprobe.Snapshot{})
	}
	if len(state.Samples) != 120 {
		t.Fatalf("history not bounded: %d", len(state.Samples))
	}
	state = accumulator.Add(now.Add(2*time.Minute), systemprobe.Snapshot{})
	if len(state.Samples) != 1 {
		t.Fatal("expired samples retained after a long gap")
	}
}
