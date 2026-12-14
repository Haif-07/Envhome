package desktop

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"envhome/internal/core"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func projectSync(p core.Project) string {
	if p.Error != "" {
		return p.Error
	}
	if !p.HasUpstream {
		return "未设置跟踪分支"
	}
	if p.Ahead == 0 && p.Behind == 0 {
		return "与远程引用一致"
	}
	var parts []string
	if p.Behind > 0 {
		parts = append(parts, fmt.Sprintf("落后远程 %d 个提交", p.Behind))
	}
	if p.Ahead > 0 {
		parts = append(parts, fmt.Sprintf("领先远程 %d 个提交", p.Ahead))
	}
	return strings.Join(parts, " · ")
}

func projectCommit(p core.Project) string {
	if p.LastCommit.IsZero() {
		return "暂无提交"
	}
	return "最近提交 " + p.LastCommit.Local().Format("01-02 15:04")
}

func (a *App) projects() {
	managing := ui.NewSignal(false)
	rows := ui.NewMemoFunc(func() []core.Project {
		var out []core.Project
		for _, p := range a.Projects.Get().Items {
			if matches(a.Query.Get(), p.Name, p.Path, p.Branch) {
				out = append(out, p)
			}
		}
		slices.SortStableFunc(out, func(a, b core.Project) int {
			attention := func(p core.Project) int {
				if p.Changes > 0 || p.Behind > 0 || p.Error != "" {
					return 1
				}
				return 0
			}
			if n := attention(b) - attention(a); n != 0 {
				return n
			}
			return strings.Compare(a.Name, b.Name)
		})
		return out
	}, nil)
	developerPage(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12)).Children(func() {
			ui.Column().Style(s.Grow(1), s.Gap(4)).Children(func() {
				ui.Text(func() string {
					items := rows.Get()
					changed, behind := 0, 0
					for _, p := range items {
						if p.Changes > 0 {
							changed++
						}
						if p.Behind > 0 {
							behind++
						}
					}
					return fmt.Sprintf("%d 个仓库 · %d 个有未提交改动 · %d 个落后远程", len(items), changed, behind)
				}).Style(s.FontSize(13), s.FontWeight(s.Medium))
				ui.Text(func() string {
					if a.Projects.Get().Loading {
						return "正在扫描仓库…"
					}
					return "同步状态来自本地远程引用，刷新不会自动拉取代码。"
				}).Style(muted, s.FontSize(11))
			})
			ui.Button("管理目录…").Key("projects-manage-directories").Style(developerButton).OnClick(func() { managing.Set(true) })
		})
		ui.Show(func() bool { return a.Projects.Get().Error != "" || len(a.Projects.Get().Warnings) > 0 }, func() {
			ui.Text(func() string {
				v := a.Projects.Get()
				return strings.TrimSpace(v.Error + " " + strings.Join(v.Warnings, " · "))
			}).Style(muted, s.TextColor(s.Palette.Danger))
		})
		ui.Column().Label("本地项目内容卡片").Style(card, s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Gap(12)).Children(func() {
			ui.Show(func() bool { return len(rows.Get()) == 0 }, func() {
				ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.Gap(12), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					ui.Icon(panelIcon("projects")).Style(s.Width(28), s.Height(28), s.TextColor(s.Palette.Accent))
					ui.Text(func() string {
						if len(a.ProjectRoots.Get()) == 0 {
							return "把你的项目放进工作台"
						}
						if a.Projects.Get().Loading {
							return "正在查找项目"
						}
						if a.Query.Get() != "" {
							return "没有匹配的仓库"
						}
						return "这些目录下还没有发现 Git 仓库"
					}).Style(s.FontSize(18), s.FontWeight(s.Medium))
					ui.Text("选择代码目录或单个仓库，自动跳过依赖与构建文件夹。").Style(muted)
					ui.Show(func() bool { return len(a.ProjectRoots.Get()) == 0 }, func() {
						ui.PrimaryButton("选择项目目录…").Disabled(a.ChoosingDirectories).OnClick(a.chooseDirectories)
					})
				})
			})
			ui.Show(func() bool { return len(rows.Get()) > 0 }, func() {
				ui.List(rows, func(p core.Project) string { return p.Path }, func(p core.Project, _ ui.ListRow) {
					ui.Row().Style(s.Padding(16, 0), s.Gap(14), s.Align(s.Center), s.Width(s.Fill)).Children(func() {
						ui.Box().Style(s.Width(36), s.Height(36), s.Radius(10), s.Background(s.Palette.Accent.Alpha(.12)), s.Align(s.Center), s.Justify(s.Center)).Children(func() { ui.Icon(panelIcon("projects")).Style(s.Width(20), s.Height(20), s.TextColor(s.Palette.Accent)) })
						ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(7)).Children(func() {
							ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
								ui.Text(p.Name).Style(s.FontSize(15), s.FontWeight(s.Bold), s.NoWrap(true))
								developerBadge(p.Branch, s.Hex("#7596e0"))
							})
							ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
								syncColor := s.Hex("#379e86")
								if p.Behind > 0 || p.Error != "" {
									syncColor = s.Hex("#dc9a44")
								}
								developerBadge(projectSync(p), syncColor)
								if p.Changes > 0 {
									developerBadge(fmt.Sprintf("%d 处未提交", p.Changes), s.Hex("#b38ae5"))
								} else {
									ui.Text("工作区干净").Style(muted, s.FontSize(11))
								}
							})
							ui.Text(p.Path).Selectable().Style(muted, s.FontSize(11), s.Width(s.Fill), s.NoWrap(true)).Tooltip(p.Path)
							ui.Text(projectCommit(p)).Style(muted, s.FontSize(10))
						})
						ui.Button("编辑器").Key("editor:" + p.Path).Label("用编辑器打开 " + p.Name).Style(developerButton).OnClick(func() { a.openProject(p, false) })
						ui.Button("终端").Key("terminal:" + p.Path).Label("用终端打开 " + p.Name).Style(developerButton).OnClick(func() { a.openProject(p, true) })
					})
				}).RowLabel(func(p core.Project) string { return p.Name }).Label("本地项目列表").EstimatedRowHeight(136).RowStyle(s.Of(s.BorderWidth(0, 0, 1, 0), s.BorderColor(s.Palette.Border))).Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill))
			})
		})
	})
	ui.Dialog(managing, func(panel ui.Element) {
		panel.Label("管理项目目录").Style(s.Width(640), s.Height(420), s.Padding(22), s.Gap(14))
		ui.Row().Style(s.Width(s.Fill), s.Gap(12), s.Align(s.Center)).Children(func() {
			ui.Text("项目目录").Style(s.FontSize(18), s.FontWeight(s.Bold), s.Grow(1))
			ui.PrimaryButton("添加目录…").Disabled(a.ChoosingDirectories).OnClick(a.chooseDirectories)
		})
		ui.Text("添加后自动扫描，移除目录只停止扫描。").Style(muted)
		ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
				ui.For(a.ProjectRoots, func(root string) string { return root }, func(root string) {
					ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Align(s.Center)).Children(func() {
						ui.Text(root).Selectable().Style(s.Grow(1), s.Width(s.Fill), s.MinWidth(0), s.NoWrap(true)).Tooltip(root)
						ui.Button("移除目录").Label("移除目录 " + root).Style(developerButton).OnClick(func() { a.removeProjectRoot(root) })
					})
				})
			})
		})
		ui.Row().Style(s.Width(s.Fill), s.Gap(12), s.Align(s.Center)).Children(func() {
			ui.Text("默认编辑器").Style(muted, s.Grow(1))
			ui.Select(a.Editor, []string{"Visual Studio Code", "Zed", "GoLand"}).Label("项目编辑器").Style(s.Width(184))
			ui.Button("完成").Key("projects-directories-done").Style(developerButton).OnClick(func() { managing.Set(false); a.savePreferences(ui.Current()) })
		})
	})
}

