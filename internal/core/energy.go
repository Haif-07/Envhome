package core

import (
	"encoding/json"
	"envhome/internal/systemprobe"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"time"
)

type EnergyApp struct {
	ID, Name                     string
	Watts, WattHours, CPUPercent float64
	Memory                       uint64
	Processes                    int
	Available                    bool
}
type EnergyPoint struct {
	At        time.Time
	Watts     float64
	Available bool
}
type EnergyRecord struct {
	Hour      time.Time
	ID, Name  string
	WattHours float64
}
type EnergyHistory struct {
	Records []EnergyRecord
	Machine []EnergyRecord
}
type EnergyState struct {
	At                                     time.Time
	Apps                                   []EnergyApp
	Points                                 []EnergyPoint
	History                                EnergyHistory
	MachineWatts                           float64
	MachineAvailable, ExternalPower, Ready bool
	Source, Error                          string
	Readable, Unreadable                   int
	Warnings                               []string
}
type EnergyAccumulator struct {
	previous map[string]systemprobe.ProcessCounters
	at       time.Time
	points   []EnergyPoint
	history  EnergyHistory
	revision uint64
	indices  map[energyRecordKey]int
}

func NewEnergyAccumulator(history EnergyHistory) *EnergyAccumulator {
	a := &EnergyAccumulator{history: EnergyHistory{Records: append([]EnergyRecord(nil), history.Records...), Machine: append([]EnergyRecord(nil), history.Machine...)}}
	a.indexRecords()
	return a
}

func (a *EnergyAccumulator) indexRecords() {
	a.indices = make(map[energyRecordKey]int, len(a.history.Records))
	for i, record := range a.history.Records {
		a.indices[energyRecordKey{record.Hour.Unix(), record.ID}] = i
	}
}
func energyKey(p systemprobe.ProcessCounters) string { return fmt.Sprintf("%d:%d", p.PID, p.Start) }
func (a *EnergyAccumulator) Add(now time.Time, r systemprobe.EnergySnapshot) EnergyState {
	elapsed := now.Sub(a.at).Seconds()
	valid := !a.at.IsZero() && elapsed > 0 && elapsed <= 30
	apps := map[string]*EnergyApp{}
	next := map[string]systemprobe.ProcessCounters{}
	increments := map[string]float64{}
	for _, p := range r.Processes {
		next[energyKey(p)] = p
		app := apps[p.ID]
		if app == nil {
			app = &EnergyApp{ID: p.ID, Name: p.Name}
			apps[p.ID] = app
		}
		app.Processes++
		app.Memory += p.Memory
		app.Available = app.Available || p.EnergyAvailable
		old, exists := a.previous[energyKey(p)]
		if !valid || !exists || old.ID != p.ID {
			continue
		}
		if p.CPUTime >= old.CPUTime {
			app.CPUPercent += float64(p.CPUTime-old.CPUTime) / 1e9 / elapsed * 100
		}
		if p.EnergyAvailable && old.EnergyAvailable && p.EnergyNJ >= old.EnergyNJ {
			delta := float64(p.EnergyNJ - old.EnergyNJ)
			watts := delta / 1e9 / elapsed
			if watts >= 0 && watts < 10000 {
				app.Watts += watts
				increments[p.ID] += delta / 3.6e12
			}
		}
	}
	hour := now.Truncate(time.Hour)
	for id, wh := range increments {
		if wh <= 0 {
			continue
		}
		key := energyRecordKey{hour.Unix(), id}
		if i, ok := a.indices[key]; ok {
			a.history.Records[i].WattHours += wh
		} else {
			a.indices[key] = len(a.history.Records)
			a.history.Records = append(a.history.Records, EnergyRecord{hour, id, apps[id].Name, wh})
		}
		a.revision++
	}
	if valid && r.PowerAvailable && len(a.points) > 0 && a.points[len(a.points)-1].Available {
		wh := (a.points[len(a.points)-1].Watts + r.PowerWatts) / 2 * elapsed / 3600
		if wh > 0 {
			a.history.Machine = addEnergyRecord(a.history.Machine, EnergyRecord{hour, "machine", "整机", wh})
			a.revision++
		}
	}
	beforeRecords, beforeMachine := len(a.history.Records), len(a.history.Machine)
	a.history.Records = pruneEnergy(a.history.Records, now)
	a.history.Machine = pruneEnergy(a.history.Machine, now)
	if beforeRecords != len(a.history.Records) {
		a.indexRecords()
	}
	if beforeRecords != len(a.history.Records) || beforeMachine != len(a.history.Machine) {
		a.revision++
	}
	a.points = append(a.points, EnergyPoint{now, r.PowerWatts, r.PowerAvailable})
	cutoff := now.Add(-time.Hour)
	i := 0
	for i < len(a.points) && a.points[i].At.Before(cutoff) {
		i++
	}
	a.points = append([]EnergyPoint(nil), a.points[i:]...)
	if len(a.points) > 1800 {
		a.points = a.points[len(a.points)-1800:]
	}
	totals := map[string]float64{}
	day := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	for _, record := range a.history.Records {
		if !record.Hour.Before(day) && !record.Hour.After(now) {
			totals[record.ID] += record.WattHours
		}
	}
	out := []EnergyApp{}
	for _, app := range apps {
		app.WattHours = totals[app.ID]
		out = append(out, *app)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Watts == out[j].Watts {
			return out[i].ID < out[j].ID
		}
		return out[i].Watts > out[j].Watts
	})
	a.previous, a.at = next, now
	return EnergyState{At: now, Apps: out, Points: append([]EnergyPoint(nil), a.points...), History: a.History(), MachineWatts: r.PowerWatts, MachineAvailable: r.PowerAvailable, ExternalPower: r.ExternalPower, Ready: valid, Source: r.PowerSource, Readable: r.Readable, Unreadable: r.Unreadable, Warnings: append([]string(nil), r.Warnings...)}
}

