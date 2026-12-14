package core

import (
	"bufio"
	"context"
	"encoding/json"
	"envhome/internal/systemprobe"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

type Scanner struct {
	Home string
	Env  []string
}

func NewScanner() *Scanner {
	h, _ := os.UserHomeDir()
	return &Scanner{Home: h, Env: os.Environ()}
}

// Run uses argument vectors, bounded execution and bounded captured output.
func Run(ctx context.Context, name string, args ...string) ([]byte, error) {
	return runTimeout(ctx, 3*time.Second, name, args...)
}

func runTimeout(ctx context.Context, timeout time.Duration, name string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	var out limitedBuffer
	cmd.Stdout, cmd.Stderr = &out, &out
	err := cmd.Run()
	if ctx.Err() != nil {
		return out.data, ctx.Err()
	}
	return out.data, err
}

type limitedBuffer struct{ data []byte }

func (b *limitedBuffer) Write(p []byte) (int, error) {
	n := len(p)
	if left := 2*1024*1024 - len(b.data); left > 0 {
		b.data = append(b.data, p[:min(left, n)]...)
	}
	return n, nil
}

func (s *Scanner) Scan(ctx context.Context) Snapshot {
	return s.ScanModules(ctx, true, true, true)
}

// ScanModules skips disabled feature collectors, including terminal execution.
func (s *Scanner) ScanModules(ctx context.Context, tools, startup, environment bool) Snapshot {
	var snap Snapshot
	local := *s
	if runtime.GOOS == "darwin" && (tools || environment) {
		env, err := CaptureTerminal(ctx, s.Env)
		if err == nil {
			local.Env = env
			snap.TerminalRead = true
			snap.TerminalEnv = env
		} else {
			snap.TerminalError = err.Error()
		}
	}
	var wg sync.WaitGroup
	var toolsIssues, startupIssues []Issue
	if tools {
		wg.Go(func() { snap.Tools, toolsIssues = local.scanTools(ctx) })
	}
	if startup {
		wg.Go(func() { snap.Startups, startupIssues = s.scanStartups(ctx) })
	}
	if environment {
		wg.Go(func() {
			snap.Variables, snap.Paths, snap.Sources = local.scanEnvironment()
			if snap.TerminalRead {
				snap.Variables = TerminalVariables(local.Env, snap.Variables)
				snap.Paths = CheckPaths(local.env("PATH"))
			}
			snap.Shadows, _ = DiagnoseCommands(snap.Paths)
		})
	}
	wg.Wait()
	snap.Issues = append(toolsIssues, startupIssues...)
	for _, p := range snap.Paths {
		if p.Empty {
			snap.Issues = append(snap.Issues, Issue{"命令搜索目录为空", "请为命令搜索目录填写完整路径。", "environment"})
		} else if !p.Exists {
			snap.Issues = append(snap.Issues, Issue{"命令搜索目录不存在", p.Path, "environment"})
		} else if p.Duplicate {
			snap.Issues = append(snap.Issues, Issue{"命令搜索目录重复", p.Path, "environment"})
		}
	}
	seen := map[string]bool{}
	unique := snap.Issues[:0]
	for _, issue := range snap.Issues {
		key := issue.Title + "\x00" + issue.Detail
		if !seen[key] {
			unique = append(unique, issue)
			seen[key] = true
		}
	}
	snap.Issues = unique
	snap.Updated = time.Now()
	return snap
}

func (s *Scanner) env(name string) string {
	for _, v := range s.Env {
		if k, value, ok := strings.Cut(v, "="); ok && k == name {
			return value
		}
	}
	return ""
}

func (s *Scanner) scanTools(ctx context.Context) ([]Tool, []Issue) {
	defs := []struct {
		name, cmd string
		args      []string
	}{
		{"Android SDK", "adb", []string{"version"}}, {"Go", "go", []string{"version"}}, {"Node.js", "node", []string{"--version"}},
		{"Python", "python3", []string{"--version"}}, {"Java / JDK", "java", []string{"-version"}},
		{"Rust", "rustc", []string{"--version"}}, {"Cargo", "cargo", []string{"--version"}},
		{"Git", "git", []string{"--version"}}, {"Homebrew", "brew", []string{"--version"}},
		{"Bun", "bun", []string{"--version"}}, {"Deno", "deno", []string{"--version"}},
	}
	dirs := filepath.SplitList(s.env("PATH"))
	extra := []string{"/opt/homebrew/bin", "/usr/local/bin", "/usr/local/go/bin", "/usr/bin", filepath.Join(s.Home, ".cargo/bin"), filepath.Join(s.Home, "go/bin")}
	for _, d := range extra {
		if !slices.Contains(dirs, d) {
			dirs = append(dirs, d)
		}
	}
	patterns := []string{
		filepath.Join(s.Home, ".nvm/versions/node/*/bin"), filepath.Join(s.Home, ".sdkman/candidates/*/*/bin"), filepath.Join(s.Home, ".asdf/installs/*/*/bin"), filepath.Join(s.Home, "sdk/go*/bin"), filepath.Join(s.Home, "Library/Android/sdk/platform-tools"), filepath.Join(s.Home, ".pyenv/versions/*/bin"),
		filepath.Join(s.Home, ".local/share/mise/installs/*/*/bin"), "/Library/Java/JavaVirtualMachines/*/Contents/Home/bin",
		filepath.Join(s.Home, "Library/Java/JavaVirtualMachines/*/Contents/Home/bin"),
	}
	for _, p := range patterns {
		if matches, err := filepath.Glob(p); err == nil {
			dirs = append(dirs, matches...)
		}
	}
	var tools []Tool
	var issues []Issue
	for _, d := range defs {
		seen := map[string]bool{}
		activePath := ""
		for _, dir := range filepath.SplitList(s.env("PATH")) {
			if dir != "" && executable(filepath.Join(dir, d.cmd)) {
				activePath, _ = filepath.EvalSymlinks(filepath.Join(dir, d.cmd))
				break
			}
		}
		for _, dir := range dirs {
			if ctx.Err() != nil {
				break
			}
			if dir == "" {
				continue
			}
			p := filepath.Join(dir, d.cmd)
			if !executable(p) {
				continue
			}
			// macOS's launcher does not identify an installed JDK. The actual
			// JavaVirtualMachines directories are scanned independently.
			if p == "/usr/bin/java" {
				continue
			}
			real, err := filepath.EvalSymlinks(p)
			if err != nil {
				real = p
			}
			if seen[real] {
				continue
			}
			seen[real] = true
			var out []byte
			var queryErr error
			out, queryErr = Run(ctx, p, d.args...)
			version := strings.TrimSpace(strings.SplitN(string(out), "\n", 2)[0])
			if d.name == "Android SDK" {
				if data, e := os.ReadFile(filepath.Join(filepath.Dir(p), "source.properties")); e == nil {
					for _, line := range strings.Split(string(data), "\n") {
						if key, v, ok := strings.Cut(line, "="); ok && strings.TrimSpace(key) == "Pkg.Revision" {
							version = strings.TrimSpace(v)
						}
					}
				}
			}
			note := ""
			if queryErr != nil {
				version = "版本查询失败"
				note = "可能是系统占位命令、缺失的运行时或查询超时。"
			}
			if len(version) > 160 {
				version = version[:160]
			}
			source := "本机安装"
			if strings.Contains(real, "/Cellar/") {
				source = "Homebrew"
			}
			if strings.Contains(p, "/.nvm/") {
				source = "nvm"
			}
			if strings.Contains(p, "/.pyenv/") {
				source = "pyenv"
			}
			tools = append(tools, Tool{ID: p, Name: d.name, Version: version, Path: p, RealPath: real, Source: source, Note: note, Active: real == activePath})
		}
	}
	sort.SliceStable(tools, func(i, j int) bool { return tools[i].Name < tools[j].Name })
	return tools, issues
}

func executable(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir() && st.Mode()&0111 != 0
}

var disabledRE = regexp.MustCompile(`"([^"]+)"\s*=>\s*(true|false)`)

func parseDisabled(text string) map[string]bool {
	out := map[string]bool{}
	for _, m := range disabledRE.FindAllStringSubmatch(text, -1) {
		out[m[1]] = m[2] == "true"
	}
	return out
}

type startupRoot struct {
	path, kind, domain string
	editable           bool
}

func startupRoots(home, gui string) []startupRoot {
	return []startupRoot{
		{filepath.Join(home, "Library/LaunchAgents"), "用户后台项", gui, true},
		{"/Library/LaunchAgents", "全局后台项", gui, false},
		{"/Library/LaunchDaemons", "全局守护进程", "system", false},
	}
}

func (s *Scanner) scanStartups(ctx context.Context) ([]Startup, []Issue) {
	if runtime.GOOS != "darwin" {
		return nil, []Issue{{"当前平台尚未支持启动项扫描", "首版针对 macOS。", "startup"}}
	}
	gui := "gui/" + strconv.Itoa(os.Getuid())
	disabled := map[string]map[string]bool{}
	known := map[string]bool{}
	for _, domain := range []string{gui, "system"} {
		out, err := Run(ctx, "/bin/launchctl", "print-disabled", domain)
		if err == nil {
			disabled[domain] = parseDisabled(string(out))
			known[domain] = true
		}
	}
	running := map[string]int{}
	out, err := Run(ctx, "/bin/launchctl", "list")
	if err == nil {
		for _, line := range strings.Split(string(out), "\n") {
			f := strings.Fields(line)
			if len(f) != 3 || f[2] == "Label" {
				continue
			}
			pid, _ := strconv.Atoi(f[0])
			running[f[2]] = pid
		}
	}
	roots := startupRoots(s.Home, gui)
	var items []Startup
	var nativeFiles = map[string]systemprobe.LaunchFile{}
	if reader, e := systemprobe.NewStartupFiles(); e == nil {
		dirs := []string{}
		for _, root := range roots {
			dirs = append(dirs, root.path)
		}
		if list, e := reader.Read(ctx, dirs); e == nil {
			for _, f := range list {
				nativeFiles[f.Path] = f
			}
		}
	}
	var issues []Issue
	for _, root := range roots {
		files, err := os.ReadDir(root.path)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			issues = append(issues, Issue{"无法读取启动项目录", root.path, "startup"})
			continue
		}
		for _, f := range files {
			if ctx.Err() != nil {
				break
			}
			if f.IsDir() || strings.HasPrefix(f.Name(), ".") || !strings.EqualFold(filepath.Ext(f.Name()), ".plist") {
				continue
			}
			p := filepath.Join(root.path, f.Name())
			var data []byte
			var err error
			nativeFile, nativeRead := nativeFiles[p]
			if !nativeRead {
				data, err = Run(ctx, "/usr/bin/plutil", "-convert", "json", "-o", "-", p)
			}
			var plist struct {
				Label, Program   string
				ProgramArguments []string
				Disabled         bool
				RunAtLoad        bool
				KeepAlive        json.RawMessage
			}
			if nativeRead && nativeFile.Valid {
				plist.Label, plist.Program, plist.Disabled = nativeFile.Label, nativeFile.Executable, nativeFile.Disabled
			} else if nativeRead {
				err = fmt.Errorf("invalid plist")
			} else {
				err = json.Unmarshal(data, &plist)
			}
			if err != nil || plist.Label == "" {
				issues = append(issues, Issue{"启动项配置无法解析", p, "startup"})
				items = append(items, Startup{ID: p, Name: strings.TrimSuffix(f.Name(), ".plist"), Kind: root.kind, Path: p, Domain: root.domain, Status: "配置无法读取", Note: "配置损坏、链接失效或当前权限不足。请查看原始文件。"})
				continue
			}
			exe := plist.Program
			if exe == "" && len(plist.ProgramArguments) > 0 {
				exe = plist.ProgramArguments[0]
			}
			enabled := !plist.Disabled
			if v, present := disabled[root.domain][plist.Label]; present {
				enabled = !v
			}
			status := "状态待确认"
			pid := 0
			if root.domain == gui {
				if v, loaded := running[plist.Label]; loaded {
					pid = v
					status = "已加载"
					if v > 0 {
						status = "运行中"
					}
				} else {
					status = "未加载"
				}
			}
			note := ""
			if exe != "" && filepath.IsAbs(exe) {
				if _, e := os.Stat(exe); os.IsNotExist(e) {
					note = "指向的程序已不存在"
					issues = append(issues, Issue{"启动项程序不存在", plist.Label + " · " + exe, "startup"})
				}
			}
			if !root.editable {
				note = strings.TrimSpace(note + " · 首版通过系统设置管理")
			}
			name := plist.Label
			if nativeFile.AppName != "" {
				name = nativeFile.AppName
			}
			runAtLoad, keepAlive := plist.RunAtLoad, string(plist.KeepAlive) == "true" || strings.HasPrefix(string(plist.KeepAlive), "{")
			if nativeRead {
				runAtLoad, keepAlive = nativeFile.RunAtLoad, nativeFile.KeepAlive
			}
			items = append(items, Startup{ID: p, Name: name, Label: plist.Label, Kind: root.kind, Path: p, Executable: exe, Domain: root.domain, Status: status, PID: pid, Enabled: enabled, EnabledKnown: known[root.domain], Editable: root.editable, Note: note, RunAtLoad: runAtLoad, KeepAlive: keepAlive})
		}
	}
	if login, err := s.ScanLoginApps(ctx); err == nil {
		items = append(items, login...)
	} else if ctx.Err() == nil {
		issues = append(issues, Issue{"登录应用暂不可读", "可在系统设置的登录项中查看。", "startup"})
	}
	sort.Slice(items, func(i, j int) bool { return items[i].Name < items[j].Name })
	return items, issues
}

