package desktop

import (
	"fmt"
	"path/filepath"
	"strings"

	"envhome/internal/core"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func variableFile(v core.Variable) string {
	if v.Source == "" {
		return "终端配置"
	}
	return filepath.Base(v.Source)
}

func (a *App) environment() { a.environmentTabs("variables") }

func (a *App) environmentTabs(initial string) {
	tab := ui.NewSignal(initial)
	showPaths := func() { tab.Set("path"); a.Query.Set("") }
	ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Padding(12, pageInset, 0), s.Gap(8), s.NoShrink(true)).Children(func() {
			ui.Button("环境变量").Label("变量").Key("environment-tab-variables").Style(developerButton, s.When(func() bool { return tab.Get() == "variables" }, s.Background(s.Palette.Accent.Alpha(.12)), s.TextColor(s.Palette.Accent))).OnClick(func() { tab.Set("variables"); a.Query.Set("") })
			ui.Button(func() string { return fmt.Sprintf("PATH · %d 个目录", len(a.Snapshot.Get().Paths)) }).Label("PATH 检查").Key("environment-tab-path").Style(developerButton, s.When(func() bool { return tab.Get() == "path" }, s.Background(s.Palette.Accent.Alpha(.12)), s.TextColor(s.Palette.Accent))).OnClick(showPaths)
			ui.Button(func() string { return fmt.Sprintf("同名遮盖 · %d", len(a.Snapshot.Get().Shadows)) }).Label("同名遮盖").Key("environment-tab-shadows").Style(developerButton, s.When(func() bool { return tab.Get() == "shadows" }, s.Background(s.Palette.Warning.Alpha(.12)), s.TextColor(s.Palette.Warning))).OnClick(func() { tab.Set("shadows"); a.Query.Set("") })
		})
		ui.DynamicOn(tab.Get, func(page string) {
			if page == "shadows" {
				a.environmentShadows()
			} else if page == "path" {
				a.environmentPaths()
			} else {
				a.environmentVariables(showPaths)
			}
		})
	})
}

func visibleEnvironmentVariables(snapshot core.Snapshot) []core.Variable {
	variables := core.ConfiguredVariables(snapshot.Variables)
	var path core.Variable
	var out []core.Variable
	for _, v := range variables {
		if v.Name == "PATH" {
			if path.ID == "" {
				path = v
			}
		} else {
			out = append(out, v)
		}
	}
	if len(snapshot.Paths) > 0 {
		if path.ID == "" {
			path = core.Variable{ID: "terminal:PATH", Name: "PATH", Source: "目录列表", Literal: true}
			if snapshot.TerminalRead {
				path.Source = "终端"
			}
		}
		paths := make([]string, len(snapshot.Paths))
		for i, entry := range snapshot.Paths {
			paths[i] = entry.Path
		}
		path.Value = strings.Join(paths, ":")
	}
	if path.ID != "" {
		out = append([]core.Variable{path}, out...)
	}
	return out
}

