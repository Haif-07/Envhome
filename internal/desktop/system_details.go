package desktop

import (
	"context"
	"slices"
	"strings"
	"time"

	"envhome/internal/core"
	"envhome/internal/systemprobe"
	"github.com/egoist/mygo/ui"
)

type systemDetails struct {
	SystemProcesses             *ui.Signal[core.ProcessState]
	ProcessMetric, DiskCategory *ui.Signal[string]
	DeveloperDisk               *ui.Signal[core.DeveloperDiskState]
	processWake                 chan struct{}
	detailsCtx                  context.Context
	detailsCancel, diskCancel   context.CancelFunc
	diskGeneration              uint64
	diskKey                     string
	processProbeFactory         func() (systemprobe.ProcessTelemetry, error)
	developerDiskRead           func(context.Context, []string, []string) core.DeveloperDiskState
}

func (a *App) initSystemDetails() {
	a.SystemProcesses = ui.NewSignalFunc(core.ProcessState{}, nil)
	a.DeveloperDisk = ui.NewSignalFunc(core.DeveloperDiskState{}, nil)
	a.ProcessMetric = ui.NewSignal("cpu")
	a.DiskCategory = ui.NewSignal("全部")
	a.processWake = make(chan struct{}, 1)
}

func (a *App) startSystemDetails(c *ui.Context) {
	ui.Watch(func() string {
		if a.Page.Get() == "system" && !c.WindowHidden().Get() && a.enabled("system") && !a.Lightweight.Get() {
			return strings.Join(a.SystemMetrics.Get(), ",")
		}
		return ""
	}, func(selection, _ string) {
		if a.detailsCancel != nil {
			a.detailsCancel()
			a.detailsCancel = nil
		}
		if a.diskCancel != nil {
			a.diskCancel()
			a.diskCancel = nil
		}
		v := a.DeveloperDisk.Peek()
		v.Loading = false
		a.DeveloperDisk.Set(v)
		a.detailsCtx = nil
		if selection == "" {
			return
		}
		moduleCtx := a.moduleContext("system")
		if moduleCtx == nil {
			return
		}
		ctx, cancel := context.WithCancel(moduleCtx)
		a.detailsCtx, a.detailsCancel = ctx, cancel
		if slices.Contains(a.SystemMetrics.Peek(), "processes") {
			go a.systemProcessWorker(c, ctx)
		}
		a.requestDeveloperDisk(c, false)
	})
	ui.Watch(func() string { return strings.Join(a.ProjectRoots.Get(), "\x00") }, func(_, _ string) {
		if a.detailsCtx != nil {
			a.requestDeveloperDisk(c, false)
		}
	})
	ui.OnCleanup(func() {
		if a.detailsCancel != nil {
			a.detailsCancel()
		}
		if a.diskCancel != nil {
			a.diskCancel()
		}
	})
}

func (a *App) systemProcessWorker(c *ui.Context, ctx context.Context) {
	factory := a.processProbeFactory
	if factory == nil {
		factory = systemprobe.NewProcessTelemetry
	}
	probe, err := factory()
	if err != nil {
		c.Post(func() {
			if ctx.Err() == nil {
				a.SystemProcesses.Set(core.ProcessState{Error: "进程信息暂不可用"})
			}
		})
		return
	}
	var accumulator core.ProcessAccumulator
	timer := time.NewTimer(0)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		case <-a.processWake:
			stopTimer(timer)
		}
		if ctx.Err() != nil {
			return
		}
		readCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
		reading, readErr := probe.Read(readCtx)
		cancel()
		if ctx.Err() != nil {
			return
		}
		if readErr != nil {
			c.Post(func() {
				if ctx.Err() == nil {
					v := a.SystemProcesses.Peek()
					v.Error = "进程信息暂不可用"
					a.SystemProcesses.Set(v)
				}
			})
		} else {
			state := accumulator.Add(time.Now(), reading)
			c.Post(func() {
				if ctx.Err() == nil {
					a.SystemProcesses.Set(state)
				}
			})
		}
		timer.Reset(3 * time.Second)
	}
}

func (a *App) requestDeveloperDisk(c *ui.Context, force bool) {
	ctx := a.detailsCtx
	if ctx == nil || ctx.Err() != nil || !slices.Contains(a.SystemMetrics.Peek(), "developer-disk") {
		return
	}
	roots := slices.Clone(a.ProjectRoots.Peek())
	env := slices.Clone(a.Scanner.Env)
	if snap := a.Snapshot.Peek(); snap.TerminalRead {
		env = slices.Clone(snap.TerminalEnv)
	}
	key := strings.Join(roots, "\x00") + "|" + strings.Join(env, "\x00")
	state := a.DeveloperDisk.Peek()
	if !force && a.diskKey == key && (state.Loading || !state.At.IsZero()) {
		return
	}
	if a.diskCancel != nil {
		a.diskCancel()
	}
	a.diskGeneration++
	generation := a.diskGeneration
	scanCtx, cancel := context.WithTimeout(ctx, 25*time.Second)
	a.diskCancel = cancel
	state.Loading = true
	a.DeveloperDisk.Set(state)
	a.diskKey = key
	read := a.developerDiskRead
	if read == nil {
		home := a.Scanner.Home
		read = func(ctx context.Context, roots, env []string) core.DeveloperDiskState {
			return (core.DeveloperDiskScanner{Home: home, Env: env}).Scan(ctx, roots)
		}
	}
	go func() {
		result := read(scanCtx, roots, env)
		cancel()
		c.Post(func() {
			if ctx.Err() != nil || generation != a.diskGeneration {
				return
			}
			result.Loading = false
			a.DeveloperDisk.Set(result)
			a.diskCancel = nil
		})
	}()
}
