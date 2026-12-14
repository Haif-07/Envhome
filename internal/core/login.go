package core

import (
	"context"
	"envhome/internal/systemprobe"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

var loginUID = regexp.MustCompile(`Records for UID (-?[0-9]+)`)

func ParseLoginItems(text string, uid int) []Startup {
	var out []Startup
	fields := map[string]string{}
	allowed := false
	flush := func() {
		if !allowed {
			return
		}
		kind := fields["Type"]
		if !strings.HasPrefix(kind, "app ") && !strings.Contains(kind, "agent") && !strings.Contains(kind, "daemon") && !strings.Contains(kind, "login item") {
			return
		}
		u, err := url.Parse(fields["URL"])
		if err != nil || u.Scheme != "file" {
			return
		}
		path := u.Path
		enabled := strings.Contains(fields["Disposition"], "[enabled,")
		status := "已禁用"
		if enabled {
			status = "已启用"
		}
		out = append(out, Startup{ID: "login:" + fields["UUID"], Name: fields["Name"], Label: fields["Identifier"], Kind: "登录应用", Path: path, Executable: fields["Executable Path"], Status: status, Enabled: enabled, EnabledKnown: true, Note: "来源：" + fields["Developer Name"] + " · 在系统设置中管理"})
	}
	for _, line := range strings.Split(text, "\n") {
		if m := loginUID.FindStringSubmatch(line); len(m) > 0 {
			flush()
			fields = map[string]string{}
			v, _ := strconv.Atoi(m[1])
			allowed = v == uid || v == -2 || v == 0
			continue
		}
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "UUID:") {
			flush()
			fields = map[string]string{}
		}
		key, value, ok := strings.Cut(line, ":")
		if ok {
			fields[key] = strings.TrimSpace(value)
		}
	}
	flush()
	return out
}

// StartupApplicationPath identifies apps, excluding embedded helpers and updaters.
// This follows Birth's distinction between everyday login apps and background jobs.
func StartupApplicationPath(item Startup, home string) string {
	if item.Kind == "登录应用" {
		return item.Path
	}
	if item.Domain == "system" || (!item.RunAtLoad && !item.KeepAlive) {
		return ""
	}
	i := strings.Index(item.Executable, ".app/")
	if i < 0 {
		return ""
	}
	bundle := item.Executable[:i] + ".app"
	mainDir := bundle + "/Contents/MacOS/"
	if !strings.HasPrefix(item.Executable, mainDir) || strings.Contains(strings.TrimPrefix(item.Executable, mainDir), "/") {
		return ""
	}
	if !strings.HasPrefix(bundle, "/Applications/") && !strings.HasPrefix(bundle, home+"/Applications/") {
		return ""
	}
	return bundle
}

func StartupApplications(items []Startup, home string) []Startup {
	var out []Startup
	seen := map[string]bool{}
	// Prefer the real Open at Login record to another mechanism for the same app.
	for _, login := range []bool{true, false} {
		for _, item := range items {
			if (item.Kind == "登录应用") != login {
				continue
			}
			path := StartupApplicationPath(item, home)
			if path == "" || seen[path] {
				continue
			}
			seen[path] = true
			out = append(out, item)
		}
	}
	return out
}
func ReadLoginItems(ctx context.Context) ([]Startup, error) {
	reader, err := systemprobe.NewLoginApps()
	if err != nil {
		return nil, fmt.Errorf("登录应用暂不可读，可在系统设置中查看")
	}
	apps, err := reader.Read(ctx)
	if err != nil {
		return nil, err
	}
	var items []Startup
	for _, app := range apps {
		items = append(items, Startup{ID: "login:" + app.Path, Name: app.Name, Kind: "登录应用", Path: app.Path,
			Status: "登录时打开", Enabled: true, EnabledKnown: true, Note: "在系统设置中管理"})
	}
	return items, nil
}