func (a *App) environmentVariables(showPaths func()) {
	rows := ui.NewMemoFunc(func() []core.Variable {
		var out []core.Variable
		query := a.Query.Get()
		for _, v := range visibleEnvironmentVariables(a.Snapshot.Get()) {
			if matches(query, v.Name, v.Source) || (!core.IsSensitive(v.Name) && matches(query, v.Value)) {
				out = append(out, v)
			}
		}
		return out
	}, nil)

	selected := ui.NewMemo(func() core.Variable {
		for _, v := range rows.Get() {
			if v.ID == a.SelectedVariable.Get() {
				return v
			}
		}
		return core.Variable{}
	})
	developerPanel("environment", "环境变量", func() {
		developerListHeader(func() {
			ui.Text(func() string { return fmt.Sprintf("%d 条变量设置", len(rows.Get())) }).Style(s.Grow(1), s.FontWeight(s.Medium))
			ui.Checkbox(a.ShowSecrets, "显示敏感值").Label("显示敏感值").Style(s.FontSize(11))
			ui.PrimaryButton("添加变量…").Style(developerButton).Disabled(a.Busy).OnClick(func() {
				a.Error.Set("")
				a.EditHint.Set("")
				a.EditName.Set("")
				a.EditValue.Set("")
				a.Editing.Set(true)
			})
		})
		ui.Show(func() bool { return a.Snapshot.Get().TerminalError != "" }, func() {
			ui.Text(func() string { return a.Snapshot.Get().TerminalError + "；暂显示配置文件。" }).Style(muted)
		})
		table := ui.Table(rows, func(v core.Variable) string { return v.ID }, []ui.TableColumn{{Title: "变量名", Width: 155}, {Title: "设置值", MinWidth: 180}, {Title: "来源", Width: 110}, {Title: "操作", Width: 235}}, func(v core.Variable, col int) {
			switch col {
			case 0:
				developerRowName("environment", v.Name, developerColor(v.Name))
			case 1:
				ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(3)).Children(func() {
					ui.Text(func() string {
						if v.Name == "PATH" {
							return fmt.Sprintf("%d 个命令搜索目录", len(a.Snapshot.Get().Paths))
						}
						return a.variableValue(v)
					}).Style(s.FontSize(12), s.NoWrap(true)).Tooltip(func() string { return a.variableValue(v) })
					if v.Name != "PATH" && !v.Managed && !v.Literal {
						ui.Text("文件中的表达式").Style(muted, s.FontSize(10), s.NoWrap(true))
					}
				})
			case 2:
				if core.IsSensitive(v.Name) {
					developerBadge("敏感变量", developerColor(v.Name))
				} else {
					ui.Text(variableFile(v)).Style(muted, s.FontSize(11), s.NoWrap(true)).Tooltip(v.Source)
				}
			case 3:
				ui.Row().Style(s.Gap(6)).Children(func() {
					if v.Name == "PATH" {
						ui.Button("查看 PATH 目录").Key("view-path-directories").Style(developerButton).OnClick(showPaths)
					} else {
						ui.Button("编辑变量…").Label("编辑 " + v.Name).Style(developerButton).Disabled(a.Busy).OnClick(func() { a.editVariable(v) })
					}
					ui.Button("复制值").Label("复制 " + v.Name + " 值").Style(developerButton).OnClick(func() { ui.Current().WriteClipboard(v.Value) })
					if v.Managed && v.Name != "PATH" {
						ui.Button("撤销…").Label("撤销 " + v.Name + " 设置").Style(developerButton).Disabled(a.Busy).OnClick(func() {
							cfg, err := a.Store.LoadConfig()
							if err != nil {
								a.Error.Set(err.Error())
								return
							}
							delete(cfg.Variables, v.Name)
							a.plan(cfg, "撤销变量设置 "+v.Name)
						})
					}
				})
			}
		}).Select(a.SelectedVariable).RowHeight(48).RowLabel(func(v core.Variable) string { return v.Name }).Label("环境变量列表").Style(developerTableStyle())
		developerSelection(table.Rows)
		ui.DynamicOn(selected.Get, func(v core.Variable) {
			if v.ID == "" {
				return
			}
			developerExpanded(v.Name+" · 变量详情", func() { a.SelectedVariable.Set("") }, func() {
				ui.Text(func() string {
					if v.Name == "PATH" {
						return strings.ReplaceAll(v.Value, ":", " · ")
					}
					return a.variableValue(v)
				}).Selectable().Style(s.Width(s.Fill), s.FontSize(12))
				developerField("来源", v.Source)
				if v.Name != "PATH" && !v.Managed && !v.Literal {
					ui.Text("文件中的表达式，终端运行后计算实际值。").Style(muted, s.FontSize(11))
				}
			})
		})
		ui.Show(func() bool { return len(rows.Get()) == 0 }, func() {
			ui.Text(func() string {
				if strings.TrimSpace(a.Query.Get()) != "" {
					return "没有匹配的变量"
				}
				return "还没有发现变量设置"
			}).Style(muted)
		})
		ui.Text("点击列表行查看完整值和来源。修改需预览确认，新开终端生效。").Style(muted, s.FontSize(11))
	})
}

