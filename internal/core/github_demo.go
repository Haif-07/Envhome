package core

import "time"

// GitHubDemo is presentation data. It has no credentials and is never saved.
func GitHubDemo(now time.Time) GitHubState {
	s := GitHubState{Demo: true, Login: "octo-demo", Name: "Octo Developer", Contributions: 0, PRCount: 3, IssueCount: 2, Message: "演示数据 · 连接后显示你的 GitHub", Updated: now}
	for i := 0; i < 364; i++ {
		count := (i*7 + i/9) % 12
		if i%7 == 5 || i%11 == 0 {
			count = 0
		}
		s.Days = append(s.Days, ContributionDay{now.AddDate(0, 0, i-363).Format("2006-01-02"), count})
		s.Contributions += count
	}
	s.PRs = []GitHubItem{
		{Title: "优化菜单栏面板交互", Repo: "octo-demo/dev-panel", Number: 42, Status: "等待你的审查", URL: "demo:pr:42"},
		{Title: "增加容器资源趋势图", Repo: "octo-demo/dev-panel", Number: 38, Status: "等待你的审查", URL: "demo:pr:38"},
		{Title: "修复断线后重复请求", Repo: "octo-demo/api-service", Number: 17, Status: "等待你的审查", URL: "demo:pr:17"},
	}
	s.Issues = []GitHubItem{
		{Title: "确认 macOS 窗口恢复行为", Repo: "octo-demo/dev-panel", Number: 29, Status: "提到了你", URL: "demo:issue:29"},
		{Title: "补充本地开发文档", Repo: "octo-demo/api-service", Number: 11, Status: "提到了你", URL: "demo:issue:11"},
	}
	s.Actions = []GitHubItem{
		{Title: "macOS build", Repo: "octo-demo/dev-panel", Status: "success", URL: "demo:action:1"},
		{Title: "Integration tests", Repo: "octo-demo/api-service", Status: "in_progress", URL: "demo:action:2"},
		{Title: "Release package", Repo: "octo-demo/cli-tools", Status: "failure", URL: "demo:action:3"},
	}
	s.Repos = []GitHubRepo{
		{Name: "octo-demo/dev-panel", Stars: 248, Delta: 12, DeltaKnown: true, URL: "demo:repo:1"},
		{Name: "octo-demo/api-service", Stars: 86, Delta: 4, DeltaKnown: true, URL: "demo:repo:2"},
		{Name: "octo-demo/cli-tools", Stars: 51, Delta: 2, DeltaKnown: true, URL: "demo:repo:3"},
	}
	return s
}
