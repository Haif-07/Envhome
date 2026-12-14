package core

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type GitHubItem struct {
	Title, URL, Repo, Status string
	Number                   int
}
type ContributionDay struct {
	Date  string
	Count int
}
type GitHubRepo struct {
	Name, URL    string
	Stars, Delta int
	DeltaKnown   bool
}
type GitHubState struct {
	Demo                              bool
	Connected, Loading                bool
	Login, Name, Avatar, URL, Message string
	Contributions                     int
	Days                              []ContributionDay
	PRs, Issues, Actions              []GitHubItem
	Repos                             []GitHubRepo
	PRCount, IssueCount               int
	Warnings                          []string
	Updated                           time.Time
}
type GitHubClient struct {
	Token, Base, GraphURL string
	Client                *http.Client
}

func (g *GitHubClient) request(ctx context.Context, method, path string, body any, out any) error {
	base := g.Base
	if base == "" {
		base = "https://api.github.com"
	}
	target := base + path
	if path == "/graphql" && g.GraphURL != "" {
		target = g.GraphURL
	}
	var reader io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		reader = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, target, reader)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+g.Token)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	req.Header.Set("User-Agent", "Envhome")
	req.Header.Set("Content-Type", "application/json")
	client := g.Client
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	}
	res, err := client.Do(req)
	if err != nil {
		return errors.New("无法连接 GitHub，请检查网络")
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		switch res.StatusCode {
		case 401:
			return errors.New("GitHub 凭据无效或已过期")
		case 403, 429:
			return errors.New("GitHub 权限不足或请求额度已用完，请稍后刷新")
		default:
			return fmt.Errorf("GitHub 请求未完成（HTTP %d）", res.StatusCode)
		}
	}
	return json.NewDecoder(io.LimitReader(res.Body, 8<<20)).Decode(out)
}
func (g *GitHubClient) Read(ctx context.Context) GitHubState {
	state := GitHubState{Updated: time.Now()}
	if strings.TrimSpace(g.Token) == "" {
		state.Message = "连接 GitHub，查看你的协作与构建状态"
		return state
	}
	var user struct {
		Login, Name string
		Avatar      string `json:"avatar_url"`
		URL         string `json:"html_url"`
	}
	if err := g.request(ctx, "GET", "/user", nil, &user); err != nil {
		state.Message = err.Error()
		return state
	}
	if user.Login == "" {
		state.Message = "GitHub 未返回有效账号，请重新连接"
		return state
	}
	state.Connected = true
	state.Login, state.Name, state.Avatar, state.URL = user.Login, user.Name, user.Avatar, user.URL
	for _, entry := range []struct {
		query string
		pr    bool
	}{{"is:open is:pr review-requested:" + user.Login, true}, {"is:open is:issue mentions:" + user.Login, false}} {
		var search struct {
			Total int `json:"total_count"`
			Items []struct {
				Title, URL string
				Number     int
				HTMLURL    string `json:"html_url"`
				RepoURL    string `json:"repository_url"`
			}
		}
		if err := g.request(ctx, "GET", "/search/issues?per_page=20&q="+url.QueryEscape(entry.query), nil, &search); err != nil {
			state.Warnings = append(state.Warnings, err.Error())
			continue
		}
		items := []GitHubItem{}
		for _, i := range search.Items {
			items = append(items, GitHubItem{Title: i.Title, URL: i.HTMLURL, Repo: strings.TrimPrefix(i.RepoURL, "https://api.github.com/repos/"), Number: i.Number})
		}
		if entry.pr {
			state.PRs, state.PRCount = items, search.Total
		} else {
			state.Issues, state.IssueCount = items, search.Total
		}
	}
	query := `query { viewer { contributionsCollection { contributionCalendar { totalContributions weeks { contributionDays { date contributionCount } } } } repositories(first:12, ownerAffiliations:[OWNER], orderBy:{field:UPDATED_AT,direction:DESC}) { nodes { nameWithOwner url stargazerCount } } } }`
	var graph struct {
		Data struct {
			Viewer struct {
				Contributions struct {
					Calendar struct {
						Total int `json:"totalContributions"`
						Weeks []struct {
							Days []struct {
								Date  string
								Count int `json:"contributionCount"`
							} `json:"contributionDays"`
						}
					} `json:"contributionCalendar"`
				} `json:"contributionsCollection"`
				Repositories struct {
					Nodes []struct {
						Name  string `json:"nameWithOwner"`
						URL   string
						Stars int `json:"stargazerCount"`
					}
				}
			}
		}
		Errors []struct{ Message string }
	}
	if err := g.request(ctx, "POST", "/graphql", map[string]string{"query": query}, &graph); err != nil {
		state.Warnings = append(state.Warnings, "贡献图和仓库信息暂不可用："+err.Error())
	} else {
		state.Contributions = graph.Data.Viewer.Contributions.Calendar.Total
		for _, w := range graph.Data.Viewer.Contributions.Calendar.Weeks {
			for _, d := range w.Days {
				state.Days = append(state.Days, ContributionDay{d.Date, d.Count})
			}
		}
		for _, r := range graph.Data.Viewer.Repositories.Nodes {
			state.Repos = append(state.Repos, GitHubRepo{Name: r.Name, URL: r.URL, Stars: r.Stars})
		}
		if len(graph.Errors) > 0 {
			state.Warnings = append(state.Warnings, "部分 GitHub 数据权限不足，请检查仓库读取权限")
		}
	}
	for i, r := range state.Repos {
		if i >= 6 || ctx.Err() != nil {
			break
		}
		var runs struct {
			Runs []struct {
				Name, Status, Conclusion string
				URL                      string `json:"html_url"`
			} `json:"workflow_runs"`
		}
		if g.request(ctx, "GET", "/repos/"+r.Name+"/actions/runs?per_page=1", nil, &runs) != nil {
			state.Warnings = append(state.Warnings, r.Name+" 的 Actions 暂不可用")
			continue
		}
		for _, run := range runs.Runs {
			status := run.Status
			if run.Conclusion != "" {
				status = run.Conclusion
			}
			state.Actions = append(state.Actions, GitHubItem{Title: run.Name, URL: run.URL, Repo: r.Name, Status: status})
		}
	}
	return state
}
func (s *Store) RecordStars(state *GitHubState) error {
	if !state.Connected || state.Demo {
		return nil
	}
	path := filepath.Join(s.Root(), "github-stars.json")
	var previous struct {
		Login string
		Stars map[string]int
	}
	b, _ := os.ReadFile(path)
	_ = json.Unmarshal(b, &previous)
	next := struct {
		Login string
		Stars map[string]int
	}{state.Login, map[string]int{}}
	for i, r := range state.Repos {
		if old, ok := previous.Stars[r.Name]; ok && previous.Login == state.Login {
			state.Repos[i].Delta, state.Repos[i].DeltaKnown = r.Stars-old, true
		}
		next.Stars[r.Name] = r.Stars
	}
	data, err := json.Marshal(next)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err = os.MkdirAll(s.Root(), 0700); err != nil {
		return err
	}
	return atomicWrite(path, data, 0600)
}
func SafeGitHubURL(value string) bool {
	u, err := url.Parse(value)
	return err == nil && u.Scheme == "https" && u.Host == "github.com" && u.User == nil
}
