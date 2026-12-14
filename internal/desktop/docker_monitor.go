package desktop

import (
	"context"
	"envhome/internal/core"
	"github.com/egoist/mygo/ui"
	"time"
)

func (a *App) dockerWorker(c *ui.Context) {
	ctx := a.panelCtx
	client := &core.DockerClient{Home: a.Scanner.Home}
	timer := time.NewTimer(0)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		case <-a.dockerWake:
		}
		moduleCtx := a.moduleContext("docker")
		if moduleCtx == nil {
			stopTimer(timer)
			continue
		}
		readCtx, cancel := context.WithTimeout(moduleCtx, 18*time.Second)
		state := client.Read(readCtx)
		cancel()
		c.Post(func() {
			if ctx.Err() == nil && moduleCtx.Err() == nil {
				a.Docker.Set(state)
			}
		})
		interval := 15 * time.Second
		if !a.systemVisible.Load() {
			interval = time.Minute
		}
		resetTimer(timer, interval)
	}
}
