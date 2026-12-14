package desktop

import (
	"context"
	"fmt"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"envhome/internal/core"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func tableStyle() s.Attr {
	return s.Of(s.Grow(1), s.Width(s.Fill), s.Background(s.Palette.Surface), s.Radius(10))
}

var toolVersionPattern = regexp.MustCompile(`(?:go|v)?[0-9]+\.[0-9]+(?:\.[0-9]+)?(?:[-+][A-Za-z0-9._-]+)?`)

func toolVersion(t core.Tool) string {
	if version := toolVersionPattern.FindString(t.Version); version != "" {
		return strings.TrimPrefix(strings.TrimPrefix(version, "go"), "v")
	}
	return t.Version
}

func toolCommandPath(t core.Tool) string {
	if t.RealPath != "" {
		return t.RealPath
	}
	return t.Path
}
func toolInstallationPath(t core.Tool) string {
	directory := filepath.Dir(toolCommandPath(t))
	if filepath.Base(directory) == "bin" || filepath.Base(directory) == "platform-tools" {
		return filepath.Dir(directory)
	}
	return directory
}
func (a *App) tools() {
	rows := ui.NewMemoFunc(func() []core.Tool {
		var out []core.Tool
		for _, t := range a.Snapshot.Get().Tools {
			if matches(a.Query.Get(), t.Name, t.Version, t.Path, t.RealPath, t.Source) {
				out = append(out, t)
			}
		}
		sort.SliceStable(out, func(i, j int) bool { return out[i].Name < out[j].Name })
		return out
	}, nil)

	selected := ui.NewMemo(func() core.Tool {
		for _, t := range rows.Get() {
			if t.ID == a.SelectedTool.Get() {
				return t
			}
		}
		return core.Tool{}
	})
	developerPanel("tools", "开发工具", func() {
		developerListHeader(func() {
			ui.Text(func() string { return fmt.Sprintf("发现 %d 个工具安装", len(rows.Get())) }).Style(s.Grow(1), s.FontWeight(s.Medium))
			developerBadge("安装信息", moduleColor("tools"))
		})
		table := ui.Table(rows, func(t core.Tool) string { return t.ID }, []ui.TableColumn{{Title: "工具", Width: 115}, {Title: "版本", Width: 72}, {Title: "来源", Width: 95}, {Title: "安装位置", MinWidth: 190}, {Title: "操作", Width: 245}}, func(t core.Tool, col int) {
			switch col {
			case 0:
				developerRowName("tools", t.Name, developerColor(t.Name))
			case 1:
				ui.Text(toolVersion(t)).Style(s.FontSize(12), s.FontWeight(s.Medium), s.NoWrap(true)).Tooltip(t.Version)
			case 2:
				developerBadge(t.Source, developerColor(t.Name))
			case 3:
				ui.Text(toolInstallationPath(t)).Style(s.FontSize(11), s.NoWrap(true)).Tooltip(toolInstallationPath(t))
			case 4:
				ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
					ui.Button("Finder").Label("在 Finder 中查看 " + t.Name).Style(developerButton).OnClick(func() {
						if a.Live {
							mygo.Shell.ShowItemInFolder(toolCommandPath(t))
						}
					})
					ui.Button("复制路径").Label("复制 " + t.Name + " 安装路径").Style(developerButton).OnClick(func() { ui.Current().WriteClipboard(toolInstallationPath(t)) })
					ui.Button("相关变量").Label("查看 " + t.Name + " 相关变量").Style(developerButton).OnClick(func() { a.Query.Set(toolVariable(t.Name)); a.Page.Set("environment") })
				})
			}
		}).Select(a.SelectedTool).RowHeight(48).RowLabel(func(t core.Tool) string { return t.Name }).Label("开发工具列表").Style(developerTableStyle())
		developerSelection(table.Rows)
		ui.DynamicOn(selected.Get, func(t core.Tool) {
			if t.ID == "" {
				return
			}
			developerExpanded(t.Name+" · 安装详情", func() { a.SelectedTool.Set("") }, func() {
				developerField("命令文件", t.Path)
				if t.RealPath != "" && t.RealPath != t.Path {
					developerField("实际文件", t.RealPath)
				}
				if t.Note != "" {
					ui.Text(t.Note).Style(muted)
				}
			})
		})
		ui.Show(func() bool { return len(rows.Get()) == 0 }, func() { ui.Text("没有匹配的开发工具").Style(muted) })
		ui.Text("点击列表行展开安装详情。").Style(muted, s.FontSize(11))
	})
}

