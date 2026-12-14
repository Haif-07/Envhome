package core

import (
	"math"
	"time"

	"envhome/internal/systemprobe"
)

type SystemSample struct {
	At                                             time.Time
	CPU, Memory, Received, Sent, DiskFree, Battery float64
}

type SystemState struct {
	Reading                                      systemprobe.Snapshot
	At                                           time.Time
	CPUPercent, ReceivedPerSecond, SentPerSecond float64
	CPUReady, NetworkReady                       bool
	Samples                                      []SystemSample
	Trend                                        []SystemSample
	Error                                        string
}

type SystemAccumulator struct {
	previous systemprobe.Snapshot
	at       time.Time
	samples  []SystemSample
	trend    []SystemSample
}

func (a *SystemAccumulator) Add(now time.Time, reading systemprobe.Snapshot) SystemState {
	s := SystemState{Reading: reading, At: now}
	seconds := now.Sub(a.at).Seconds()
	validInterval := !a.at.IsZero() && seconds > 0 && seconds <= 15
	if validInterval && reading.CPUAvailable && a.previous.CPUAvailable {
		before := []uint64{a.previous.CPUUser, a.previous.CPUSystem, a.previous.CPUIdle, a.previous.CPUNice}
		after := []uint64{reading.CPUUser, reading.CPUSystem, reading.CPUIdle, reading.CPUNice}
		var total, idle uint64
		valid := true
		for i := range after {
			if after[i] < before[i] {
				valid = false
				break
			}
			delta := after[i] - before[i]
			total += delta
			if i == 2 {
				idle = delta
			}
		}
		if valid && total > 0 {
			s.CPUReady = true
			s.CPUPercent = float64(total-idle) / float64(total) * 100
		}
	}
	if validInterval && reading.NetworkAvailable && a.previous.NetworkAvailable {
		s.NetworkReady = true
		previous := map[string]systemprobe.InterfaceCounters{}
		for _, p := range a.previous.Interfaces {
			previous[p.Name] = p
		}
		for _, p := range reading.Interfaces {
			old, ok := previous[p.Name]
			if !ok {
				continue
			}
			if p.Received >= old.Received {
				s.ReceivedPerSecond += float64(p.Received-old.Received) / seconds
			}
			if p.Sent >= old.Sent {
				s.SentPerSecond += float64(p.Sent-old.Sent) / seconds
			}
		}
	}
	sample := SystemSample{At: now, CPU: math.NaN(), Memory: math.NaN(), Received: math.NaN(), Sent: math.NaN(), DiskFree: math.NaN(), Battery: math.NaN()}
	if s.CPUReady {
		sample.CPU = s.CPUPercent
	}
	if reading.MemoryAvailable && reading.MemoryTotal > 0 {
		sample.Memory = float64(reading.MemoryUsed) / float64(reading.MemoryTotal) * 100
	}
	if reading.DiskAvailable {
		sample.DiskFree = float64(reading.DiskFree) / (1 << 30)
	}
	if s.NetworkReady {
		sample.Received = s.ReceivedPerSecond
		sample.Sent = s.SentPerSecond
	}
	if reading.BatteryPresent {
		sample.Battery = reading.BatteryPercent
	}
	cutoff := now.Add(-time.Minute)
	var next []SystemSample
	for _, old := range a.samples {
		if !old.At.Before(cutoff) {
			next = append(next, old)
		}
	}
	next = append(next, sample)
	if len(next) > 120 {
		next = next[len(next)-120:]
	}
	a.trend = append(a.trend, sample)
	start := 0
	for start < len(a.trend) && a.trend[start].At.Before(now.Add(-time.Hour)) {
		start++
	}
	a.trend = append([]SystemSample(nil), a.trend[start:]...)
	if len(a.trend) > 3601 {
		a.trend = a.trend[len(a.trend)-3601:]
	}
	s.Trend = append([]SystemSample(nil), a.trend...)
	a.samples = next
	a.at, a.previous = now, reading
	s.Samples = append([]SystemSample(nil), next...)
	return s
}
