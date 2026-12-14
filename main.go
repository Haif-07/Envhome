package main

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"time"

	"envhome/internal/core"
	"envhome/internal/desktop"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

//go:embed resources/tray.png
var trayIcon []byte

// Native window verification is supplied only by the e2e build.
var checkNativeWindow func(*mygo.Window, *desktop.App)

func main() {
	scanner := core.NewScanner()
	if len(os.Args) > 1 && os.Args[1] == "--scan-summary" {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		snap := scanner.Scan(ctx)
		data, _ := json.MarshalIndent(map[string]any{"tools": len(snap.Tools), "startupItems": len(snap.Startups), "variables": len(snap.Variables), "pathEntries": len(snap.Paths), "issues": len(snap.Issues), "updated": snap.Updated}, "", "  ")
		fmt.Println(string(data))
		return
	}
	a := desktop.New(scanner, core.NewStore(scanner.Home), true)
	mygo.App.SetActivationPolicy(mygo.ActivationPolicyRegular)
	mygo.App.OnWindowAllClosed(func() {})
	quitting := false
	mygo.App.OnBeforeQuit(func(*mygo.QuitEvent) {
		quitting = true
		if err := a.FlushClash(); err != nil {
			log.Println("clash history save failed")
		}
		if err := a.FlushEnergy(); err != nil {
			log.Println("energy history save failed")
		}
	})
	mygo.App.OnQuitCanceled(func() { quitting = false })
	mygo.App.WhenReady(func() {
		var panel *mygo.Window
		var flyout *mygo.Window
		trayReady := false
		closeFlyout := func() {
			if flyout != nil {
				flyout.Close()
				flyout = nil
			}
		}
		a.ApplyWindowMode = func() {
			if a.Lightweight.Peek() && !trayReady {
				panel.Update(func() { a.Lightweight.Set(false); a.Error.Set("菜单栏暂不可用，无法进入轻量模式。") })
			}
			if a.Lightweight.Peek() {
				closeFlyout()
				panel.Hide()
				mygo.App.SetActivationPolicy(mygo.ActivationPolicyAccessory)
			} else {
				mygo.App.SetActivationPolicy(mygo.ActivationPolicyRegular)
				mygo.App.Show()
				if panel.IsMinimized() {
					panel.Restore()
				}
				panel.Show()
				panel.Focus()
			}
		}
		a.MinimizeWindow = func() { panel.Minimize() }
		a.ToggleMaximizeWindow = func() { panel.ToggleMaximize() }
		a.HidePanel = func() { panel.Update(func() { a.Lightweight.Set(true); a.ApplyWindowMode() }) }

		a.Quit = mygo.App.Quit
		panel = mygo.NewWindow(mygo.WindowOptions{Title: "Envhome", Hidden: true, Width: 1280, Height: 860, MinWidth: 1100, MinHeight: 680, StateKey: "dashboard", TitleBarStyle: mygo.TitleBarHiddenInset, TrafficLightPosition: &mygo.Point{X: 20, Y: 20}, Vibrancy: mygo.VibrancySidebar, Content: ui.View(a.View)})
		a.Window = panel
		panel.OnClose(func(e *mygo.CloseEvent) {
			if !quitting {
				e.PreventDefault()
				a.HidePanel()
			}
		})
		panel.OnMaximize(func() { panel.Update(func() { a.Maximized.Set(true) }) })
		panel.OnUnmaximize(func() { panel.Update(func() { a.Maximized.Set(false) }) })
		show := func() { closeFlyout(); panel.Update(func() { a.Lightweight.Set(false); a.ApplyWindowMode() }) }
		a.ShowDashboard = show
		mygo.App.OnActivate(func(visible bool) {
			if !visible && !a.Lightweight.Peek() && !panel.IsMinimized() {
				show()
			}
		})
		toggle := func() {
			if panel.IsVisible() && !panel.IsMinimized() {
				a.HidePanel()
			} else {
				show()
			}
		}

		tray, err := mygo.NewTray(mygo.TrayOptions{ID: "envhome-dashboard", Icon: trayIcon, IconIsTemplate: true, MonospacedTitle: true, ToolTip: "Envhome · 开发者面板"})
		if err != nil {
			// Keep a visible window and Dock entry if the menu-bar entry fails.
			log.Println("menu bar:", err)
			mygo.App.SetActivationPolicy(mygo.ActivationPolicyRegular)
		} else {
			trayReady = true
			menu := mygo.NewMenu([]*mygo.MenuItem{
				{Label: "打开完整面板", Click: func(*mygo.MenuItem, *mygo.Window) { show() }},
				{Label: "最小化窗口", Click: func(*mygo.MenuItem, *mygo.Window) {
					panel.Update(func() { a.Lightweight.Set(false); a.ApplyWindowMode(); panel.Minimize() })
				}},
				{Label: "最大化 / 恢复窗口", Click: func(*mygo.MenuItem, *mygo.Window) {
					panel.Update(func() { a.Lightweight.Set(false); a.ApplyWindowMode(); panel.ToggleMaximize() })
				}},
				{Label: "进入轻量模式", Click: func(*mygo.MenuItem, *mygo.Window) { a.HidePanel() }},
				mygo.Separator(),
				{Label: "退出 Envhome", Click: func(*mygo.MenuItem, *mygo.Window) { mygo.App.Quit() }},
			})

			a.TrayUpdate = func(title, tip string) { tray.SetTitle(title); tray.SetToolTip(tip) }
			a.ShowMenu = func() {
				if flyout != nil {
					flyout.Close()
					flyout = nil
					return
				}
				f := mygo.NewFlyout(mygo.FlyoutOptions{Tray: tray, Placement: mygo.PlacementBottom, Gap: 8, Width: 420, Height: 650, Focusable: true, Shadow: true, Vibrancy: mygo.VibrancyPopover, CornerRadius: 18, Content: ui.View(a.MenuView)})
				flyout = f
				f.OnClosed(func() {
					if flyout == f {
						flyout = nil
					}
				})
			}
			tray.OnClick(a.ShowMenu)
			tray.OnRightClick(func() {
				tray.SetMenu(menu)
				tray.PopUpMenu()
				tray.SetMenu(nil)
			})
			mygo.App.OnQuit(tray.Destroy)
		}
		if err := mygo.GlobalShortcut.Register("Alt+Shift+Space", toggle); err != nil {
			log.Println("global shortcut:", err)
			panel.Update(func() {
				a.Error.Set("快捷键 ⌥⇧Space 被占用或无法注册，可以从菜单栏打开面板。")
			})
		}
		mygo.App.OnQuit(mygo.GlobalShortcut.UnregisterAll)
		if err != nil || !a.Lightweight.Peek() {
			show()
		} else {
			a.ApplyWindowMode()
		}
		if checkNativeWindow != nil {
			checkNativeWindow(panel, a)
		}
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
