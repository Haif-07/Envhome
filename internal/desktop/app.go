package desktop

import (
	"context"
	"fmt"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"envhome/internal/core"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var (
	fill       = s.Of(s.Width(s.Fill), s.Height(s.Fill))
	muted      = s.Of(s.TextColor(s.Palette.TextMuted), s.FontSize(12))
	card       = s.Of(s.Background(s.Palette.Surface), s.BorderColor(s.Palette.Border), s.BorderWidth(1), s.Radius(16), s.Padding(20), s.Gap(10))
	labelStyle = s.Of(s.FontSize(11), s.FontWeight(s.Medium), s.TextColor(s.Palette.TextMuted))
)

type App struct {
	monitor
	systemDetails
	softwareIcons
	modules
	clashMonitor
	dashboardPreferences
	Window                             *mygo.Window
	Projects                           *ui.Signal[core.ProjectState]
	Ports                              *ui.Signal[core.PortState]
	ProjectRoots                       *ui.Signal[[]string]
	Editor                             *ui.Signal[string]
	ProcessPending                     *ui.Signal[*core.Listener]
	EndingProcess, ChoosingDirectories *ui.Signal[bool]
	ProjectScanner                     *core.ProjectScanner
	PortScanner                        *core.PortScanner
	panelCtx                           context.Context
	panelCancel, projectReadCancel     context.CancelFunc
	projectRequests                    chan projectRequest
	portsWake                          chan struct{}
	projectGeneration                  uint64
	preferenceRevision                 atomic.Uint64
	preferenceMu                       sync.Mutex
	preferenceWG                       sync.WaitGroup
	projectRead                        func(context.Context, []string) ([]core.Project, []string)
	portRead                           func(context.Context) ([]core.Listener, []string, error)
	portEnd                            func(context.Context, core.Listener) error
	directoryPicker                    func() ([]string, error)
	projectOpener                      func(context.Context, string, string) error

	Scanner                                         *core.Scanner
	Store                                           *core.Store
	Live                                            bool
	refreshQueued                                   bool
	Page, Query, Error                              *ui.Signal[string]
	Snapshot                                        *ui.Signal[core.Snapshot]
	System                                          *ui.Signal[core.SystemState]
	Busy, ShowSecrets                               *ui.Signal[bool]
	SelectedTool, SelectedStartup, SelectedVariable *ui.Signal[string]
	History                                         *ui.Signal[[]core.Change]
	Editing, EditingPaths                           *ui.Signal[bool]
	EditName, EditValue, EditPaths, EditHint        *ui.Signal[string]
	Pending                                         *ui.Signal[*core.Change]
	StartupPending                                  *ui.Signal[*core.Startup]
	RemovingStartup                                 *ui.Signal[bool]
	SignerTarget, SignerValue                       *ui.Signal[string]
	UndoPending                                     *ui.Signal[*core.Change]
	cancel                                          context.CancelFunc
	systemCancel                                    context.CancelFunc
	systemVisible                                   atomic.Bool
	menuVisible                                     atomic.Bool
	systemWake                                      chan struct{}
	systemProbeFactory                              telemetryFactory
	HidePanel                                       func()
	Quit                                            func()
}

func New(scanner *core.Scanner, store *core.Store, live bool) *App {
	a := &App{Scanner: scanner, Store: store, Live: live, Page: ui.NewSignal("overview"), Query: ui.NewSignal(""), Error: ui.NewSignal(""), Snapshot: ui.NewSignalFunc(core.Snapshot{}, nil), System: ui.NewSignalFunc(core.SystemState{}, nil), systemWake: make(chan struct{}, 1), Busy: ui.NewSignal(false), ShowSecrets: ui.NewSignal(false), SelectedTool: ui.NewSignal(""), SelectedStartup: ui.NewSignal(""), SelectedVariable: ui.NewSignal(""), History: ui.NewSignalFunc([]core.Change{}, nil), Editing: ui.NewSignal(false), EditingPaths: ui.NewSignal(false), EditName: ui.NewSignal(""), EditValue: ui.NewSignal(""), EditPaths: ui.NewSignal(""), EditHint: ui.NewSignal(""), Pending: ui.NewSignal[*core.Change](nil), StartupPending: ui.NewSignal[*core.Startup](nil), UndoPending: ui.NewSignal[*core.Change](nil), RemovingStartup: ui.NewSignal(false), SignerTarget: ui.NewSignal(""), SignerValue: ui.NewSignal("")}
	prefs, err := store.LoadPanelPreferences()
	a.initMonitor(prefs)
	a.initSoftwareIcons()
	a.initClash(prefs)
	a.initDashboard(prefs)
	a.modules = modules{Modules: ui.NewSignalFunc(prefs.Modules, nil), SystemMetrics: ui.NewSignalFunc(prefs.SystemMetrics, nil), Lightweight: ui.NewSignal(prefs.Lightweight), Maximized: ui.NewSignal(false), SidebarCollapsed: ui.NewSignal(false), moduleSessions: map[string]moduleSession{}}
	a.ProjectRoots = ui.NewSignalFunc(prefs.ProjectRoots, nil)
	a.initSystemDetails()
	a.Editor = ui.NewSignal(prefs.Editor)
	a.Projects = ui.NewSignalFunc(core.ProjectState{}, nil)
	a.Ports = ui.NewSignalFunc(core.PortState{}, nil)
	a.ProcessPending = ui.NewSignal[*core.Listener](nil)
	a.EndingProcess, a.ChoosingDirectories = ui.NewSignal(false), ui.NewSignal(false)
	a.ProjectScanner, a.PortScanner = &core.ProjectScanner{}, core.NewPortScanner()
	a.projectRequests, a.portsWake = make(chan projectRequest, 1), make(chan struct{}, 1)
	if err != nil {
		a.Error.Set("面板偏好读取失败：" + err.Error())
	}
	return a
}

func themes() (*ui.Theme, *ui.Theme) {
	l, d := ui.LightTheme(), ui.DarkTheme()
	l.Background = s.Hex("#f5f5f9")
	l.Surface = s.Hex("#ffffff")
	l.Border = s.Hex("#e5e5ed")
	l.Text = s.Hex("#252535")
	l.TextMuted = s.Hex("#848493")
	l.Accent = s.Hex("#3485fa")
	l.AccentHover = s.Hex("#2975e7")
	l.AccentPressed = s.Hex("#2065d1")
	d.Background = s.Hex("#121214")
	d.Surface = s.Hex("#202024")
	d.Border = s.Hex("#303036")
	d.Text = s.Hex("#f2f2f4")
	d.TextMuted = s.Hex("#94949d")
	d.Accent = s.Hex("#438cfa")
	d.AccentHover = s.Hex("#569aff")
	d.AccentPressed = s.Hex("#2e77db")
	l.Radius = 8
	d.Radius = 8
	return l, d
}

func (a *App) View() {
	c := ui.Current()
	l, d := themes()
	c.SetThemes(l, d)
	a.panelCtx, a.panelCancel = context.WithCancel(context.Background())
	a.startModules(c)
	a.startSoftwareIcons(c)
	c.Root().Style(s.Background(func() s.Color {
		if c.Vibrancy().Get() {
			return s.Transparent
		}
		return s.Palette.Background
	}))
	ui.Column().Style(fill, s.Overflow(s.Clip)).Children(func() {
		ui.Row().Style(fill, s.MinHeight(0), s.Overflow(s.Clip)).Children(func() {
			ui.Show(func() bool { return !a.SidebarCollapsed.Get() }, a.sidebar)
			ui.Column().Style(s.Grow(1), s.Height(s.Fill), s.MinWidth(0), s.MinHeight(0), s.Overflow(s.Clip), s.Background(s.Palette.Background)).Children(func() {
				a.toolbar()
				ui.Show(func() bool { return a.Error.Get() != "" }, func() {
					ui.Row().Style(s.NoShrink(true), s.Padding(10, 24), s.Gap(12), s.Background(s.Palette.Danger.Alpha(.08))).Children(func() {
						ui.Text(a.Error).Style(s.Grow(1), s.FontSize(12), s.TextColor(s.Palette.Danger))
						ui.Button("关闭提示").OnClick(func() { a.Error.Set("") })
					})
				})
				ui.Column().Key("page-content").Style(s.Grow(1), s.Width(s.Fill), s.MinWidth(0), s.MinHeight(0), s.Overflow(s.Clip)).Children(func() {
					ui.DynamicOn(a.Page.Get, func(page string) {
						if id := pageModule(page); id != "" && !a.enabledPeek(id) {
							ui.Text("此模块已关闭，可在设置中重新启用。").Style(muted)
							return
						}
						switch page {
						case "system":
							a.systemPage()
						case "clash":
							a.clash()
						case "energy":
							a.energy()
						case "github":
							a.github()
						case "docker":
							a.docker()
						case "path":
							a.pathDiagnostics()
						case "overview":
							a.overview()
						case "projects":
							a.projects()
						case "ports":
							a.ports()
						case "tools":
							a.tools()
						case "startup":
							a.startups()
						case "environment":
							a.environment()
						case "history":
							a.history()
						case "settings":
							a.settings()
						}
					})
				})
			})
		})
	})
	a.dialogs()
	if a.Live {
		a.startSystem(c)
		a.startSystemDetails(c)
		a.startLocalServices(c)
		a.startMonitor(c)
		c.After(30*time.Millisecond, a.refresh)
	}
	ui.OnCleanup(func() {
		a.panelCancel()
		if a.projectReadCancel != nil {
			a.projectReadCancel()
		}
		if a.cancel != nil {
			a.cancel()
		}
		if a.systemCancel != nil {
			a.systemCancel()
		}
	})
}

var pageNames = map[string]string{"system": "系统状态", "clash": "Clash 流量", "energy": "软件耗电", "github": "GitHub", "docker": "Docker", "path": "PATH 检查", "overview": "总览", "tools": "开发工具", "startup": "启动项", "environment": "环境变量", "history": "变更记录", "settings": "设置", "projects": "本地项目", "ports": "端口与进程"}

const sidebarWidth float32 = 240
const pageInset float32 = 26

// Text sits just inside the visible edge of a rounded tile or card.
const opticalTextInset float32 = 4
const sidebarGroupInset float32 = 8 + opticalTextInset

var navigationSections = []struct {
	id, title string
	modules   []string
}{
	{"usage", "使用统计", []string{"energy", "clash"}},
	{"work", "开发工作", []string{"projects", "github", "docker"}},
	{"development", "开发环境", []string{"tools", "environment"}},
	{"system", "系统管理", []string{"system", "ports", "startup"}},
}

// Both pane headers share the same height, leaving the native controls clear.
func toolbarHeight(c *ui.Context) float32 { return max(60, c.TitleBar().Get().Bottom+8) }

func (a *App) deviceName() string {
	if !a.Live {
		return "Demo Mac"
	}
	host, _ := os.Hostname()
	host = strings.TrimSuffix(host, ".local")
	if host == "" {
		return "这台 Mac"
	}
	return host
}

func (a *App) sidebar() {
	c := ui.Current()
	ui.Column().Key("navigation-pane").Style(s.Height(s.Fill), s.Width(sidebarWidth), s.NoShrink(true), s.Overflow(s.Clip), s.Background(func() s.Color {
		if c.Theme().Dark {
			return s.Hex("#1b1b1d")
		}
		return s.Hex("#ededf1")
	}), s.BorderWidth(0, 1, 0, 0), s.BorderColor(s.Palette.Border)).Children(func() {
		ui.Row().Key("sidebar-toolbar").DragWindow().Style(s.Width(s.Fill), s.Height(func() float32 { return toolbarHeight(c) }), s.NoShrink(true), s.Padding(0, 12), s.Align(s.Center)).Children(func() {
			ui.Box().Style(s.Grow(1))
			iconButton("显示或隐藏侧栏", "sidebar", func() { a.SidebarCollapsed.Set(true) }).Key("toggle-sidebar")
		})
		ui.Sidebar(a.Page, func() {
			a.navigationItem("overview", panelIcon("overview"), "总览")
			for _, section := range navigationSections {
				a.navigationGroup(section.id, section.title, section.modules)
			}
		}).Label("主导航").Key("main-navigation").Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.NoShrink(false), s.Background(s.Transparent), s.Padding(0, 12, 12), s.Gap(2)).OnChange(func() { a.Query.Set("") })
		ui.Row().Key("sidebar-footer").Style(s.Width(s.Fill), s.Padding(14, 18, 14, 12+sidebarGroupInset), s.Gap(8), s.Align(s.Center), s.NoShrink(true)).Children(func() {
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(3)).Children(func() {
				ui.Text(a.deviceName()).Style(s.FontSize(12), s.FontWeight(s.Semibold), s.NoWrap(true))
				ui.Text("macOS · Envhome").Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.NoWrap(true))
			})
			iconButton("变更记录", "history", func() { a.Query.Set(""); a.Page.Set("history") }).Key("nav-history")
			iconButton("设置", "settings", func() { a.Query.Set(""); a.Page.Set("settings") }).Key("nav-settings").Style(s.When(func() bool { return a.Page.Get() == "settings" }, s.Background(s.Palette.Accent.Alpha(.14))))
		})
	})
}
func (a *App) navigationGroup(id, label string, ids []string) {
	ui.Show(func() bool {
		for _, id := range ids {
			if a.enabled(id) {
				return true
			}
		}
		return false
	}, func() {
		ui.Column().Role(ui.RoleGroup).Label(label).Key("nav-group-"+id).Style(s.Width(s.Fill), s.Padding(10, 0, 0), s.Gap(2), s.NoShrink(true)).Children(func() {
			ui.Text(label).Label(label+"分组标题").Key("nav-group-title-"+id).Style(s.Margin(0, 8, 4, sidebarGroupInset), s.FontSize(11), s.FontWeight(s.Semibold), s.TextColor(s.Palette.TextMuted), s.NoWrap(true))
			for _, id := range ids {
				a.navigationItem(id, panelIcon(id), pageNames[id])
			}
		})
	})
}
func (a *App) navigationItem(id string, icon *ui.SVG, label string) {
	ui.Show(func() bool { return pageModule(id) == "" || a.enabled(pageModule(id)) }, func() {
		selected := func() bool { return a.Page.Get() == id || id == "environment" && a.Page.Get() == "path" }
		ui.SidebarItem(id, nil, label).Key("nav-"+id).Style(s.Width(s.Fill), s.Height(34), s.Padding(4, 8), s.Gap(10), s.FontSize(13), s.Radius(8),
			s.Background(s.Transparent), s.TextColor(s.Palette.Text),
			s.Hover(s.Background(s.Palette.TextMuted.Alpha(.09))),
			s.When(selected, s.Background(s.Hex("#377ff3")), s.TextColor(s.Hex("#ffffff")), s.Hover(s.Background(s.Hex("#377ff3"))))).Children(func() {
			color := navigationColor(id)
			ui.Box().Key("nav-icon-"+id).Style(s.Order(-1), s.Width(24), s.Height(24), s.NoShrink(true), s.Radius(6), s.Background(color), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				ui.Icon(icon).Style(s.Width(16), s.Height(16), s.TextColor(s.Hex("#ffffff")))
			})
			ui.Text(func() string { return a.navigationValue(id) }).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.NoWrap(true), s.NoShrink(true),
				s.When(selected, s.TextColor(s.Hex("#ffffff").Alpha(.8))))
		})
	})
}

