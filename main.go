package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"time"

	"envora/internal/core"
	"envora/internal/desktop"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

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
	mygo.App.WhenReady(func() {
		mygo.NewWindow(mygo.WindowOptions{Title: "Envora", Width: 1280, Height: 820, MinWidth: 1100, MinHeight: 680, StateKey: "main", Content: ui.View(a.View)})
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
