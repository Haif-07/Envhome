package desktop

import (
	"fmt"
	"path/filepath"
	"strings"

	"envora/internal/core"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func variableFile(v core.Variable) string {
	if v.Source == "" {
		return "终端配置"
	}
	return filepath.Base(v.Source)
}

func (a *App) environment() {
	rows := ui.NewMemoFunc(func() []core.Variable {
		var out []core.Variable
		query := a.Query.Get()
		for _, v := range core.ConfiguredVariables(a.Snapshot.Get().Variables) {
			if matches(query, v.Name, v.Source) {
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
	splitView(func() {
		ui.Column().Style(fill, s.Padding(0, 28, 24), s.Gap(12)).Children(func() {
			ui.Text("来自终端配置文件。保存修改后，请新开终端。").Style(muted)
			ui.Row().Style(s.Gap(10), s.Align(s.Center), s.Width(s.Fill)).Children(func() {
				ui.Text(func() string { return fmt.Sprintf("%d 条变量设置", len(rows.Get())) }).Style(muted, s.Grow(1))
				ui.Button("管理 PATH…").Disabled(a.Busy).OnClick(a.openPaths)
				ui.PrimaryButton("添加变量…").Disabled(a.Busy).OnClick(func() {
					a.Error.Set("")
					a.EditHint.Set("")
					a.EditName.Set("")
					a.EditValue.Set("")
					a.Editing.Set(true)
				})
			})
			ui.Show(func() bool { return len(rows.Get()) > 0 }, func() {
				ui.Table(rows, func(v core.Variable) string { return v.ID }, []ui.TableColumn{{Title: "变量名", Width: 210}, {Title: "设置值", MinWidth: 130}, {Title: "配置文件", Width: 125}}, func(v core.Variable, col int) {
					switch col {
					case 0:
						ui.Text(v.Name).Style(s.NoWrap(true), s.FontWeight(s.Medium), s.FontSize(12))
					case 1:
						ui.Text(func() string { return brief(a.variableValue(v), 46) }).Style(s.NoWrap(true), s.FontSize(12))
					case 2:
						ui.Text(variableFile(v)).Style(s.NoWrap(true), s.FontSize(11))
					}
				}).Select(a.SelectedVariable).RowLabel(func(v core.Variable) string { return v.Name }).Label("环境变量列表").Style(tableStyle())
			})
			ui.Show(func() bool { return len(rows.Get()) == 0 }, func() {
				ui.Column().Style(card, s.Grow(1), s.Width(s.Fill), s.Justify(s.Center), s.Gap(10)).Children(func() {
					ui.Text(func() string {
						if strings.TrimSpace(a.Query.Get()) != "" {
							return "没有匹配的变量"
						}
						return "还没有发现变量设置"
					}).Style(s.FontSize(17), s.FontWeight(s.Medium))
					ui.Text(func() string {
						if strings.TrimSpace(a.Query.Get()) != "" {
							return "试试其他变量名，或清空搜索。"
						}
						return "点击“添加变量”开始设置，例如 JAVA_HOME。复杂脚本中的变量可能无法直接识别。"
					}).Style(muted, s.Width(s.Fill))
				})
			})
			ui.Checkbox(a.ShowSecrets, "显示敏感变量的值").Label("显示敏感值")
		})
	}, func() {
		ui.ScrollView().Style(fill, s.Background(s.Palette.Surface)).Children(func() {
			ui.DynamicOn(selected.Get, func(v core.Variable) {
				if v.ID == "" {
					emptyDetail("选择变量查看或编辑。PATH 用来告诉终端去哪些目录查找命令，可通过“管理 PATH”设置。")
					return
				}
				ui.Column().Style(s.Padding(24), s.Gap(16), s.Width(s.Fill)).Children(func() {
					ui.Text(v.Name).Style(s.FontSize(20), s.FontWeight(s.Bold))
					detailField("配置文件", v.Source)
					ui.Text("设置值").Style(labelStyle)
					ui.Text(func() string { return a.variableValue(v) }).Selectable().Style(s.FontSize(12), s.Width(s.Fill))
					if !v.Managed && !v.Literal {
						ui.Text("这里保留文件中的表达式，终端运行后会计算实际值。").Style(muted, s.Width(s.Fill))
					}
					ui.Button("复制值").OnClick(func() { ui.Current().WriteClipboard(v.Value) })
					if v.Name == "PATH" {
						ui.Button("管理 PATH…").Disabled(a.Busy).OnClick(a.openPaths)
					} else {
						ui.Button("编辑变量…").Disabled(a.Busy).OnClick(func() { a.editVariable(v) })
					}
					if v.Managed {
						ui.Button("撤销此设置…").Disabled(a.Busy).OnClick(func() {
							cfg, err := a.Store.LoadConfig()
							if err != nil {
								a.Error.Set(err.Error())
								return
							}
							delete(cfg.Variables, v.Name)
							a.plan(cfg, "撤销变量设置 "+v.Name)
						})
						ui.Text("撤销后，其他配置文件中的同名设置可能继续生效。").Style(muted, s.Width(s.Fill))
					}
					ui.Text("保存后新开 zsh 终端生效。").Style(muted)
				})
			})
		})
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
