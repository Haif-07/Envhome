package desktop

import (
	"fmt"
	"net"
	"slices"
	"strings"

	"envhome/internal/core"
	"envhome/internal/systemprobe"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func primarySystemAddress(addresses []systemprobe.NetworkAddress) systemprobe.NetworkAddress {
	for _, address := range addresses {
		ip := net.ParseIP(address.Address)
		if ip != nil && ip.To4() != nil && strings.HasPrefix(address.Interface, "en") {
			return address
		}
	}
	for _, address := range addresses {
		ip := net.ParseIP(address.Address)
		if ip != nil && ip.To4() != nil && !strings.HasPrefix(address.Interface, "utun") {
			return address
		}
	}
	if len(addresses) > 0 {
		return addresses[0]
	}
	return systemprobe.NetworkAddress{Address: "暂无网络地址"}
}

func (a *App) systemNetworkInfo() {
	expanded := ui.NewSignal(false)
	ui.Column().Style(s.Width(s.Fill), s.Gap(8), s.Padding(12, 0, 0), s.BorderWidth(1, 0, 0), s.BorderColor(s.Palette.Border)).Children(func() {
		ui.Box().Style(s.Width(s.Fill), s.Columns(s.Repeat(3, s.Fr(1))), s.Gap(12)).Children(func() {
			ui.Column().Style(s.Gap(6), s.MinWidth(0)).Children(func() {
				ui.Text("本机 IP").Style(labelStyle)
				ui.Text(func() string { return primarySystemAddress(a.System.Get().Reading.Addresses).Address }).Selectable().Style(s.FontSize(13), s.FontWeight(s.Medium), s.Width(s.Fill), s.NoWrap(true)).Tooltip(func() string { return systemAddresses(a.System.Get().Reading.Addresses) })
				ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
					ui.Text(func() string { return primarySystemAddress(a.System.Get().Reading.Addresses).Interface }).Style(muted, s.FontSize(11))
					ui.Show(func() bool { return len(a.System.Get().Reading.Addresses) > 1 }, func() {
						ui.Button(func() string {
							if expanded.Get() {
								return "收起其他地址"
							}
							return fmt.Sprintf("其他地址 · %d", len(a.System.Get().Reading.Addresses)-1)
						}).Key("system-network-details").Style(developerButton, s.Height(22), s.FontSize(10)).OnClick(func() { expanded.Set(!expanded.Peek()) })
					})
				})
			})
			a.systemInfo("DNS", func() string {
				v := a.System.Get().Reading.DNSServers
				if len(v) == 0 {
					return "暂无 DNS 信息"
				}
				return strings.Join(v, " · ")
			})
			a.systemInfo("运行时间", func() string { return uptimeLabel(a.System.Get().Reading.UptimeSeconds) })
		})
		ui.Show(expanded, func() {
			addresses := ui.NewMemoFunc(func() []systemprobe.NetworkAddress { return a.System.Get().Reading.Addresses }, slices.Equal)
			ui.Column().Label("全部网络地址").Style(s.Width(s.Fill), s.Gap(6), s.Padding(10), s.Radius(8), s.Background(s.Palette.TextMuted.Alpha(.05))).Children(func() {
				ui.For(addresses, func(v systemprobe.NetworkAddress) string { return v.Interface + ":" + v.Address }, func(v systemprobe.NetworkAddress) {
					ui.Row().Style(s.Width(s.Fill), s.Gap(12), s.Align(s.Center)).Children(func() {
						ui.Text(v.Interface).Style(muted, s.FontSize(11), s.Width(90))
						ui.Text(v.Address).Selectable().Style(s.FontSize(12), s.Grow(1), s.MinWidth(0), s.NoWrap(true)).Tooltip(v.Address)
					})
				})
			})
		})
	})
}

func systemAddresses(addresses []systemprobe.NetworkAddress) string {
	if len(addresses) == 0 {
		return "暂无网络地址"
	}
	values := make([]string, 0, len(addresses))
	for _, a := range addresses {
		label := a.Interface
		if strings.HasPrefix(label, "utun") {
			label = "VPN · " + label
		}
		values = append(values, a.Address+"（"+label+"）")
	}
	return strings.Join(values, "\n")
}

func uptimeLabel(seconds float64) string {
	if seconds <= 0 {
		return "—"
	}
	minutes := int(seconds) / 60
	days, hours := minutes/1440, minutes/60%24
	if days > 0 {
		return fmt.Sprintf("%d 天 %d 小时 %d 分钟", days, hours, minutes%60)
	}
	if hours > 0 {
		return fmt.Sprintf("%d 小时 %d 分钟", hours, minutes%60)
	}
	if minutes > 0 {
		return fmt.Sprintf("%d 分钟", minutes)
	}
	return "不足 1 分钟"
}

