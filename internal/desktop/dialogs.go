package desktop

import (
	"context"
	"fmt"
	"strings"

	"envora/internal/core"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *App) dialogError() {
	ui.Show(func() bool { return a.Error.Get() != "" }, func() { ui.Text(a.Error).Style(s.FontSize(12), s.TextColor(s.Palette.Danger), s.Width(s.Fill)) })
}

func (a *App) dialogs() {
	ui.Dialog(a.Editing, func(panel ui.Element) {
		panel.Label("编辑环境变量").Style(s.Width(480), s.Gap(14), s.Padding(24))
		ui.Text("设置终端环境变量").Style(s.FontSize(20), s.FontWeight(s.Bold))
		ui.Text("填写变量名和实际值，保存在“我的配置”中。$变量和命令会按普通文字保存。").Style(muted)
		ui.Text("保存后新开 zsh 终端生效；已有终端和图形应用不会自动更新。").Style(muted)
		ui.TextInput(a.EditName).Placeholder("例如 JAVA_HOME").Label("变量名").Style(s.Width(s.Fill))
		ui.TextArea(a.EditValue).Placeholder("输入变量值").Label("变量值").Style(s.Width(s.Fill), s.Height(110))
		a.dialogError()
		ui.Row().Style(s.Gap(10), s.Justify(s.End)).Children(func() {
			ui.Button("取消").OnClick(func() { a.Editing.Set(false) })
			ui.PrimaryButton("预览变化").OnClick(func() {
				cfg, err := a.Store.LoadConfig()
				if err != nil {
					a.Error.Set(err.Error())
					return
				}
				name := strings.TrimSpace(a.EditName.Peek())
				cfg.Variables[name] = a.EditValue.Peek()
				a.plan(cfg, "设置变量 "+name)
			})
		})
	})
	ui.Dialog(a.EditingPaths, func(panel ui.Element) {
		panel.Label("管理 PATH").Style(s.Width(550), s.Gap(14), s.Padding(24))
		ui.Text("PATH 管理").Style(s.FontSize(20), s.FontWeight(s.Bold))
		ui.Text("PATH 告诉终端去哪些目录查找命令。例如加入 Go 的 bin 目录后，终端就能找到 go 命令。").Style(muted)
		ui.Text("我添加的目录").Style(s.FontWeight(s.Medium))
		ui.Text("每行一个完整目录路径，按从上到下的顺序加入 PATH 前部；终端已有的同名目录不会重复加入。").Style(muted)
		ui.TextArea(a.EditPaths).Placeholder("/opt/homebrew/bin\n/Users/you/bin").Label("PATH 目录").Style(s.Width(s.Fill), s.Height(180))
		ui.Text("这里只管理你在 Envora 中添加的目录。保存后新开 zsh 终端生效。").Style(muted)
		showPaths := ui.NewSignal(false)
		ui.Checkbox(showPaths, "查看 Envora 启动时的 PATH（诊断参考）")
		ui.Show(showPaths, func() {
			ui.Text("仅供排查，不代表终端完整 PATH；刷新不会重新启动 Envora。").Style(muted)
			ui.ScrollView().Style(s.Width(s.Fill), s.Height(100)).Children(func() {
				ui.For(ui.NewMemoFunc(func() []core.PathEntry { return a.Snapshot.Get().Paths }, nil), func(p core.PathEntry) int { return p.Index }, func(p core.PathEntry) {
					status := ""
					if !p.Exists {
						status = " · 不存在"
					}
					if p.Duplicate {
						status += " · 重复"
					}
					ui.Text(fmt.Sprintf("%d. %s%s", p.Index, p.Path, status)).Style(s.FontSize(11))
				})
			})
		})
		a.dialogError()
		ui.Row().Style(s.Gap(10), s.Justify(s.End)).Children(func() {
			ui.Button("取消").OnClick(func() { a.EditingPaths.Set(false) })
			ui.PrimaryButton("预览变化").OnClick(func() {
				cfg, err := a.Store.LoadConfig()
				if err != nil {
					a.Error.Set(err.Error())
					return
				}
				cfg.Paths = nil
				seen := map[string]bool{}
				for _, line := range strings.Split(a.EditPaths.Peek(), "\n") {
					p := strings.TrimSpace(line)
					if p != "" && !seen[p] {
						cfg.Paths = append(cfg.Paths, p)
						seen[p] = true
					}
				}
				a.plan(cfg, "更新终端 PATH 目录")
			})
		})
	})
	ui.DialogFor(a.Pending, func(change *core.Change, panel ui.Element) {
		panel.Label("变更预览").Style(s.Width(650), s.MaxWidth(760), s.Gap(14), s.Padding(24))
		ui.Text(change.Title).Style(s.FontSize(20), s.FontWeight(s.Bold))
		ui.Text(fmt.Sprintf("将修改 %d 个文件，并保留原内容供撤销。", len(change.Files))).Style(muted)
		ui.Text("保存后新开 zsh 终端生效。已有终端和图形应用不会自动更新。").Style(muted)
		var b strings.Builder
		for _, f := range change.Files {
			fmt.Fprintf(&b, "%s\n\n--- 原内容 ---\n%s\n+++ 新内容 +++\n%s\n\n", f.Path, brief(string(f.Before), 4000), brief(string(f.After), 4000))
		}
		ui.TextArea(ui.NewSignal(b.String())).ReadOnly(true).Label("文件变化").Style(s.Width(s.Fill), s.Height(330), s.FontSize(11))
		a.dialogError()
		ui.Row().Style(s.Gap(10), s.Justify(s.End)).Children(func() {
			ui.Button("取消").Disabled(a.Busy).OnClick(func() { a.Pending.Set(nil) })
			ui.PrimaryButton("保存配置").Disabled(a.Busy).OnClick(func() {
				a.runOperation(func() error { return a.Store.Apply(*change) }, func() {
					a.Pending.Set(nil)
					a.EnvironmentView.Set(environmentManaged)
					ui.Current().Toast("配置已保存。请新开 zsh 终端使其生效。")
				})
			})
		})
	})
	ui.DialogFor(a.StartupPending, func(item *core.Startup, panel ui.Element) {
		action := map[bool]string{true: "禁用", false: "启用"}[item.Enabled]
		removing := a.RemovingStartup.Peek()
		if removing {
			action = "移除并备份"
		}
		panel.Label("启动项操作").Style(s.Width(480), s.Gap(16), s.Padding(24))
		ui.Text(action+"启动项").Style(s.FontSize(20), s.FontWeight(s.Bold))
		detailField("名称", item.Name)
		detailField("配置", item.Path)
		if removing {
			ui.Text("将先停用这个用户后台项，再移除配置文件。原文件和启用状态会保存在变更记录中，供恢复。").Style(muted)
		} else {
			ui.Text("操作会更新自动启动状态，并相应卸载或加载这个用户后台项。").Style(muted)
		}
		a.dialogError()
		ui.Row().Style(s.Gap(10), s.Justify(s.End)).Children(func() {
			ui.Button("取消").Disabled(a.Busy).OnClick(func() { a.StartupPending.Set(nil) })
			ui.PrimaryButton("确认" + action).Disabled(a.Busy).OnClick(func() {
				a.runOperation(func() error {
					if removing {
						return a.Store.RemoveStartup(context.Background(), *item)
					}
					return a.Store.ToggleStartup(context.Background(), *item, !item.Enabled)
				}, func() { a.StartupPending.Set(nil) })
			})
		})
	})
	ui.DialogFor(a.UndoPending, func(change *core.Change, panel ui.Element) {
		panel.Label("撤销配置").Style(s.Width(460), s.Gap(16), s.Padding(24))
		ui.Text("撤销这次配置修改？").Style(s.FontSize(20), s.FontWeight(s.Bold))
		ui.Text(change.Title).Style(muted)
		ui.Text("只在文件仍与这次保存结果一致时恢复，避免覆盖后续编辑。").Style(muted)
		a.dialogError()
		ui.Row().Style(s.Gap(10), s.Justify(s.End)).Children(func() {
			ui.Button("取消").Disabled(a.Busy).OnClick(func() { a.UndoPending.Set(nil) })
			ui.PrimaryButton("确认撤销").Disabled(a.Busy).OnClick(func() {
				a.runOperation(func() error { return a.Store.Undo(*change) }, func() { a.UndoPending.Set(nil) })
			})
		})
	})
}
