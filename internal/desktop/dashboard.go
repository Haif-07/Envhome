package desktop

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"envhome/internal/core"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var dashboardCard = s.Of(card, s.Padding(20), s.Gap(10), s.MinWidth(0))

func (a *App) overview() {
	c := ui.Current()
	ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
		cards := ui.NewMemoFunc(func() []string {
			var out []string
			for _, id := range core.ExpandDashboardCards(a.DashboardCards.Get()) {
				metric, isSystem := strings.CutPrefix(id, "system-")
				if a.enabled(core.DashboardModule(id)) && (!isSystem || a.systemMetricEnabled(metric)) {
					out = append(out, id)
				}
			}
			return out
		}, func(x, y []string) bool { return slices.Equal(x, y) })
		ui.Box().Style(s.Width(s.Fill), s.Padding(12, pageInset, 24), s.Gap(14), s.Columns(func() s.TrackList {
			return s.Repeat(a.dashboardColumnCount(c.Size().Get().Width), s.Fr(1))
		})).Children(func() {
			ui.For(cards, func(id string) string { return id }, func(id string) {
				switch id {
				case "energy":
					a.energyCard()
				case "system":
					a.systemCard()
				case "system-info":
					a.systemOverviewInfo()
				case "system-cpu", "system-memory", "system-disk", "system-network", "system-battery", "system-thermal":
					a.systemOverviewMetric(strings.TrimPrefix(id, "system-"))
				case "github":
					a.githubCard()
				case "tools":
					a.toolsCard()
				case "environment":
					a.environmentCard()
				case "startup":
					a.startupCard()
				case "projects":
					a.projectsCard()
				case "ports":
					a.portsCard()
				case "docker":
					a.dockerCard()
				case "clash":
					a.clashCard()
				}
			})
			ui.Show(func() bool { return len(cards.Get()) == 0 }, func() {
				ui.Column().Style(card, s.ColumnSpan(2), s.Padding(28), s.Gap(12)).Children(func() {
					ui.Text("总览还没有卡片").Style(s.FontSize(18), s.FontWeight(s.Semibold))
					ui.Text("选择要显示的卡片。").Style(muted)
					ui.Button("自定义总览").OnClick(a.openDashboardEditor)
					ui.Show(func() bool { return len(a.Modules.Get()) == 0 }, func() { ui.Button("管理模块").OnClick(func() { a.Page.Set("settings") }) })
				})
			})
		})
	})
}

func dashboardHeading[T ui.StringValue](title string, status T) {
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
		name := map[string]string{"Clash 流量": "clash", "系统状态": "system", "GitHub": "github", "开发工具": "tools", "环境变量": "environment", "登录启动项": "startup", "本地项目": "projects", "端口与进程": "ports", "Docker 状态": "docker", "软件耗电": "energy", "整机功率": "energy", "耗电记录": "energy"}[title]
		color := moduleColor(name)
		ui.Box().Style(s.Width(28), s.Height(28), s.Radius(8), s.Background(color.Alpha(.13)), s.Align(s.Center), s.Justify(s.Center)).Children(func() { ui.Icon(panelIcon(name)).Style(s.Width(16), s.Height(16), s.TextColor(color)) })
		ui.Text(title).Style(s.TextColor(color), s.FontSize(15), s.FontWeight(s.Bold), s.Grow(1))
		ui.Text(status).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.Background(s.Palette.TextMuted.Alpha(.08)), s.Padding(4, 7), s.Radius(5))
	})
}