// ScanLoginApps reads Open at Login without scripts, sfltool or authorization UI.
func (s *Scanner) ScanLoginApps(ctx context.Context) ([]Startup, error) { return ReadLoginItems(ctx) }

var assignmentRE = regexp.MustCompile(`^\s*(?:export\s+)?([A-Za-z_][A-Za-z0-9_]*)\s*=\s*(.*?)\s*$`)

func ParseAssignments(text, source string) []Variable {
	var out []Variable
	scan := bufio.NewScanner(strings.NewReader(text))
	scan.Buffer(make([]byte, 4096), 1024*1024)
	line := 0
	for scan.Scan() {
		line++
		m := assignmentRE.FindStringSubmatch(scan.Text())
		if len(m) != 3 {
			continue
		}
		value := m[2]
		literal := value != "" && !strings.ContainsAny(value, " \t$`\\;#&|<>(){}\"'")
		// Only literal assignments are displayed as decoded values; nothing is evaluated.
		if len(value) >= 2 && value[0] == '\'' && value[len(value)-1] == '\'' && !strings.ContainsRune(value[1:len(value)-1], '\'') {
			value = value[1 : len(value)-1]
			literal = true
		} else if len(value) >= 2 && value[0] == '"' && value[len(value)-1] == '"' && !strings.ContainsAny(value[1:len(value)-1], "$`\\\"") {
			value = value[1 : len(value)-1]
			literal = true
		}
		out = append(out, Variable{ID: fmt.Sprintf("%s:%d", source, line), Name: m[1], Value: value, Source: fmt.Sprintf("%s:%d", source, line), Scope: "终端配置文件", Literal: literal})
	}
	return out
}

