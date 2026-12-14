package desktop

import (
	"context"
	"envhome/internal/core"
	"envhome/internal/systemprobe"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"strings"
	"sync"
	"time"
)

const (
	clashSampleInterval  = 5 * time.Second
	clashDisplayInterval = time.Minute
	clashRetryInterval   = time.Minute
)

func clashShouldPublish(now, last time.Time, state, previous core.ClashState, force bool) bool {
	return force || last.IsZero() || now.Sub(last) >= clashDisplayInterval || state.Connected != previous.Connected || state.Message != previous.Message
}

type clashRequest struct {
	controller, token string
	save              bool
}
type clashMonitor struct {
	Clash                                   *ui.Signal[core.ClashState]
	ClashController, ClashDraft, ClashToken *ui.Signal[string]
	ClashSavedToken                         *ui.Signal[string]
	ClashConfigured                         *ui.Signal[bool]
	ClashGroup                              *ui.Signal[string]
	clashWake                               chan struct{}
	clashRequests                           chan clashRequest
	clashMu                                 sync.Mutex
	clashHistory                            core.ClashProxyHistory
	clashInitialized                        bool
	clashSaveMu                             sync.Mutex
	clashVersion, clashSaved                uint64
}

func (a *App) initClash(p core.PanelPreferences) {
	a.clashMonitor = clashMonitor{Clash: ui.NewSignalFunc(core.ClashState{Controller: p.ClashController, Message: "尚未连接"}, nil), ClashController: ui.NewSignal(p.ClashController), ClashDraft: ui.NewSignal(p.ClashController), ClashGroup: ui.NewSignal("app"), ClashToken: ui.NewSignal(p.ClashSecret), ClashSavedToken: ui.NewSignal(p.ClashSecret), ClashConfigured: ui.NewSignal(p.ClashConfigured), clashWake: make(chan struct{}, 1), clashRequests: make(chan clashRequest, 1)}
}
func (a *App) startClash(c *ui.Context) {
	ctx := a.panelCtx
	initialController := a.ClashController.Peek()
	initialToken, configured := a.ClashSavedToken.Peek(), a.ClashConfigured.Peek()
	go func() {
		history, loadErr := a.Store.LoadClashProxyHistory()
		acc := core.NewClashProxyAccumulator(history)
		a.clashMu.Lock()
		a.clashHistory, a.clashInitialized = history, true
		a.clashMu.Unlock()
		processes := core.NewClashProcessResolver()
		controller := initialController
		token := initialToken
		loaded := false
		secrets, secretErr := systemprobe.NewSecrets()
		timer := time.NewTimer(0)
		defer timer.Stop()
		saved := time.Now()
		var published time.Time
		var previous core.ClashState
		var previousSession context.Context
		for {
			var req clashRequest
			manual := false
			select {
			case <-ctx.Done():
				a.FlushClash()
				return
			case req = <-a.clashRequests:
			case <-a.clashWake:
				manual = true
			case <-timer.C:
			}
			moduleCtx := a.moduleContext("clash")
			if moduleCtx == nil {
				acc.Reset()
				a.FlushClash()
				stopTimer(timer)
				continue
			}
			if moduleCtx != previousSession {
				acc.Reset()
				previousSession = moduleCtx
			}
			if !loaded {
				if !configured && token == "" && !req.save && secretErr == nil {
					readCtx, cancel := context.WithTimeout(moduleCtx, 5*time.Second)
					token, _ = secrets.Load(readCtx, "dev.envhome.clash", controller)
					cancel()
					if moduleCtx.Err() != nil {
						continue
					}
					if token != "" {
						migrated := token
						c.Post(func() {
							if ctx.Err() == nil && !a.ClashConfigured.Peek() {
								a.ClashSavedToken.Set(migrated)
								a.ClashToken.Set(migrated)
								a.ClashConfigured.Set(true)
								a.savePreferences(c)
							}
						})
					}
				}
				loaded = true
			}
			endpoint, candidate := controller, token
			if req.save {
				endpoint, candidate = req.controller, req.token
				controller, token = endpoint, candidate
				acc.Reset()
			}
			readCtx, cancel := context.WithTimeout(moduleCtx, 5*time.Second)
			totals, err := (&core.ClashClient{Controller: endpoint, Token: candidate, Processes: processes}).ReadProxy(readCtx)
			cancel()
			if moduleCtx.Err() != nil {
				acc.Reset()
				resetTimer(timer, clashSampleInterval)
				continue
			}
			state := core.ClashState{Controller: controller, ProxyHistory: acc.History()}
			if err != nil {
				state.Message = err.Error()
				acc.Reset()
			} else {
				if err == nil {
					state = acc.Add(time.Now(), endpoint, totals)
					if loadErr != nil {
						state.Message += " · 旧记录读取失败"
					}
					a.clashMu.Lock()
					a.clashHistory = state.ProxyHistory
					a.clashInitialized = true
					a.clashVersion = acc.Revision()
					a.clashMu.Unlock()
					if time.Since(saved) >= historySaveInterval {
						if e := a.FlushClash(); e != nil {
							state.Message += " · 历史保存失败"
						}
						saved = time.Now()
					}
				}
			}
			success := req.save && err == nil
			now := time.Now()
			if clashShouldPublish(now, published, state, previous, manual || req.save) {
				published, previous = now, state
				c.Post(func() {
					if ctx.Err() != nil || moduleCtx.Err() != nil {
						return
					}
					a.Clash.Set(state)
					if success {
						a.ClashController.Set(endpoint)
					}
				})
			}
			interval := clashSampleInterval
			if err != nil {
				interval = clashRetryInterval
			}
			resetTimer(timer, interval)
		}
	}()
}
func (a *App) FlushClash() error {
	a.clashSaveMu.Lock()
	defer a.clashSaveMu.Unlock()
	a.clashMu.Lock()
	if !a.clashInitialized || a.clashVersion == a.clashSaved {
		a.clashMu.Unlock()
		return nil
	}
	history, version := a.clashHistory, a.clashVersion
	a.clashMu.Unlock()
	if err := a.Store.SaveClashProxyHistory(history); err != nil {
		return err
	}
	a.clashMu.Lock()
	a.clashSaved = version
	a.clashMu.Unlock()
	return nil
}
func (a *App) connectClash() {
	endpoint, err := core.ValidateClashController(a.ClashDraft.Peek())
	if err != nil {
		a.Error.Set(err.Error())
		return
	}
	if !a.Live {
		return
	}
	state := a.Clash.Peek()
	if state.Loading {
		return
	}
	state.Loading = true
	state.Message = "正在连接…"
	a.Clash.Set(state)
	select {
	case a.clashRequests <- clashRequest{endpoint, strings.TrimSpace(a.ClashToken.Peek()), true}:
		a.ClashController.Set(endpoint)
		a.ClashSavedToken.Set(strings.TrimSpace(a.ClashToken.Peek()))
		a.ClashConfigured.Set(true)
		a.savePreferences(ui.Current())
	default:
		state.Loading = false
		state.Message = "连接请求正在处理中，请稍后重试"
		a.Clash.Set(state)
	}
}
func (a *App) clash() {
	ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Padding(12, pageInset, 24), s.Gap(16)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Gap(16)).Children(func() {
				for _, metric := range []struct{ title, kind string }{{"近 3 天代理流量", "total"}, {"下载", "download"}, {"上传", "upload"}} {
					ui.Column().Style(card, s.Grow(1), s.Basis(0), s.MinWidth(0)).Children(func() {
						ui.Text(metric.title).Style(labelStyle)
						ui.Text(func() string {
							state := a.Clash.Get()
							up, down := core.ClashProxyUsage(state.ProxyHistory, time.Now(), state.Controller)
							value := up + down
							if metric.kind == "download" {
								value = down
							}
							if metric.kind == "upload" {
								value = up
							}
							return formatBytes(float64(value))
						}).Style(s.FontSize(30), s.FontWeight(s.Bold))
						ui.Text("今天与前两天").Style(muted, s.FontSize(11))
					})
				}
			})
			ui.Row().Style(s.Width(s.Fill), s.Gap(12), s.Align(s.Center)).Children(func() {
				ui.Text(func() string { return a.Clash.Get().Message }).Style(muted, s.Grow(1))
				ui.Text(func() string {
					state := a.Clash.Get()
					if state.At.IsZero() {
						return ""
					}
					return "更新于 " + state.At.Format("15:04")
				}).Style(muted, s.FontSize(11))
				ui.Show(func() bool { return a.Clash.Get().Connected }, func() {
					ui.Button("连接设置").OnClick(func() { a.Query.Set(""); a.Page.Set("settings") })
				})
			})
			ui.Column().Style(card, s.Width(s.Fill)).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Text("近 3 天流量排行").Style(s.FontSize(18), s.FontWeight(s.Bold), s.Grow(1))
					for _, group := range []struct{ id, label string }{{"app", "软件"}, {"domain", "网址"}} {
						ui.Button(group.label).Key("clash-group-"+group.id).Style(s.Height(30), s.Radius(7), s.When(func() bool { return a.ClashGroup.Get() == group.id }, s.Background(clashDownload.Alpha(.15)), s.TextColor(clashDownload))).OnClick(func() { a.ClashGroup.Set(group.id) })
					}
				})
				rows := ui.NewMemoFunc(func() []core.ClashTrafficRank {
					state := a.Clash.Get()
					ranks := core.ClashProxyRanking(state.ProxyHistory, time.Now(), state.Controller, a.ClashGroup.Get())
					out := []core.ClashTrafficRank{}
					for _, r := range ranks {
						if matches(a.Query.Get(), r.Name) {
							out = append(out, r)
						}
					}
					return out[:min(20, len(out))]
				}, nil)
				ui.For(rows, func(r core.ClashTrafficRank) string { return r.Name }, func(r core.ClashTrafficRank) {
					ui.Column().Style(s.Width(s.Fill), s.Gap(5), s.Padding(8, 0)).Children(func() {
						ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12)).Children(func() {
							ui.Show(func() bool { return a.ClashGroup.Get() == "app" }, func() { a.softwareIcon("", r.Name, 24) })
							ui.Text(r.Name).Style(s.Grow(1), s.MinWidth(0), s.NoWrap(true), s.FontSize(13), s.FontWeight(s.Medium))
							ui.Text(formatBytes(float64(r.Upload+r.Download))).Style(s.FontSize(13), s.FontWeight(s.Medium))
						})
						ui.Box().Style(s.Width(s.Fill), s.Height(6), s.Radius(3), s.Background(clashDownload.Alpha(.1))).Children(func() {
							ui.Row().Style(s.Height(6), s.Radius(3), s.Overflow(s.Clip), s.Width(func() s.Length {
								items := rows.Get()
								if len(items) == 0 {
									return s.Percent(0)
								}
								maxValue := items[0].Upload + items[0].Download
								if maxValue <= 0 {
									return s.Percent(0)
								}
								return s.Percent(float32(float64(r.Upload+r.Download) / float64(maxValue) * 100))
							})).Children(func() {
								ui.Box().Style(s.Height(6), s.Width(s.Percent(float32(float64(r.Download)/float64(r.Upload+r.Download)*100))), s.Background(clashDownload))
								ui.Box().Style(s.Height(6), s.Grow(1), s.Background(clashUpload))
							})
						})
						ui.Text("↓ "+formatBytes(float64(r.Download))+"  ↑ "+formatBytes(float64(r.Upload))).Style(muted, s.FontSize(11))
					})
				})
				ui.Show(func() bool { return len(rows.Get()) == 0 }, func() {
					ui.Text(func() string {
						state := a.Clash.Get()
						up, down := core.ClashUnattributedUsage(state.ProxyHistory, time.Now(), state.Controller)
						if a.ClashGroup.Get() == "app" && strings.TrimSpace(a.Query.Get()) == "" && up+down > 0 {
							return "暂未识别到软件，流量已保留"
						}
						return "还没有匹配的代理流量记录"
					}).Style(muted, s.Padding(20, 0))
				})
				ui.Text("按上传 + 下载排序 · 仅代理流量").Style(muted, s.FontSize(11))
				ui.Show(func() bool {
					state := a.Clash.Get()
					up, down := core.ClashUnattributedUsage(state.ProxyHistory, time.Now(), state.Controller)
					return a.ClashGroup.Get() == "app" && up+down > 0
				}, func() {
					ui.Column().Key("clash-unattributed").Style(s.Width(s.Fill), s.Padding(12), s.Gap(8), s.Radius(8), s.Background(s.Palette.Surface)).Children(func() {
						ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12)).Children(func() {
							ui.Text("未识别来源").Style(s.Grow(1), s.FontSize(12), s.FontWeight(s.Medium))
							ui.Text(func() string {
								state := a.Clash.Get()
								up, down := core.ClashUnattributedUsage(state.ProxyHistory, time.Now(), state.Controller)
								return formatBytes(float64(up + down))
							}).Style(s.FontSize(12))
						})
						ui.Text("缺少进程信息，仍计入总量和网址排行；旧记录无法补回软件名。").Style(muted, s.FontSize(11))
						ui.Row().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
							ui.Button("查看网址排行").Style(developerButton).OnClick(func() { a.ClashGroup.Set("domain"); a.Query.Set("") })
							ui.Button("复制识别配置").Tooltip("在 Clash / Mihomo 配置中开启进程查找，对后续连接生效").Style(developerButton).OnClick(func() { ui.Current().WriteClipboard("find-process-mode: always\n") })
						})
					})
				})
			})
			a.clashDailyChart()
			ui.Show(func() bool { return !a.Clash.Get().Connected }, a.clashSettings)
		})
	})
}

