package desktop

import (
	"envhome/internal/core"
	"fmt"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"math"
	"slices"
	"strings"
	"time"
)

var energyColor = s.Hex("#f5c542")

func (a *App) energy() {
	ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Padding(12, pageInset, 24), s.Gap(18)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Gap(16)).Children(func() {
				ui.Column().Label("整机功率卡").Style(card, s.Grow(1), s.Basis(0), s.MinWidth(0), s.Height(320)).Children(func() {
					dashboardHeading("整机功率", "实时")
					ui.Text(func() string { return machinePower(a.Energy.Get()) }).Style(s.FontSize(42), s.FontWeight(s.Bold))
					ui.Text(func() string { return a.Energy.Get().Source }).Style(muted)
					a.timeRanges()
					a.energyGraph(90)
				})
				ui.Column().Label("耗电记录卡").Style(card, s.Grow(1), s.Basis(0), s.MinWidth(0), s.Height(320)).Children(func() {
					dashboardHeading("耗电记录", "持续采集")
					ui.Text(func() string {
						state := a.Energy.Get()
						total := 0.0
						for _, r := range state.History.Records {
							if r.Hour.In(state.At.Location()).Format("2006-01-02") == state.At.Format("2006-01-02") {
								total += r.WattHours
							}
						}
						return fmt.Sprintf("%.3f Wh", total)
					}).Style(s.FontSize(42), s.FontWeight(s.Bold))
					ui.Text("今日记录到的软件耗电").Style(muted)
					ui.Text("软件值来自 macOS 能耗估算计数；与整机功率是两种独立数据。").Style(muted, s.Width(s.Fill))
					ui.Box().Style(s.Grow(1))
					ui.Text("仅累计 Envhome 运行期间的数据，历史保留 7 天。").Style(muted, s.Width(s.Fill))
				})
			})
			ui.Column().Style(card, s.Width(s.Fill)).Children(func() {
				ui.Row().Style(s.Gap(8), s.Width(s.Fill), s.Align(s.Center)).Children(func() {
					ui.Text("软件耗电排行").Style(s.FontSize(20), s.FontWeight(s.Bold), s.Grow(1))
					for _, option := range []struct{ id, label string }{{"live", "实时功率"}, {"today", "今日耗电"}, {"week", "近 7 天"}} {
						ui.Button(option.label).Style(s.When(func() bool { return a.EnergyPeriod.Get() == option.id }, s.Background(energyColor.Alpha(.18)), s.TextColor(energyColor))).OnClick(func() { a.EnergyPeriod.Set(option.id) })
					}
				})
				ui.Text(func() string {
					state := a.Energy.Get()
					if state.At.IsZero() {
						return "正在读取软件能耗…"
					}
					return fmt.Sprintf("%d 个可读进程 · %d 个受权限限制 · 更新于 %s", state.Readable, state.Unreadable, state.At.Format("15:04:05"))
				}).Style(muted)
				rows := ui.NewMemoFunc(func() []core.EnergyApp {
					rows := core.EnergyRanking(a.Energy.Get(), a.EnergyPeriod.Get())
					filtered := slices.DeleteFunc(rows, func(item core.EnergyApp) bool { return !matches(a.Query.Get(), item.Name, item.ID) })
					return filtered[:min(5, len(filtered))]
				}, nil)
				ui.For(rows, func(item core.EnergyApp) string { return item.ID }, func(item core.EnergyApp) { a.energyRow(item, false) })
				ui.Show(func() bool { return len(rows.Get()) == 0 }, func() {
					ui.Text("暂无记录。保持 Envhome 运行后，这里会逐渐显示耗电排行。").Style(muted)
				})
				ui.Text("显示耗电最高的 5 个软件；搜索可查找其他软件。退出的软件保留历史。").Style(muted, s.FontSize(11))
			})
			ui.Show(func() bool { return a.Energy.Get().Error != "" || len(a.Energy.Get().Warnings) > 0 }, func() {
				ui.Text(func() string {
					state := a.Energy.Get()
					return strings.Join(append([]string{state.Error}, state.Warnings...), " · ")
				}).Style(muted)
			})
		})
	})
}
func softwarePower(value float64) string {
	if value >= 1 {
		return fmt.Sprintf("%.2f W", value)
	}
	if value >= .001 {
		return fmt.Sprintf("%.0f mW", value*1000)
	}
	if value > 0 {
		return "<1 mW"
	}
	return "0 mW"
}
func machinePower(state core.EnergyState) string {
	if state.Error != "" || !state.MachineAvailable {
		return "— W"
	}
	return fmt.Sprintf("%.1f W", state.MachineWatts)
}
func (a *App) timeRanges() {
	ui.Row().Style(s.Gap(4)).Children(func() {
		ui.Text("图表显示最近").Style(labelStyle, s.Padding(0, 6, 0, 0)).Tooltip("例如选择 5 分钟，图表就显示最近 5 分钟的变化")
		for _, option := range []struct{ id, label string }{{"1m", "1 分钟"}, {"5m", "5 分钟"}, {"15m", "15 分钟"}, {"1h", "1 小时"}} {
			ui.Button(option.label).Tooltip("查看最近 "+option.label+"的变化").Key("trend-"+option.id).Style(s.Radius(8), s.When(func() bool { return a.Range.Get() == option.id }, s.Background(s.Hex("#548fd8").Alpha(.18)), s.TextColor(s.Hex("#548fd8")))).OnClick(func() { a.Range.Set(option.id) })
		}
	})
}
func rangeDuration(value string) time.Duration {
	switch value {
	case "5m":
		return 5 * time.Minute
	case "15m":
		return 15 * time.Minute
	case "1h":
		return time.Hour
	}
	return time.Minute
}
func (a *App) energyGraph(height float32) {
	var graph ui.Element
	ui.Box().Ref(&graph).Style(s.Width(s.Fill), s.Height(height), s.Radius(12), s.Background(energyColor.Alpha(.06))).Draw(func(p *ui.Painter, r ui.Rect) {
		state := a.Energy.Peek()
		points := state.Points
		duration := rangeDuration(a.Range.Peek())
		from := state.At.Add(-duration)
		maxValue := 5.0
		for _, point := range points {
			if point.Available && point.At.After(from) {
				maxValue = math.Max(maxValue, point.Watts)
			}
		}
		values := make([]float64, 48)
		available := make([]bool, 48)
		for _, point := range points {
			if point.At.Before(from) || !point.Available {
				continue
			}
			col := min(47, max(0, int(point.At.Sub(from).Seconds()/duration.Seconds()*47)))
			values[col] = point.Watts
			available[col] = true
		}
		drawDotGraph(p, r, values, available, maxValue, energyColor)
	})
	ui.Effect(func() { a.Energy.Get(); a.Range.Get(); graph.Repaint() })
}
func drawDotGraph(p *ui.Painter, r ui.Rect, values []float64, available []bool, ceiling float64, color s.Color) {
	if ceiling <= 0 {
		return
	}
	columns := len(values)
	if columns == 0 {
		return
	}
	rows := 6
	dx := (r.W - 20) / float32(columns)
	dy := (r.H - 16) / float32(rows)
	radius := max(float32(1.2), min(float32(2.7), dx*.31))
	for col, value := range values {
		level := int(math.Ceil(max(0, min(1, value/ceiling)) * float64(rows)))
		for row := 0; row < rows; row++ {
			c := color.Alpha(.1)
			if available[col] && row < level {
				c = color
			}
			p.FillPath((&ui.Path{}).Circle(r.X+10+float32(col)*dx, r.Y+r.H-8-float32(row)*dy, radius), c)
		}
	}
}
func (a *App) energyRow(item core.EnergyApp, compact bool) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(6), s.Padding(8, 0)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Align(s.Center)).Children(func() {
			a.softwareIcon(item.ID, item.Name, 22)
			ui.Text(brief(item.Name, 32)).Style(s.Grow(1), s.FontSize(13), s.FontWeight(s.Medium))
			ui.Text(func() string {
				if compact || a.EnergyPeriod.Get() == "live" {
					if !item.Available || !a.Energy.Get().Ready || a.Energy.Get().Error != "" {
						return "— W"
					}
					return softwarePower(item.Watts)
				}
				return fmt.Sprintf("%.3f Wh", item.WattHours)
			}).Style(muted)
		})
		ui.Box().Style(s.Width(s.Fill), s.Height(5), s.Radius(3), s.Background(energyColor.Alpha(.13))).Children(func() {
			ui.Box().Style(s.Height(5), s.Radius(3), s.Background(energyColor), s.Width(func() s.Length {
				rows := core.EnergyRanking(a.Energy.Get(), "live")
				if !compact {
					rows = core.EnergyRanking(a.Energy.Get(), a.EnergyPeriod.Get())
				}
				largest := 0.0
				value := item.Watts
				if !compact && a.EnergyPeriod.Get() != "live" {
					value = item.WattHours
				}
				for _, row := range rows {
					v := row.Watts
					if !compact && a.EnergyPeriod.Get() != "live" {
						v = row.WattHours
					}
					largest = max(largest, v)
				}
				if largest == 0 {
					return s.Percent(0)
				}
				return s.Percent(float32(value / largest * 100))
			}))
		})
		if !compact {
			ui.Text(item.ID).Style(muted, s.FontSize(10), s.NoWrap(true))
		}
	})
}
func (a *App) energyCard() {
	period := ui.NewSignal("today")
	today := ui.NewMemoFunc(func() []core.EnergyApp { return core.EnergyRanking(a.Energy.Get(), "today") }, nil)
	rows := ui.NewMemoFunc(func() []core.EnergyApp {
		items := today.Get()
		if period.Get() == "live" {
			state := a.Energy.Get()
			if !state.Ready || state.Error != "" {
				return nil
			}
			items = core.EnergyRanking(state, "live")
			items = slices.DeleteFunc(items, func(item core.EnergyApp) bool { return !item.Available })
		}
		return items[:min(3, len(items))]
	}, nil)
	openRanking := func(query string) { a.EnergyPeriod.Set(period.Peek()); a.Query.Set(query); a.Page.Set("energy") }
	ui.Column().Label("总览耗电卡片").Style(dashboardCard, s.Width(s.Fill)).Children(func() {
		dashboardHeading("软件耗电", "今日记录")
		ui.Text(func() string {
			if a.Energy.Get().At.IsZero() && len(today.Get()) == 0 {
				return "— Wh"
			}
			total := 0.0
			for _, item := range today.Get() {
				total += item.WattHours
			}
			return fmt.Sprintf("%.3f Wh", total)
		}).Label("总览今日软件耗电").Style(s.FontSize(30), s.FontWeight(s.Bold))
		ui.Text(func() string { return fmt.Sprintf("今日累计 · %d 个软件", len(today.Get())) }).Style(muted, s.FontSize(11))
		ui.Column().Label("总览整机功率摘要").Style(s.Width(s.Fill), s.Padding(10), s.Gap(4), s.Radius(10), s.Background(energyColor.Alpha(.06))).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Text("整机功率").Style(muted, s.FontSize(11), s.Grow(1))
				ui.Text(func() string { return machinePower(a.Energy.Get()) }).Tooltip(func() string { return a.Energy.Get().Source }).Style(s.FontSize(15), s.FontWeight(s.Medium))
			})
			ui.Show(func() bool { state := a.Energy.Get(); return state.MachineAvailable && state.Error == "" }, func() { a.energyGraph(36) })
		})
		ui.Column().Label("总览软件耗电排行").Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(4)).Children(func() {
				ui.Text("软件排行").Style(muted, s.FontSize(11), s.FontWeight(s.Medium), s.Grow(1))
				for _, option := range []struct{ id, label string }{{"today", "今日"}, {"live", "实时"}} {
					ui.Button(option.label).Label("总览耗电"+option.label).Style(menuFlatButton, s.Height(25), s.Padding(0, 8), s.Radius(6), s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.When(func() bool { return period.Get() == option.id }, s.Background(energyColor.Alpha(.15)), s.TextColor(s.Palette.Text))).OnClick(func() { period.Set(option.id) })
				}
			})
			ui.For(rows, func(item core.EnergyApp) string { return item.ID }, func(item core.EnergyApp) {
				ui.Button("").Label("总览耗电软件 "+item.Name).Tooltip(item.Name).Style(menuFlatButton, s.Width(s.Fill), s.Height(50), s.Padding(6, 0), s.Radius(6)).Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
						a.softwareIcon(item.ID, item.Name, 24)
						ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(7)).Children(func() {
							ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
								ui.Text(item.Name).Style(s.Grow(1), s.MinWidth(0), s.FontSize(12), s.NoWrap(true), s.MaxLines(1))
								ui.Text(func() string {
									if period.Get() == "live" {
										return softwarePower(item.Watts)
									}
									return fmt.Sprintf("%.3f Wh", item.WattHours)
								}).Style(s.FontSize(11), s.NoShrink(true))
							})
							ui.Box().Style(s.Width(s.Fill), s.Height(4), s.Radius(2), s.Overflow(s.Clip), s.Background(energyColor.Alpha(.12))).Children(func() {
								ui.Box().Style(s.Height(4), s.Radius(2), s.Background(energyColor), s.Width(func() s.Length {
									peak, value := 0.0, item.WattHours
									for _, row := range rows.Get() {
										v := row.WattHours
										if period.Get() == "live" {
											v = row.Watts
											value = item.Watts
										}
										peak = max(peak, v)
									}
									if peak == 0 {
										return s.Percent(0)
									}
									return s.Percent(float32(value / peak * 100))
								}))
							})
						})
					})
				}).OnClick(func() { openRanking(item.Name) })
			})
			ui.Show(func() bool { return len(rows.Get()) == 0 }, func() {
				ui.Text(func() string {
					if period.Get() == "live" {
						if a.Energy.Get().Error != "" {
							return "实时功率暂不可读"
						}
						if !a.Energy.Get().Ready {
							return "正在计算软件功率"
						}
						return "暂无可读取的软件"
					}
					return "暂无今日耗电记录"
				}).Style(muted, s.FontSize(12), s.Padding(24, 0))
			})
		})
		ui.Box().Style(s.Grow(1), s.MinHeight(0))
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.Padding(8, 0, 0), s.BorderWidth(1, 0, 0, 0), s.BorderColor(s.Palette.Border)).Children(func() {
			ui.Text(func() string {
				state := a.Energy.Get()
				if state.Error != "" {
					if len(today.Get()) > 0 {
						return "读取异常 · 保留记录"
					}
					return "读取异常"
				}
				if state.At.IsZero() {
					return "正在读取"
				}
				return "记录中 · " + state.At.Format("15:04")
			}).Label("总览耗电记录状态").Tooltip(func() string { return a.Energy.Get().Error }).Style(muted, s.FontSize(10), s.Grow(1), s.MinWidth(0), s.NoWrap(true))
			ui.Button("完整排行").Label("查看耗电排行与历史").Style(menuFlatButton, s.Height(28), s.Padding(0, 6), s.Radius(6), s.FontSize(11), s.TextColor(s.Palette.Text), s.NoShrink(true)).OnClick(func() { openRanking("") })
		})
	})
}
