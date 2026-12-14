package desktop

import (
	"context"
	"slices"
	"time"

	"envhome/internal/core"
	"envhome/internal/systemprobe"
	"github.com/egoist/mygo/ui"
)

type telemetryFactory func() (systemprobe.Telemetry, error)

func (a *App) startSystem(c *ui.Context) {
	ctx, cancel := context.WithCancel(context.Background())
	a.systemCancel = cancel
	factory := a.systemProbeFactory
	if factory == nil {
		factory = systemprobe.NewTelemetry
	}
	ui.Watch(func() bool { return !c.WindowHidden().Get() }, func(visible, _ bool) {
		a.systemVisible.Store(visible)
		if visible {
			select {
			case a.systemWake <- struct{}{}:
			default:
			}
			select {
			case a.energyWake <- struct{}{}:
			default:
			}
		}
	})
	go func() {
		probe, err := factory()
		if err != nil {
			c.Post(func() {
				if ctx.Err() == nil {
					a.System.Set(core.SystemState{Error: "系统采集器暂不可用：" + err.Error()})
				}
			})
			return
		}
		var accumulator core.SystemAccumulator
		timer := time.NewTimer(0)
		defer timer.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-a.systemWake:
				if !timer.Stop() {
					select {
					case <-timer.C:
					default:
					}
				}
			case <-timer.C:
			}
			moduleCtx := a.moduleContext("system")
			if moduleCtx == nil {
				stopTimer(timer)
				continue
			}
			metrics := a.systemReadMetrics()
			if len(metrics) == 0 {
				stopTimer(timer)
				continue
			}
			readCtx, stopRead := context.WithTimeout(ctx, 2*time.Second)
			stopModule := context.AfterFunc(moduleCtx, stopRead)
			reading, err := probe.Read(readCtx, metrics)
			stopRead()
			stopModule()
			if ctx.Err() != nil {
				return
			}
			if err != nil {
				message := err.Error()
				c.Post(func() {
					if ctx.Err() == nil && moduleCtx.Err() == nil && slices.Equal(metrics, a.systemReadMetrics()) {
						state := a.System.Peek()
						state.Error = "系统数据暂不可用：" + message
						a.System.Set(state)
					}
				})
			} else {
				state := accumulator.Add(time.Now(), reading)
				c.Post(func() {
					if ctx.Err() == nil && moduleCtx.Err() == nil && slices.Equal(metrics, a.systemReadMetrics()) {
						a.System.Set(state)
					}
				})
			}
			interval := time.Second
			if !a.systemVisible.Load() {
				interval = 5 * time.Second
			}
			timer.Reset(interval)
		}
	}()
}
