package desktop

import (
	"envhome/internal/core"
	"fmt"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/netimage"
	"math"
	"strings"
	"time"
)

// Let AppKit's popover material provide the frosted background and contrast.
// A thin tint keeps the app's palette without hiding the native blur.
const menuTintOpacity float32 = .18

func menuThemes() (*ui.Theme, *ui.Theme) {
	l, d := themes()
	l.TextMuted, d.TextMuted = s.Hex("#3a3a43"), s.Hex("#f2f2f4")
	d.Text = s.Hex("#fafafa")
	l.Accent, d.Accent = s.Hex("#10385f"), s.Hex("#e5efff")
	return l, d
}

func (a *App) MenuView() {
	c := ui.Current()
	ui.Watch(func() bool { return !c.WindowHidden().Get() }, func(visible, _ bool) {
		a.menuVisible.Store(visible)
		if visible && a.Live {
			select {
			case a.energyWake <- struct{}{}:
			default:
			}
		}
	})
	ui.OnCleanup(func() { a.menuVisible.Store(false) })
	l, d := menuThemes()
	c.SetThemes(l, d)
	c.Root().Style(s.Background(s.Transparent))
	// AppKit blurs the windows behind the flyout and clips its outer corners.
	ui.Column().Label("菜单栏面板").Style(fill, s.Padding(20), s.Gap(16), s.Overflow(s.Clip), s.Background(func() s.Color {
		if c.Vibrancy().Get() {
			return c.Theme().Surface.Alpha(menuTintOpacity)
		}
		return c.Theme().Background
	})).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Height(35), s.NoShrink(true), s.Padding(3), s.Gap(3), s.Radius(9), s.Background(s.Palette.TextMuted.Alpha(.1))).Children(func() {
			for _, item := range []struct{ id, label string }{{"energy", "耗电"}, {"github", "GitHub"}, {"clash", "Clash"}} {
				ui.Button(item.label).Key("menu-tab-"+item.id).Label("菜单栏"+item.label).Style(menuFlatButton, s.Grow(1), s.Basis(0), s.MinWidth(0), s.Height(29), s.Radius(6), s.TextColor(s.Palette.TextMuted), s.When(func() bool { return a.MenuPanel.Get() == item.id }, s.Background(s.Palette.Surface.Alpha(.55)), s.TextColor(s.Palette.Text))).OnClick(func() { a.MenuPanel.Set(item.id) })
			}
		})
		ui.DynamicOn(a.MenuPanel.Get, func(id string) {
			ui.Column().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill), s.Gap(12)).Children(func() {
				a.menuPrimary(id)
				ui.Column().Label("菜单栏内容").Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill), s.Gap(8)).Children(func() {
					ui.Show(func() bool { return a.enabled(id) }, func() {
						switch id {
						case "github":
							a.menuGitHub()
						case "clash":
							a.menuClash()
						default:
							a.menuEnergy()
						}
					})
					ui.Show(func() bool { return !a.enabled(id) }, func() {
						ui.Text("模块已关闭").Style(s.FontSize(16), s.FontWeight(s.Medium))
						ui.Text("在设置中开启后，这里会显示对应数据。").Style(muted)
						ui.Button("打开模块设置").OnClick(func() { a.openMenuPage("settings") })
					})
				})
			})
		})
		ui.Column().Style(s.Width(s.Fill), s.Height(47), s.Gap(12), s.NoShrink(true)).Children(func() {
			ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(s.Palette.TextMuted.Alpha(.18)))
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12)).Children(func() {
				ui.Button("打开 Envhome").Label("打开完整面板").Style(menuFlatButton, s.Height(34), s.Radius(8), s.Padding(0, 12), s.Background(s.Palette.TextMuted.Alpha(.1))).OnClick(func() { a.openMenuPage(a.MenuPanel.Peek()) })
				ui.Box().Style(s.Grow(1))
				ui.Button("").Key("menu-settings").Label("菜单栏设置").Tooltip("设置").Style(menuFlatButton, s.Width(32), s.Height(32), s.MinWidth(0), s.Padding(0), s.Gap(0), s.Radius(8), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					ui.Icon(panelIcon("settings")).Label("菜单栏设置图标").Style(s.Width(18), s.Height(18), s.TextColor(s.Palette.TextMuted))
				}).OnClick(func() { a.openMenuPage("settings") })
			})
		})
	})
}