func (a *App) navigationValue(id string) string {
	switch id {
	case "system":
		state := a.System.Get()
		if a.systemMetricEnabled("cpu") && state.CPUReady {
			return fmt.Sprintf("%.0f%%", state.CPUPercent)
		}
		if a.systemMetricEnabled("memory") && state.Reading.MemoryAvailable && state.Reading.MemoryTotal > 0 {
			return fmt.Sprintf("%.0f%%", float64(state.Reading.MemoryUsed)/float64(state.Reading.MemoryTotal)*100)
		}
	case "energy":
		state := a.Energy.Get()
		if state.MachineAvailable {
			return fmt.Sprintf("%.1f W", state.MachineWatts)
		}
	case "ports":
		state := a.Ports.Get()
		if !state.Updated.IsZero() {
			return fmt.Sprint(len(state.Items))
		}
	case "projects":
		state := a.Projects.Get()
		if !state.Updated.IsZero() {
			return fmt.Sprint(len(state.Items))
		}
	}
	return ""
}

func navigationColor(id string) s.Color {
	switch id {
	case "overview", "github", "history":
		return s.Hex("#929297")
	case "system", "projects", "tools":
		return s.Hex("#2586f5")
	case "environment":
		return s.Hex("#32b765")
	case "energy":
		return s.Hex("#eebc35")
	case "startup":
		return s.Hex("#f29c24")
	default:
		return s.Hex("#3bbab7")
	}
}
func iconButton(label, id string, click func()) ui.Element {
	return ui.Button("").Label(label).Tooltip(label).Style(s.Width(30), s.Height(30), s.Padding(6), s.Background(s.Transparent), s.BorderWidth(0), s.Radius(6), s.Hover(s.Background(s.Palette.SurfaceHover))).OnClick(click).Children(func() { ui.Icon(panelIcon(id)).Style(s.Width(18), s.Height(18), s.TextColor(s.Palette.TextMuted)) })
}