func toolVariable(name string) string {
	switch name {
	case "Java / JDK":
		return "JAVA"
	case "Go":
		return "GO"
	case "Python":
		return "PYTHON"
	case "Rust", "Cargo":
		return "CARGO"
	case "Node.js":
		return "NODE"
	}
	return "PATH"
}

func (a *App) startups() {
	scope := ui.NewSignal("apps")
	rows := ui.NewMemoFunc(func() []core.Startup {
		var out []core.Startup
		items := a.Snapshot.Get().Startups
		if scope.Get() == "apps" {
			items = core.StartupApplications(items, a.Scanner.Home)
		}
		for _, t := range items {
			if scope.Get() == "background" && core.StartupApplicationPath(t, a.Scanner.Home) != "" {
				continue
			}
			if matches(a.Query.Get(), t.Name, t.Kind, t.Path, t.Executable) {
				out = append(out, t)
			}
		}
		return out
	}, nil)

	selected := ui.NewMemo(func() core.Startup {
		for _, t := range rows.Get() {
			if t.ID == a.SelectedStartup.Get() {
				return t
			}
		}
		return core.Startup{}
	})
	developerPanel("startup", "启动项", func() {
		developerListHeader(func() {
			for _, item := range []struct{ id, label string }{{"apps", "启动应用"}, {"background", "后台服务"}, {"all", "全部"}} {
				ui.Button(item.label).Style(developerButton, s.When(func() bool { return scope.Get() == item.id }, s.Background(moduleColor("startup").Alpha(.13)), s.TextColor(moduleColor("startup")))).OnClick(func() { scope.Set(item.id) })
			}
			ui.Box().Style(s.Grow(1))
			ui.Button("系统设置").Style(developerButton).OnClick(openLoginSettings)
		})
		ui.Text(func() string { return fmt.Sprintf("%d 个启动项", len(rows.Get())) }).Style(muted)
		table := ui.Table(rows, func(t core.Startup) string { return t.ID }, []ui.TableColumn{{Title: "名称", MinWidth: 190}, {Title: "类别", Width: 105}, {Title: "运行状态", Width: 90}, {Title: "启用状态", Width: 90}, {Title: "操作", Width: 220}}, func(t core.Startup, col int) {
			color := s.Hex("#8d78c5")
			enabled := "待确认"
			if t.EnabledKnown {
				if t.Enabled {
					color = s.Hex("#399a84")
					enabled = "已启用"
				} else {
					color = s.Hex("#b98748")
					enabled = "已禁用"
				}
			}
			switch col {
			case 0:
				ui.Row().Style(s.Gap(8), s.MinWidth(0), s.Width(s.Fill), s.Align(s.Center)).Children(func() {
					a.softwareIcon(t.Executable, t.Name, 24)
					ui.Text(t.Name).Style(s.MinWidth(0), s.FontSize(12), s.FontWeight(s.Medium), s.NoWrap(true)).Tooltip(t.Name)
				})
			case 1:
				ui.Text(t.Kind).Style(s.FontSize(11), s.NoWrap(true))
			case 2:
				ui.Text(t.Status).Style(s.FontSize(11), s.NoWrap(true))
			case 3:
				developerBadge(enabled, color)
			case 4:
				ui.Row().Style(s.Gap(6)).Children(func() {
					if t.Editable && t.EnabledKnown {
						ui.Button(map[bool]string{true: "禁用启动项…", false: "启用启动项…"}[t.Enabled]).Label(map[bool]string{true: "禁用 ", false: "启用 "}[t.Enabled] + t.Name).Style(developerButton).Disabled(a.Busy).OnClick(func() { a.RemovingStartup.Set(false); copy := t; a.StartupPending.Set(&copy) })
					} else {
						ui.Button("系统设置").Label("管理 " + t.Name).Style(developerButton).OnClick(openLoginSettings)
					}
					ui.PopoverMenuButton("更多操作", func(m *ui.Menu) {
						m.Item("复制配置路径").OnClick(func() { ui.Current().WriteClipboard(t.Path) })
						m.Item("读取开发者签名").OnClick(func() { a.SelectedStartup.Set(t.ID); a.readSigner(t) })
						if t.Editable && t.EnabledKnown {
							m.Separator()
							m.Item("移除并备份…").Danger().OnClick(func() { a.RemovingStartup.Set(true); copy := t; a.StartupPending.Set(&copy) })
						}
					}).Label("更多操作 " + t.Name).Style(developerButton).Disabled(a.Busy)
				})
			}
		}).Select(a.SelectedStartup).RowHeight(48).RowLabel(func(t core.Startup) string { return t.Name }).Label("启动项列表").Style(developerTableStyle())
		developerSelection(table.Rows)
		ui.DynamicOn(selected.Get, func(t core.Startup) {
			if t.ID == "" {
				return
			}
			developerExpanded(t.Name+" · 启动详情", func() { a.SelectedStartup.Set("") }, func() {
				developerField("启动程序", t.Executable)
				developerField("配置路径", t.Path)
				if t.PID > 0 {
					ui.Text(fmt.Sprintf("进程 PID · %d", t.PID)).Style(muted, s.FontSize(11))
				}
				if t.Note != "" {
					ui.Text(t.Note).Style(muted)
				}
				ui.Show(func() bool { return a.SignerTarget.Get() == t.ID }, func() { ui.Text(a.SignerValue).Selectable().Style(muted) })
			})
		})
		ui.Show(func() bool { return len(rows.Get()) == 0 }, func() { ui.Text("没有匹配的启动项").Style(muted) })
		ui.Text("点击列表行展开启动程序和配置路径。").Style(muted, s.FontSize(11))
	})
}

