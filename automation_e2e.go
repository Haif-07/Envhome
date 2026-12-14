//go:build e2e

package main

import (
	"encoding/json"
	"envhome/internal/desktop"
	"github.com/egoist/mygo"
	_ "github.com/egoist/mygo/plugins/automation"
	"os"
	"time"
)

func init() {
	path := os.Getenv("ENVHOME_WINDOW_CHECK")
	if path == "" {
		return
	}
	checkNativeWindow = func(w *mygo.Window, a *desktop.App) {
		results := []map[string]any{}
		record := func(name string, ok bool) {
			results = append(results, map[string]any{"check": name, "passed": ok, "visible": w.IsVisible(), "lightweight": a.Lightweight.Peek(), "policy": mygo.App.ActivationPolicy()})
		}
		stages := []func(){
			func() {
				a.ShowDashboard()
				if w.IsMaximized() {
					w.Unmaximize()
				}
			},
			func() { a.ToggleMaximizeWindow() },
			func() { record("native-maximize", w.IsMaximized()); a.ToggleMaximizeWindow() },
			func() { record("native-unmaximize", !w.IsMaximized()); a.MinimizeWindow() },
			func() { record("native-minimize", w.IsMinimized()); a.ShowDashboard() },
			func() { record("restore-from-minimize", !w.IsMinimized() && w.IsVisible()); a.HidePanel() },
			func() {
				record("lightweight-hidden-and-no-dock", !w.IsVisible() && a.Lightweight.Peek() && mygo.App.ActivationPolicy() == mygo.ActivationPolicyAccessory)
				a.ShowMenu()
			},
			func() {
				popup := false
				for _, other := range mygo.Windows() {
					if other != w && other.IsVisible() {
						popup = true
					}
				}
				record("menu-flyout-in-lightweight", popup)
				a.ShowDashboard()
			},
			func() {
				record("return-to-regular-window", w.IsVisible() && !a.Lightweight.Peek() && mygo.App.ActivationPolicy() == mygo.ActivationPolicyRegular)
				data, _ := json.MarshalIndent(results, "", "  ")
				os.WriteFile(path, data, 0600)
			},
		}
		var next func(int)
		next = func(i int) {
			if i >= len(stages) {
				return
			}
			time.AfterFunc(700*time.Millisecond, func() { w.Update(func() { stages[i](); next(i + 1) }) })
		}
		next(0)
	}
}
