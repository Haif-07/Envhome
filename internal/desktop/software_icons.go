package desktop

import (
	"context"
	"envhome/internal/systemprobe"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"strings"
	"time"
)

type iconRequest struct {
	path, name string
	value      *ui.Signal[ui.ImageSource]
}
type softwareIcons struct {
	icons        map[string]*ui.Signal[ui.ImageSource]
	iconRequests chan iconRequest
	iconRead     func(context.Context, string, string) ([]byte, error)
	iconsStarted bool
}

func (a *App) initSoftwareIcons() {
	a.icons = map[string]*ui.Signal[ui.ImageSource]{}
	a.iconRequests = make(chan iconRequest, 256)
}
func (a *App) startSoftwareIcons(c *ui.Context) {
	if !a.Live || a.iconsStarted {
		return
	}
	a.iconsStarted = true
	ctx := a.panelCtx
	go func() {
		read := a.iconRead
		if read == nil {
			reader, err := systemprobe.NewApplicationIcons()
			if err != nil {
				return
			}
			read = reader.Read
		}
		for {
			select {
			case <-ctx.Done():
				return
			case request := <-a.iconRequests:
				readCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
				data, err := read(readCtx, request.path, request.name)
				cancel()
				if err != nil || len(data) == 0 || len(data) > 128<<10 {
					continue
				}
				bitmap, err := ui.DecodeBitmap(data)
				if err != nil {
					continue
				}
				c.Post(func() {
					if ctx.Err() == nil {
						request.value.Set(bitmap)
					}
				})
			}
		}
	}()
}
func (a *App) softwareIcon(path, name string, size float32) {
	key := path + "\x00" + strings.ToLower(name)
	value := a.icons[key]
	if value == nil {
		value = ui.NewSignal[ui.ImageSource](nil)
		if len(a.icons) < 256 {
			a.icons[key] = value
			if a.Live {
				a.iconRequests <- iconRequest{path, name, value}
			}
		}
	}
	ui.Box().Label(name+" 应用图标").Style(s.Width(size), s.Height(size), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
		ui.Show(func() bool { return value.Get() != nil }, func() { ui.Image(value).Style(s.Width(size), s.Height(size)) })
		ui.Show(func() bool { return value.Get() == nil }, func() {
			ui.Box().Style(s.Width(size), s.Height(size), s.Radius(6), s.Background(s.Palette.TextMuted.Alpha(.12)), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				ui.Icon(panelIcon("tools")).Style(s.Width(size*.64), s.Height(size*.64), s.TextColor(s.Palette.TextMuted))
			})
		})
	})
}