func (a *App) systemCard() {
	ui.Column().Label("系统状态卡").Style(dashboardCard, s.ColumnSpan(2)).Children(func() {
		dashboardHeading("系统状态", func() string {
			state := a.System.Get()
			if state.Error != "" {
				return "读取异常"
			}
			if state.At.IsZero() {
				return "正在读取"
			}
			return "实时"
		})
		ui.Box().Style(s.Width(s.Fill), s.Columns(s.Repeat(3, s.Fr(1))), s.Gap(10)).Children(func() {
			a.systemMetric("CPU", "cpu", s.Palette.Accent)
			a.systemMetric("内存", "memory", s.Hex("#597fe0"))
			a.systemMetric("磁盘占用", "disk", s.Hex("#379e86"))
			a.systemMetric("网速", "network", s.Hex("#4c9ce6"))
			a.systemMetric("电池", "battery", s.Hex("#379e86"))
			ui.Column().Style(s.Gap(3), s.MinWidth(0), s.Padding(8), s.Radius(10), s.Background(s.Palette.TextMuted.Alpha(.045))).Children(func() {
				ui.Text("发热状态").Style(labelStyle)
				ui.Text(func() string {
					state := a.System.Get()
					if state.At.IsZero() {
						return "—"
					}
					return thermalLabel(state.Reading.ThermalState)
				}).Style(s.FontSize(23), s.FontWeight(s.Medium))
				ui.Text("系统反馈的发热程度").Style(muted, s.FontSize(11))
				ui.Text("当前不显示摄氏度读数").Style(muted, s.FontSize(11), s.Padding(8, 0))
			})
		})
		a.timeRanges()
		a.systemNetworkInfo()
		ui.Show(func() bool { return a.System.Get().Error != "" }, func() {
			ui.Text(func() string {
				state := a.System.Get()
				if !state.At.IsZero() {
					return state.Error + "；保留 " + state.At.Format("15:04:05") + " 的数据。"
				}
				return state.Error
			}).Style(s.FontSize(11), s.TextColor(s.Palette.Danger))
		})
		ui.Show(func() bool { return len(a.System.Get().Reading.Warnings) > 0 }, func() {
			ui.Text(func() string { return strings.Join(a.System.Get().Reading.Warnings, " · ") }).Style(muted, s.FontSize(11))
		})
	})
}

func (a *App) systemMetric(title, kind string, color s.Color) {
	ui.Column().Style(s.Gap(3), s.MinWidth(0), s.Padding(8), s.Radius(10), s.Background(color.Alpha(.07))).Children(func() {
		ui.Text(title).Style(labelStyle)
		ui.Text(func() string { return systemMetricValue(kind, a.System.Get()) }).Style(s.FontSize(28), s.FontWeight(s.Bold))
		ui.Text(func() string { return systemMetricDetail(kind, a.System.Get()) }).Style(muted, s.FontSize(11))
		a.sparkline(kind, color)
	})
}

func systemMetricValue(kind string, state core.SystemState) string {
	if state.At.IsZero() {
		return "—"
	}
	r := state.Reading
	switch kind {
	case "cpu":
		if state.CPUReady {
			return fmt.Sprintf("%.1f%%", state.CPUPercent)
		}
	case "memory":
		if r.MemoryAvailable && r.MemoryTotal > 0 {
			return fmt.Sprintf("%.0f%%", float64(r.MemoryUsed)/float64(r.MemoryTotal)*100)
		}
	case "disk":
		if r.DiskAvailable {
			if r.DiskTotal > 0 {
				return fmt.Sprintf("%.0f%%", float64(r.DiskTotal-min(r.DiskTotal, r.DiskFree))/float64(r.DiskTotal)*100)
			}
		}
	case "network":
		if state.NetworkReady {
			return "↓ " + formatBytes(state.ReceivedPerSecond) + "/s"
		}
	case "battery":
		if r.BatteryPresent {
			return fmt.Sprintf("%.0f%%", r.BatteryPercent)
		}
		return "无电池"
	case "thermal":
		return thermalLabel(r.ThermalState)
	}
	return "—"
}

