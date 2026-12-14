package desktop

import (
	"context"
	"envhome/internal/core"
	"envhome/internal/systemprobe"
	"fmt"
	"github.com/egoist/mygo/ui"
	"time"
)

func (a *App) startTray(c *ui.Context) {
	lastTitle, lastTip, initialized := "", "", false
	ui.Effect(func() {
		metric := a.TrayMetric.Get()
		source := ""
		if a.TrayUpdate == nil {
			return
		}
		title := ""
		if metric == "power" && a.enabled("energy") {
			state := a.Energy.Get()
			source = state.Source
			title = "— W"
			if state.MachineAvailable && state.Error == "" {
				title = fmt.Sprintf("%.1f W", state.MachineWatts)
			}
		} else if metric == "cpu" && a.systemMetricEnabled("cpu") {
			sys := a.System.Get()
			if sys.CPUReady {
				title = fmt.Sprintf("%.0f%%", sys.CPUPercent)
			}
		}
		tip := "Envhome · 开发者面板"
		if source != "" {
			tip = "Envhome · 耗电记录\n" + source
		}
		if !initialized || title != lastTitle || tip != lastTip {
			a.TrayUpdate(title, tip)
			lastTitle, lastTip, initialized = title, tip, true
		}
	})
}

func (a *App) energyWorker(c *ui.Context) {
	ctx := a.panelCtx
	factory := a.energyProbeFactory
	if factory == nil {
		factory = systemprobe.NewEnergyTelemetry
	}
	probe, err := factory()
	if err != nil {
		c.Post(func() {
			if ctx.Err() == nil {
				a.Energy.Set(core.EnergyState{Error: "能耗采集器暂不可用"})
			}
		})
		return
	}
	history, loadErr := a.Store.LoadEnergyHistory()
	acc := core.NewEnergyAccumulator(history)
	a.energyMu.Lock()
	a.energyHistory, a.energyInitialized = history, true
	a.energyMu.Unlock()
	defer a.FlushEnergy()
	timer := time.NewTimer(0)
	defer timer.Stop()
	saved := time.Now()
	var previousSession context.Context
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		case <-a.energyWake:
		}
		moduleCtx := a.moduleContext("energy")
		if moduleCtx == nil {
			acc.ResetBaseline()
			a.FlushEnergy()
			stopTimer(timer)
			continue
		}
		if moduleCtx != previousSession {
			acc.ResetBaseline()
			previousSession = moduleCtx
		}
		readCtx, cancel := context.WithTimeout(moduleCtx, 3*time.Second)
		reading, err := probe.Read(readCtx)
		cancel()
		if ctx.Err() != nil {
			return
		}
		if err != nil {
			c.Post(func() {
				if ctx.Err() == nil && moduleCtx.Err() == nil {
					state := a.Energy.Peek()
					state.Error = "能耗数据暂不可读"
					a.Energy.Set(state)
				}
			})
		} else if moduleCtx.Err() == nil {
			state := acc.Add(time.Now(), reading)
			if loadErr != nil {
				state.Warnings = append(state.Warnings, "历史记录读取失败，本次从新记录开始")
			}
			a.energyMu.Lock()
			a.energyInitialized = true
			a.energyHistory = state.History
			a.energyVersion = acc.Revision()
			a.energyMu.Unlock()
			if time.Since(saved) >= historySaveInterval {
				if e := a.FlushEnergy(); e != nil {
					state.Warnings = append(state.Warnings, "耗电历史保存失败")
				}
				saved = time.Now()
			}
			c.Post(func() {
				if ctx.Err() == nil && moduleCtx.Err() == nil {
					a.Energy.Set(state)
				}
			})
		}
		resetTimer(timer, a.energyInterval())
	}
}

func (a *App) FlushEnergy() error {
	a.energySaveMu.Lock()
	defer a.energySaveMu.Unlock()
	a.energyMu.Lock()
	if !a.energyInitialized || a.energyVersion == a.energySaved {
		a.energyMu.Unlock()
		return nil
	}
	history, version := a.energyHistory, a.energyVersion
	a.energyMu.Unlock()
	if err := a.Store.SaveEnergyHistory(history); err != nil {
		return err
	}
	a.energyMu.Lock()
	a.energySaved = version
	a.energyMu.Unlock()
	return nil
}
