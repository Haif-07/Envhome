package desktop

import (
	"context"
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"envora/internal/core"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func splitView(first, second func()) {
	ui.Split(ui.NewSignal[float32](300), first, second).Second().Limits(ui.SplitLimits{FirstMin: 490, SecondMin: 260, SecondMax: 420}).Style(s.Grow(1), s.Width(s.Fill))
}
func tableStyle() s.Attr {
	return s.Of(s.Grow(1), s.Width(s.Fill), s.Background(s.Palette.Surface), s.Radius(10))
}

func (a *App) tools() {
	rows := ui.NewMemoFunc(func() []core.Tool {
		var out []core.Tool
		for _, t := range a.Snapshot.Get().Tools {
			if matches(a.Query.Get(), t.Name, t.Version, t.Path, t.Source) {
				out = append(out, t)
			}
		}
		return out
	}, nil)
	order := ui.NewSignal(ui.SortOrder{Column: "name"})
	sorted := ui.NewMemoFunc(func() []core.Tool {
		out := append([]core.Tool(nil), rows.Get()...)
		o := order.Get()
		sort.SliceStable(out, func(i, j int) bool {
			l, r := out[i].Name, out[j].Name
			if o.Column == "version" {
				l, r = out[i].Version, out[j].Version
			}
			if o.Descending {
				return l > r
			}
			return l < r
		})
		return out
	}, nil)
	selected := ui.NewMemo(func() core.Tool {
		id := a.SelectedTool.Get()
		for _, t := range a.Snapshot.Get().Tools {
			if t.ID == id {
				return t
			}
		}
		return core.Tool{}
	})
	splitView(func() {
		ui.Column().Style(fill, s.Padding(0, 28, 24), s.Gap(12)).Children(func() {
			ui.Text(func() string {
				return fmt.Sprintf("%d 个安装位置 · 仅查看和检查已有环境", len(rows.Get()))
			}).Style(muted)
			ui.Table(sorted, func(t core.Tool) string { return t.ID }, []ui.TableColumn{{Title: "工具", ID: "name", Width: 155, Sortable: true}, {Title: "版本", ID: "version", MinWidth: 170, Sortable: true}, {Title: "来源", Width: 125}}, func(t core.Tool, col int) {
				switch col {
				case 0:
					ui.Text(t.Name).Style(s.NoWrap(true), s.FontWeight(s.Medium))
				case 1:
					ui.Text(brief(t.Version, 40)).Style(s.NoWrap(true), s.FontSize(12))
				case 2:
					ui.Text(t.Source).Style(s.NoWrap(true), s.FontSize(11))
				}
			}).Select(a.SelectedTool).Sort(order).RowLabel(func(t core.Tool) string { return t.Name }).Label("开发工具列表").Style(tableStyle())
			ui.Show(func() bool { return len(rows.Get()) == 0 }, func() { ui.Text("没有匹配的开发工具。可以刷新或调整搜索条件。").Style(muted) })
		})
	}, func() {
		ui.ScrollView().Style(fill, s.Background(s.Palette.Surface)).Children(func() {
			ui.DynamicOn(selected.Get, func(t core.Tool) {
				if t.ID == "" {
					emptyDetail("选择一个工具，查看它的安装位置和配置。")
					return
				}
				ui.Column().Style(s.Padding(24), s.Gap(20), s.Width(s.Fill)).Children(func() {
					ui.Text(t.Name).Style(s.FontSize(20), s.FontWeight(s.Bold))
					detailField("版本", t.Version)
					detailField("可执行路径", t.Path)
					detailField("真实路径", t.RealPath)
					detailField("发现来源", t.Source)
					if t.Current {
						detailField("命令解析", "当前应用 PATH 首先命中这个路径。终端结果可能不同。")
					}
					if t.Note != "" {
						detailField("说明", t.Note)
					}
					ui.Button("复制路径").OnClick(func() { ui.Current().WriteClipboard(t.Path) })
					ui.Button("查看相关变量").OnClick(func() { a.Query.Set(toolVariable(t.Name)); a.Page.Set("environment") })
				})
			})
		})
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
	rows := ui.NewMemoFunc(func() []core.Startup {
		var out []core.Startup
		for _, t := range a.Snapshot.Get().Startups {
			if matches(a.Query.Get(), t.Name, t.Kind, t.Path, t.Executable) {
				out = append(out, t)
			}
		}
		return out
	}, nil)
	selected := ui.NewMemo(func() core.Startup {
		id := a.SelectedStartup.Get()
		for _, t := range a.Snapshot.Get().Startups {
			if t.ID == id {
				return t
			}
		}
		return core.Startup{}
	})
	splitView(func() {
		ui.Column().Style(fill, s.Padding(0, 28, 24), s.Gap(12)).Children(func() {
			ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
				ui.Text(func() string { return fmt.Sprintf("%d 个启动项", len(rows.Get())) }).Style(muted, s.Grow(1))
				ui.Button("读取登录应用").Disabled(a.Busy).OnClick(a.loadLogin)
				ui.Button("系统设置").OnClick(openLoginSettings)
			})
			ui.Table(rows, func(t core.Startup) string { return t.ID }, []ui.TableColumn{{Title: "名称", MinWidth: 210}, {Title: "类别", Width: 110}, {Title: "状态", Width: 95}, {Title: "启用", Width: 60}}, func(t core.Startup, col int) {
				switch col {
				case 0:
					ui.Text(brief(t.Name, 36)).Style(s.NoWrap(true), s.FontSize(12))
				case 1:
					ui.Text(t.Kind).Style(s.NoWrap(true), s.FontSize(11))
				case 2:
					ui.Text(t.Status).Style(s.NoWrap(true), s.FontSize(11))
				case 3:
					text := "待确认"
					if t.EnabledKnown {
						if t.Enabled {
							text = "是"
						} else {
							text = "否"
						}
					}
					ui.Text(text).Style(s.NoWrap(true), s.FontSize(11))
				}
			}).Select(a.SelectedStartup).RowLabel(func(t core.Startup) string { return t.Name }).Label("启动项列表").Style(tableStyle())
			ui.Text("登录应用按需读取，首次可能请求自动化权限。").Style(muted)
		})
	}, func() {
		ui.ScrollView().Style(fill, s.Background(s.Palette.Surface)).Children(func() {
			ui.DynamicOn(selected.Get, func(t core.Startup) {
				if t.ID == "" {
					emptyDetail("选择一个启动项，查看来源和运行状态。")
					return
				}
				ui.Column().Style(s.Padding(24), s.Gap(18), s.Width(s.Fill)).Children(func() {
					ui.Text(brief(t.Name, 48)).Style(s.FontSize(17), s.FontWeight(s.Bold))
					detailField("类别", t.Kind)
					detailField("配置路径", t.Path)
					detailField("启动程序", t.Executable)
					detailField("运行状态", t.Status)
					if t.PID > 0 {
						detailField("进程 PID", fmt.Sprint(t.PID))
					}
					if t.Note != "" {
						detailField("说明", t.Note)
					}
					ui.Button("复制配置路径").OnClick(func() { ui.Current().WriteClipboard(t.Path) })
					if t.Editable && t.EnabledKnown {
						ui.Button(map[bool]string{true: "禁用启动项…", false: "启用启动项…"}[t.Enabled]).Disabled(a.Busy).OnClick(func() { a.RemovingStartup.Set(false); copy := t; a.StartupPending.Set(&copy) })
						ui.Button("移除并备份…").Disabled(a.Busy).OnClick(func() { a.RemovingStartup.Set(true); copy := t; a.StartupPending.Set(&copy) })
					} else {
						ui.Button("前往系统设置").OnClick(openLoginSettings)
					}
					ui.Button("读取开发者签名").OnClick(func() { a.readSigner(t) })
					ui.Show(func() bool { return a.SignerTarget.Get() == t.ID }, func() { ui.Text(a.SignerValue).Selectable().Style(muted) })
				})
			})
		})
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
func (a *App) loadLogin() {
	c := ui.Current()
	a.Busy.Set(true)
	go func() {
		items, err := a.Scanner.ScanLoginApps(context.Background())
		c.Post(func() {
			a.Busy.Set(false)
			if err != nil {
				a.Error.Set(err.Error())
				return
			}
			snap := a.Snapshot.Peek()
			var out []core.Startup
			for _, t := range snap.Startups {
				if t.Kind != "登录应用" {
					out = append(out, t)
				}
			}
			snap.Startups = append(out, items...)
			a.Snapshot.Set(snap)
		})
	}()
}

func (a *App) environment() {
	rows := ui.NewMemoFunc(func() []core.Variable {
		var out []core.Variable
		for _, v := range a.Snapshot.Get().Variables {
			if matches(a.Query.Get(), v.Name, v.Source, v.Scope) {
				out = append(out, v)
			}
		}
		return out
	}, nil)
	selected := ui.NewMemo(func() core.Variable {
		id := a.SelectedVariable.Get()
		for _, v := range a.Snapshot.Get().Variables {
			if v.ID == id {
				return v
			}
		}
		return core.Variable{}
	})
	splitView(func() {
		ui.Column().Style(fill, s.Padding(0, 28, 24), s.Gap(12)).Children(func() {
			ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
				ui.Text(func() string { return fmt.Sprintf("%d 条变量记录", len(rows.Get())) }).Style(muted, s.Grow(1))
				ui.Button("管理 PATH…").OnClick(a.openPaths)
				ui.PrimaryButton("添加变量…").OnClick(func() { a.EditName.Set(""); a.EditValue.Set(""); a.Editing.Set(true) })
			})
			ui.Table(rows, func(v core.Variable) string { return v.ID }, []ui.TableColumn{{Title: "变量", Width: 175}, {Title: "值", MinWidth: 160}, {Title: "来源", Width: 160}}, func(v core.Variable, col int) {
				switch col {
				case 0:
					ui.Text(v.Name).Style(s.NoWrap(true), s.FontWeight(s.Medium), s.FontSize(12))
				case 1:
					ui.Text(func() string {
						if core.IsSensitive(v.Name) && !a.ShowSecrets.Get() {
							return "••••••••"
						}
						return brief(v.Value, 46)
					}).Style(s.NoWrap(true), s.FontSize(12))
				case 2:
					ui.Text(brief(filepath.Base(v.Source), 25)).Style(s.NoWrap(true), s.FontSize(11))
				}
			}).Select(a.SelectedVariable).RowLabel(func(v core.Variable) string { return v.Name }).Label("环境变量列表").Style(tableStyle())
			ui.Checkbox(a.ShowSecrets, "显示敏感变量的值").Label("显示敏感值")
		})
	}, func() {
		ui.ScrollView().Style(fill, s.Background(s.Palette.Surface)).Children(func() {
			ui.DynamicOn(selected.Get, func(v core.Variable) {
				if v.ID == "" {
					emptyDetail("选择变量查看来源。新增或修改会写入独立的终端配置区块。")
					return
				}
				ui.Column().Style(s.Padding(24), s.Gap(18), s.Width(s.Fill)).Children(func() {
					ui.Text(v.Name).Style(s.FontSize(20), s.FontWeight(s.Bold))
					detailField("来源", v.Source)
					detailField("作用域", v.Scope)
					ui.Text("值").Style(labelStyle)
					ui.Text(func() string {
						if core.IsSensitive(v.Name) && !a.ShowSecrets.Get() {
							return "••••••••"
						}
						return v.Value
					}).Selectable().Style(s.FontSize(12), s.Width(s.Fill))
					ui.Button("复制值").OnClick(func() { ui.Current().WriteClipboard(v.Value) })
					ui.Button("在终端配置中设置…").OnClick(func() { a.EditName.Set(v.Name); a.EditValue.Set(v.Value); a.Editing.Set(true) })
					if v.Managed {
						ui.Button("移除管理的变量…").OnClick(func() {
							cfg, err := a.Store.LoadConfig()
							if err != nil {
								a.Error.Set(err.Error())
								return
							}
							delete(cfg.Variables, v.Name)
							a.plan(cfg, "移除变量 "+v.Name)
						})
					}
					ui.Text("修改后需新开终端。已运行的应用不会自动获取新变量。").Style(muted)
				})
			})
		})
	})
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
	for _, v := range a.Scanner.Env {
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

func (a *App) settings() {
	ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
		ui.Column().Style(s.Padding(4, 28, 28), s.Gap(18), s.Width(s.Fill)).Children(func() {
			ui.Column().Style(card, s.Width(s.Fill)).Children(func() {
				ui.Text("配置与备份").Style(s.FontSize(18), s.FontWeight(s.Bold))
				detailField("Envora 配置", a.Store.Root())
				detailField("变更快照", filepath.Join(a.Scanner.Home, "Library/Application Support/Envora/changes"))
				ui.Text("配置保存在本机，不需要账号或云服务。").Style(muted)
			})
			ui.Column().Style(card, s.Width(s.Fill)).Children(func() {
				ui.Text("启动项权限").Style(s.FontSize(18), s.FontWeight(s.Bold))
				ui.Text("用户后台项可以在应用内启停。全局后台项和系统登录项目通过系统设置管理。").Style(muted)
				ui.Button("打开登录项设置").OnClick(openLoginSettings)
			})
			ui.Column().Style(card, s.Width(s.Fill)).Children(func() {
				ui.Text("关于 Envora").Style(s.FontSize(18), s.FontWeight(s.Bold))
				ui.Text("开发环境、启动项和环境变量，在一个地方看清。").Style(muted)
				ui.Text("版本 0.1.0 · macOS 本地预览版").Style(muted)
			})
		})
	})
}
