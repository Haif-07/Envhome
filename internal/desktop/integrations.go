package desktop

import (
	"envhome/internal/core"
	"fmt"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/netimage"
	"strings"
)

func (a *App) github() {
	ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Padding(12, pageInset, 24), s.Gap(16)).Children(func() {
			ui.Column().Style(card, s.Width(s.Fill)).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Gap(14), s.Align(s.Center)).Children(func() {
					ui.Show(func() bool { return a.GitHub.Get().Demo }, func() {
						ui.Box().Style(s.Width(48), s.Height(48), s.Radius(14), s.Background(s.Hex("#35c565").Alpha(.13)), s.Align(s.Center), s.Justify(s.Center)).Children(func() { ui.Icon(panelIcon("github")).Style(s.Width(28), s.Height(28), s.TextColor(s.Hex("#35c565"))) })
					})
					ui.Show(func() bool { return a.GitHub.Get().Connected }, func() {
						ui.DynamicOn(func() string { return a.GitHub.Get().Avatar }, func(url string) {
							if strings.HasPrefix(url, "https://avatars.githubusercontent.com/") {
								netimage.Image(url).Style(s.Width(48), s.Height(48), s.Radius(24))
							}
						})
					})
					ui.Column().Style(s.Grow(1), s.Gap(6), s.MinWidth(0)).Children(func() {
						ui.Text(func() string { state := a.GitHub.Get(); return strings.TrimSpace(state.Name + " @" + state.Login) }).Style(s.FontSize(21), s.FontWeight(s.Bold), s.NoWrap(true))
						ui.Text(func() string {
							state := a.GitHub.Get()
							return fmt.Sprintf("%d 次贡献 · %d 个待处理 PR · %d 个被 @ 的 Issue", state.Contributions, state.PRCount, state.IssueCount)
						}).Style(muted)
					})
					ui.Text(func() string {
						if a.GitHub.Get().Demo {
							return "演示数据"
						}
						return "已连接"
					}).Style(s.FontSize(11), s.Padding(5, 8), s.Radius(6), s.Background(s.Palette.Accent.Alpha(.12)), s.TextColor(s.Palette.Accent))
				})
				ui.Text(func() string {
					if a.GitHub.Get().Loading {
						return "正在验证连接…"
					}
					return a.GitHub.Get().Message
				}).Style(muted)
				a.contributionGraph()
				ui.Show(func() bool { return a.GitHub.Get().Connected }, func() {
					ui.Row().Style(s.Gap(8)).Children(func() {
						ui.Button("打开个人主页").OnClick(func() { a.openGitHub(a.GitHub.Peek().URL) })
						ui.Button("断开连接").Disabled(func() bool { return a.GitHub.Get().Loading }).OnClick(func() { a.requestGitHub(githubRequest{disconnect: true}) })
					})
				})
			})
			ui.Show(func() bool { return !a.GitHub.Get().Connected }, func() {
				ui.Column().Style(card, s.Width(s.Fill)).Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
						ui.Text("连接你的 GitHub").Style(s.Grow(1), s.FontSize(17), s.FontWeight(s.Semibold))
						ui.Button("使用 GitHub CLI 连接").Disabled(func() bool { return a.GitHub.Get().Loading }).OnClick(func() { a.requestGitHub(githubRequest{useCLI: true, save: true}) })
						ui.Button("复制 CLI 登录命令").OnClick(func() { ui.Current().WriteClipboard("gh auth login --hostname github.com --web") })
					})
					ui.Text("已登录 gh 可直接连接；也可以创建 Token，选择要查看的仓库并开启 Issues、Pull requests、Actions 读取权限。").Style(muted)
					ui.Row().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
						ui.TextInput(a.GitHubToken).Password(true).Placeholder("粘贴 Personal Access Token").Label("GitHub 凭据").Style(s.Grow(1), s.MinWidth(0), s.Height(32), s.Radius(7))
						ui.PrimaryButton("验证并连接").Disabled(func() bool { return a.GitHub.Get().Loading || strings.TrimSpace(a.GitHubToken.Get()) == "" }).OnClick(func() { a.requestGitHub(githubRequest{token: a.GitHubToken.Peek(), save: true}) })
						ui.Button("创建 Token").OnClick(func() { ui.Current().OpenURL("https://github.com/settings/personal-access-tokens/new") })
					})
					ui.Text("验证成功后切换到真实数据。凭据仅保存在 macOS 钥匙串，演示数据不会写入历史。").Style(muted)
				})
			})
			ui.Box().Style(s.Width(s.Fill), s.Columns(s.Repeat(2, s.Fr(1))), s.Gap(16)).Children(func() {
				a.githubItems("待处理 PR", func() []core.GitHubItem { return a.GitHub.Get().PRs })
				a.githubItems("被 @ 的 Issue", func() []core.GitHubItem { return a.GitHub.Get().Issues })
				a.githubItems("Actions 构建", func() []core.GitHubItem { return a.GitHub.Get().Actions })
				ui.Column().Style(card).Children(func() {
					ui.Text("仓库 Star 变化").Style(s.FontSize(18), s.FontWeight(s.Bold))
					ui.Text("与上次刷新比较").Style(muted)
					ui.For(func() []core.GitHubRepo { return a.GitHub.Get().Repos }, func(r core.GitHubRepo) string { return r.Name }, func(r core.GitHubRepo) {
						delta := "首次记录"
						if r.DeltaKnown {
							delta = fmt.Sprintf("%+d", r.Delta)
						}
						ui.Button(fmt.Sprintf("%s   ★ %d   %s", r.Name, r.Stars, delta)).Style(s.Width(s.Fill)).Tooltip(func() string {
							if a.GitHub.Get().Demo {
								return "演示条目"
							}
							return "在 GitHub 中打开"
						}).OnClick(func() { a.openGitHub(r.URL) })
					})
				})
			})
			ui.Show(func() bool { return len(a.GitHub.Get().Warnings) > 0 }, func() { ui.Text(func() string { return strings.Join(a.GitHub.Get().Warnings, " · ") }).Style(muted) })
		})
	})
}
func (a *App) openGitHub(url string) {
	if core.SafeGitHubURL(url) {
		ui.Current().OpenURL(url)
	}
}
func (a *App) githubItems(title string, items func() []core.GitHubItem) {
	ui.Column().Style(card).Children(func() {
		ui.Text(title).Style(s.FontSize(18), s.FontWeight(s.Bold))
		filtered := ui.NewMemoFunc(func() []core.GitHubItem {
			out := []core.GitHubItem{}
			for _, item := range items() {
				if matches(a.Query.Get(), item.Title, item.Repo) {
					out = append(out, item)
				}
			}
			return out
		}, nil)
		ui.For(filtered, func(item core.GitHubItem) string { return item.URL }, func(item core.GitHubItem) {
			ui.Button(item.Title).Style(s.Width(s.Fill)).Tooltip(func() string {
				if a.GitHub.Get().Demo {
					return "演示条目"
				}
				return "在 GitHub 中打开"
			}).OnClick(func() { a.openGitHub(item.URL) })
			ui.Text(item.Repo+" · "+item.Status).Style(muted, s.FontSize(11))
		})
		ui.Show(func() bool { return len(items()) == 0 }, func() { ui.Text("暂无条目").Style(muted) })
	})
}
func (a *App) contributionGraph() {
	var graph ui.Element
	ui.Box().Ref(&graph).Style(s.Width(s.Fill), s.Height(95)).Draw(func(p *ui.Painter, r ui.Rect) {
		days := a.GitHub.Peek().Days
		if len(days) == 0 {
			return
		}
		columns := (len(days) + 6) / 7
		dx := min(float32(14), (r.W-12)/float32(columns))
		for i, day := range days {
			color := s.Hex("#35c565").Alpha(.12)
			if day.Count > 0 {
				color = s.Hex("#35c565").Alpha(min(float32(1), .3+float32(day.Count)*.07))
			}
			p.FillPath((&ui.Path{}).Circle(r.X+6+float32(i/7)*dx, r.Y+8+float32(i%7)*12, min(float32(3.5), dx*.34)), color)
		}
	})
	ui.Effect(func() { a.GitHub.Get(); graph.Repaint() })
}
func (a *App) pathDiagnostics() { a.environmentTabs("path") }
