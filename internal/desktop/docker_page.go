package desktop

import (
	"fmt"
	"strings"

	"envhome/internal/core"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *App) docker() {
	c := ui.Current()
	rows := ui.NewMemoFunc(func() []core.Container {
		out := []core.Container{}
		for _, v := range a.Docker.Get().Containers {
			if matches(a.Query.Get(), v.Name, v.Image, v.Ports, v.ID) {
				out = append(out, v)
			}
		}
		return out
	}, nil)
	ui.ScrollView().Key("docker-page-content").Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Padding(12, pageInset, 24), s.Gap(16)).Children(func() {
			a.dockerEngineCard()
			ui.Box().Style(s.Width(s.Fill), s.Gap(16), s.Columns(func() s.TrackList {
				width := c.Size().Get().Width
				if !a.SidebarCollapsed.Get() {
					width -= sidebarWidth
				}
				if width < 740 {
					return s.Repeat(1, s.Fr(1))
				}
				return s.Tracks(s.Fr(1.4), s.Fr(1))
			})).Children(func() {
				ui.Column().Label("Docker 容器列表卡片").Style(card, s.Width(s.Fill), s.MinWidth(0), s.Gap(12)).Children(func() {
					ui.Text("容器").Style(s.FontSize(18), s.FontWeight(s.Bold))
					ui.Text("镜像、端口映射与资源占用 · 可启动或停止").Style(muted, s.FontSize(12))
					ui.For(rows, func(v core.Container) string { return v.ID }, func(v core.Container) { a.dockerContainerRow(v) })
					ui.Show(func() bool { return len(rows.Get()) == 0 }, func() {
						ui.Text(func() string {
							if !a.Docker.Get().Running {
								return "启动引擎后显示容器"
							}
							return "没有匹配的容器"
						}).Style(muted, s.Padding(16, 0))
					})
				})
				a.dockerDiskCard()
			})
			ui.Text(func() string { return strings.Join(a.Docker.Get().Warnings, " · ") }).Style(muted, s.FontSize(11))
		})
	})
}

func (a *App) dockerEngineCard() {
	ui.Column().Label("Docker 引擎卡片").Style(card, s.Width(s.Fill), s.Gap(12)).Children(func() {
		ui.Text("Docker 引擎").Style(s.FontSize(18), s.FontWeight(s.Bold))
		ui.Text(func() string { v := a.Docker.Get(); return v.Provider + " · 上下文 " + v.Context }).Style(muted, s.FontSize(12))
		ui.Row().Style(s.Width(s.Fill), s.Gap(12), s.Align(s.Center), s.Padding(14), s.Radius(12), s.Background(s.Palette.TextMuted.Alpha(.07))).Children(func() {
			ui.Box().Style(s.Width(10), s.Height(10), s.Radius(5), s.Background(func() s.Color {
				if a.Docker.Get().Running {
					return s.Hex("#32c768")
				}
				return s.Palette.Danger
			}))
			ui.Text(func() string {
				if a.Docker.Get().Running {
					return "运行中"
				}
				return "未启动"
			}).Style(s.FontSize(15), s.FontWeight(s.Bold))
			ui.Text(func() string {
				v := a.Docker.Get()
				if !v.Running {
					if v.Message != "" {
						return v.Message
					}
					return "正在检查本地服务…"
				}
				running := 0
				for _, item := range v.Containers {
					if item.State == "running" {
						running++
					}
				}
				return fmt.Sprintf("Engine %s · %d / %d 个容器运行中", v.Version, running, len(v.Containers))
			}).Style(muted, s.FontSize(12), s.Grow(1), s.MinWidth(0))
			ui.Show(func() bool { return a.Docker.Get().Running && a.Docker.Get().Provider == "Docker Desktop" }, func() {
				ui.Button("重启 Docker…").Key("docker-restart").Style(developerButton).Disabled(a.DockerBusy).OnClick(func() { a.DockerOperation.Set("restart") })
			})
			ui.Button(func() string {
				if a.Docker.Get().Provider == "OrbStack" {
					return "打开 OrbStack"
				}
				if a.Docker.Get().Running {
					return "打开 Docker"
				}
				return "启动 Docker Desktop"
			}).Key("docker-open-provider").Style(developerButton).OnClick(a.launchDocker)
		})
	})
}