func (a *App) systemInfo(title string, value func() string) {
	ui.Column().Style(s.Gap(6), s.MinWidth(0)).Children(func() {
		ui.Text(title).Style(labelStyle).Tooltip(func() string {
			if title == "运行时间" {
				return "从本机上次开机开始累计"
			}
			if title == "DNS" {
				return "当前网络和 VPN 配置中的 DNS 服务器"
			}
			return "当前活动网络接口的本机地址"
		})
		ui.Text(value).Selectable().Style(s.FontSize(12), s.Width(s.Fill), s.NoWrap(true)).Tooltip(value)
	})
}

func (a *App) systemPage() {
	ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
		ui.Column().Style(s.Padding(12, pageInset, 24), s.Width(s.Fill), s.Gap(16)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Gap(12), s.Align(s.Center)).Children(func() {
				ui.Text("只展示设置中开启的指标").Style(muted, s.Grow(1))
				ui.Button("调整系统指标").Key("system-customize").Style(developerButton).OnClick(func() { a.Page.Set("settings") })
			})
			ui.Show(func() bool {
				for _, kind := range []string{"cpu", "memory", "disk", "network", "battery"} {
					if a.systemMetricEnabled(kind) {
						return true
					}
				}
				return false
			}, a.timeRanges)
			metrics := ui.NewMemoFunc(func() []string {
				var out []string
				for _, kind := range []string{"cpu", "memory", "disk", "network", "battery", "thermal"} {
					if a.systemMetricEnabled(kind) {
						out = append(out, kind)
					}
				}
				return out
			}, slices.Equal)
			ui.Box().Style(s.Width(s.Fill), s.Gap(16), s.Columns(func() s.TrackList { return s.Repeat(max(1, min(2, len(metrics.Get()))), s.Fr(1)) })).Children(func() {
				ui.For(metrics, func(kind string) string { return kind }, func(kind string) { a.systemMetricCard(kind, false) })
			})
			ui.Show(func() bool { return a.systemMetricEnabled("info") }, func() {
				ui.Column().Label("网络与运行时间系统指标").Style(card, s.Width(s.Fill)).Children(func() {
					ui.Text("网络与运行时间").Style(s.FontSize(16), s.FontWeight(s.Bold))
					a.systemNetworkInfo()
				})
			})
			ui.Show(func() bool { return a.systemMetricEnabled("processes") }, a.systemProcessCard)
			ui.Show(func() bool { return a.systemMetricEnabled("developer-disk") }, a.developerDiskCard)
			ui.Show(func() bool { return len(a.SystemMetrics.Get()) == 0 }, func() { ui.Text("系统指标已全部关闭，可在设置中选择需要的内容。").Style(muted) })
		})
	})
}

func (a *App) systemProcessCard() {
	ui.Column().Label("进程占用排行").Style(card, s.Width(s.Fill), s.Gap(12)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
			ui.Text("进程占用排行").Style(s.FontSize(16), s.FontWeight(s.Bold), s.Grow(1))
			for _, option := range []struct{ id, label string }{{"cpu", "CPU 占用"}, {"memory", "内存占用"}} {
				color := s.Hex("#548fd8")
				if option.id == "memory" {
					color = s.Hex("#8b78cb")
				}
				ui.Button(option.label).Key("process-sort-"+option.id).Style(s.Radius(8), s.When(func() bool { return a.ProcessMetric.Get() == option.id }, s.Background(color.Alpha(.16)), s.TextColor(color))).OnClick(func() { a.ProcessMetric.Set(option.id) })
			}
		})
		ui.Text("占用最高的 5 个进程").Style(muted, s.FontSize(11))
		rows := ui.NewMemoFunc(func() []core.ProcessUsage {
			return core.ProcessRanking(a.SystemProcesses.Get(), a.ProcessMetric.Get(), 5)
		}, nil)
		ui.Dynamic(func() {
			items, metric := rows.Get(), a.ProcessMetric.Get()
			maxValue := float64(0)
			for _, p := range items {
				maxValue = max(maxValue, processRankValue(p, metric))
			}
			ui.Column().Label("进程资源排行列表").Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
				for i, p := range items {
					color := s.Hex("#548fd8")
					if metric == "memory" {
						color = s.Hex("#8b78cb")
					}
					ui.Row().Label(fmt.Sprintf("排行 %d · %s", i+1, p.Name)).Style(s.Width(s.Fill), s.Gap(10), s.Padding(8, 0), s.Align(s.Center)).Children(func() {
						ui.Text(fmt.Sprint(i+1)).Style(s.Width(16), s.FontSize(12), s.TextColor(color), s.FontWeight(s.Bold))
						path := p.AppPath
						if path == "" {
							path = p.Path
						}
						name := p.AppName
						if name == "" {
							name = p.Name
						}
						a.softwareIcon(path, name, 26)
						ui.Text(p.Name).Style(s.Grow(1), s.MinWidth(0), s.FontSize(13), s.FontWeight(s.Medium), s.NoWrap(true)).Tooltip(p.Name)
						ui.Box().Style(s.Width(120), s.Height(5), s.Radius(3), s.Background(color.Alpha(.12))).Children(func() {
							width := float32(0)
							if maxValue > 0 {
								width = float32(processRankValue(p, metric)/maxValue) * 120
							}
							ui.Box().Style(s.Width(width), s.Height(5), s.Radius(3), s.Background(color))
						})
						value := "—"
						if metric == "memory" {
							value = formatBytes(float64(p.Memory))
						} else if p.CPUReady {
							value = fmt.Sprintf("%.1f%%", p.CPUPercent)
						}
						ui.Text(value).Style(s.Width(80), s.FontSize(13), s.TextColor(color), s.FontWeight(s.Medium))
					})
				}
			})
		})
		ui.Text(func() string {
			v := a.SystemProcesses.Get()
			if v.Error != "" {
				return v.Error
			}
			if v.At.IsZero() {
				return "正在读取进程信息…"
			}
			if v.Unreadable > 0 {
				return "部分系统进程受权限限制"
			}
			return ""
		}).Style(muted, s.FontSize(11))
	})
}

