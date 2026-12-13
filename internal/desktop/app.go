package desktop

import (
	"context"
	"fmt"
	"strings"
	"time"

	"envora/internal/core"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var (
	fill       = s.Of(s.Width(s.Fill), s.Height(s.Fill))
	muted      = s.Of(s.TextColor(s.Palette.TextMuted), s.FontSize(12))
	card       = s.Of(s.Background(s.Palette.Surface), s.BorderColor(s.Palette.Border), s.BorderWidth(1), s.Radius(12), s.Padding(20), s.Gap(10))
	labelStyle = s.Of(s.FontSize(11), s.FontWeight(s.Medium), s.TextColor(s.Palette.TextMuted))
)

type App struct {
	Scanner                                         *core.Scanner
	Store                                           *core.Store
	Live                                            bool
	Page, Query, Error                              *ui.Signal[string]
	Snapshot                                        *ui.Signal[core.Snapshot]
	Busy, ShowSecrets                               *ui.Signal[bool]
	EnvironmentView                                 *ui.Signal[int]
	SelectedTool, SelectedStartup, SelectedVariable *ui.Signal[string]
	History                                         *ui.Signal[[]core.Change]
	Editing, EditingPaths                           *ui.Signal[bool]
	EditName, EditValue, EditPaths                  *ui.Signal[string]
	Pending                                         *ui.Signal[*core.Change]
	StartupPending                                  *ui.Signal[*core.Startup]
	RemovingStartup                                 *ui.Signal[bool]
	SignerTarget, SignerValue                       *ui.Signal[string]
	UndoPending                                     *ui.Signal[*core.Change]
	cancel                                          context.CancelFunc
}

func New(scanner *core.Scanner, store *core.Store, live bool) *App {
	return &App{Scanner: scanner, Store: store, Live: live, Page: ui.NewSignal("overview"), Query: ui.NewSignal(""), Error: ui.NewSignal(""), Snapshot: ui.NewSignalFunc(core.Snapshot{}, nil), Busy: ui.NewSignal(false), ShowSecrets: ui.NewSignal(false), EnvironmentView: ui.NewSignal(0), SelectedTool: ui.NewSignal(""), SelectedStartup: ui.NewSignal(""), SelectedVariable: ui.NewSignal(""), History: ui.NewSignalFunc([]core.Change{}, nil), Editing: ui.NewSignal(false), EditingPaths: ui.NewSignal(false), EditName: ui.NewSignal(""), EditValue: ui.NewSignal(""), EditPaths: ui.NewSignal(""), Pending: ui.NewSignal[*core.Change](nil), StartupPending: ui.NewSignal[*core.Startup](nil), UndoPending: ui.NewSignal[*core.Change](nil), RemovingStartup: ui.NewSignal(false), SignerTarget: ui.NewSignal(""), SignerValue: ui.NewSignal("")}
}

func themes() (*ui.Theme, *ui.Theme) {
	l, d := ui.LightTheme(), ui.DarkTheme()
	l.Background = s.Hex("#f7f9fc")
	l.Surface = s.Hex("#ffffff")
	l.Border = s.Hex("#e3e8f0")
	l.Text = s.Hex("#1e2b42")
	l.TextMuted = s.Hex("#748198")
	l.Accent = s.Hex("#386df4")
	l.AccentHover = s.Hex("#285ee3")
	l.AccentPressed = s.Hex("#1e4fca")
	d.Background = s.Hex("#111722")
	d.Surface = s.Hex("#1a2332")
	d.Border = s.Hex("#2c384b")
	d.Text = s.Hex("#e7edf7")
	d.TextMuted = s.Hex("#97a4ba")
	d.Accent = s.Hex("#6692ff")
	l.Radius = 8
	d.Radius = 8
	return l, d
}

func (a *App) View() {
	c := ui.Current()
	l, d := themes()
	c.SetThemes(l, d)
	ui.Row().Style(fill).Children(func() {
		a.sidebar()
		ui.Column().Style(s.Grow(1), s.Height(s.Fill), s.MinWidth(0)).Children(func() {
			a.toolbar()
			ui.Show(func() bool { return a.Error.Get() != "" }, func() {
				ui.Row().Style(s.Padding(10, 24), s.Gap(12), s.Background(s.Palette.Danger.Alpha(.08))).Children(func() {
					ui.Text(a.Error).Style(s.Grow(1), s.FontSize(12), s.TextColor(s.Palette.Danger))
					ui.Button("关闭提示").OnClick(func() { a.Error.Set("") })
				})
			})
			ui.DynamicOn(a.Page.Get, func(page string) {
				switch page {
				case "overview":
					a.overview()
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
	a.dialogs()
	if a.Live {
		c.After(30*time.Millisecond, a.refresh)
	}
	ui.OnCleanup(func() {
		if a.cancel != nil {
			a.cancel()
		}
	})
}

var pageNames = map[string]string{"overview": "总览", "tools": "开发环境", "startup": "启动项", "environment": "环境变量", "history": "变更记录", "settings": "设置"}
var descriptions = map[string]string{"overview": "让电脑上的开发配置清楚、可控。", "tools": "查看已有工具的版本、位置和配置来源。", "startup": "了解哪些程序会自动启动，以及它们来自哪里。", "environment": "设置终端变量和命令搜索路径，保存前可预览。", "history": "记录每次操作，让配置变化可以追溯。", "settings": "管理本地配置与应用偏好。"}

func (a *App) sidebar() {
	ui.Column().Style(s.Width(206), s.Height(s.Fill), s.Padding(24, 12), s.Gap(22), s.Background(s.Palette.Surface), s.BorderWidth(0, 1, 0, 0), s.BorderColor(s.Palette.Border)).Children(func() {
		ui.Row().Style(s.Padding(10, 10), s.Gap(10), s.Align(s.Center)).Children(func() {
			ui.Box().Style(s.Width(32), s.Height(32), s.Radius(10), s.Background(s.Palette.Accent), s.Align(s.Center), s.Justify(s.Center)).Children(func() { ui.Text("E").Style(s.FontSize(20), s.FontWeight(s.Bold), s.TextColor(s.Palette.AccentText)) })
			ui.Text("Envora").Style(s.FontSize(21), s.FontWeight(s.Bold))
		})
		ui.Sidebar(a.Page, func() {
			ui.SidebarSection("工作空间", nil, func() {
				ui.SidebarItem("overview", nil, "总览")
				ui.SidebarItem("tools", nil, "开发环境")
				ui.SidebarItem("startup", nil, "启动项")
				ui.SidebarItem("environment", nil, "环境变量")
			})
			ui.SidebarSection("管理", nil, func() { ui.SidebarItem("history", nil, "变更记录"); ui.SidebarItem("settings", nil, "设置") })
		}).Label("主导航").Style(s.Width(s.Fill), s.Grow(1))
		ui.Column().Style(s.Padding(12), s.Gap(5)).Children(func() { ui.Text("本地运行 · macOS").Style(muted); ui.Text("Envora 0.1.1").Style(muted) })
	})
}

func (a *App) toolbar() {
	ui.Row().Style(s.Width(s.Fill), s.Padding(24, 28), s.Gap(18), s.Align(s.Center)).Children(func() {
		ui.Column().Style(s.Grow(1), s.Gap(5)).Children(func() {
			ui.Text(func() string { return pageNames[a.Page.Get()] }).Style(s.FontSize(26), s.FontWeight(s.Bold))
			ui.Text(func() string { return descriptions[a.Page.Get()] }).Style(muted)
		})
		ui.TextInput(a.Query).Placeholder("搜索名称、变量或路径").Label("搜索").Style(s.Width(240))
		ui.Button(func() string {
			if a.Busy.Get() {
				return "读取中…"
			}
			return "刷新"
		}).Disabled(a.Busy).OnClick(a.refresh)
	})
}

func (a *App) refresh() {
	if a.Busy.Peek() {
		return
	}
	c := ui.Current()
	a.Busy.Set(true)
	a.Error.Set("")
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	a.cancel = cancel
	go func() {
		defer cancel()
		snap := a.Scanner.Scan(ctx)
		history := a.Store.History()
		timedOut := ctx.Err() != nil
		c.Post(func() {
			a.Snapshot.Set(snap)
			a.History.Set(history)
			a.Busy.Set(false)
			if timedOut {
				a.Error.Set("部分扫描超时，已保留读取到的结果。")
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

func (a *App) overview() {
	ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Padding(4, 28, 28), s.Gap(22)).Children(func() {
			ui.Row().Style(s.Gap(16), s.Width(s.Fill)).Children(func() {
				a.statCard("开发环境", func() string { return fmt.Sprint(len(a.Snapshot.Get().Tools)) }, "已发现的工具安装位置", "tools")
				a.statCard("系统启动项", func() string { return fmt.Sprint(len(a.Snapshot.Get().Startups)) }, "启动来源和运行状态", "startup")
				a.statCard("环境变量", func() string {
					count := 0
					for _, v := range a.Snapshot.Get().Variables {
						if v.Managed {
							count++
						}
					}
					return fmt.Sprint(count)
				}, "你在 Envora 中保存的变量", "environment")
			})
			ui.Column().Style(card, s.Width(s.Fill)).Children(func() {
				ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
					ui.Text("需要关注").Style(s.FontSize(17), s.FontWeight(s.Bold))
					ui.Text(func() string { return fmt.Sprintf("%d 项", len(a.Snapshot.Get().Issues)) }).Style(muted)
				})
				ui.Show(func() bool { return len(a.Snapshot.Get().Issues) == 0 }, func() {
					ui.Text(func() string {
						if a.Busy.Get() {
							return "正在读取电脑上的配置…"
						}
						if a.Snapshot.Get().Updated.IsZero() {
							return "点击刷新，开始检查本机配置。"
						}
						return "当前扫描未发现明显的路径问题。"
					}).Style(muted)
				})
				issues := ui.NewMemoFunc(func() []core.Issue {
					var out []core.Issue
					for _, i := range a.Snapshot.Get().Issues {
						if matches(a.Query.Get(), i.Title, i.Detail) {
							out = append(out, i)
						}
					}
					return out[:min(len(out), 12)]
				}, nil)
				ui.For(issues, func(i core.Issue) string { return i.Title + i.Detail }, func(i core.Issue) {
					ui.Row().Style(s.Width(s.Fill), s.Padding(10, 0), s.Gap(14), s.Align(s.Center)).Children(func() {
						ui.Column().Style(s.Grow(1), s.Gap(4)).Children(func() { ui.Text(i.Title).Style(s.FontWeight(s.Medium)); ui.Text(brief(i.Detail, 120)).Style(muted) })
						ui.Button("查看").OnClick(func() { a.Query.Set(""); a.Page.Set(i.Page) })
					})
				})
			})
			ui.Row().Style(s.Gap(16), s.Width(s.Fill)).Children(func() {
				ui.Column().Style(card, s.Grow(1)).Children(func() {
					ui.Text("先看清，再修改").Style(s.FontSize(17), s.FontWeight(s.Bold))
					ui.Text("刷新只读取配置。保存环境变量或启停启动项前，会展示具体变化。").Style(muted)
					ui.Button("查看变更记录").OnClick(func() { a.Page.Set("history") })
				})
				ui.Column().Style(card, s.Grow(1)).Children(func() {
					ui.Text("配置的生效范围").Style(s.FontSize(17), s.FontWeight(s.Bold))
					ui.Text("这里保存的设置用于新开的 zsh 终端。已有终端和图形应用不会自动更新。").Style(muted)
					ui.Button("检查环境变量").OnClick(func() { a.Page.Set("environment") })
				})
			})
			ui.Text(func() string {
				snap := a.Snapshot.Get()
				if snap.Updated.IsZero() {
					return "尚未扫描"
				}
				return "上次读取：" + snap.Updated.Format("15:04:05")
			}).Style(muted)
		})
	})
}

func (a *App) statCard(title string, value func() string, description, page string) {
	ui.Column().Style(card, s.Grow(1)).Children(func() {
		ui.Text(title).Style(labelStyle)
		ui.Text(value).Style(s.FontSize(38), s.FontWeight(s.Bold), s.TextColor(s.Palette.Accent))
		ui.Text(description).Style(muted)
		ui.Button("查看" + pageNames[page]).OnClick(func() { a.Query.Set(""); a.Page.Set(page) })
	})
}
