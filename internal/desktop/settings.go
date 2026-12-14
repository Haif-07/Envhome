package desktop

import (
	"envhome/internal/core"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"path/filepath"
	"slices"
)

var moduleDescriptions = map[string]string{
	"system": "按需开启下方独立系统指标", "energy": "软件排行、整机功率和历史", "github": "PR、Issue、构建与贡献", "docker": "容器、资源占用与磁盘", "tools": "已安装工具、位置与来源", "environment": "终端变量与 PATH 检查", "startup": "登录应用与启动代理", "projects": "仓库状态、编辑器和终端", "ports": "监听端口与进程管理", "clash": "近 3 天代理流量排行与图表",
}

func settingsGroup(title, description string, fn func()) {
	ui.Column().Style(s.Width(s.Fill), s.Padding(20), s.Gap(16), s.Radius(16), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border)).Children(func() {
		ui.Column().Style(s.Gap(5)).Children(func() {
			ui.Text(title).Style(s.FontSize(16), s.FontWeight(s.Bold))
			if description != "" {
				ui.Text(description).Style(muted)
			}
		})
		fn()
	})
}
func (a *App) settings() {
	ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Padding(12, pageInset, 24)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(16)).Children(func() {
				settingsGroup("运行模式", "", func() {
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(16)).Children(func() {
						ui.Column().Style(s.Grow(1), s.Gap(5)).Children(func() {
							ui.Text("轻量模式").Style(s.FontSize(14), s.FontWeight(s.Medium))
							ui.Text("只显示菜单栏，继续记录耗电和流量。").Style(muted)
						})
						on := ui.NewSignal(a.Lightweight.Peek())
						ui.Watch(a.Lightweight.Get, func(v, _ bool) { on.Set(v) })
						first := true
						ui.Watch(on.Get, func(v, _ bool) {
							if first {
								first = false
								return
							}
							a.setLightweight(v)
						})
						ui.Switch(on, "").Label("轻量模式开关").Key("lightweight-switch")
					})
					ui.Text("⌥⇧Space 打开面板").Style(muted)
				})
				settingsGroup("功能模块", "关闭模块后停止采集。", func() {
					for _, section := range navigationSections {
						ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
							ui.Text(section.title).Style(labelStyle)
							ui.Box().Style(s.Width(s.Fill), s.Columns(s.Repeat(2, s.Fr(1))), s.Gap(10)).Children(func() {
								for _, id := range section.modules {
									ui.Row().Style(s.Padding(12), s.Gap(10), s.Align(s.Center), s.MinWidth(0), s.Radius(10), s.Background(s.Palette.Background)).Children(func() {
										color := moduleColor(id)
										ui.Box().Style(s.Width(30), s.Height(30), s.Radius(8), s.Background(color.Alpha(.16)), s.Align(s.Center), s.Justify(s.Center)).Children(func() { ui.Icon(panelIcon(id)).Style(s.Width(17), s.Height(17), s.TextColor(color)) })
										ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(4)).Children(func() {
											ui.Text(pageNames[id]).Style(s.FontSize(13), s.FontWeight(s.Medium))
											ui.Text(moduleDescriptions[id]).Style(muted, s.FontSize(10))
										})
										on := ui.NewSignal(a.enabledPeek(id))
										ui.Watch(func() bool { return a.enabled(id) }, func(v, _ bool) { on.Set(v) })
										first := true
										ui.Watch(on.Get, func(v, _ bool) {
											if first {
												first = false
												return
											}
											a.toggleModule(id, v)
										})
										ui.Switch(on, "").Label(pageNames[id] + "模块开关").Key("module-" + id)
									})
								}
							})
						})
					}
				})
				a.systemMetricSettings()
				a.menuPreferences()
				ui.Show(func() bool { return a.enabled("clash") }, a.clashSettings)
				settingsGroup("本地数据与应用", "Envhome 0.5.15 · macOS", func() {
					ui.Row().Style(s.Width(s.Fill), s.Gap(16), s.Align(s.Center)).Children(func() {
						ui.Column().Style(s.Grow(1), s.Gap(5)).Children(func() {
							ui.Text("所有记录保存在这台 Mac").Style(s.FontSize(14), s.FontWeight(s.Medium))
							ui.Text("耗电保留 7 天，Clash 代理流量保留近 3 天。").Style(muted)
						})
						ui.Button("打开数据目录").OnClick(func() { ui.Current().OpenURL("file://" + a.Store.Root()) })
						if a.Quit != nil {
							ui.Button("退出应用").OnClick(a.Quit)
						}
					})
					ui.Collapsible("查看数据位置", ui.NewSignal(false), func() {
						detailField("记录与偏好", a.Store.Root())
						detailField("变更快照", filepath.Join(a.Scanner.Home, "Library/Application Support/Envhome/changes"))
					})
				})
			})
		})
	})
}

