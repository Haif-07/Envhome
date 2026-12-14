package desktop

import (
	"context"
	"fmt"
	"os/exec"
	"time"

	"envhome/internal/core"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *App) dockerManagementDialogs() {
	ui.Dialog(a.DockerImagesOpen, func(panel ui.Element) {
		panel.Label("Docker 镜像管理").Style(s.Width(700), s.Height(500), s.Padding(20), s.Gap(12))
		ui.Text("本地镜像").Style(s.FontSize(18), s.FontWeight(s.Bold))
		images := ui.NewMemoFunc(func() []core.DockerImage { return a.Docker.Get().Images }, nil)
		ui.Table(images, func(v core.DockerImage) string { return v.ID }, []ui.TableColumn{{Title: "镜像", MinWidth: 280}, {Title: "磁盘占用", Width: 110}, {Title: "关联容器", Width: 100}}, func(v core.DockerImage, col int) {
			switch col {
			case 0:
				ui.Text(v.Name).Style(s.FontSize(12), s.NoWrap(true)).Tooltip(v.Name)
			case 1:
				ui.Text(formatBytes(float64(v.Bytes))).Style(s.FontSize(12))
			case 2:
				ui.Text(fmt.Sprint(v.Containers)).Style(s.FontSize(12))
			}
		}).RowHeight(44).Label("Docker 镜像列表").Style(s.Grow(1), s.Width(s.Fill))
		ui.Text("镜像之间可能共享层，单个镜像大小不能直接相加。").Style(muted, s.FontSize(11))
		ui.Button("关闭").Style(developerButton).OnClick(func() { a.DockerImagesOpen.Set(false) })
	})
	ui.DialogFor(a.DockerOperation, func(operation string, panel ui.Element) {
		panel.Label("确认 Docker 管理操作").Style(s.Width(480), s.Padding(24), s.Gap(14))
		title, detail := "清理可回收空间？", "清理未使用的构建缓存与悬空镜像。保留所有容器、数据卷和有标签的镜像。"
		if operation == "restart" {
			title, detail = "重启 Docker Desktop？", "引擎重启期间，正在运行的容器服务会暂时中断。"
		}
		ui.Text(title).Style(s.FontSize(20), s.FontWeight(s.Bold))
		ui.Text(detail).Style(muted, s.Width(s.Fill))
		a.dialogError()
		ui.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.Gap(8)).Children(func() {
			ui.Button("取消").Disabled(a.DockerBusy).OnClick(func() { a.DockerOperation.Set("") })
			ui.PrimaryButton("确认").Label("确认 Docker 管理操作").Disabled(a.DockerBusy).OnClick(func() { a.manageDocker(operation) })
		})
	})
}

func (a *App) manageDocker(operation string) {
	if a.DockerBusy.Peek() {
		return
	}
	state := a.Docker.Peek()
	if !state.Running {
		return
	}
	c, ctx := ui.Current(), a.panelCtx
	a.DockerBusy.Set(true)
	a.Error.Set("")
	go func() {
		actionCtx, cancel := context.WithTimeout(ctx, 2*time.Minute)
		defer cancel()
		var err error
		var released int64
		if operation == "prune" {
			released, err = (&core.DockerClient{Home: a.Scanner.Home, Socket: state.Socket}).PruneCaches(actionCtx)
		} else if operation == "restart" && state.Provider == "Docker Desktop" {
			path := ""
			for _, candidate := range []string{"docker", "/usr/local/bin/docker", "/opt/homebrew/bin/docker"} {
				if found, e := exec.LookPath(candidate); e == nil {
					path = found
					break
				}
			}
			if path == "" {
				err = fmt.Errorf("未找到 Docker CLI")
			} else {
				_, err = core.Run(actionCtx, path, "desktop", "restart")
			}
		} else {
			err = fmt.Errorf("当前引擎不支持此操作")
		}
		c.Post(func() {
			if ctx.Err() != nil {
				return
			}
			a.DockerBusy.Set(false)
			if err != nil {
				a.Error.Set(err.Error())
				if released > 0 {
					a.DockerNotice.Set("已释放 " + formatBytes(float64(released)) + "，部分操作未完成")
				}
				return
			}
			a.DockerOperation.Set("")
			if operation == "prune" {
				a.DockerNotice.Set("已释放 " + formatBytes(float64(released)))
			}
			select {
			case a.dockerWake <- struct{}{}:
			default:
			}
		})
	}()
}
