package desktop

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var systemWidgetNames = map[string]string{
	"cpu": "CPU", "memory": "内存", "disk": "磁盘占用", "network": "网速",
	"battery": "电池", "thermal": "发热状态", "info": "网络与运行时间",
	"processes": "进程排行", "developer-disk": "开发文件磁盘占用",
}

func dashboardName(id string) string {
	if kind, ok := strings.CutPrefix(id, "system-"); ok {
		return systemWidgetNames[kind]
	}
	return pageNames[id]
}

func systemWidgetColor(kind string) s.Color {
	switch kind {
	case "memory":
		return s.Hex("#8b78cb")
	case "disk", "battery":
		return s.Hex("#379e86")
	case "thermal":
		return s.Hex("#dc9a44")
	}
	return s.Hex("#548fd8")
}

func (a *App) systemOverviewMetric(kind string) {
	a.systemMetricCard(kind, true)
}

func (a *App) systemMetricCard(kind string, overview bool) {
	color := systemWidgetColor(kind)
	label, key := systemWidgetNames[kind]+"系统指标", "system-metric-"+kind
	if overview {
		label, key = systemWidgetNames[kind]+"总览模块", "overview-system-"+kind
	}
	ui.Column().Label(label).Key(key).Style(dashboardCard, s.Width(s.Fill), s.BorderColor(color.Alpha(.25))).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.Icon(panelIcon("system")).Style(s.Width(20), s.Height(20), s.TextColor(color))
			ui.Text(systemWidgetNames[kind]).Style(s.FontSize(15), s.FontWeight(s.Bold), s.TextColor(color), s.Grow(1))
			ui.Text(func() string {
				v := a.System.Get()
				if v.Error != "" {
					return "读取异常"
				}
				if v.At.IsZero() {
					return "正在读取"
				}
				return "实时"
			}).Style(muted, s.FontSize(10))
		})
		ui.Text(func() string { return systemMetricValue(kind, a.System.Get()) }).Style(s.FontSize(32), s.FontWeight(s.Bold))
		ui.Text(func() string { return systemMetricDetail(kind, a.System.Get()) }).Style(muted, s.FontSize(11))
		if kind == "thermal" {
			ui.Text("当前不显示摄氏度读数").Style(muted, s.FontSize(11), s.Grow(1))
		} else {
			a.sparkline(kind, color)
		}
		ui.Text(func() string {
			v := a.System.Get()
			if v.Error != "" && !v.At.IsZero() {
				return v.Error + "；保留 " + v.At.Format("15:04:05") + " 的数据。"
			}
			return v.Error
		}).Style(muted, s.FontSize(11))
		if overview {
			ui.Button("查看系统状态").Label("查看" + systemWidgetNames[kind] + "详情").Style(developerButton).OnClick(func() { a.Page.Set("system"); a.Query.Set("") })
		}
	})
}

func (a *App) systemOverviewInfo() {
	ui.Column().Label("网络与运行时间总览模块").Key("overview-system-info").Style(dashboardCard).Children(func() {
		ui.Text("网络与运行时间").Style(s.FontSize(15), s.FontWeight(s.Bold), s.TextColor(systemWidgetColor("info")))
		for _, title := range []string{"本机 IP", "DNS", "运行时间"} {
			ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
				ui.Text(title).Style(labelStyle)
				value := func() string {
					reading := a.System.Get().Reading
					switch title {
					case "本机 IP":
						return primarySystemAddress(reading.Addresses).Address
					case "DNS":
						if len(reading.DNSServers) > 0 {
							return strings.Join(reading.DNSServers, " · ")
						}
						return "暂无 DNS 信息"
					default:
						return uptimeLabel(reading.UptimeSeconds)
					}
				}
				ui.Text(value).Style(s.FontSize(12), s.Width(s.Fill), s.NoWrap(true)).Tooltip(value)
			})
		}
		ui.Button("查看系统状态").Label("查看网络与运行时间详情").Style(developerButton).OnClick(func() { a.Page.Set("system"); a.Query.Set("") })
	})
}