func pageSearchPlaceholder(page string) string {
	switch page {
	case "clash":
		return "搜索软件或网址"
	case "tools":
		return "搜索开发工具"
	case "environment":
		return "搜索变量或路径"
	case "startup":
		return "搜索启动项"
	case "projects":
		return "搜索项目"
	case "ports":
		return "搜索端口或进程"
	case "energy":
		return "搜索软件"
	case "docker":
		return "搜索容器或镜像"
	case "github":
		return "搜索 PR 或 Issue"
	case "path":
		return "搜索路径或命令"
	case "history":
		return "搜索变更记录"
	}
	return ""
}
func (a *App) toolbar() {
	c := ui.Current()
	ui.Row().Key("main-toolbar").DragWindow().Style(s.Width(s.Fill), s.Height(func() float32 { return toolbarHeight(c) }), s.NoShrink(true), s.Padding(0, pageInset), s.Gap(12), s.Align(s.Center), s.Background(s.Palette.Background), s.ZIndex(1)).Children(func() {
		ui.Show(a.SidebarCollapsed, func() {
			ui.Box().Style(s.Width(func() float32 { return max(88, c.TitleBar().Get().Left+12) - 26 }), s.NoShrink(true))
			iconButton("显示或隐藏侧栏", "sidebar", func() { a.SidebarCollapsed.Set(false) }).Key("toggle-sidebar")
		})
		ui.Column().Key("page-heading").Label("页面标题区").Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
			ui.Text(func() string { return pageNames[a.Page.Get()] }).Key("page-title").Style(s.Margin(0, 0, 0, opticalTextInset), s.FontSize(18), s.FontWeight(s.Bold), s.NoWrap(true))
		})
		ui.Show(func() bool { return pageSearchPlaceholder(a.Page.Get()) != "" }, func() {
			ui.TextInput(a.Query).Placeholder(func() string { return pageSearchPlaceholder(a.Page.Get()) }).Label("搜索").Key("page-search").Style(s.Width(220), s.Height(30), s.FontSize(12), s.Radius(7), s.Background(s.Palette.Surface))
		})
		ui.Show(func() bool { return a.Page.Get() == "overview" }, func() {
			iconButton("自定义总览", "customize", a.openDashboardEditor).Key("customize-dashboard")
		})
		ui.Show(func() bool { return a.Page.Get() != "settings" }, func() {
			iconButton("刷新", "refresh", a.refreshCurrentPage).Disabled(a.refreshDisabled).Key("refresh-page")
		})
		iconButton("进入轻量模式", "lightweight", func() { a.setLightweight(true) })
	})
}

