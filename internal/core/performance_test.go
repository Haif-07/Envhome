package core

import (
	"fmt"
	"testing"
	"time"

	"envhome/internal/systemprobe"
)

func BenchmarkClashProxyUsage(b *testing.B) {
	now := time.Now()
	history := ClashProxyHistory{}
	for i := range 10000 {
		history.Records = append(history.Records, ClashProxyRecord{Hour: now.Add(-time.Duration(i%48) * time.Hour), Controller: "local", App: fmt.Sprint(i % 100), Domain: fmt.Sprint(i), Download: 100})
	}
	b.Run("copy-and-sort", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			var total int64
			for _, r := range pruneProxy(history.Records, now) {
				total += r.Download
			}
			if total == 0 {
				b.Fatal("missing traffic")
			}
		}
	})
	b.Run("direct-aggregation", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			_, down := ClashProxyUsage(history, now, "local")
			if down == 0 {
				b.Fatal("missing traffic")
			}
		}
	})
}

func BenchmarkEnergyAccumulator(b *testing.B) {
	now := time.Now()
	history := EnergyHistory{}
	reading := systemprobe.EnergySnapshot{}
	for i := range 1000 {
		id := fmt.Sprint(i)
		reading.Processes = append(reading.Processes, systemprobe.ProcessCounters{PID: i + 1, Start: 1, ID: id, Name: id, EnergyNJ: 1, EnergyAvailable: true})
		for hour := range 20 {
			history.Records = append(history.Records, EnergyRecord{Hour: now.Add(-time.Duration(hour) * time.Hour).Truncate(time.Hour), ID: id, Name: id, WattHours: .01})
		}
	}
	a := NewEnergyAccumulator(history)
	a.Add(now, reading)
	b.ReportAllocs()
	i := 0
	for b.Loop() {
		i++
		for p := range reading.Processes {
			reading.Processes[p].EnergyNJ += 1e9
		}
		state := a.Add(now.Add(time.Duration(i)*time.Second), reading)
		if len(state.Apps) != 1000 {
			b.Fatal("missing applications")
		}
	}
}