type energyRecordKey struct {
	hour int64
	id   string
}

// Revision changes only when retained energy history changes.
func (a *EnergyAccumulator) Revision() uint64 { return a.revision }

func addEnergyRecord(records []EnergyRecord, r EnergyRecord) []EnergyRecord {
	for i := len(records) - 1; i >= 0; i-- {
		if records[i].Hour.Equal(r.Hour) && records[i].ID == r.ID {
			records[i].WattHours += r.WattHours
			return records
		}
	}
	return append(records, r)
}
func pruneEnergy(records []EnergyRecord, now time.Time) []EnergyRecord {
	cutoff := now.Add(-7 * 24 * time.Hour)
	valid := func(r EnergyRecord) bool {
		return !r.Hour.Before(cutoff) && !r.Hour.After(now) && r.WattHours > 0 && !math.IsNaN(r.WattHours) && !math.IsInf(r.WattHours, 0)
	}
	clean := len(records) <= 20000
	for _, r := range records {
		if !valid(r) {
			clean = false
			break
		}
	}
	if clean {
		return records
	}
	out := make([]EnergyRecord, 0, len(records))
	for _, r := range records {
		if valid(r) {
			out = append(out, r)
		}
	}
	if len(out) > 20000 {
		sort.SliceStable(out, func(i, j int) bool { return out[i].Hour.Before(out[j].Hour) })
		out = out[len(out)-20000:]
	}
	return out
}
func (a *EnergyAccumulator) History() EnergyHistory {
	return EnergyHistory{append([]EnergyRecord(nil), a.history.Records...), append([]EnergyRecord(nil), a.history.Machine...)}
}
func EnergyRanking(state EnergyState, period string) []EnergyApp {
	if period == "live" {
		return append([]EnergyApp(nil), state.Apps...)
	}
	apps := map[string]EnergyApp{}
	day := time.Date(state.At.Year(), state.At.Month(), state.At.Day(), 0, 0, 0, 0, state.At.Location())
	for _, r := range state.History.Records {
		if period == "today" && (r.Hour.Before(day) || r.Hour.After(state.At)) {
			continue
		}
		app := apps[r.ID]
		app.ID, app.Name = r.ID, r.Name
		app.WattHours += r.WattHours
		apps[r.ID] = app
	}
	out := []EnergyApp{}
	for _, app := range apps {
		out = append(out, app)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].WattHours == out[j].WattHours {
			return out[i].ID < out[j].ID
		}
		return out[i].WattHours > out[j].WattHours
	})
	return out
}
func (s *Store) LoadEnergyHistory() (EnergyHistory, error) {
	var h EnergyHistory
	p := filepath.Join(s.Root(), "energy.json")
	info, err := os.Stat(p)
	if os.IsNotExist(err) {
		return h, nil
	}
	if err != nil {
		return h, err
	}
	if info.Size() > 8<<20 {
		return h, fmt.Errorf("耗电历史文件过大")
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return h, err
	}
	err = json.Unmarshal(b, &h)
	h.Records = pruneEnergy(h.Records, time.Now())
	h.Machine = pruneEnergy(h.Machine, time.Now())
	return h, err
}
func (s *Store) SaveEnergyHistory(h EnergyHistory) error {
	b, err := json.Marshal(h)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err = os.MkdirAll(s.Root(), 0700); err != nil {
		return err
	}
	return atomicWrite(filepath.Join(s.Root(), "energy.json"), b, 0600)
}

// ResetBaseline prevents charging intervals while the module is disabled.
func (a *EnergyAccumulator) ResetBaseline() { a.at = time.Time{}; a.previous = nil }
