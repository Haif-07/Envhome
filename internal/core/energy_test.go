package core

import (
	"envhome/internal/systemprobe"
	"math"
	"testing"
	"time"
)

func TestEnergyCountsAggregateAndNeverInventSleepOrPIDReuse(t *testing.T) {
	now := time.Date(2026, 12, 14, 8, 0, 0, 0, time.UTC)
	acc := NewEnergyAccumulator(EnergyHistory{})
	read := systemprobe.EnergySnapshot{PowerWatts: 10, PowerAvailable: true, Processes: []systemprobe.ProcessCounters{{PID: 10, Start: 1, ID: "app", Name: "Editor", EnergyNJ: 1e9, EnergyAvailable: true}, {PID: 11, Start: 2, ID: "app", Name: "Editor", EnergyNJ: 2e9, EnergyAvailable: true}}}
	first := acc.Add(now, read)
	if first.Ready || first.Apps[0].Watts != 0 || len(first.History.Records) != 0 {
		t.Fatal("baseline was charged as energy")
	}
	read.Processes[0].EnergyNJ += 6e9
	read.Processes[1].EnergyNJ += 3e9
	state := acc.Add(now.Add(3*time.Second), read)
	if len(state.Apps) != 1 || state.Apps[0].Processes != 2 || state.Apps[0].Watts != 3 || math.Abs(state.Apps[0].WattHours-9e9/3.6e12) > 1e-10 {
		t.Fatalf("aggregate: %+v", state.Apps)
	}
	total := state.History.Records[0].WattHours
	machine := state.History.Machine[0].WattHours
	read.Processes[0].Start = 3
	read.Processes[0].EnergyNJ += 30e9
	read.Processes[1].EnergyNJ = 0
	reset := acc.Add(now.Add(6*time.Second), read)
	if reset.Apps[0].Watts != 0 || reset.History.Records[0].WattHours != total {
		t.Fatal("PID reuse or counter reset generated energy")
	}
	read.Processes[0].EnergyNJ += 90e9
	sleep := acc.Add(now.Add(time.Hour), read)
	if sleep.Ready || sleep.Apps[0].Watts != 0 || sleep.History.Records[0].WattHours != total {
		t.Fatal("sleep gap generated energy")
	}
	if sleep.History.Machine[0].WattHours <= machine {
		t.Fatal("valid machine interval missing")
	}
	read.Processes = nil
	exited := acc.Add(now.Add(time.Hour+3*time.Second), read)
	ranking := EnergyRanking(exited, "today")
	if len(ranking) != 1 || ranking[0].Name != "Editor" {
		t.Fatal("exited app history lost")
	}
}
func TestEnergyHistoryStorageAndRetention(t *testing.T) {
	store := NewStore(t.TempDir())
	h, err := store.LoadEnergyHistory()
	if err != nil || len(h.Records) != 0 {
		t.Fatal(err)
	}
	now := time.Now()
	h.Records = []EnergyRecord{{Hour: now.Truncate(time.Hour), ID: "editor", Name: "Editor", WattHours: 1.25}, {Hour: now.Add(-9 * 24 * time.Hour), ID: "old", WattHours: 10}}
	if err = store.SaveEnergyHistory(h); err != nil {
		t.Fatal(err)
	}
	loaded, err := store.LoadEnergyHistory()
	if err != nil || len(loaded.Records) != 1 || loaded.Records[0].WattHours != 1.25 {
		t.Fatalf("history: %+v %v", loaded, err)
	}
}

func TestIdleEnergyDoesNotCreateRecordsOrDirtyHistory(t *testing.T) {
	now := time.Now()
	a := NewEnergyAccumulator(EnergyHistory{})
	r := systemprobe.EnergySnapshot{Processes: []systemprobe.ProcessCounters{{PID: 1, Start: 1, ID: "idle", EnergyNJ: 1, EnergyAvailable: true}}}
	a.Add(now, r)
	state := a.Add(now.Add(10*time.Second), r)
	if !state.Ready || len(state.History.Records) != 0 || a.Revision() != 0 {
		t.Fatal("unchanged counters produced stored energy")
	}
	r.Processes[0].EnergyNJ += 10e9
	before := state
	state = a.Add(now.Add(20*time.Second), r)
	if len(state.History.Records) != 1 || a.Revision() == 0 || len(before.History.Records) != 0 {
		t.Fatal("actual energy increment was lost or mutated a published snapshot")
	}
}