func portCategory(p core.Listener) string {
	if p.Category != "" {
		return p.Category
	}
	return core.ListenerCategory(p, nil)
}
func portColor(category string) s.Color {
	switch category {
	case core.PortDevelopment:
		return s.Hex("#398bd3")
	case core.PortDocker:
		return s.Hex("#8871cc")
	case core.PortProxy:
		return s.Hex("#ce9050")
	case core.PortSystem:
		return s.Hex("#499b81")
	}
	return s.Palette.TextMuted
}
func (a *App) ports() {
	category := ui.NewSignal("全部")
	searched := ui.NewMemoFunc(func() []core.Listener {
		var out []core.Listener
		for _, p := range a.Ports.Get().Items {
			if matches(a.Query.Get(), p.Name, strconv.Itoa(p.Port), strconv.Itoa(p.PID), p.Address, p.Mapping, portCategory(p)) {
				out = append(out, p)
			}
		}
		return out
	}, nil)
	rows := ui.NewMemoFunc(func() []core.Listener {
		var out []core.Listener
		for _, p := range searched.Get() {
			if category.Get() == "全部" || portCategory(p) == category.Get() {
				out = append(out, p)
			}
		}
		slices.SortStableFunc(out, func(a, b core.Listener) int {
			priority := func(p core.Listener) int {
				return slices.Index([]string{core.PortDevelopment, core.PortDocker, core.PortProxy, core.PortSystem, core.PortOther}, portCategory(p))
			}
			if n := priority(a) - priority(b); n != 0 {
				return n
			}
			if a.Port != b.Port {
				return a.Port - b.Port
			}
			return a.PID - b.PID
		})
		return out
	}, nil)
	developerPanel("ports", "端口与进程", func() {
		ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.NoShrink(true)).Children(func() {
			for _, group := range []string{core.PortDevelopment, core.PortDocker, core.PortProxy, core.PortSystem, core.PortOther} {
				color := portColor(group)
				ui.Button(func() string {
					n := 0
					for _, p := range searched.Get() {
						if portCategory(p) == group {
							n++
						}
					}
					return fmt.Sprintf("%s · %d", group, n)
				}).Label("筛选"+group).Style(developerButton, s.FontSize(11), s.TextColor(color), s.Background(color.Alpha(.08)), s.When(func() bool { return category.Get() == group }, s.Background(color.Alpha(.18)))).OnClick(func() { category.Set(group) })
			}
		})

		developerListHeader(func() {
			ui.Text(func() string {
				if a.Ports.Get().Loading {
					return "正在读取 TCP 监听端口…"
				}
				processes := map[int]bool{}
				for _, p := range rows.Get() {
					if p.PID > 0 {
						processes[p.PID] = true
					}
				}
				return fmt.Sprintf("%d 个 TCP 监听端口 · %d 个进程", len(rows.Get()), len(processes))
			}).Style(s.Grow(1), s.FontWeight(s.Medium))
			ui.Button("全部端口").Style(developerButton, s.When(func() bool { return category.Get() == "全部" }, s.Background(s.Palette.Accent.Alpha(.12)))).OnClick(func() { category.Set("全部") })
		})
		ui.Text("Docker 显示宿主机 → 容器端口；系统代理依据本机代理配置和进程识别，开发端口依据常用端口和工具进程识别。").Style(muted, s.FontSize(11))
		ui.Show(func() bool { return a.Ports.Get().Error != "" || len(a.Ports.Get().Warnings) > 0 }, func() {
			ui.Text(func() string {
				state := a.Ports.Get()
				message := state.Error
				if message != "" && !state.Updated.IsZero() {
					message += "；保留 " + state.Updated.Format("15:04:05") + " 的数据"
				}
				return strings.TrimSpace(message + " " + strings.Join(state.Warnings, " · "))
			}).Style(muted, s.TextColor(s.Palette.Danger))
		})
		ui.Table(rows, func(p core.Listener) string { return p.ID }, []ui.TableColumn{{Title: "端口", Width: 62}, {Title: "分类", Width: 100}, {Title: "所属进程", Width: 115}, {Title: "PID", Width: 55}, {Title: "监听地址", Width: 110}, {Title: "容器映射", MinWidth: 150}, {Title: "操作", Width: 115}}, func(p core.Listener, col int) {
			color := portColor(portCategory(p))
			switch col {
			case 0:
				ui.Text(strconv.Itoa(p.Port)).Style(s.FontWeight(s.Bold), s.TextColor(color), s.FontSize(13))
			case 1:
				developerBadge(portCategory(p), color)
			case 2:
				ui.Text(p.Name).Style(s.FontSize(12), s.FontWeight(s.Medium), s.NoWrap(true)).Tooltip(p.Name + " · " + p.Executable)
			case 3:
				value := "—"
				if p.PID > 0 {
					value = strconv.Itoa(p.PID)
				}
				ui.Text(value).Style(muted, s.FontSize(11))
			case 4:
				ui.Text(p.Address).Selectable().Style(s.FontSize(11), s.NoWrap(true)).Tooltip(p.Address)
			case 5:
				mapping := p.Mapping
				if mapping == "" {
					mapping = "—"
				}
				ui.Text(mapping).Selectable().Style(s.FontSize(11), s.TextColor(color), s.NoWrap(true)).Tooltip(p.Mapping)
			case 6:
				if p.Mapping != "" {
					ui.Button(func() string {
						if !a.enabled("docker") {
							return "Docker 设置"
						}
						return "查看容器"
					}).Label("查看端口 " + strconv.Itoa(p.Port) + " 容器").Style(developerButton).OnClick(func() {
						a.Query.Set("")
						if a.enabledPeek("docker") {
							a.Page.Set("docker")
						} else {
							a.Page.Set("settings")
						}
					})
				} else if p.CanEnd {
					ui.Button("结束进程").Key("end:" + p.ID).Label(fmt.Sprintf("结束 %s 进程 %d", p.Name, p.PID)).Style(developerButton).Disabled(a.EndingProcess).OnClick(func() { copy := p; a.Error.Set(""); a.ProcessPending.Set(&copy) })
				} else {
					ui.Text("只读 · 受保护").Style(muted, s.FontSize(10))
				}
			}
		}).RowHeight(48).RowLabel(func(p core.Listener) string { return fmt.Sprintf("%s 端口 %d", p.Name, p.Port) }).Label("TCP 监听端口列表").Style(developerTableStyle())

		ui.Show(func() bool { return len(rows.Get()) == 0 && !a.Ports.Get().Loading }, func() { ui.Text("没有匹配的监听端口").Style(muted) })
		ui.Text(func() string {
			state := a.Ports.Get()
			if state.Updated.IsZero() {
				return "结束前需确认，确认后发送正常退出请求。"
			}
			return "更新于 " + state.Updated.Format(time.TimeOnly) + " · 结束前需确认，确认后发送正常退出请求。"
		}).Style(muted, s.FontSize(11))
	})
}
