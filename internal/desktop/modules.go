package desktop

import (
	"context"
	"envhome/internal/core"
	"github.com/egoist/mygo/ui"
	"slices"
	"strings"
	"sync"
)

type moduleSession struct {
	ctx    context.Context
	cancel context.CancelFunc
}
type modules struct {
	Modules                                               *ui.Signal[[]string]
	SystemMetrics                                         *ui.Signal[[]string]
	systemMetricIDs                                       []string
	Lightweight, Maximized, SidebarCollapsed              *ui.Signal[bool]
	MinimizeWindow, ToggleMaximizeWindow, ApplyWindowMode func()
	moduleMu                                              sync.Mutex
	moduleSessions                                        map[string]moduleSession
}

func (a *App) enabled(id string) bool     { return slices.Contains(a.Modules.Get(), id) }
func (a *App) enabledPeek(id string) bool { return slices.Contains(a.Modules.Peek(), id) }
func pageModule(id string) string {
	if id == "path" {
		return "environment"
	}
	if core.ValidModule(id) {
		return id
	}
	return ""
}
func (a *App) startModules(c *ui.Context) {
	first := true
	firstMenu := true
	ui.Watch(a.MenuPanel.Get, func(value, previous string) {
		if firstMenu {
			firstMenu = false
			return
		}
		if value != previous {
			a.savePreferences(c)
		}
	})
	ui.OnCleanup(func() {
		a.preferenceWG.Wait()
		a.moduleMu.Lock()
		defer a.moduleMu.Unlock()
		for _, session := range a.moduleSessions {
			session.cancel()
		}
		a.moduleSessions = map[string]moduleSession{}
	})
	ui.Watch(func() string {
		return strings.Join(a.Modules.Get(), ",") + "|" + strings.Join(a.MenuSections.Get(), ",") + "|" + a.TrayMetric.Get() + "|" + boolKey(a.Lightweight.Get()) + "|" + strings.Join(a.SystemMetrics.Get(), ",")
	}, func(_, _ string) {
		a.syncModuleSessions()
		a.clearPausedLoading()
		if !first {
			a.savePreferences(c)
			if id := pageModule(a.Page.Peek()); id != "" && !a.enabledPeek(id) {
				a.Page.Set("overview")
				a.Query.Set("")
			}
			a.wakeLocalServices()
			a.wakeMonitors()
			if a.Live {
				a.refresh()
			}
		}
		first = false
	})
}
func boolKey(v bool) string {
	if v {
		return "1"
	}
	return "0"
}
func (a *App) syncModuleSessions() {
	a.moduleMu.Lock()
	defer a.moduleMu.Unlock()
	a.systemMetricIDs = slices.Clone(a.SystemMetrics.Peek())
	for _, id := range core.ModuleIDs {
		active := a.enabledPeek(id)
		if id == "system" {
			active = active && len(a.systemMetricIDs) > 0
		}
		if a.Lightweight.Peek() && id != "energy" && id != "clash" && id != "github" {
			active = active && (slices.Contains(a.MenuSections.Peek(), id) || (id == "system" && a.TrayMetric.Peek() == "cpu"))
		}
		session, exists := a.moduleSessions[id]
		if active && !exists {
			ctx, cancel := context.WithCancel(a.panelCtx)
			a.moduleSessions[id] = moduleSession{ctx, cancel}
		}
		if !active && exists {
			session.cancel()
			delete(a.moduleSessions, id)
		}
	}
}

func (a *App) systemMetricEnabled(id string) bool {
	return a.enabled("system") && slices.Contains(a.SystemMetrics.Get(), id)
}

func (a *App) systemReadMetrics() []string {
	a.moduleMu.Lock()
	defer a.moduleMu.Unlock()
	var metrics []string
	for _, id := range a.systemMetricIDs {
		if id != "processes" && id != "developer-disk" {
			metrics = append(metrics, id)
		}
	}
	return metrics
}

func (a *App) toggleSystemMetric(id string, on bool) {
	items := slices.Clone(a.SystemMetrics.Peek())
	if on && !slices.Contains(items, id) {
		items = append(items, id)
	}
	if !on {
		items = slices.DeleteFunc(items, func(v string) bool { return v == id })
	}
	a.SystemMetrics.Set(items)
}
func (a *App) moduleContext(id string) context.Context {
	a.moduleMu.Lock()
	defer a.moduleMu.Unlock()
	if session, ok := a.moduleSessions[id]; ok {
		return session.ctx
	}
	return nil
}
func (a *App) toggleModule(id string, enabled bool) {
	items := slices.Clone(a.Modules.Peek())
	if enabled && !slices.Contains(items, id) {
		items = append(items, id)
	}
	if !enabled {
		items = slices.DeleteFunc(items, func(v string) bool { return v == id })
	}
	a.Modules.Set(items)
}
func (a *App) setLightweight(value bool) {
	a.Lightweight.Set(value)
	if a.ApplyWindowMode != nil {
		a.ApplyWindowMode()
	}
}
func (a *App) wakeMonitors() {
	for _, ch := range []chan struct{}{a.systemWake, a.dockerWake, a.energyWake, a.clashWake, a.githubWake} {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
}

func (a *App) clearPausedLoading() {
	if a.moduleContext("github") == nil {
		v := a.GitHub.Peek()
		if v.Loading {
			v.Loading = false
			a.GitHub.Set(v)
		}
	}
	if a.moduleContext("clash") == nil {
		v := a.Clash.Peek()
		v.Loading = false
		v.Ready = false
		v.Connected = false
		v.Message = "模块已暂停"
		a.Clash.Set(v)
	}
	if a.moduleContext("projects") == nil {
		v := a.Projects.Peek()
		if v.Loading {
			v.Loading = false
			a.Projects.Set(v)
		}
	}
	if a.moduleContext("ports") == nil {
		v := a.Ports.Peek()
		if v.Loading {
			v.Loading = false
			a.Ports.Set(v)
		}
	}
}