func (a *App) dockerContainerRow(item core.Container) {
	color := s.Palette.Danger
	actionColor := s.Hex("#438cfa")
	action := "启动容器"
	if item.State == "running" {
		color = s.Hex("#32c768")
		actionColor = s.Palette.Danger
		action = "停止容器"
	}
	ui.Row().Label("Docker 容器 · "+item.Name).Key("docker-container-"+item.ID).Style(s.Width(s.Fill), s.MinWidth(0), s.Padding(16, 0), s.Gap(12), s.Align(s.Center), s.BorderWidth(0, 0, 1, 0), s.BorderColor(s.Palette.Border)).Children(func() {
		ui.Box().Style(s.Width(10), s.Height(10), s.Radius(5), s.Background(color))
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(5)).Children(func() {
			ui.Text(item.Name).Style(s.FontSize(15), s.FontWeight(s.Bold), s.Width(s.Fill), s.NoWrap(true)).Tooltip(item.Name)
			ui.Text(item.Image).Style(muted, s.FontSize(11), s.Width(s.Fill), s.NoWrap(true)).Tooltip(item.Image)
			if item.Ports != "" {
				ui.Text(item.Ports).Style(muted, s.FontSize(11), s.Width(s.Fill), s.NoWrap(true)).Tooltip(item.Ports)
			}
			ui.Text(item.Status).Style(muted, s.FontSize(11), s.Width(s.Fill), s.NoWrap(true))
		})
		ui.Column().Style(s.Width(82), s.Gap(4)).Children(func() {
			ui.Text("CPU").Style(muted, s.FontSize(10))
			cpu := "—"
			if item.CPUAvailable {
				cpu = fmt.Sprintf("%.1f%%", item.CPUPercent)
			}
			ui.Text(cpu).Style(s.FontSize(12), s.FontWeight(s.Bold))
			ui.Text("内存").Style(muted, s.FontSize(10))
			memory := "—"
			if item.StatsAvailable {
				memory = formatBytes(float64(item.Memory))
			}
			ui.Text(memory).Style(s.FontSize(12), s.FontWeight(s.Bold))
		})
		ui.Button(action).Label(action+" "+item.Name).Key("docker-change-"+item.ID).Style(developerButton, s.TextColor(actionColor), s.Background(actionColor.Alpha(.12))).Disabled(a.DockerBusy).OnClick(func() { a.DockerPending.Set(&DockerAction{Item: item, Start: item.State != "running"}) })
	})
}

func (a *App) dockerDiskCard() {
	ui.Column().Label("Docker 磁盘占用卡片").Style(card, s.Width(s.Fill), s.MinWidth(0), s.Gap(14)).Children(func() {
		ui.Text("镜像与卷磁盘占用").Style(s.FontSize(18), s.FontWeight(s.Bold))
		ui.Text("关注镜像、数据卷与构建缓存的增长").Style(muted, s.FontSize(12))
		ui.Text(func() string {
			v := a.Docker.Get()
			if !v.DiskAvailable {
				return "等待磁盘数据"
			}
			prefix := ""
			if v.DiskPartial {
				prefix = "至少 "
			}
			return prefix + formatBytes(float64(v.DiskTotal()))
		}).Style(s.FontSize(30), s.FontWeight(s.Bold))
		ui.Text(func() string {
			v := a.Docker.Get()
			if !v.DiskAvailable {
				return "引擎启动后读取"
			}
			return "总占用 · 可回收至少 " + formatBytes(float64(v.DiskReclaimable()))
		}).Style(muted, s.FontSize(12))
		var graph ui.Element
		ui.Box().Ref(&graph).Style(s.Width(s.Fill), s.Height(14)).Draw(func(p *ui.Painter, r ui.Rect) {
			v := a.Docker.Peek()
			total := v.DiskTotal()
			x := r.X
			if total <= 0 {
				p.Fill(r, s.Palette.Border, 0)
				return
			}
			for _, part := range dockerDiskParts(v) {
				w := r.W * float32(float64(part.bytes)/float64(total))
				p.Fill(ui.Rect{X: x, Y: r.Y, W: w, H: r.H}, part.color, 0)
				x += w
			}
		})
		ui.Effect(func() { a.Docker.Get(); graph.Repaint() })
		for i := 0; i < 4; i++ {
			ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
				ui.Box().Style(s.Width(8), s.Height(8), s.Radius(4), s.Background(dockerDiskParts(core.DockerState{})[i].color))
				ui.Text(func() string {
					v := a.Docker.Get()
					part := dockerDiskParts(v)[i]
					if !v.DiskAvailable {
						return part.name + " · 暂不可用"
					}
					return fmt.Sprintf("%s %d 个 · %s", part.name, part.count, formatBytes(float64(part.bytes)))
				}).Style(s.FontSize(12), s.Grow(1))
			})
		}
		ui.Text("共享构建层计入镜像；可回收值按可独立释放的空间统计。").Style(muted, s.FontSize(11), s.Width(s.Fill))
		ui.Row().Style(s.Gap(8), s.Width(s.Fill)).Children(func() {
			ui.Button("清理可回收空间…").Key("docker-prune").Style(developerButton, s.TextColor(s.Hex("#438cfa")), s.Background(s.Hex("#438cfa").Alpha(.12))).Disabled(func() bool { return !a.Docker.Get().Running || a.DockerBusy.Get() }).OnClick(func() { a.DockerOperation.Set("prune") })
			ui.Button("管理镜像").Key("docker-images").Style(developerButton).Disabled(func() bool { return !a.Docker.Get().Running }).OnClick(func() { a.DockerImagesOpen.Set(true) })
		})
		ui.Text(a.DockerNotice).Style(muted, s.FontSize(11))
	})
}

type dockerDiskPart struct {
	name  string
	count int
	bytes int64
	color s.Color
}

func dockerDiskParts(v core.DockerState) []dockerDiskPart {
	return []dockerDiskPart{
		{"镜像", v.ImagesCount, v.ImagesBytes, s.Hex("#2996e8")},
		{"卷", v.VolumesCount, v.VolumesBytes, s.Hex("#32c768")},
		{"构建缓存", v.CacheCount, v.CacheBytes, s.Hex("#f3a22c")},
		{"容器层", len(v.Containers), v.ContainersBytes, s.Hex("#b65bda")},
	}
}
