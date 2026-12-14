package desktop

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"envhome/internal/systemprobe"
	"github.com/egoist/mygo/ui"
)

type blockingTelemetry struct {
	started, stopped chan struct{}
	calls            atomic.Int32
	metrics          []string
}

func (p *blockingTelemetry) Read(ctx context.Context, metrics []string) (systemprobe.Snapshot, error) {
	p.calls.Add(1)
	p.metrics = append([]string{}, metrics...)
	close(p.started)
	<-ctx.Done()
	close(p.stopped)
	return systemprobe.Snapshot{}, ctx.Err()
}

func TestSystemWorkerStopsAndRejectsResultsAfterCleanup(t *testing.T) {
	a := testApp(t)
	a.SystemMetrics.Set([]string{"cpu"})
	p := &blockingTelemetry{started: make(chan struct{}), stopped: make(chan struct{})}
	a.systemProbeFactory = func() (systemprobe.Telemetry, error) { return p, nil }
	tt := ui.NewTester(func() {
		a.panelCtx, a.panelCancel = context.WithCancel(context.Background())
		a.startModules(ui.Current())
		a.startSystem(ui.Current())
		ui.OnCleanup(func() { a.systemCancel(); a.panelCancel() })
	}, 100, 100)
	select {
	case <-p.started:
	case <-time.After(time.Second):
		tt.Close()
		t.Fatal("worker did not start")
	}
	if !a.systemVisible.Load() {
		tt.Close()
		t.Fatal("foreground visibility was not observed")
	}
	if len(p.metrics) != 1 || p.metrics[0] != "cpu" {
		tt.Close()
		t.Fatal("worker read disabled system metrics", p.metrics)
	}
	tt.Close()
	select {
	case <-p.stopped:
	case <-time.After(time.Second):
		t.Fatal("cleanup did not cancel the in-flight native read")
	}
	if p.calls.Load() != 1 || a.System.Peek().Error != "" {
		t.Fatal("cleanup started another read or published a canceled error")
	}
}