var clashDownload = s.Hex("#45b9b6")
var clashUpload = s.Hex("#558df2")

func (a *App) clashDailyChart() {
	ui.Column().Style(card, s.Width(s.Fill)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10)).Children(func() {
			ui.Text("每日代理用量").Style(s.FontSize(18), s.FontWeight(s.Bold), s.Grow(1))
			ui.Text("● 下载").Style(s.FontSize(11), s.TextColor(clashDownload))
			ui.Text("● 上传").Style(s.FontSize(11), s.TextColor(clashUpload))
		})
		days := ui.NewMemoFunc(func() []core.ClashTrafficDay {
			state := a.Clash.Get()
			return core.ClashProxyDays(state.ProxyHistory, time.Now(), state.Controller)
		}, nil)
		ui.Column().Label("代理流量图表").Style(s.Width(s.Fill), s.Gap(14), s.Padding(6, 0)).Children(func() {
			ui.For(days, func(day core.ClashTrafficDay) string { return day.Day.Format("2006-01-02") }, func(day core.ClashTrafficDay) {
				ui.Row().Style(s.Width(s.Fill), s.Gap(14), s.Align(s.Center)).Children(func() {
					ui.Text(day.Day.Format("01/02")).Style(muted, s.FontSize(12), s.Width(42), s.NoShrink(true))
					ui.Box().Style(s.Grow(1), s.MinWidth(0), s.Height(12), s.Radius(4), s.Background(clashDownload.Alpha(.1))).Children(func() {
						ui.Row().Style(s.Height(12), s.Radius(4), s.Overflow(s.Clip), s.Width(func() s.Length {
							peak := int64(1)
							for _, d := range days.Get() {
								peak = max(peak, d.Upload+d.Download)
							}
							return s.Percent(float32(float64(day.Upload+day.Download) / float64(peak) * 100))
						})).Children(func() {
							percent := float32(float64(day.Download) / float64(max(int64(1), day.Upload+day.Download)) * 100)
							ui.Box().Style(s.Height(12), s.Width(s.Percent(percent)), s.Background(clashDownload))
							ui.Box().Style(s.Height(12), s.Grow(1), s.Background(clashUpload))
						})
					})
					ui.Text(formatBytes(float64(day.Upload+day.Download))).Style(s.FontSize(12), s.Width(82), s.TextAlign(s.End), s.NoShrink(true))
				})
			})
		})
	})
}

