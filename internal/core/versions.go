package core

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type VersionState struct {
	Latest   map[string]string
	Warnings []string
	Updated  time.Time
	Loading  bool
}

var versionNumber = regexp.MustCompile(`[0-9]+\.[0-9]+(?:\.[0-9]+)?`)

func NewerVersion(latest, current string) bool {
	l, c := versionNumber.FindString(latest), versionNumber.FindString(current)
	if l == "" || c == "" {
		return false
	}
	a, b := strings.Split(l, "."), strings.Split(c, ".")
	for i := 0; i < 3; i++ {
		var x, y int
		if i < len(a) {
			x, _ = strconv.Atoi(a[i])
		}
		if i < len(b) {
			y, _ = strconv.Atoi(b[i])
		}
		if x != y {
			return x > y
		}
	}
	return false
}
func LatestVersions(ctx context.Context) VersionState {
	state := VersionState{Latest: map[string]string{}, Updated: time.Now()}
	client := &http.Client{Timeout: 8 * time.Second}
	get := func(target string, out any) error {
		req, err := http.NewRequestWithContext(ctx, "GET", target, nil)
		if err != nil {
			return err
		}
		req.Header.Set("User-Agent", "Envhome")
		res, err := client.Do(req)
		if err != nil {
			return err
		}
		defer res.Body.Close()
		if res.StatusCode != 200 {
			return fmt.Errorf("HTTP %d", res.StatusCode)
		}
		return json.NewDecoder(io.LimitReader(res.Body, 4<<20)).Decode(out)
	}
	var goVersions []struct {
		Version string
		Stable  bool
	}
	if get("https://go.dev/dl/?mode=json", &goVersions) == nil {
		for _, v := range goVersions {
			if v.Stable {
				state.Latest["Go"] = strings.TrimPrefix(v.Version, "go")
				break
			}
		}
	} else {
		state.Warnings = append(state.Warnings, "Go 新版检查失败")
	}
	var node []struct {
		Version string
		LTS     any
	}
	if get("https://nodejs.org/dist/index.json", &node) == nil {
		for _, v := range node {
			if _, ok := v.LTS.(string); ok {
				state.Latest["Node.js"] = strings.TrimPrefix(v.Version, "v")
				break
			}
		}
	} else {
		state.Warnings = append(state.Warnings, "Node LTS 检查失败")
	}
	var java struct{ Versions []struct{ Semver string } }
	if get("https://api.adoptium.net/v3/info/release_versions?release_type=ga&page_size=1&sort_order=DESC", &java) == nil && len(java.Versions) > 0 {
		state.Latest["Java / JDK"] = java.Versions[0].Semver
	} else {
		state.Warnings = append(state.Warnings, "JDK 新版检查失败")
	}
	var tags []struct{ Name string }
	if get("https://api.github.com/repos/git/git/tags?per_page=100", &tags) == nil {
		stable := regexp.MustCompile(`^v[0-9]+\.[0-9]+\.[0-9]+$`)
		for _, tag := range tags {
			if stable.MatchString(tag.Name) && (state.Latest["Git"] == "" || NewerVersion(tag.Name, state.Latest["Git"])) {
				state.Latest["Git"] = strings.TrimPrefix(tag.Name, "v")
			}
		}
	} else {
		state.Warnings = append(state.Warnings, "Git 新版检查失败")
	}

	req, _ := http.NewRequestWithContext(ctx, "GET", "https://dl.google.com/android/repository/repository2-1.xml", nil)
	if res, err := client.Do(req); err == nil {
		defer res.Body.Close()
		if res.StatusCode == 200 {
			data, _ := io.ReadAll(io.LimitReader(res.Body, 4<<20))
			var doc struct {
				Packages []struct {
					Path     string `xml:"path,attr"`
					Revision struct {
						Major int `xml:"major"`
						Minor int `xml:"minor"`
						Micro int `xml:"micro"`
					}
				} `xml:"remotePackage"`
			}
			if xml.Unmarshal(data, &doc) == nil {
				for _, p := range doc.Packages {
					if p.Path == "platform-tools" {
						state.Latest["Android SDK"] = fmt.Sprintf("%d.%d.%d", p.Revision.Major, p.Revision.Minor, p.Revision.Micro)
					}
				}
			}
		}
	}
	return state
}
func SwitchConfig(cfg ManagedConfig, t Tool) (ManagedConfig, error) {
	if !filepath.IsAbs(t.Path) || !executable(t.Path) {
		return cfg, errors.New("安装文件已不存在，请重新扫描")
	}
	if t.Name == "Java / JDK" && t.Path == "/usr/bin/java" {
		return cfg, errors.New("请选择实际的 JDK 安装")
	}
	cfg.Variables = cloneVariables(cfg.Variables)
	bin := filepath.Dir(t.Path)
	paths := []string{bin}
	for _, p := range cfg.Paths {
		if p != bin {
			paths = append(paths, p)
		}
	}
	cfg.Paths = paths
	switch t.Name {
	case "Java / JDK":
		cfg.Variables["JAVA_HOME"] = filepath.Dir(bin)
	case "Go":
		real := t.RealPath
		if real == "" {
			real = t.Path
		}
		if filepath.Base(filepath.Dir(real)) == "bin" {
			cfg.Variables["GOROOT"] = filepath.Dir(filepath.Dir(real))
		}
	case "Android SDK":
		cfg.Variables["ANDROID_HOME"] = filepath.Dir(bin)
		cfg.Variables["ANDROID_SDK_ROOT"] = filepath.Dir(bin)
	}
	return cfg, ValidateConfig(cfg)
}
func cloneVariables(v map[string]string) map[string]string {
	out := map[string]string{}
	for k, value := range v {
		out[k] = value
	}
	return out
}

func (s *Store) LoadVersionCache() (VersionState, error) {
	var state VersionState
	b, err := os.ReadFile(filepath.Join(s.Root(), "versions.json"))
	if os.IsNotExist(err) {
		return state, nil
	}
	if err != nil {
		return state, err
	}
	err = json.Unmarshal(b, &state)
	if state.Updated.After(time.Now()) || time.Since(state.Updated) > 24*time.Hour {
		return VersionState{}, nil
	}
	return state, err
}
func (s *Store) SaveVersionCache(state VersionState) error {
	if len(state.Latest) == 0 {
		return nil
	}
	b, err := json.Marshal(state)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err = os.MkdirAll(s.Root(), 0700); err != nil {
		return err
	}
	return atomicWrite(filepath.Join(s.Root(), "versions.json"), b, 0600)
}
