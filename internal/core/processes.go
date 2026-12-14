package core

import (
	"math"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"envhome/internal/systemprobe"
)

type ProcessUsage struct {
	PID                          int
	Start                        uint64
	Name, AppName, Path, AppPath string
	CPUPercent                   float64
	CPUReady                     bool
	Memory                       uint64
}

type ProcessState struct {
	Items      []ProcessUsage
	At         time.Time
	Unreadable int
	Error      string
}

type ProcessAccumulator struct {
	at       time.Time
	previous map[int]systemprobe.ProcessCounters
}

func (a *ProcessAccumulator) Add(at time.Time, snapshot systemprobe.ProcessSnapshot) ProcessState {
	state := ProcessState{At: at, Unreadable: snapshot.Unreadable}
	seconds := at.Sub(a.at).Seconds()
	next := make(map[int]systemprobe.ProcessCounters, len(snapshot.Processes))
	for _, p := range snapshot.Processes {
		if p.PID <= 0 {
			continue
		}
		if _, exists := next[p.PID]; exists {
			continue
		}
		next[p.PID] = p
		name := filepath.Base(p.Path)
		if p.Path == "" || name == "." {
			name = p.Name
		}
		if name == "" {
			name = "未命名进程"
		}
		row := ProcessUsage{PID: p.PID, Start: p.Start, Name: name, AppName: p.Name, Path: p.Path, AppPath: p.ID, Memory: p.Memory}
		old, ok := a.previous[p.PID]
		if ok && old.Start == p.Start && old.Path == p.Path && seconds > 0 && seconds <= 15 && p.CPUTime >= old.CPUTime {
			row.CPUPercent = float64(p.CPUTime-old.CPUTime) / 1e9 / seconds * 100
			row.CPUReady = !math.IsNaN(row.CPUPercent) && !math.IsInf(row.CPUPercent, 0)
		}
		state.Items = append(state.Items, row)
	}
	a.at, a.previous = at, next
	return state
}

// ProcessRanking returns a copy; switching the display never mutates a sample.
func ProcessRanking(state ProcessState, metric string, limit int) []ProcessUsage {
	items := slices.Clone(state.Items)
	slices.SortFunc(items, func(a, b ProcessUsage) int {
		if metric == "memory" && a.Memory != b.Memory {
			if a.Memory > b.Memory {
				return -1
			}
			return 1
		}
		if a.CPUReady != b.CPUReady {
			if a.CPUReady {
				return -1
			}
			return 1
		}
		if a.CPUPercent != b.CPUPercent {
			if a.CPUPercent > b.CPUPercent {
				return -1
			}
			return 1
		}
		if a.Memory != b.Memory {
			if a.Memory > b.Memory {
				return -1
			}
			return 1
		}
		if n := strings.Compare(a.Name, b.Name); n != 0 {
			return n
		}
		return a.PID - b.PID
	})
	if limit > 0 && len(items) > limit {
		items = items[:limit]
	}
	return items
}