func (a *App) clashCard() {
	ui.Column().Label("总览 Clash 卡片").Style(dashboardCard, s.Width(s.Fill)).Children(func() {
		usage := ui.NewMemo(func() core.ClashTrafficRank {
			state := a.Clash.Get()
			up, down := core.ClashProxyUsage(state.ProxyHistory, time.Now(), state.Controller)
			return core.ClashTrafficRank{Upload: up, Download: down}
		})
		hasUsage := func() bool { v := usage.Get(); return v.Upload+v.Download > 0 }
		dashboardHeading("Clash 流量", "近 3 天")
		ui.Text(func() string {
			v := usage.Get()
			if v.Upload+v.Download == 0 && !a.Clash.Get().Connected {
				return "—"
			}
			return formatBytes(float64(v.Upload + v.Download))
		}).Label("总览代理流量总量").Style(s.FontSize(30), s.FontWeight(s.Bold))
		ui.Row().Style(s.Width(s.Fill), s.Gap(14)).Children(func() {
			ui.Text(func() string { return "↓ " + formatBytes(float64(usage.Get().Download)) }).Style(s.FontSize(11), s.TextColor(clashDownload))
			ui.Text(func() string { return "↑ " + formatBytes(float64(usage.Get().Upload)) }).Style(s.FontSize(11), s.TextColor(clashUpload))
			ui.Text("仅代理").Style(muted, s.FontSize(11))
		})
		ui.Show(hasUsage, func() {
			days := ui.NewMemoFunc(func() []core.ClashTrafficDay {
				state := a.Clash.Get()
				return core.ClashProxyDays(state.ProxyHistory, time.Now(), state.Controller)
			}, nil)
			ui.Column().Label("总览三天代理用量").Style(s.Width(s.Fill), s.Gap(8), s.Padding(8, 0)).Children(func() {
				ui.For(days, func(day core.ClashTrafficDay) string { return day.Day.Format("2006-01-02") }, func(day core.ClashTrafficDay) {
					ui.Row().Style(s.Width(s.Fill), s.Height(18), s.Align(s.Center), s.Gap(8)).Children(func() {
						ui.Text(day.Day.Format("01/02")).Style(muted, s.FontSize(10), s.Width(34), s.NoShrink(true))
						ui.Box().Style(s.Grow(1), s.MinWidth(0), s.Height(6), s.Radius(3), s.Overflow(s.Clip), s.Background(clashDownload.Alpha(.1))).Children(func() {
							ui.Row().Style(s.Height(6), s.Radius(3), s.Overflow(s.Clip), s.Width(func() s.Length {
								peak := int64(1)
								for _, d := range days.Get() {
									peak = max(peak, d.Upload+d.Download)
								}
								return s.Percent(float32(float64(day.Upload+day.Download) / float64(peak) * 100))
							})).Children(func() {
								percent := float32(float64(day.Download) / float64(max(int64(1), day.Upload+day.Download)) * 100)
								ui.Box().Style(s.Height(6), s.Width(s.Percent(percent)), s.Background(clashDownload))
								ui.Box().Style(s.Height(6), s.Grow(1), s.Background(clashUpload))
							})
						})
						ui.Text(formatBytes(float64(day.Upload+day.Download))).Style(s.FontSize(10), s.Width(65), s.NoShrink(true), s.TextAlign(s.End))
					})
				})
			})
			a.clashCardRanking("app", "软件排行")
			a.clashCardRanking("domain", "网址排行")
		})
		ui.Show(func() bool { return !hasUsage() }, func() {
			ui.Column().Style(s.Width(s.Fill), s.Padding(20, 0), s.Gap(6)).Children(func() {
				ui.Text(func() string {
					if a.Clash.Get().Connected {
						return "暂无代理流量"
					}
					return "连接 Clash 后开始记录"
				}).Style(s.FontSize(13), s.FontWeight(s.Medium))
				ui.Text("记录软件和网址用量，自动排除直连。").Style(muted, s.FontSize(11))
			})
		})
		ui.Show(func() bool {
			state := a.Clash.Get()
			up, down := core.ClashUnattributedUsage(state.ProxyHistory, time.Now(), state.Controller)
			return up+down > 0
		}, func() {
			ui.Text(func() string {
				state := a.Clash.Get()
				up, down := core.ClashUnattributedUsage(state.ProxyHistory, time.Now(), state.Controller)
				return "未识别来源 · " + formatBytes(float64(up+down))
			}).Style(muted, s.FontSize(11))
		})
		ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center), s.Padding(8, 0, 0), s.BorderWidth(1, 0, 0, 0), s.BorderColor(s.Palette.Border)).Children(func() {
			ui.Text(func() string {
				state := a.Clash.Get()
				if state.Loading {
					return "正在连接…"
				}
				if !state.Connected {
					if hasUsage() {
						return "连接中断 · 保留记录"
					}
					return "尚未连接"
				}
				if !state.Ready {
					return "开始记录中"
				}
				return "记录中 · " + state.At.Format("15:04")
			}).Label("总览 Clash 连接状态").Tooltip(func() string { return a.Clash.Get().Message }).Style(muted, s.FontSize(10), s.Grow(1), s.MinWidth(0), s.NoWrap(true))
			ui.Button(func() string {
				if !hasUsage() && !a.Clash.Get().Connected {
					return "连接设置"
				}
				return "完整排行"
			}).Label("查看软件与网址排行").Style(menuFlatButton, s.Height(28), s.Padding(0, 6), s.Radius(6), s.FontSize(11), s.TextColor(moduleColor("clash")), s.NoShrink(true)).OnClick(func() { a.openClashRanking("app") })
		})
	})
}