func (a *App) refreshAll() {
	a.wakeLocalServices()
	if !a.Live {
		return
	}
	a.wakeMonitors()
	a.refresh()
}

func (a *App) refreshDisabled() bool {
	if a.Busy.Get() {
		return true
	}
	page := a.Page.Get()
	id := page
	if id == "path" {
		id = "environment"
	}
	if page != "overview" && page != "history" && !a.enabled(id) {
		return true
	}
	switch page {
	case "projects":
		return a.Projects.Get().Loading
	case "system":
		return a.DeveloperDisk.Get().Loading
	case "ports":
		return a.Ports.Get().Loading || a.EndingProcess.Get()
	case "github":
		state := a.GitHub.Get()
		return state.Loading || state.Demo || !state.Connected
	case "clash":
		return a.Clash.Get().Loading
	case "docker":
		return a.DockerBusy.Get()
	}
	return false
}

func (a *App) refreshCurrentPage() {
	if !a.Live || a.refreshDisabled() {
		return
	}
	var wake chan struct{}
	switch a.Page.Peek() {
	case "overview":
		a.refreshAll()
	case "projects":
		a.refreshProjects()
	case "ports":
		a.refreshPorts()
	case "github":
		a.requestGitHub(githubRequest{})
	case "system":
		wake = a.systemWake
		select {
		case a.processWake <- struct{}{}:
		default:
		}
		a.requestDeveloperDisk(ui.Current(), true)
	case "energy":
		wake = a.energyWake
	case "clash":
		wake = a.clashWake
	case "docker":
		wake = a.dockerWake
	case "history":
		a.History.Set(a.Store.History())
	case "tools", "startup", "environment", "path":
		a.refresh()
	}
	if wake != nil {
		select {
		case wake <- struct{}{}:
		default:
		}
	}
}

