package desktop

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"envhome/internal/core"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

type projectRequest struct {
	ctx        context.Context
	roots      []string
	generation uint64
	cancel     context.CancelFunc
}

func (a *App) startLocalServices(c *ui.Context) {
	ui.Watch(func() string { return strings.Join(a.ProjectRoots.Get(), "\x00") }, func(_, _ string) { a.requestProjects(a.ProjectRoots.Peek()) })
	firstEditor := true
	ui.Watch(a.Editor.Get, func(_, _ string) {
		if firstEditor {
			firstEditor = false
			return
		}
		a.savePreferences(c)
	})
	ui.Watch(func() bool { return !c.WindowHidden().Get() }, func(visible, _ bool) {
		if visible {
			a.wakeLocalServices()
		}
	})
	readProjects := a.projectRead
	if readProjects == nil {
		readProjects = a.ProjectScanner.Scan
	}
	readPorts := a.portRead
	if readPorts == nil {
		readPorts = a.PortScanner.Read
	}
	dockerPorts := &core.DockerClient{Home: a.Scanner.Home}
	ctx := a.panelCtx
	go func() {
		timer := time.NewTimer(time.Hour)
		defer timer.Stop()
		var current projectRequest
		for {
			select {
			case <-ctx.Done():
				return
			case current = <-a.projectRequests:
			case <-timer.C:
			}
			moduleCtx := a.moduleContext("projects")
			if moduleCtx == nil || current.ctx == nil || current.ctx.Err() != nil {
				stopTimer(timer)
				continue
			}
			request := current
			stopModule := context.AfterFunc(moduleCtx, func() {
				if request.cancel != nil {
					request.cancel()
				}
			})
			c.Post(func() {
				if a.currentProjectRequest(request) {
					state := a.Projects.Peek()
					state.Loading = true
					a.Projects.Set(state)
				}
			})
			readCtx, stop := context.WithTimeout(request.ctx, 12*time.Second)
			items, warnings := readProjects(readCtx, request.roots)
			err := readCtx.Err()
			stop()
			stopModule()
			if request.ctx.Err() == nil {
				state := core.ProjectState{Items: items, Warnings: warnings, Updated: time.Now()}
				if err != nil {
					state.Error = "项目扫描超时，请选择更具体的目录"
				}
				c.Post(func() {
					if a.currentProjectRequest(request) {
						a.Projects.Set(state)
					}
				})
			}
			interval := 10 * time.Second
			if !a.systemVisible.Load() {
				interval = time.Minute
			}
			if len(request.roots) == 0 {
				stopTimer(timer)
			} else {
				resetTimer(timer, interval)
			}
		}
	}()
	go func() {
		timer := time.NewTimer(0)
		defer timer.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-a.portsWake:
			case <-timer.C:
			}
			moduleCtx := a.moduleContext("ports")
			if moduleCtx == nil {
				stopTimer(timer)
				continue
			}
			c.Post(func() {
				if ctx.Err() == nil && moduleCtx.Err() == nil {
					state := a.Ports.Peek()
					state.Loading = true
					a.Ports.Set(state)
				}
			})
			readCtx, stop := context.WithTimeout(moduleCtx, 6*time.Second)
			items, warnings, err := readPorts(readCtx)
			if err == nil && a.Live {
				mappingCtx, cancelMapping := context.WithTimeout(readCtx, 1500*time.Millisecond)
				published, mappingErr := dockerPorts.PublishedPorts(mappingCtx)
				cancelMapping()
				if mappingErr != nil {
					warnings = append(warnings, "Docker 映射读取失败，当前仅显示可见的本机监听端口。")
				} else {
					items = core.WithPublishedPorts(items, published)
				}
			}
			stop()
			if ctx.Err() != nil {
				return
			}
			c.Post(func() {
				if ctx.Err() != nil || moduleCtx.Err() != nil {
					return
				}
				if err != nil {
					state := a.Ports.Peek()
					state.Error, state.Loading = err.Error(), false
					a.Ports.Set(state)
					return
				}
				a.Ports.Set(core.PortState{Items: items, Warnings: warnings, Updated: time.Now()})
			})
			interval := 3 * time.Second
			if !a.systemVisible.Load() {
				interval = 15 * time.Second
			}
			resetTimer(timer, interval)
		}
	}()
}

func (a *App) currentProjectRequest(request projectRequest) bool {
	return a.panelCtx.Err() == nil && request.ctx.Err() == nil && request.generation == a.projectGeneration && a.moduleContext("projects") != nil
}

func (a *App) requestProjects(roots []string) {
	if a.projectReadCancel != nil {
		a.projectReadCancel()
	}
	ctx, cancel := context.WithCancel(a.panelCtx)
	a.projectReadCancel = cancel
	a.projectGeneration++
	request := projectRequest{ctx: ctx, roots: slices.Clone(roots), generation: a.projectGeneration, cancel: cancel}
	select {
	case <-a.projectRequests:
	default:
	}
	a.projectRequests <- request
}