func openLoginSettings() {
	ui.Current().OpenURL("x-apple.systempreferences:com.apple.LoginItems-Settings.extension")
}

func (a *App) readSigner(item core.Startup) {
	c := ui.Current()
	a.SignerTarget.Set(item.ID)
	a.SignerValue.Set("读取中…")
	go func() {
		value, err := core.InspectSigner(context.Background(), item)
		c.Post(func() {
			if err != nil {
				value = err.Error()
			}
			a.SignerTarget.Set(item.ID)
			a.SignerValue.Set(value)
		})
	}()
}
func (a *App) openPaths() {
	cfg, err := a.Store.LoadConfig()
	if err != nil {
		a.Error.Set(err.Error())
		return
	}
	a.EditPaths.Set(strings.Join(cfg.Paths, "\n"))
	a.EditingPaths.Set(true)
}
func (a *App) plan(cfg core.ManagedConfig, title string) {
	zdotdir := ""
	env := a.Scanner.Env
	if a.Snapshot.Peek().TerminalRead {
		env = a.Snapshot.Peek().TerminalEnv
	}
	for _, v := range env {
		if strings.HasPrefix(v, "ZDOTDIR=") {
			zdotdir = strings.TrimPrefix(v, "ZDOTDIR=")
		}
	}
	change, err := a.Store.PlanConfig(cfg, zdotdir, title)
	if err != nil {
		a.Error.Set(err.Error())
		return
	}
	if len(change.Files) == 0 {
		a.Error.Set("配置没有变化。")
		return
	}
	a.Editing.Set(false)
	a.EditingPaths.Set(false)
	a.Pending.Set(&change)
}

func (a *App) history() {
	rows := ui.NewMemoFunc(func() []core.Change {
		var out []core.Change
		for _, c := range a.History.Get() {
			if matches(a.Query.Get(), c.Title, c.Status) {
				out = append(out, c)
			}
		}
		return out
	}, nil)
	ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
		ui.Column().Style(s.Padding(4, 28, 28), s.Gap(14), s.Width(s.Fill)).Children(func() {
			ui.Show(func() bool { return len(rows.Get()) == 0 }, func() {
				ui.Column().Style(card, s.Width(s.Fill)).Children(func() {
					ui.Text("还没有变更记录").Style(s.FontSize(18), s.FontWeight(s.Bold))
					ui.Text("保存环境配置或启停启动项后，记录会显示在这里。").Style(muted)
				})
			})
			ui.For(rows, func(c core.Change) string { return c.ID }, func(c core.Change) {
				ui.Row().Style(card, s.Width(s.Fill), s.Align(s.Center), s.Gap(14)).Children(func() {
					ui.Column().Style(s.Grow(1), s.Gap(6)).Children(func() {
						ui.Text(c.Title).Style(s.FontWeight(s.Medium))
						ui.Text(c.Created.Format("2006-01-02 15:04:05") + " · " + c.Status).Style(muted)
						if c.Error != "" {
							ui.Text(c.Error).Style(s.FontSize(12), s.TextColor(s.Palette.Danger))
						}
					})
					if c.Status == "已应用" && len(c.Files) > 0 {
						ui.Button("撤销…").Disabled(a.Busy).OnClick(func() { copy := c; a.UndoPending.Set(&copy) })
					}
				})
			})
		})
	})
}