func CheckPaths(value string) []PathEntry {
	seen := map[string]bool{}
	var out []PathEntry
	for i, p := range strings.Split(value, ":") {
		st, err := os.Stat(p)
		key := filepath.Clean(p)
		out = append(out, PathEntry{Index: i + 1, Path: p, Exists: err == nil && st.IsDir(), Duplicate: seen[key], Empty: p == ""})
		seen[key] = true
	}
	return out
}

func (s *Scanner) scanEnvironment() ([]Variable, []PathEntry, []Source) {
	var vars []Variable
	dir := s.env("ZDOTDIR")
	if dir == "" {
		dir = s.Home
	}
	var sources []Source
	for _, name := range []string{".zshenv", ".zprofile", ".zshrc", ".bash_profile", ".bashrc"} {
		p := filepath.Join(dir, name)
		data, err := os.ReadFile(p)
		if len(data) > 2*1024*1024 {
			data = data[:2*1024*1024]
		}
		assignments := ParseAssignments(string(data), p)
		sources = append(sources, Source{Path: p, Exists: err == nil, Assignments: len(assignments)})
		vars = append(vars, assignments...)
	}
	store := NewStore(s.Home)
	var paths []PathEntry
	if cfg, err := store.LoadConfig(); err == nil {
		for key, value := range cfg.Variables {
			vars = append(vars, Variable{ID: "managed:" + key, Name: key, Value: value, Source: store.ScriptPath(), Scope: "终端配置文件", Managed: true, Literal: true})
		}
		if len(cfg.Paths) > 0 {
			paths = CheckPaths(strings.Join(cfg.Paths, ":"))
		}
	}
	sort.Slice(vars, func(i, j int) bool {
		if vars[i].Name == vars[j].Name {
			return vars[i].Source < vars[j].Source
		}
		return vars[i].Name < vars[j].Name
	})
	return ConfiguredVariables(vars), paths, sources
}

func IsSensitive(name string) bool {
	n := strings.ToUpper(name)
	for _, word := range []string{"TOKEN", "SECRET", "PASSWORD", "PASSWD", "PRIVATE", "CREDENTIAL", "API_KEY", "ACCESS_KEY"} {
		if strings.Contains(n, word) {
			return true
		}
	}
	return false
}