func (a *App) systemMetricSettings() {
	settingsGroup("系统指标", "关闭后同步从系统状态和总览隐藏，并停止对应的指标读取。", func() {
		ui.Row().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
			for _, choice := range []struct{ kind, label string }{{"cpu", "只看 CPU"}, {"memory", "只看内存"}, {"all", "显示全部"}} {
				ui.Button(choice.label).Key("system-preset-" + choice.kind).Style(developerButton).OnClick(func() {
					a.toggleModule("system", true)
					if choice.kind == "all" {
						a.SystemMetrics.Set(core.DefaultSystemMetrics())
						return
					}
					a.SystemMetrics.Set([]string{choice.kind})
					id := "system-" + choice.kind
					if !slices.Contains(a.DashboardCards.Peek(), id) {
						a.DashboardCards.Set(append(slices.Clone(a.DashboardCards.Peek()), id))
					}
					a.savePreferences(ui.Current())
				})
			}
		})
		ui.Box().Style(s.Width(s.Fill), s.Columns(s.Repeat(2, s.Fr(1))), s.Gap(10)).Children(func() {
			for _, kind := range core.DefaultSystemMetrics() {
				ui.Row().Style(s.Width(s.Fill), s.Padding(10), s.Gap(12), s.Align(s.Center), s.Radius(8), s.Background(s.Palette.Background)).Children(func() {
					ui.Text(systemWidgetNames[kind]).Style(s.FontSize(13), s.Grow(1))
					on := ui.NewSignal(slices.Contains(a.SystemMetrics.Peek(), kind))
					ui.Watch(func() bool { return slices.Contains(a.SystemMetrics.Get(), kind) }, func(v, _ bool) { on.Set(v) })
					ui.Switch(on, "").Label(systemWidgetNames[kind] + "指标开关").Key("system-toggle-" + kind).Disabled(func() bool { return !a.enabled("system") }).OnChange(func() { a.toggleSystemMetric(kind, on.Peek()) })
				})
			}
		})
	})
}
func (a *App) menuPreferences() {
	settingsGroup("菜单栏", "选择点击后显示的内容。", func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12)).Children(func() {
			ui.Text("菜单栏指标").Style(s.Grow(1), s.FontSize(13))
			for _, item := range []struct{ id, label string }{{"power", "整机功率"}, {"cpu", "CPU"}, {"icon", "仅图标"}} {
				ui.Button(item.label).Disabled(func() bool {
					return (item.id == "power" && !a.enabled("energy")) || (item.id == "cpu" && !a.systemMetricEnabled("cpu"))
				}).Style(s.Radius(8), s.When(func() bool { return a.TrayMetric.Get() == item.id }, s.Background(s.Palette.Accent.Alpha(.18)), s.TextColor(s.Palette.Accent))).OnClick(func() { a.TrayMetric.Set(item.id) })
			}
		})
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(7)).Children(func() {
			ui.Text("打开时显示").Style(s.Grow(1), s.FontSize(13))
			for _, item := range []struct{ id, label string }{{"energy", "耗电"}, {"github", "GitHub"}, {"clash", "Clash"}} {
				ui.Button(item.label).Style(s.Radius(8), s.When(func() bool { return a.MenuPanel.Get() == item.id }, s.Background(s.Palette.Accent.Alpha(.18)), s.TextColor(s.Palette.Accent))).OnClick(func() { a.MenuPanel.Set(item.id) })
			}
		})
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(14)).Children(func() {
			ui.Text("三种面板可在顶部切换，并记住上次选择。图标按需读取并缓存。").Style(muted, s.Grow(1))
			if a.ShowMenu != nil {
				ui.Button("预览小面板").OnClick(a.ShowMenu)
			}
		})
	})
}