func pathEntryStatus(p core.PathEntry) string {
	if p.Empty {
		return "空目录"
	}
	if !p.Exists {
		return "失效"
	}
	if p.Duplicate {
		return "重复"
	}
	return "有效"
}
func (a *App) environmentPaths() {
	rows := ui.NewMemoFunc(func() []core.PathEntry {
		var out []core.PathEntry
		for _, p := range a.Snapshot.Get().Paths {
			if matches(a.Query.Get(), p.Path, pathEntryStatus(p)) {
				out = append(out, p)
			}
		}
		return out
	}, nil)

	developerPanel("environment", "PATH", func() {
		developerListHeader(func() {
			ui.Text("终端命令搜索路径").Style(s.Grow(1), s.FontWeight(s.Medium))
			ui.PrimaryButton("管理 PATH…").Style(developerButton).Disabled(a.Busy).OnClick(a.openPaths)
		})
		ui.Text(func() string {
			return fmt.Sprintf("%d 个目录 · 按从上到下的顺序查找命令", len(rows.Get()))
		}).Style(muted)
		ui.Table(rows, func(p core.PathEntry) int { return p.Index }, []ui.TableColumn{{Title: "顺序", Width: 55}, {Title: "目录", MinWidth: 300}, {Title: "状态", Width: 90}, {Title: "操作", Width: 110}}, func(p core.PathEntry, col int) {
			color := s.Hex("#499b81")
			if p.Empty || !p.Exists {
				color = s.Palette.Danger
			} else if p.Duplicate {
				color = s.Palette.Warning
			}
			switch col {
			case 0:
				ui.Text(fmt.Sprintf("%02d", p.Index)).Style(muted, s.FontSize(12))
			case 1:
				ui.Text(p.Path).Selectable().Style(s.FontSize(12), s.NoWrap(true)).Tooltip(p.Path)
			case 2:
				developerBadge(pathEntryStatus(p), color)
			case 3:
				ui.Button("复制路径").Label("复制 PATH 目录 " + fmt.Sprint(p.Index)).Style(developerButton).OnClick(func() { ui.Current().WriteClipboard(p.Path) })
			}
		}).RowHeight(44).RowLabel(func(p core.PathEntry) string { return p.Path }).Label("PATH 目录列表").Style(developerTableStyle())
		ui.Show(func() bool { return len(rows.Get()) == 0 }, func() { ui.Text("没有匹配的 PATH 目录，点击顶部刷新重新读取。").Style(muted) })

	})
}

func (a *App) environmentShadows() {
	shadows := ui.NewMemoFunc(func() []core.ShadowCommand {
		var out []core.ShadowCommand
		for _, item := range a.Snapshot.Get().Shadows {
			if matches(a.Query.Get(), item.Name, item.Active, strings.Join(item.Hidden, " ")) {
				out = append(out, item)
			}
		}
		return out
	}, nil)

	developerPanel("environment", "同名命令遮盖", func() {
		developerListHeader(func() {
			ui.Text(func() string { return fmt.Sprintf("%d 个同名命令", len(shadows.Get())) }).Style(s.Grow(1), s.FontWeight(s.Medium))
			ui.Button("管理 PATH…").Style(developerButton).Disabled(a.Busy).OnClick(a.openPaths)
		})
		ui.Text("终端优先执行 PATH 中靠前目录的命令，后面的同名命令会被遮盖。").Style(muted, s.FontSize(12))
		ui.Table(shadows, func(v core.ShadowCommand) string { return v.Name }, []ui.TableColumn{{Title: "命令", Width: 250}, {Title: "实际执行", MinWidth: 200}, {Title: "被遮盖的安装", MinWidth: 240}}, func(v core.ShadowCommand, col int) {
			switch col {
			case 0:
				developerRowName("environment", v.Name, s.Palette.Warning)
			case 1:
				ui.Text(v.Active).Selectable().Style(s.FontSize(12), s.Width(s.Fill), s.NoWrap(true)).Tooltip(v.Active)
			case 2:
				ui.Text(strings.Join(v.Hidden, " · ")).Selectable().Style(muted, s.FontSize(12), s.Width(s.Fill), s.NoWrap(true)).Tooltip(strings.Join(v.Hidden, "\n"))
			}
		}).RowHeight(48).RowLabel(func(v core.ShadowCommand) string { return v.Name }).Label("同名遮盖列表").Style(developerTableStyle())
		ui.Show(func() bool { return len(shadows.Get()) == 0 }, func() { ui.Text("未发现匹配的同名命令遮盖。").Style(muted) })
	})
}

func (a *App) editVariable(v core.Variable) {
	a.Error.Set("")
	a.EditName.Set(v.Name)
	a.EditValue.Set("")
	a.EditHint.Set("")
	if v.Managed || v.Literal {
		a.EditValue.Set(v.Value)
	} else {
		a.EditHint.Set("原设置包含表达式。请填写实际值，例如完整目录路径。")
	}
	a.Editing.Set(true)
}

func (a *App) variableValue(v core.Variable) string {
	if core.IsSensitive(v.Name) && !a.ShowSecrets.Get() {
		return "••••••••"
	}
	return v.Value
}