func (a *App) openClashRanking(group string) {
	a.ClashGroup.Set(group)
	a.Query.Set("")
	a.Page.Set("clash")
}

func (a *App) clashCardRanking(group, title string) {
	ranks := ui.NewMemoFunc(func() []core.ClashTrafficRank {
		state := a.Clash.Get()
		items := core.ClashProxyRanking(state.ProxyHistory, time.Now(), state.Controller, group)
		return items[:min(2, len(items))]
	}, nil)
	ui.Column().Label("总览 Clash "+title).Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
		ui.Text(title).Style(muted, s.FontSize(11), s.FontWeight(s.Medium))
		ui.For(ranks, func(rank core.ClashTrafficRank) string { return rank.Name }, func(rank core.ClashTrafficRank) {
			ui.Button("").Label("总览 "+group+" "+rank.Name).Tooltip(rank.Name+" · "+formatBytes(float64(rank.Upload+rank.Download))).Style(menuFlatButton, s.Width(s.Fill), s.Height(34), s.Padding(3, 0), s.Radius(6)).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
					if group == "app" {
						a.softwareIcon("", rank.Name, 20)
					} else {
						ui.Icon(panelIcon("globe")).Style(s.Width(20), s.Height(20), s.TextColor(clashDownload), s.NoShrink(true))
					}
					ui.Text(rank.Name).Style(s.Grow(1), s.MinWidth(0), s.FontSize(12), s.NoWrap(true), s.MaxLines(1))
					ui.Text(formatBytes(float64(rank.Upload+rank.Download))).Style(s.FontSize(11), s.NoShrink(true))
				})
			}).OnClick(func() { a.openClashRanking(group) })
		})
		ui.Show(func() bool { return len(ranks.Get()) == 0 }, func() {
			message := "暂无可识别的软件"
			if group == "domain" {
				message = "暂无网址记录"
			}
			ui.Text(message).Style(muted, s.FontSize(11), s.Padding(8, 0))
		})
	})
}

func (a *App) clashSettings() {
	settingsGroup("Clash / Mihomo", "连接本机外部控制器，轻量模式下也会继续记录。", func() {
		ui.TextInput(a.ClashDraft).Placeholder("http://127.0.0.1:9090").Label("控制器地址").Style(s.Width(s.Fill))
		ui.TextInput(a.ClashToken).Password(true).Placeholder("控制器 Secret（无密钥可留空）").Label("控制器 Secret").Style(s.Width(s.Fill))
		ui.Row().Style(s.Width(s.Fill), s.Gap(12), s.Align(s.Center)).Children(func() {
			ui.Text("地址和 Secret 保存在本机配置文件，重新打开会自动恢复。").Style(muted, s.Grow(1))
			ui.PrimaryButton("保存并连接").Disabled(func() bool { return !a.enabled("clash") || a.Clash.Get().Loading }).OnClick(a.connectClash)
		})
		ui.Text("请先在 Clash 客户端开启外部控制器。仅保存软件名、目标域名和小时流量汇总，保留含今天的近 3 天。").Style(muted)
	})
}
