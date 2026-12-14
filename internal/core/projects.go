package core

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

type Project struct {
	Path, Name, Branch, Error string
	Changes, Ahead, Behind    int
	HasUpstream               bool
	LastCommit                time.Time
}

type ProjectState struct {
	Items    []Project
	Warnings []string
	Updated  time.Time
	Error    string
	Loading  bool
}

type ProjectScanner struct {
	command func(context.Context, string, ...string) ([]byte, error)
}

func (s *ProjectScanner) run(ctx context.Context, args ...string) ([]byte, error) {
	if s.command != nil {
		return s.command(ctx, "/usr/bin/git", args...)
	}
	return Run(ctx, "/usr/bin/git", args...)
}

// Scan is bounded to three levels, 5000 folders and 200 repositories. It skips
// dependencies and never fetches or invokes configured filesystem monitors.
func (s *ProjectScanner) Scan(ctx context.Context, roots []string) ([]Project, []string) {
	var paths, warnings []string
	seen := map[string]bool{}
	visited := 0
	for _, root := range roots {
		if ctx.Err() != nil {
			break
		}
		root = filepath.Clean(root)
		if canonical, err := filepath.EvalSymlinks(root); err == nil {
			root = canonical
		}
		err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if err != nil {
				warnings = append(warnings, "无法访问目录："+path)
				if entry != nil && entry.IsDir() {
					return fs.SkipDir
				}
				return nil
			}
			if !entry.IsDir() {
				return nil
			}
			visited++
			if visited > 5000 || len(paths) >= 200 {
				return fs.SkipAll
			}
			rel, _ := filepath.Rel(root, path)
			if path != root {
				name := entry.Name()
				if strings.HasPrefix(name, ".") || slices.Contains([]string{"node_modules", "vendor", "build", "dist", "target", "venv"}, name) {
					return fs.SkipDir
				}
				if strings.Count(rel, string(filepath.Separator)) >= 3 {
					return fs.SkipDir
				}
			}
			if info, err := os.Stat(filepath.Join(path, ".git")); err == nil && (info.IsDir() || info.Mode().IsRegular()) {
				canonical, err := filepath.EvalSymlinks(path)
				if err != nil {
					canonical = path
				}
				if !seen[canonical] {
					seen[canonical] = true
					paths = append(paths, canonical)
				}
				return fs.SkipDir
			}
			return nil
		})
		if err != nil && ctx.Err() == nil {
			warnings = append(warnings, "扫描目录失败："+root)
		}
		if visited > 5000 || len(paths) >= 200 {
			warnings = append(warnings, "已达到扫描上限，请选择更具体的项目目录。")
			break
		}
	}
	sort.Strings(paths)
	items := make([]Project, len(paths))
	jobs := make(chan int, len(paths))
	for i := range paths {
		jobs <- i
	}
	close(jobs)
	var workers sync.WaitGroup
	for range min(4, len(paths)) {
		workers.Go(func() {
			for i := range jobs {
				items[i] = s.read(ctx, paths[i])
			}
		})
	}
	workers.Wait()
	return items, warnings
}

func (s *ProjectScanner) read(ctx context.Context, path string) Project {
	p := Project{Path: path, Name: filepath.Base(path)}
	args := []string{"--no-optional-locks", "-C", path, "-c", "core.fsmonitor=false", "-c", "core.untrackedCache=false"}
	out, err := s.run(ctx, append(slices.Clone(args), "status", "--porcelain=v2", "--branch", "-z")...)
	if err != nil {
		p.Error = "无法读取仓库状态"
		return p
	}
	parseProjectStatus(&p, out)
	out, err = s.run(ctx, append(slices.Clone(args), "log", "-1", "--format=%ct")...)
	if err == nil {
		if seconds, err := strconv.ParseInt(strings.TrimSpace(string(out)), 10, 64); err == nil {
			p.LastCommit = time.Unix(seconds, 0)
		}
	}
	return p
}

func parseProjectStatus(p *Project, data []byte) {
	records := strings.Split(string(data), "\x00")
	for i := 0; i < len(records); i++ {
		r := records[i]
		switch {
		case strings.HasPrefix(r, "# branch.head "):
			p.Branch = strings.TrimPrefix(r, "# branch.head ")
			if p.Branch == "(detached)" {
				p.Branch = "游离 HEAD"
			}
		case strings.HasPrefix(r, "# branch.upstream "):
			p.HasUpstream = true
		case strings.HasPrefix(r, "# branch.ab "):
			fmt.Sscanf(strings.TrimPrefix(r, "# branch.ab "), "+%d -%d", &p.Ahead, &p.Behind)
		case strings.HasPrefix(r, "1 "), strings.HasPrefix(r, "u "), strings.HasPrefix(r, "? "):
			p.Changes++
		case strings.HasPrefix(r, "2 "):
			p.Changes++
			i++ // A rename has a second NUL-separated original path.
		}
	}
	if p.Branch == "" {
		p.Branch = "未初始化"
	}
}
