package core

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

type ShadowCommand struct {
	Name, Active string
	Hidden       []string
}

func CaptureTerminal(ctx context.Context, env []string) ([]string, error) {
	ctx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "/bin/zsh", "-lic", `/usr/bin/printf '\000ENVHOME_START\000'; /usr/bin/env -0; /usr/bin/printf '\000ENVHOME_END\000'`)
	clean := []string{"PATH=/usr/bin:/bin:/usr/sbin:/sbin", "TERM=xterm-256color"}
	for _, line := range env {
		key, _, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		switch key {
		case "HOME", "USER", "LOGNAME", "SHELL", "LANG", "TMPDIR", "SSH_AUTH_SOCK", "ZDOTDIR":
			clean = append(clean, line)
		default:
			if strings.HasPrefix(key, "LC_") {
				clean = append(clean, line)
			}
		}
	}
	cmd.Env = clean
	var output limitedBuffer
	cmd.Stdout = &output
	cmd.Stderr = &output
	if err := cmd.Run(); err != nil {
		return nil, errors.New("终端配置读取失败或超时，请检查 zsh 配置")
	}
	data := string(output.data)
	_, data, ok := strings.Cut(data, "\x00ENVHOME_START\x00")
	if !ok {
		return nil, errors.New("终端没有返回环境变量")
	}
	data, _, ok = strings.Cut(data, "\x00ENVHOME_END\x00")
	if !ok {
		return nil, errors.New("终端环境数据不完整")
	}
	out := []string{}
	for _, line := range strings.Split(data, "\x00") {
		if name, _, ok := strings.Cut(line, "="); ok && variableName.MatchString(name) {
			out = append(out, line)
		}
	}
	return out, nil
}
func TerminalVariables(env []string, configured []Variable) []Variable {
	saved := map[string]Variable{}
	for _, v := range ConfiguredVariables(configured) {
		saved[v.Name] = v
	}
	out := []Variable{}
	for _, line := range env {
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		v := Variable{ID: "terminal:" + key, Name: key, Value: value, Source: "终端", Scope: "终端", Literal: true}
		if cfg, ok := saved[key]; ok {
			v.Managed = cfg.Managed
			v.Source = cfg.Source
		}
		out = append(out, v)
		delete(saved, key)
	}
	for _, v := range saved {
		out = append(out, v)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}
func DiagnoseCommands(paths []PathEntry) ([]ShadowCommand, bool) {
	seen := map[string][]string{}
	count := 0
	truncated := false
	for _, entry := range paths {
		if !entry.Exists || entry.Empty || entry.Duplicate {
			continue
		}
		files, err := os.ReadDir(entry.Path)
		if err != nil {
			continue
		}
		for _, file := range files {
			count++
			if count > 20000 {
				truncated = true
				break
			}
			if file.IsDir() {
				continue
			}
			p := filepath.Join(entry.Path, file.Name())
			if executable(p) {
				seen[file.Name()] = append(seen[file.Name()], p)
			}
		}
		if truncated {
			break
		}
	}
	out := []ShadowCommand{}
	for name, files := range seen {
		if len(files) > 1 {
			out = append(out, ShadowCommand{Name: name, Active: files[0], Hidden: files[1:]})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, truncated
}