func systemMetricDetail(kind string, state core.SystemState) string {
	if state.At.IsZero() {
		return "等待系统数据"
	}
	r := state.Reading
	switch kind {
	case "cpu":
		if !r.CPUAvailable {
			return "暂不可用"
		}
		if !state.CPUReady {
			return "正在计算使用率"
		}
		return "整机使用率"
	case "memory":
		if r.MemoryAvailable {
			return formatBytes(float64(r.MemoryUsed)) + " / " + formatBytes(float64(r.MemoryTotal))
		}
	case "disk":
		if r.DiskAvailable {
			return "已用 " + formatBytes(float64(r.DiskTotal-min(r.DiskTotal, r.DiskFree))) + " · 剩余 " + formatBytes(float64(r.DiskFree))
		}
	case "network":
		if !r.NetworkAvailable {
			return "暂不可用"
		}
		if !state.NetworkReady {
			return "正在计算网速"
		}
		return "↑ " + formatBytes(state.SentPerSecond) + "/s · Wi-Fi / 以太网"
	case "battery":
		if !r.BatteryPresent {
			return "未检测到内置电池"
		}
		if r.BatteryCharging {
			return "正在充电"
		}
		return "未在充电"
	case "thermal":
		return "系统反馈的发热程度"
	}
	return "暂不可用"
}

func formatBytes(value float64) string {
	units := []string{"B", "KB", "MB", "GB", "TB"}
	index := 0
	for value >= 1024 && index < len(units)-1 {
		value /= 1024
		index++
	}
	if index == 0 {
		return fmt.Sprintf("%.0f %s", value, units[index])
	}
	return fmt.Sprintf("%.1f %s", value, units[index])
}

func thermalLabel(value string) string {
	switch value {
	case "nominal":
		return "正常"
	case "fair":
		return "略热"
	case "serious":
		return "较热"
	case "critical":
		return "过热"
	}
	return "暂不可用"
}

// Draw callbacks do not track signals; repaint the existing element on updates.
func (a *App) sparkline(kind string, color s.Color) {
	var graph ui.Element
	ui.Box().Ref(&graph).Style(s.Width(s.Fill), s.Height(45)).Draw(func(p *ui.Painter, r ui.Rect) {
		state := a.System.Peek()
		p.Line(r.X, r.Y+r.H-2, r.X+r.W, r.Y+r.H-2, 1, s.Palette.Border)
		samples := state.Trend
		if len(samples) == 0 {
			samples = state.Samples
		}
		duration := rangeDuration(a.Range.Peek())
		if len(samples) < 2 {
			return
		}
		ceiling := 100.0
		if kind == "disk" {
			ceiling = float64(state.Reading.DiskTotal) / (1 << 30)
		}
		if kind == "network" {
			ceiling = 1024
			for _, sample := range samples {
				for _, value := range []float64{sample.Received, sample.Sent} {
					if !math.IsNaN(value) && !math.IsInf(value, 0) {
						ceiling = math.Max(ceiling, value)
					}
				}
			}
		}
		if ceiling <= 0 {
			return
		}
		from := state.At.Add(-duration)
		points, upload := make([][2]float32, 0, len(state.Samples)), make([][2]float32, 0, len(state.Samples))
		for _, sample := range samples {
			if sample.At.Before(from) {
				continue
			}
			value := sample.CPU
			switch kind {
			case "memory":
				value = sample.Memory
			case "disk":
				value = float64(state.Reading.DiskTotal)/(1<<30) - sample.DiskFree
			case "network":
				value = sample.Received
			case "battery":
				value = sample.Battery
			}
			x := r.X + 2 + float32(sample.At.Sub(from).Seconds()/duration.Seconds())*(r.W-4)
			y := func(v float64) float32 {
				return r.Y + r.H - 3 - float32(math.Min(1, math.Max(0, v/ceiling)))*(r.H-6)
			}
			points = append(points, [2]float32{x, y(value)})
			if kind == "network" {
				upload = append(upload, [2]float32{x, y(sample.Sent)})
			}
		}
		values, ready := make([]float64, 48), make([]bool, 48)
		for _, point := range points {
			col := min(47, max(0, int((point[0]-r.X)/r.W*47)))
			value := float64((r.Y+r.H-3-point[1])/(r.H-6)) * ceiling
			if !math.IsNaN(value) && !math.IsInf(value, 0) {
				values[col] = value
				ready[col] = true
			}
		}
		drawDotGraph(p, r, values, ready, ceiling, color)
		p.StrokePolyline(points, 1.5, color)
		if len(upload) > 0 {
			p.StrokePolyline(upload, 1.5, s.Hex("#7d6cd6"))
		}
	})
	ui.Effect(func() { a.System.Get(); a.Range.Get(); graph.Repaint() })
}