func (a *App) refresh() {
	if a.Busy.Peek() {
		a.refreshQueued = true
		return
	}
	c := ui.Current()
	a.Busy.Set(true)
	a.Error.Set("")
	ctx, cancel := context.WithTimeout(a.panelCtx, 30*time.Second)
	a.cancel = cancel
	tools, startup, environment := a.moduleContext("tools"), a.moduleContext("startup"), a.moduleContext("environment")
	go func() {
		defer cancel()
		stops := []func() bool{}
		for _, moduleCtx := range []context.Context{tools, startup, environment} {
			if moduleCtx != nil {
				stops = append(stops, context.AfterFunc(moduleCtx, cancel))
			}
		}
		defer func() {
			for _, stop := range stops {
				stop()
			}
		}()
		snap := a.Scanner.ScanModules(ctx, tools != nil, startup != nil, environment != nil)
		history := a.Store.History()
		timedOut := ctx.Err() != nil
		c.Post(func() {
			if a.panelCtx.Err() != nil {
				return
			}
			if tools != nil && tools.Err() != nil {
				snap.Tools = nil
			}
			if startup != nil && startup.Err() != nil {
				snap.Startups = nil
			}
			if environment != nil && environment.Err() != nil {
				snap.Variables = nil
				snap.Paths = nil
				snap.Shadows = nil
			}
			a.Snapshot.Set(snap)
			a.History.Set(history)
			a.Busy.Set(false)
			if timedOut && ctx.Err() == context.DeadlineExceeded {
				a.Error.Set("部分扫描超时，已保留读取到的结果。")
			}
			if a.refreshQueued {
				a.refreshQueued = false
				a.refresh()
			}
		})
	}()
}