func processRankValue(p core.ProcessUsage, metric string) float64 {
	if metric == "memory" {
		return float64(p.Memory)
	}
	if p.CPUReady {
		return p.CPUPercent
	}
	return 0
}

func diskItemSize(item core.DeveloperDiskItem) string {
	if item.Partial {
		if item.Bytes == 0 {
			return "未完成"
		}
		return "至少 " + formatBytes(float64(item.Bytes))
	}
	return formatBytes(float64(item.Bytes))
}

func (a *App) developerDiskCard() {
	expanded := ui.NewSignal(false)
	ui.Watch(a.DiskCategory.Get, func(_, _ string) { expanded.Set(false) })
	ui.Column().Label("开发文件磁盘占用").Style(card, s.Width(s.Fill), s.Gap(12)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Text("开发文件磁盘占用").Style(s.FontSize(16), s.FontWeight(s.Bold), s.Grow(1))
			ui.Text(func() string {
				v := a.DeveloperDisk.Get()
				if v.Loading {
					return "后台扫描中…"
				}
				if v.At.IsZero() {
					return "等待扫描"
				}
				return "更新于 " + v.At.Format("15:04")
			}).Style(muted, s.FontSize(11))
		})
		ui.Text("构建缓存、下载的开发包、SDK 和项目构建产物。点击分类查看占用最多的目录。").Style(muted, s.FontSize(11), s.Width(s.Fill))
		ui.Box().Style(s.Width(s.Fill), s.Columns(s.Repeat(4, s.Fr(1))), s.Gap(8)).Children(func() {
			for _, category := range []string{"构建缓存", "依赖与下载包", "SDK 与工具包", "项目构建与依赖"} {
				color := diskCategoryColor(category)
				ui.Button("").Label("查看"+category+"磁盘占用").Key("disk-category:"+category).Style(s.Width(s.Fill), s.Padding(10), s.Height(62), s.Radius(9), s.Background(color.Alpha(.07)), s.TextColor(color), s.BorderWidth(1), s.BorderColor(color.Alpha(.16)), s.When(func() bool { return a.DiskCategory.Get() == category }, s.Background(color.Alpha(.16)), s.BorderColor(color.Alpha(.5)))).OnClick(func() { a.DiskCategory.Set(category) }).Children(func() {
					ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
						ui.Text(category).Style(s.FontSize(11), s.TextColor(color), s.NoWrap(true))
						ui.Text(func() string { return developerDiskTotal(a.DeveloperDisk.Get(), category) }).Style(s.FontSize(16), s.FontWeight(s.Bold), s.TextColor(color), s.NoWrap(true))
					})
				})
			}
		})
		ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Align(s.Center)).Children(func() {
			ui.Text(func() string { return "已统计 " + developerDiskTotal(a.DeveloperDisk.Get(), "全部") }).Style(s.FontWeight(s.Medium), s.Grow(1))
			ui.Button("全部目录").Key("disk-all-categories").Style(developerButton, s.When(func() bool { return a.DiskCategory.Get() == "全部" }, s.TextColor(s.Palette.Accent))).OnClick(func() { a.DiskCategory.Set("全部") })
		})
		rows := ui.NewMemoFunc(func() []core.DeveloperDiskItem {
			var out []core.DeveloperDiskItem
			category := a.DiskCategory.Get()
			for _, item := range a.DeveloperDisk.Get().Items {
				if category == "全部" || item.Category == category {
					out = append(out, item)
				}
			}
			return out
		}, nil)
		ui.Dynamic(func() {
			items := rows.Get()
			if !expanded.Get() {
				items = items[:min(5, len(items))]
			}
			maxBytes := uint64(0)
			for _, item := range items {
				maxBytes = max(maxBytes, item.Bytes)
			}
			ui.Column().Label("开发目录占用列表").Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
				for _, item := range items {
					color := diskCategoryColor(item.Category)
					ui.Row().Label(item.Name).Style(s.Width(s.Fill), s.Gap(10), s.Padding(9, 0), s.Align(s.Center), s.BorderWidth(0, 0, 1), s.BorderColor(s.Palette.Border.Alpha(.6))).Children(func() {
						ui.Box().Style(s.Width(28), s.Height(28), s.Radius(7), s.Background(color.Alpha(.1)), s.Align(s.Center), s.Justify(s.Center)).Children(func() { ui.Icon(panelIcon("projects")).Style(s.Width(16), s.Height(16), s.TextColor(color)) })
						ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(3)).Children(func() {
							ui.Text(item.Name).Style(s.FontSize(13), s.FontWeight(s.Medium), s.NoWrap(true)).Tooltip(item.Path)
							ui.Text(item.Category).Style(muted, s.FontSize(10))
							if item.Partial {
								ui.Text(item.Note).Style(s.FontSize(10), s.TextColor(s.Hex("#b88e56")))
							}
						})
						ui.Box().Style(s.Width(100), s.Height(5), s.Radius(3), s.Background(color.Alpha(.12))).Children(func() {
							width := float32(0)
							if maxBytes > 0 {
								width = float32(float64(item.Bytes)/float64(maxBytes)) * 100
							}
							ui.Box().Style(s.Width(width), s.Height(5), s.Radius(3), s.Background(color))
						})
						ui.Text(diskItemSize(item)).Style(s.Width(105), s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(color))
						ui.Button("Finder").Label("在 Finder 中显示 " + item.Name).Style(developerButton).OnClick(func() { a.revealDeveloperDirectory(item.Path) })
					})
				}
			})
		})
		ui.Show(func() bool { return len(rows.Get()) > 5 }, func() {
			ui.Button(func() string {
				if expanded.Get() {
					return "收起，显示前 5 项"
				}
				return fmt.Sprintf("查看全部 %d 项", len(rows.Get()))
			}).Key("disk-expand-list").Style(developerButton).OnClick(func() { expanded.Set(!expanded.Peek()) })
		})
		ui.Show(func() bool { return !a.DeveloperDisk.Get().Loading && len(rows.Get()) == 0 }, func() {
			ui.Text("未发现对应的开发目录。项目构建占用使用「本地项目」中选定的扫描目录。").Style(muted, s.FontSize(11))
		})
		ui.Show(func() bool { return len(a.DeveloperDisk.Get().Warnings) > 0 }, func() {
			ui.Text(func() string { return strings.Join(a.DeveloperDisk.Get().Warnings, " · ") }).Style(muted, s.FontSize(11))
		})
		ui.Text("“至少”表示目录尚未完整扫描。按文件分配大小统计，克隆文件可能共享空间。").Style(muted, s.FontSize(10))
	})
}

func developerDiskTotal(state core.DeveloperDiskState, category string) string {
	if state.At.IsZero() {
		return "—"
	}
	var total uint64
	partial := false
	for _, item := range state.Items {
		if category == "全部" || item.Category == category {
			total += item.Bytes
			partial = partial || item.Partial
		}
	}
	value := formatBytes(float64(total))
	if partial {
		return "至少 " + value
	}
	return value
}

func (a *App) revealDeveloperDirectory(path string) {
	if !a.Live {
		return
	}
	c := ui.Current()
	ctx := a.panelCtx
	go func() {
		_, err := core.Run(ctx, "/usr/bin/open", "-R", path)
		c.Post(func() {
			if ctx.Err() == nil && err != nil {
				a.Error.Set("无法在 Finder 中显示此目录")
			}
		})
	}()
}

func diskCategoryColor(category string) s.Color {
	switch category {
	case "构建缓存":
		return s.Hex("#8874cc")
	case "依赖与下载包":
		return s.Hex("#398bd3")
	case "SDK 与工具包":
		return s.Hex("#469b81")
	default:
		return s.Hex("#ce9050")
	}
}