var menuFlatButton = s.Of(s.Background(s.Transparent), s.BorderWidth(0), s.Shadow(s.BoxShadow{}), s.Hover(s.Shadow(s.BoxShadow{})), s.Pressed(s.Shadow(s.BoxShadow{})))

func (a *App) openMenuPage(id string) {
	a.Page.Set(id)
	a.Query.Set("")
	if a.ShowDashboard != nil {
		a.ShowDashboard()
	}
}
func (a *App) menuPrimary(id string) {
	unit := ""
	if id == "energy" {
		unit = "W"
	}
	if id == "github" {
		unit = "PR"
	}
	menuHeading(id, pageNames[id], func() string {
		if !a.enabled(id) {
			return "—"
		}
		switch id {
		case "github":
			return fmt.Sprint(a.GitHub.Get().PRCount)
		case "clash":
			state := a.Clash.Get()
			up, down := core.ClashProxyUsage(state.ProxyHistory, time.Now(), state.Controller)
			return formatBytes(float64(up + down))
		default:
			state := a.Energy.Get()
			if state.Error != "" || !state.MachineAvailable {
				return "—"
			}
			return fmt.Sprintf("%.1f", state.MachineWatts)
		}
	}, unit)
}
func menuHeading(id, title string, value func() string, unit string) {
	color := moduleColor(id)
	ui.Row().Label("菜单栏标题").Style(s.Width(s.Fill), s.Height(48), s.Align(s.Center), s.Gap(12), s.NoShrink(true)).Children(func() {
		ui.Box().Style(s.Width(34), s.Height(34), s.Radius(10), s.Background(color.Alpha(.14)), s.Align(s.Center), s.Justify(s.Center)).Children(func() { ui.Icon(panelIcon(id)).Style(s.Width(21), s.Height(21), s.TextColor(color)) })
		ui.Text(title).Style(s.Grow(1), s.MinWidth(0), s.NoWrap(true), s.FontSize(19), s.FontWeight(s.Bold), s.TextColor(s.Palette.Text))
		ui.Row().Style(s.Align(s.Baseline), s.Gap(3)).Children(func() {
			ui.Text(value).Style(s.FontSize(37), s.FontWeight(s.Bold), s.NoWrap(true))
			if unit != "" {
				ui.Text(unit).Style(muted, s.FontSize(13), s.FontWeight(s.Medium))
			}
		})
	})
}
func menuMetric(title string, value func() string) {
	ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Gap(6)).Children(func() {
		ui.Text(title).Style(muted, s.FontSize(11))
		ui.Text(value).Style(s.FontSize(16), s.FontWeight(s.Semibold), s.NoWrap(true))
	})
}
func menuSection(title string) { ui.Text(title).Style(muted, s.FontSize(12), s.FontWeight(s.Semibold)) }
func (a *App) menuEnergy() {
	ui.Column().Style(s.Width(s.Fill), s.Height(88), s.Gap(8), s.NoShrink(true)).Children(func() {
		ui.Text("整机功率 · 最近 5 分钟").Style(muted, s.FontSize(11))
		var graph ui.Element
		ui.Box().Ref(&graph).Label("菜单栏功率趋势").Style(s.Width(s.Fill), s.Height(64)).Draw(func(p *ui.Painter, rect ui.Rect) {
			state := a.Energy.Peek()
			from := state.At.Add(-5 * time.Minute)
			values, available := make([]float64, 42), make([]bool, 42)
			peak := 5.0
			for _, point := range state.Points {
				if !point.Available || point.At.Before(from) {
					continue
				}
				index := min(41, max(0, int(point.At.Sub(from).Seconds()/300*41)))
				values[index], available[index] = point.Watts, true
				peak = math.Max(peak, point.Watts)
			}
			drawDotGraph(p, rect, values, available, peak, energyColor)
		})
		ui.Effect(func() { a.Energy.Get(); graph.Repaint() })
	})
	ui.Row().Style(s.Width(s.Fill), s.Height(42), s.NoShrink(true), s.Gap(14)).Children(func() {
		menuMetric("今日软件耗电", func() string {
			total := 0.0
			for _, item := range core.EnergyRanking(a.Energy.Get(), "today") {
				total += item.WattHours
			}
			return fmt.Sprintf("%.3f Wh", total)
		})
		menuMetric("电源", func() string {
			state := a.Energy.Get()
			if state.At.IsZero() {
				return "—"
			}
			if state.ExternalPower {
				return "已接入"
			}
			return "电池"
		})
		menuMetric("记录软件", func() string { return fmt.Sprintf("%d 个", len(core.EnergyRanking(a.Energy.Get(), "today"))) })
	})
	ui.Column().Style(s.Width(s.Fill), s.Height(232), s.NoShrink(true), s.Gap(4)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
			ui.Text("软件排行").Style(muted, s.FontSize(12), s.FontWeight(s.Semibold), s.Grow(1))
			for _, item := range []struct{ id, label string }{{"today", "今日"}, {"live", "实时"}} {
				ui.Button(item.label).Label("菜单栏耗电"+item.label).Style(menuFlatButton, s.Height(25), s.Padding(0, 8), s.Radius(6), s.TextColor(s.Palette.TextMuted), s.When(func() bool { return a.MenuEnergyPeriod.Get() == item.id }, s.Background(energyColor.Alpha(.12)), s.TextColor(s.Palette.Text))).OnClick(func() { a.MenuEnergyPeriod.Set(item.id) })
			}
		})
		rows := ui.NewMemoFunc(func() []core.EnergyApp {
			items := core.EnergyRanking(a.Energy.Get(), a.MenuEnergyPeriod.Get())
			return items[:min(5, len(items))]
		}, nil)
		ui.For(rows, func(item core.EnergyApp) string { return item.ID }, func(item core.EnergyApp) {
			ui.Row().Label("耗电排行 "+item.Name).Style(s.Width(s.Fill), s.Height(37), s.NoShrink(true), s.Gap(10), s.Align(s.Center)).Children(func() {
				a.softwareIcon(item.ID, item.Name, 24)
				ui.Text(item.Name).Style(s.Grow(1), s.MinWidth(0), s.NoWrap(true), s.FontSize(14))
				ui.Text(func() string {
					if a.MenuEnergyPeriod.Get() == "live" {
						state := a.Energy.Get()
						if !state.Ready || state.Error != "" || !item.Available {
							return "— W"
						}
						return softwarePower(item.Watts)
					}
					return fmt.Sprintf("%.3f Wh", item.WattHours)
				}).Style(muted, s.FontSize(13))
			})
		})
		ui.Show(func() bool { return len(rows.Get()) == 0 }, func() { ui.Text("暂无耗电记录").Style(muted, s.Padding(12, 0)) })
	})
	ui.Text(func() string {
		state := a.Energy.Get()
		if state.Error != "" {
			return state.Error
		}
		if state.At.IsZero() {
			return "正在读取能耗"
		}
		return "macOS 估算 · 更新于 " + state.At.Format("15:04")
	}).Label("菜单栏耗电状态").Style(muted, s.FontSize(10), s.NoWrap(true), s.MaxLines(1))
}
func (a *App) menuGitHub() {
	ui.Row().Style(s.Width(s.Fill), s.Height(24), s.NoShrink(true), s.Gap(10), s.Align(s.Center)).Children(func() {
		ui.DynamicOn(func() string { return a.GitHub.Get().Avatar }, func(url string) {
			if strings.HasPrefix(url, "https://avatars.githubusercontent.com/") {
				netimage.Image(url).Style(s.Width(24), s.Height(24), s.Radius(12))
			}
		})
		ui.Text(func() string { return "@" + a.GitHub.Get().Login }).Style(s.Grow(1), s.MinWidth(0), s.NoWrap(true), s.FontSize(13))
		ui.Text(func() string {
			state := a.GitHub.Get()
			if state.Demo {
				return "演示数据"
			}
			if state.Connected {
				return "已连接"
			}
			return "未连接"
		}).Style(muted, s.FontSize(10))
		ui.Show(func() bool { return !a.GitHub.Get().Connected }, func() {
			ui.Button("连接").Label("连接 GitHub").Style(menuFlatButton, s.Height(24), s.Padding(0, 8), s.Radius(6), s.TextColor(s.Palette.Accent)).OnClick(func() { a.openMenuPage("github") })
		})
	})
	a.contributionGraph()
	ui.Row().Style(s.Width(s.Fill), s.Height(42), s.NoShrink(true), s.Gap(14)).Children(func() {
		menuMetric("待审查 PR", func() string { return fmt.Sprint(a.GitHub.Get().PRCount) })
		menuMetric("提到我的 Issue", func() string { return fmt.Sprint(a.GitHub.Get().IssueCount) })
		menuMetric("贡献", func() string { return fmt.Sprint(a.GitHub.Get().Contributions) })
	})
	ui.Column().Label("菜单栏 PR 列表").Style(s.Width(s.Fill), s.Height(109), s.NoShrink(true), s.Gap(5)).Children(func() {
		menuSection("待处理 PR")
		ui.For(func() []core.GitHubItem { items := a.GitHub.Get().PRs; return items[:min(2, len(items))] }, func(item core.GitHubItem) string { return item.URL }, func(item core.GitHubItem) { a.menuGitHubItem(item, false) })
		ui.Show(func() bool { return len(a.GitHub.Get().PRs) == 0 }, func() { ui.Text("没有待处理 PR").Style(muted) })
	})
	ui.Column().Label("菜单栏 Actions 列表").Style(s.Width(s.Fill), s.Height(67), s.NoShrink(true), s.Gap(5)).Children(func() {
		menuSection("Actions 构建")
		ui.For(func() []core.GitHubItem { items := a.GitHub.Get().Actions; return items[:min(1, len(items))] }, func(item core.GitHubItem) string { return item.URL }, func(item core.GitHubItem) { a.menuGitHubItem(item, true) })
		ui.Show(func() bool { return len(a.GitHub.Get().Actions) == 0 }, func() { ui.Text("暂无构建记录").Style(muted) })
	})
}
func (a *App) menuGitHubItem(item core.GitHubItem, action bool) {
	ui.Button("").Label(item.Title).Tooltip(item.Repo+" · "+item.Status).Style(menuFlatButton, s.Width(s.Fill), s.MinWidth(0), s.Padding(4, 0), s.Height(42), s.Radius(6)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(9)).Children(func() {
			color := s.Hex("#35c565")
			if action {
				if item.Status == "failure" {
					color = s.Hex("#f16a77")
				} else if item.Status != "success" {
					color = energyColor
				}
			}
			ui.Box().Style(s.Width(6), s.Height(6), s.Radius(3), s.Background(color), s.NoShrink(true))
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(3)).Children(func() {
				ui.Text(item.Title).Style(s.Width(s.Fill), s.FontSize(12), s.NoWrap(true), s.MaxLines(1))
				ui.Text(item.Repo).Style(s.Width(s.Fill), muted, s.FontSize(10), s.NoWrap(true), s.MaxLines(1))
			})
		})
	}).OnClick(func() { a.openGitHub(item.URL) })
}
func (a *App) menuClash() {
	ui.Row().Style(s.Width(s.Fill), s.Height(24), s.NoShrink(true), s.Align(s.Center)).Children(func() {
		ui.Text("近 3 天 · 仅代理流量").Style(muted, s.FontSize(11), s.Grow(1))
		ui.Show(func() bool { return !a.Clash.Get().Connected }, func() {
			ui.Button("连接").Label("连接 Clash").Style(menuFlatButton, s.Height(24), s.Padding(0, 8), s.Radius(6), s.TextColor(s.Palette.Accent)).OnClick(func() { a.openMenuPage("clash") })
		})
	})
	ui.Row().Style(s.Width(s.Fill), s.Height(42), s.NoShrink(true), s.Gap(14)).Children(func() {
		menuMetric("下载", func() string {
			state := a.Clash.Get()
			_, down := core.ClashProxyUsage(state.ProxyHistory, time.Now(), state.Controller)
			return formatBytes(float64(down))
		})
		menuMetric("上传", func() string {
			state := a.Clash.Get()
			up, _ := core.ClashProxyUsage(state.ProxyHistory, time.Now(), state.Controller)
			return formatBytes(float64(up))
		})
	})
	ui.Column().Label("菜单栏每日用量").Style(s.Width(s.Fill), s.Height(89), s.NoShrink(true), s.Gap(7)).Children(func() {
		menuSection("每日用量")
		days := ui.NewMemoFunc(func() []core.ClashTrafficDay {
			state := a.Clash.Get()
			return core.ClashProxyDays(state.ProxyHistory, time.Now(), state.Controller)
		}, nil)
		ui.For(days, func(day core.ClashTrafficDay) string { return day.Day.Format("2006-01-02") }, func(day core.ClashTrafficDay) {
			ui.Row().Style(s.Width(s.Fill), s.Height(18), s.NoShrink(true), s.Align(s.Center), s.Gap(10)).Children(func() {
				ui.Text(day.Day.Format("01/02")).Style(muted, s.FontSize(10), s.Width(35))
				ui.Box().Style(s.Grow(1), s.Height(7), s.Radius(3.5), s.Overflow(s.Clip), s.Background(clashDownload.Alpha(.12))).Children(func() {
					ui.Box().Style(s.Height(7), s.Radius(3.5), s.Background(clashDownload), s.Width(func() s.Length {
						peak := int64(1)
						for _, d := range days.Get() {
							peak = max(peak, d.Upload+d.Download)
						}
						return s.Percent(float32(float64(day.Upload+day.Download) / float64(peak) * 100))
					}))
				})
				ui.Text(formatBytes(float64(day.Upload+day.Download))).Style(muted, s.FontSize(10), s.Width(65), s.TextAlign(s.End))
			})
		})
	})
	ui.Column().Label("菜单栏软件流量排行").Style(s.Width(s.Fill), s.Height(125), s.NoShrink(true), s.Gap(4)).Children(func() {
		menuSection("软件流量排行")
		ui.For(func() []core.ClashTrafficRank {
			state := a.Clash.Get()
			items := core.ClashProxyRanking(state.ProxyHistory, time.Now(), state.Controller, "app")
			return items[:min(3, len(items))]
		}, func(item core.ClashTrafficRank) string { return item.Name }, func(item core.ClashTrafficRank) {
			ui.Row().Label("流量排行 "+item.Name).Style(s.Width(s.Fill), s.Height(32), s.NoShrink(true), s.Align(s.Center), s.Gap(10)).Children(func() {
				a.softwareIcon("", item.Name, 24)
				ui.Text(item.Name).Style(s.Grow(1), s.MinWidth(0), s.NoWrap(true), s.FontSize(13))
				ui.Text(formatBytes(float64(item.Upload+item.Download))).Style(muted, s.FontSize(12))
			})
		})
		ui.Show(func() bool {
			state := a.Clash.Get()
			return len(core.ClashProxyRanking(state.ProxyHistory, time.Now(), state.Controller, "app")) == 0
		}, func() { ui.Text("暂无软件流量记录").Style(muted, s.FontSize(12)) })
	})
	ui.Column().Label("菜单栏网址流量排行").Style(s.Width(s.Fill), s.Height(94), s.NoShrink(true), s.Gap(4)).Children(func() {
		menuSection("网址流量排行")
		ui.For(func() []core.ClashTrafficRank {
			state := a.Clash.Get()
			items := core.ClashProxyRanking(state.ProxyHistory, time.Now(), state.Controller, "domain")
			return items[:min(3, len(items))]
		}, func(item core.ClashTrafficRank) string { return item.Name }, func(item core.ClashTrafficRank) {
			ui.Row().Style(s.Width(s.Fill), s.Height(22), s.NoShrink(true), s.Align(s.Center), s.Gap(10)).Children(func() {
				ui.Text(item.Name).Style(s.Grow(1), s.MinWidth(0), s.NoWrap(true), s.FontSize(12))
				ui.Text(formatBytes(float64(item.Upload+item.Download))).Style(muted, s.FontSize(11))
			})
		})
		ui.Show(func() bool {
			state := a.Clash.Get()
			return len(core.ClashProxyRanking(state.ProxyHistory, time.Now(), state.Controller, "domain")) == 0
		}, func() { ui.Text("暂无网址流量记录").Style(muted, s.FontSize(12)) })
	})
	ui.Text(func() string {
		state := a.Clash.Get()
		up, down := core.ClashUnattributedUsage(state.ProxyHistory, time.Now(), state.Controller)
		if up+down > 0 {
			return "未识别来源 · " + formatBytes(float64(up+down))
		}
		return state.Message
	}).Label("菜单栏 Clash 状态").Style(muted, s.FontSize(10), s.NoWrap(true), s.MaxLines(1))
}