func (a *App) runOperation(fn func() error, onSuccess func()) {
	if a.Busy.Peek() {
		return
	}
	a.Busy.Set(true)
	a.Error.Set("")
	c := ui.Current()
	go func() {
		err := fn()
		c.Post(func() {
			a.Busy.Set(false)
			a.History.Set(a.Store.History())
			if err != nil {
				a.Error.Set(err.Error())
				return
			}
			if onSuccess != nil {
				onSuccess()
			}
			a.refresh()
		})
	}()
}

func matches(query string, values ...string) bool {
	q := strings.ToLower(strings.TrimSpace(query))
	return q == "" || strings.Contains(strings.ToLower(strings.Join(values, " ")), q)
}
func brief(v string, n int) string {
	r := []rune(v)
	if len(r) > n {
		return string(r[:n]) + "…"
	}
	return v
}
func detailField(label, value string) {
	ui.Column().Style(s.Gap(5), s.Width(s.Fill)).Children(func() {
		ui.Text(label).Style(labelStyle)
		if value == "" {
			value = "—"
		}
		ui.Text(value).Selectable().Style(s.FontSize(12), s.Width(s.Fill))
	})
}
func emptyDetail(text string) {
	ui.Column().Style(s.Padding(24), s.Gap(12)).Children(func() { ui.Text("详情").Style(s.FontSize(17), s.FontWeight(s.Bold)); ui.Text(text).Style(muted) })
}