func moduleColor(name string) s.Color {
	switch name {
	case "clash":
		return s.Hex("#45b9b6")
	case "energy":
		return energyColor
	case "system", "tools", "projects":
		return s.Hex("#438cfa")
	case "github", "environment":
		return s.Hex("#41c76d")
	case "docker", "ports":
		return s.Hex("#48c6cd")
	case "startup":
		return s.Hex("#f6aa38")
	}
	return s.Palette.Accent
}
func (a *App) githubCard() {
	ui.Column().Style(dashboardCard).Children(func() {
		dashboardHeading("GitHub", func() string {
			state := a.GitHub.Get()
			if state.Demo {
				return "演示数据"
			}
			if state.Loading {
				return "读取中"
			}
			if state.Connected {
				return "@" + state.Login
			}
			return "尚未连接"
		})
		ui.Text(func() string {
			state := a.GitHub.Get()
			if state.Connected || state.Demo {
				return fmt.Sprintf("%d 次贡献", state.Contributions)
			}
			return "协作与构建"
		}).Style(s.FontSize(25), s.FontWeight(s.Bold))
		ui.Text(func() string {
			state := a.GitHub.Get()
			if state.Connected || state.Demo {
				return fmt.Sprintf("%d 个待处理 PR · %d 个被 @ 的 Issue", state.PRCount, state.IssueCount)
			}
			return "连接账号，查看 PR、Issue 与 Actions。"
		}).Style(muted, s.Grow(1))
		a.contributionGraph()
		ui.Button("查看 GitHub").OnClick(func() { a.Page.Set("github"); a.Query.Set("") })
	})
}

func scanStatus(state core.Snapshot) string {
	if state.Updated.IsZero() {
		return "等待读取"
	}
	return "已读取"
}

func compactRow(name, value string) {
	ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Align(s.Center)).Children(func() {
		ui.Text(name).Style(s.FontSize(12), s.Grow(1), s.NoWrap(true))
		ui.Text(value).Style(muted, s.FontSize(11), s.NoWrap(true))
	})
}

func (a *App) toolsCard() {
	ui.Column().Style(dashboardCard).Children(func() {
		dashboardHeading("开发工具", func() string { return scanStatus(a.Snapshot.Get()) })
		ui.Text(func() string { return fmt.Sprintf("发现 %d 个工具安装", len(a.Snapshot.Get().Tools)) }).Style(s.FontSize(18), s.FontWeight(s.Medium))
		ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.Gap(9)).Children(func() {
			ui.For(func() []core.Tool { tools := a.Snapshot.Get().Tools; return tools[:min(3, len(tools))] }, func(t core.Tool) string { return t.ID }, func(t core.Tool) { compactRow(t.Name, brief(toolVersion(t), 22)) })
		})
		ui.Button("查看安装信息").OnClick(func() { a.Page.Set("tools"); a.Query.Set("") })
	})
}

func (a *App) environmentCard() {
	ui.Column().Style(dashboardCard).Children(func() {
		dashboardHeading("环境变量", func() string { return scanStatus(a.Snapshot.Get()) })
		ui.Text(func() string {
			return fmt.Sprintf("%d 条变量设置", len(visibleEnvironmentVariables(a.Snapshot.Get())))
		}).Style(s.FontSize(18), s.FontWeight(s.Medium))
		ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.Gap(9)).Children(func() {
			ui.For(func() []core.Variable {
				vars := visibleEnvironmentVariables(a.Snapshot.Get())
				return vars[:min(2, len(vars))]
			}, func(v core.Variable) string { return v.ID }, func(v core.Variable) { compactRow(v.Name, "已配置") })
			ui.Text("保存前预览 · 支持撤销").Style(muted, s.FontSize(11))
		})
		ui.Button("管理变量与 PATH").OnClick(func() { a.Page.Set("environment"); a.Query.Set("") })
	})
}

