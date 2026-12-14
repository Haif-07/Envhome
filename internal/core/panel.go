package core

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
)

type PanelPreferences struct {
	GitHubConnected  bool     `json:"githubConnected"`
	DashboardCards   []string `json:"dashboardCards"`
	DashboardColumns int      `json:"dashboardColumns"`
	ProjectRoots     []string `json:"projectRoots"`
	Editor           string   `json:"editor"`
	MenuSections     []string `json:"menuSections"`
	MenuPanel        string   `json:"menuPanel"`
	TrayMetric       string   `json:"trayMetric"`
	Modules          []string `json:"modules"`
	Lightweight      bool     `json:"lightweight"`
	ClashController  string   `json:"clashController"`
	ClashSecret      string   `json:"clashSecret"`
	ClashConfigured  bool     `json:"clashConfigured"`
	SystemMetrics    []string `json:"systemMetrics"`
}

func (s *Store) LoadPanelPreferences() (PanelPreferences, error) {
	p := DefaultPanelPreferences()
	data, err := os.ReadFile(filepath.Join(s.Root(), "panel.json"))
	if os.IsNotExist(err) {
		return p, nil
	}
	if err != nil {
		return p, err
	}
	err = json.Unmarshal(data, &p)
	if err != nil {
		return DefaultPanelPreferences(), err
	}
	if p.DashboardCards == nil {
		p.DashboardCards = DefaultDashboardCards()
	}
	if p.Modules == nil {
		p.Modules = DefaultModules()
	}
	if p.SystemMetrics == nil {
		p.SystemMetrics = DefaultSystemMetrics()
	}
	if p.ClashController == "" {
		p.ClashController = "http://127.0.0.1:9090"
	}
	if len(p.MenuSections) == 0 {
		p.MenuSections = []string{"energy"}
	}
	if p.TrayMetric == "" {
		p.TrayMetric = "power"
	}
	if p.MenuPanel == "" {
		p.MenuPanel = "energy"
	}
	if p.Editor == "" {
		p.Editor = "Visual Studio Code"
	}
	if err := validatePanelPreferences(p); err != nil {
		return DefaultPanelPreferences(), err
	}
	p.DashboardCards = ExpandDashboardCards(p.DashboardCards)
	return p, nil
}

func DefaultPanelPreferences() PanelPreferences {
	return PanelPreferences{DashboardCards: DefaultDashboardCards(), Editor: "Visual Studio Code", MenuSections: []string{"energy"}, MenuPanel: "energy", TrayMetric: "power", Modules: DefaultModules(), SystemMetrics: DefaultSystemMetrics(), ClashController: "http://127.0.0.1:9090"}
}

func DefaultSystemMetrics() []string {
	return []string{"cpu", "memory", "disk", "network", "battery", "thermal", "info", "processes", "developer-disk"}
}

func validatePanelPreferences(p PanelPreferences) error {
	seenMetrics := map[string]bool{}
	for _, id := range p.SystemMetrics {
		valid := false
		for _, item := range DefaultSystemMetrics() {
			valid = valid || id == item
		}
		if !valid || seenMetrics[id] {
			return errors.New("系统指标无效或重复")
		}
		seenMetrics[id] = true
	}
	if p.MenuPanel != "" && p.MenuPanel != "energy" && p.MenuPanel != "github" && p.MenuPanel != "clash" {
		return errors.New("菜单栏面板无效")
	}
	seenCards := map[string]bool{}
	for _, id := range p.DashboardCards {
		if !ValidDashboardCard(id) || seenCards[id] {
			return errors.New("总览卡片无效或重复")
		}
		seenCards[id] = true
	}
	if p.DashboardColumns != 0 && p.DashboardColumns != 2 && p.DashboardColumns != 3 {
		return errors.New("总览列数无效")
	}
	for _, id := range p.Modules {
		if !ValidModule(id) {
			return errors.New("功能模块无效")
		}
	}
	if p.ClashController != "" {
		if _, err := ValidateClashController(p.ClashController); err != nil {
			return err
		}
	}
	allowed := map[string]bool{"energy": true, "system": true, "projects": true, "ports": true, "docker": true, "github": true, "clash": true}
	for _, item := range p.MenuSections {
		if !allowed[item] {
			return errors.New("菜单栏内容无效")
		}
	}
	if p.TrayMetric != "" && p.TrayMetric != "power" && p.TrayMetric != "cpu" && p.TrayMetric != "icon" {
		return errors.New("菜单栏指标无效")
	}
	for _, root := range p.ProjectRoots {
		if !filepath.IsAbs(root) {
			return errors.New("项目目录必须使用完整路径")
		}
	}
	if p.Editor != "Visual Studio Code" && p.Editor != "Zed" && p.Editor != "GoLand" {
		return errors.New("请选择支持的编辑器")
	}
	return nil
}

func (s *Store) SavePanelPreferences(p PanelPreferences) error {
	if err := validatePanelPreferences(p); err != nil {
		return err
	}
	data, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := os.MkdirAll(s.Root(), 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(s.Root(), ".panel-*.json")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(data); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), filepath.Join(s.Root(), "panel.json"))
}

func DefaultDashboardCards() []string {
	return ExpandDashboardCards([]string{"energy", "system", "github", "tools", "environment", "startup", "projects", "ports", "docker", "clash"})
}

func SystemDashboardCards() []string {
	return []string{"system-cpu", "system-memory", "system-disk", "system-network", "system-battery", "system-thermal", "system-info"}
}

func DashboardModule(id string) string {
	for _, metric := range SystemDashboardCards() {
		if id == metric {
			return "system"
		}
	}
	return id
}

func ValidDashboardCard(id string) bool { return ValidModule(DashboardModule(id)) }

// Preserve the position of the old combined system card and explicit empty layouts.
func ExpandDashboardCards(cards []string) []string {
	out := make([]string, 0, len(cards))
	seen := map[string]bool{}
	for _, id := range cards {
		ids := []string{id}
		if id == "system" {
			ids = SystemDashboardCards()
		}
		for _, item := range ids {
			if !seen[item] {
				out = append(out, item)
				seen[item] = true
			}
		}
	}
	return out
}