func (a *App) refreshProjects() {
	if a.Live {
		a.requestProjects(a.ProjectRoots.Peek())
	}
}
func (a *App) refreshPorts() {
	if a.Live {
		select {
		case a.portsWake <- struct{}{}:
		default:
		}
	}
}

func (a *App) wakeLocalServices() {
	if !a.Live {
		return
	}
	a.requestProjects(a.ProjectRoots.Peek())
	select {
	case a.portsWake <- struct{}{}:
	default:
	}
}

func (a *App) savePreferences(c *ui.Context) {
	prefs := core.PanelPreferences{GitHubConnected: a.GitHubAutoConnect.Peek(), DashboardCards: append([]string{}, a.DashboardCards.Peek()...), DashboardColumns: a.DashboardColumns.Peek(), ProjectRoots: slices.Clone(a.ProjectRoots.Peek()), Editor: a.Editor.Peek(), MenuSections: slices.Clone(a.MenuSections.Peek()), MenuPanel: a.MenuPanel.Peek(), TrayMetric: a.TrayMetric.Peek(), Modules: append([]string{}, a.Modules.Peek()...), Lightweight: a.Lightweight.Peek(), ClashController: a.ClashController.Peek(), ClashSecret: a.ClashSavedToken.Peek(), ClashConfigured: a.ClashConfigured.Peek(), SystemMetrics: append([]string{}, a.SystemMetrics.Peek()...)}
	revision := a.preferenceRevision.Add(1)
	ctx := a.panelCtx
	a.preferenceWG.Add(1)
	go func() {
		defer a.preferenceWG.Done()
		a.preferenceMu.Lock()
		defer a.preferenceMu.Unlock()
		if ctx.Err() != nil || revision != a.preferenceRevision.Load() {
			return
		}
		err := a.Store.SavePanelPreferences(prefs)
		if err != nil {
			c.Post(func() {
				if ctx.Err() == nil && revision == a.preferenceRevision.Load() {
					a.Error.Set("面板偏好保存失败：" + err.Error())
				}
			})
		}
	}()
}

func (a *App) chooseDirectories() {
	if a.ChoosingDirectories.Peek() {
		return
	}
	c, ctx := ui.Current(), a.panelCtx
	a.ChoosingDirectories.Set(true)
	picker := a.directoryPicker
	if picker == nil {
		picker = func() ([]string, error) {
			return mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: a.Window, Title: "选择项目所在目录", ButtonLabel: "添加目录", Directory: true, Multiple: true})
		}
	}
	go func() {
		paths, err := picker()
		c.Post(func() {
			if ctx.Err() != nil {
				return
			}
			a.ChoosingDirectories.Set(false)
			if err != nil {
				a.Error.Set("目录选择失败：" + err.Error())
				return
			}
			roots := slices.Clone(a.ProjectRoots.Peek())
			for _, path := range paths {
				if filepath.IsAbs(path) {
					path = filepath.Clean(path)
					if !slices.Contains(roots, path) {
						roots = append(roots, path)
					}
				}
			}
			if slices.Equal(roots, a.ProjectRoots.Peek()) {
				return
			}
			a.ProjectRoots.Set(roots)
			a.Projects.Set(core.ProjectState{})
			a.savePreferences(c)
		})
	}()
}

func (a *App) removeProjectRoot(path string) {
	roots := slices.DeleteFunc(slices.Clone(a.ProjectRoots.Peek()), func(root string) bool { return root == path })
	a.ProjectRoots.Set(roots)
	a.Projects.Set(core.ProjectState{})
	a.savePreferences(ui.Current())
}

func (a *App) openProject(project core.Project, terminal bool) {
	c, ctx := ui.Current(), a.panelCtx
	editor := a.Editor.Peek()
	if terminal {
		editor = "Terminal"
	}
	open := a.projectOpener
	if open == nil {
		open = func(ctx context.Context, editor, path string) error {
			_, err := core.Run(ctx, "/usr/bin/open", "-a", editor, "--", path)
			return err
		}
	}
	go func() {
		err := open(ctx, editor, project.Path)
		if err != nil {
			c.Post(func() {
				if ctx.Err() == nil {
					a.Error.Set(fmt.Sprintf("无法用 %s 打开项目，请检查应用是否已安装：%v", editor, err))
				}
			})
		}
	}()
}

func (a *App) endProcess(item core.Listener) {
	if a.EndingProcess.Peek() {
		return
	}
	c, ctx := ui.Current(), a.panelCtx
	end := a.portEnd
	if end == nil {
		end = a.PortScanner.End
	}
	a.EndingProcess.Set(true)
	a.Error.Set("")
	go func() {
		readCtx, cancel := context.WithTimeout(ctx, 4*time.Second)
		defer cancel()
		err := end(readCtx, item)
		c.Post(func() {
			if ctx.Err() != nil {
				return
			}
			a.EndingProcess.Set(false)
			if err != nil {
				a.Error.Set(err.Error())
				return
			}
			a.ProcessPending.Set(nil)
			c.Toast("已发送退出请求")
			select {
			case a.portsWake <- struct{}{}:
			default:
			}
		})
	}()
}