func (a *App) startupCard() {
	ui.Column().Style(dashboardCard).Children(func() {
		dashboardHeading("登录启动项", func() string { return scanStatus(a.Snapshot.Get()) })
		ui.Text(func() string {
			return fmt.Sprintf("%d 个启动应用", len(core.StartupApplications(a.Snapshot.Get().Startups, a.Scanner.Home)))
		}).Style(s.FontSize(18), s.FontWeight(s.Medium))
		ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.Gap(9)).Children(func() {
			ui.For(func() []core.Startup {
				items := core.StartupApplications(a.Snapshot.Get().Startups, a.Scanner.Home)
				return items[:min(2, len(items))]
			}, func(item core.Startup) string { return item.ID }, func(item core.Startup) { compactRow(brief(item.Name, 24), item.Status) })
			ui.Text("登录应用 · 后台服务分类查看").Style(muted, s.FontSize(11))
		})
		ui.Button("查看启动项目").OnClick(func() { a.Page.Set("startup"); a.Query.Set("") })
	})
}

func (a *App) projectsCard() {
	ui.Column().Style(dashboardCard).Children(func() {
		dashboardHeading("本地项目", func() string {
			if len(a.ProjectRoots.Get()) == 0 {
				return "选择目录"
			}
			if a.Projects.Get().Loading {
				return "扫描中"
			}
			if a.Projects.Get().Error != "" {
				return "读取异常"
			}
			return "本地仓库"
		})
		ui.Text(func() string {
			if len(a.ProjectRoots.Get()) == 0 {
				return "把代码接入工作台"
			}
			return fmt.Sprintf("%d 个仓库", len(a.Projects.Get().Items))
		}).Style(s.FontSize(18), s.FontWeight(s.Medium))
		ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.Gap(9)).Children(func() {
			ui.For(func() []core.Project { items := a.Projects.Get().Items; return items[:min(2, len(items))] }, func(p core.Project) string { return p.Path }, func(p core.Project) { compactRow(brief(p.Name, 24), brief(p.Branch, 18)) })
			ui.Text("分支、改动与同步状态").Style(muted, s.FontSize(11))
		})
		ui.Button("查看本地项目").OnClick(func() { a.Page.Set("projects"); a.Query.Set("") })
	})
}

func (a *App) portsCard() {
	ui.Column().Style(dashboardCard).Children(func() {
		dashboardHeading("端口与进程", func() string {
			state := a.Ports.Get()
			if state.Error != "" {
				return "读取异常"
			}
			if state.Updated.IsZero() {
				return "等待读取"
			}
			return "TCP"
		})
		ui.Text(func() string { return fmt.Sprintf("%d 个监听端口", len(a.Ports.Get().Items)) }).Style(s.FontSize(18), s.FontWeight(s.Medium))
		ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.Gap(9)).Children(func() {
			ui.For(func() []core.Listener { items := a.Ports.Get().Items; return items[:min(2, len(items))] }, func(p core.Listener) string { return p.ID }, func(p core.Listener) { compactRow(fmt.Sprintf(":%d", p.Port), brief(p.Name, 22)) })
			ui.Text("常用端口优先 · 操作需确认").Style(muted, s.FontSize(11))
		})
		ui.Button("查看端口与进程").OnClick(func() { a.Page.Set("ports"); a.Query.Set("") })
	})
}

func (a *App) dockerCard() {
	ui.Column().Style(dashboardCard).Children(func() {
		dashboardHeading("Docker 状态", func() string {
			if a.Docker.Get().Running {
				return "已运行"
			}
			return "未运行"
		})
		ui.Text(func() string {
			state := a.Docker.Get()
			if state.Running {
				return fmt.Sprintf("%d 个容器", len(state.Containers))
			}
			return "容器工作台"
		}).Style(s.FontSize(25), s.FontWeight(s.Bold))
		ui.Text(func() string {
			state := a.Docker.Get()
			if state.Running {
				return "Docker " + state.Version
			}
			if state.Message != "" {
				return state.Message
			}
			return "正在检查本地服务"
		}).Style(muted, s.Grow(1))
		ui.Button("查看 Docker").OnClick(func() { a.Page.Set("docker"); a.Query.Set("") })
	})
}
