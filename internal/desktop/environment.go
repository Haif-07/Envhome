package desktop

import (
	"fmt"
	"path/filepath"
	"strings"

	"envora/internal/core"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	environmentManaged = iota
	environmentFiles
	environmentDiagnostics
)

func variableView(v core.Variable) int {
	if v.Managed {
		return environmentManaged
	}
	if strings.HasPrefix(v.ID, "process:") {
		return environmentDiagnostics
	}
	return environmentFiles
}

func variableSource(v core.Variable) string {
	switch variableView(v) {
	case environmentManaged:
		return "Envora 保存"
	case environmentDiagnostics:
		return "应用启动环境"
	default:
		return filepath.Base(v.Source)
	}
}

func environmentHelp(view int) (string, string) {
	switch view {
	case environmentFiles:
		return "终端配置文件中的设置", "只读取文件中的赋值文字；$变量、命令和条件逻辑未执行，不能据此判断终端最终值。"
	case environmentDiagnostics:
		return "Envora 启动时读到的变量", "这些变量取决于你从哪里打开 Envora，仅用于排查问题；它们不是终端的实时结果。"
	default:
		return "你在 Envora 中保存的设置", "保存后新开 zsh 终端生效。已有终端和图形应用不会自动更新。"
	}
}

func (a *App) environment() {
	rows := ui.NewMemoFunc(func() []core.Variable {
		var out []core.Variable
		view, query := a.EnvironmentView.Get(), a.Query.Get()
		for _, v := range a.Snapshot.Get().Variables {
			if variableView(v) == view && matches(query, v.Name, v.Source, variableSource(v)) {
				out = append(out, v)
			}
		}
		return out
	}, nil)
	selected := ui.NewMemo(func() core.Variable {
		id := a.SelectedVariable.Get()
		for _, v := range rows.Get() {
			if v.ID == id {
				return v
			}
		}
		return core.Variable{}
	})
	ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Gap(16)).Children(func() {
		ui.Row().Style(s.Padding(0, 28), s.Gap(12), s.Align(s.Center), s.Width(s.Fill)).Children(func() {
			ui.Segmented(a.EnvironmentView, "我的配置", "配置文件", "高级诊断").Label("变量视图")
			ui.Box().Style(s.Grow(1))
			ui.Button("管理 PATH…").Disabled(a.Busy).OnClick(a.openPaths)
			ui.PrimaryButton("添加变量…").Disabled(a.Busy).OnClick(func() {
				a.Error.Set("")
				a.EditName.Set("")
				a.EditValue.Set("")
				a.Editing.Set(true)
			})
		})
		splitView(func() {
			ui.Column().Style(fill, s.Padding(0, 28, 24), s.Gap(12)).Children(func() {
				ui.Column().Style(card, s.Width(s.Fill), s.Padding(16), s.Gap(6)).Children(func() {
					ui.Text(func() string { title, _ := environmentHelp(a.EnvironmentView.Get()); return title }).Style(s.FontWeight(s.Medium), s.FontSize(14))
					ui.Text(func() string { _, help := environmentHelp(a.EnvironmentView.Get()); return help }).Style(muted, s.Width(s.Fill))
				})
				ui.Text(func() string { return fmt.Sprintf("%d 条记录", len(rows.Get())) }).Style(muted)
				ui.Show(func() bool { return len(rows.Get()) > 0 }, func() {
					ui.Table(rows, func(v core.Variable) string { return v.ID }, []ui.TableColumn{{Title: "变量名", Width: 155}, {Title: "记录值", MinWidth: 130}, {Title: "来自哪里", Width: 135}}, func(v core.Variable, col int) {
						switch col {
						case 0:
							ui.Text(v.Name).Style(s.NoWrap(true), s.FontWeight(s.Medium), s.FontSize(12))
						case 1:
							ui.Text(func() string { return brief(a.variableValue(v), 46) }).Style(s.NoWrap(true), s.FontSize(12))
						case 2:
							ui.Text(brief(variableSource(v), 25)).Style(s.NoWrap(true), s.FontSize(11))
						}
					}).Select(a.SelectedVariable).RowLabel(func(v core.Variable) string { return v.Name }).Label("环境变量列表").Style(tableStyle())
				})
				ui.Show(func() bool { return len(rows.Get()) == 0 }, func() {
					ui.Column().Style(card, s.Grow(1), s.Width(s.Fill), s.Justify(s.Center), s.Gap(12)).Children(func() {
						ui.Text(func() string {
							if strings.TrimSpace(a.Query.Get()) != "" {
								return "没有匹配的变量"
							}
							switch a.EnvironmentView.Get() {
							case environmentFiles:
								return "没有读到配置文件中的简单赋值"
							case environmentDiagnostics:
								return "尚未读取应用启动环境"
							default:
								return "还没有在 Envora 中保存变量"
							}
						}).Style(s.FontSize(17), s.FontWeight(s.Medium))
						ui.Text(func() string {
							if strings.TrimSpace(a.Query.Get()) != "" {
								return "可以清空搜索，或切换视图继续查找。"
							}
							switch a.EnvironmentView.Get() {
							case environmentFiles:
								return "复杂脚本中的设置可能无法识别。这不代表终端没有环境变量。"
							case environmentDiagnostics:
								return "点击刷新，读取 Envora 启动时获得的变量。"
							default:
								return "点“添加变量”开始设置，例如 JAVA_HOME。想查看已有终端配置，请切换到“配置文件”。"
							}
						}).Style(muted, s.Width(s.Fill))
						ui.Show(func() bool { return a.EnvironmentView.Get() == environmentManaged && a.Query.Get() == "" }, func() {
							ui.Button("查看已有配置").OnClick(func() { a.EnvironmentView.Set(environmentFiles) })
						})
					})
				})
				ui.Checkbox(a.ShowSecrets, "显示敏感变量的值").Label("显示敏感值")
			})
		}, func() {
			ui.ScrollView().Style(fill, s.Background(s.Palette.Surface)).Children(func() {
				ui.DynamicOn(selected.Get, func(v core.Variable) {
					if v.ID == "" {
						emptyDetail("选择一条变量查看详情。PATH 是终端查找命令时依次检查的目录，可通过“管理 PATH”单独设置。")
						return
					}
					ui.Column().Style(s.Padding(24), s.Gap(16), s.Width(s.Fill)).Children(func() {
						ui.Text(v.Name).Style(s.FontSize(20), s.FontWeight(s.Bold))
						detailField("来自哪里", variableSource(v))
						if variableView(v) != environmentDiagnostics {
							detailField("文件位置", v.Source)
						}
						_, help := environmentHelp(variableView(v))
						detailField("如何理解这条记录", help)
						valueLabel := "保存的值"
						if variableView(v) == environmentFiles {
							valueLabel = "文件中的赋值文字（未执行）"
						}
						if variableView(v) == environmentDiagnostics {
							valueLabel = "应用启动时的值"
						}
						ui.Text(valueLabel).Style(labelStyle)
						ui.Text(func() string { return a.variableValue(v) }).Selectable().Style(s.FontSize(12), s.Width(s.Fill))
						ui.Button("复制值").OnClick(func() { ui.Current().WriteClipboard(v.Value) })
						if v.Name == "PATH" {
							ui.Button("管理 PATH…").Disabled(a.Busy).OnClick(a.openPaths)
						} else {
							button := "用这个变量名新建配置…"
							if v.Managed {
								button = "修改变量…"
							}
							ui.Button(button).Disabled(a.Busy).OnClick(func() {
								a.Error.Set("")
								a.EditName.Set(v.Name)
								a.EditValue.Set("")
								if v.Managed {
									a.EditValue.Set(v.Value)
								}
								a.Editing.Set(true)
							})
						}
						if v.Managed {
							ui.Button("移除我的配置…").Disabled(a.Busy).OnClick(func() {
								cfg, err := a.Store.LoadConfig()
								if err != nil {
									a.Error.Set(err.Error())
									return
								}
								delete(cfg.Variables, v.Name)
								a.plan(cfg, "移除变量 "+v.Name)
							})
							ui.Text("移除后，原配置文件中的同名设置仍可能生效。").Style(muted, s.Width(s.Fill))
						}
						if variableView(v) == environmentFiles {
							ui.Text("新建配置时请填写实际值，例如完整目录；这里的 $变量 和命令不会自动换算。").Style(muted, s.Width(s.Fill))
						}
					})
				})
			})
		})
	})
}

func (a *App) variableValue(v core.Variable) string {
	if core.IsSensitive(v.Name) && !a.ShowSecrets.Get() {
		return "••••••••"
	}
	return v.Value
}
