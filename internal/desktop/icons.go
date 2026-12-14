package desktop

import "github.com/egoist/mygo/ui"

var panelIcons = func() map[string]*ui.SVG {
	shapes := map[string]string{
		"up":          `<path d="m6 14 6-6 6 6"/>`,
		"down":        `<path d="m6 10 6 6 6-6"/>`,
		"customize":   `<path d="M4 7h16M4 17h16M8 4v6m8 4v6"/>`,
		"refresh":     `<path d="M21 3v5h-5"/><path d="M21 8a9 9 0 1 0 0 8"/>`,
		"clash":       `<path d="m3 7 4-4 4 4M7 3v14m14 0-4 4-4-4m4 4V7"/>`,
		"globe":       `<circle cx="12" cy="12" r="9"/><ellipse cx="12" cy="12" rx="4" ry="9"/><path d="M3 12h18"/>`,
		"sidebar":     `<rect x="3" y="4" width="18" height="16" rx="2"/><path d="M9 4v16M5 8h2m-2 4h2m-2 4h2"/>`,
		"minimize":    `<path d="M5 12h14"/>`,
		"maximize":    `<rect x="4" y="4" width="16" height="16" rx="1"/>`,
		"lightweight": `<path d="M5 4h14v3H5zM8 11v6m4-6v10m4-10v6"/>`,
		"energy":      `<path d="m13 2-8 12h6l-1 8 9-13h-7l1-7Z"/>`,
		"overview":    `<rect x="3" y="3" width="7" height="9" rx="1.5"/><rect x="14" y="3" width="7" height="5" rx="1.5"/><rect x="14" y="12" width="7" height="9" rx="1.5"/><rect x="3" y="16" width="7" height="5" rx="1.5"/>`,
		"projects":    `<path d="M3 7V5a2 2 0 0 1 2-2h5l2 3h7a2 2 0 0 1 2 2v11a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V7Z"/><path d="m9 11-3 3 3 3m6-6 3 3-3 3"/>`,
		"ports":       `<path d="M8 3v5m8-5v5M6 8h12v4a6 6 0 0 1-6 6v3m0-3a6 6 0 0 1-6-6"/>`,
		"tools":       `<path d="m12 3 8 5-8 5-8-5 8-5Zm-8 9 8 5 8-5m-16 5 8 5 8-5"/>`,
		"environment": `<path d="M8 3H5v18h3m8-18h3v18h-3M10 9l4 6m0-6-4 6"/>`,
		"startup":     `<path d="M12 3v9m-5-6a8 8 0 1 0 10 0"/>`,
		"history":     `<path d="M3 10a9 9 0 1 1 1 7M3 4v6h6m3-4v7l4 2"/>`,
		"settings":    `<path d="M10.02 5.08L10.33 2.55L13.67 2.55L13.98 5.08L15.49 5.70L17.51 4.14L19.86 6.49L18.30 8.51L18.92 10.02L21.45 10.33L21.45 13.67L18.92 13.98L18.30 15.49L19.86 17.51L17.51 19.86L15.49 18.30L13.98 18.92L13.67 21.45L10.33 21.45L10.02 18.92L8.51 18.30L6.49 19.86L4.14 17.51L5.70 15.49L5.08 13.98L2.55 13.67L2.55 10.33L5.08 10.02L5.70 8.51L4.14 6.49L6.49 4.14L8.51 5.70Z"/><circle cx="12" cy="12" r="3.2"/>`,
		"github":      `<path d="M9 19c-5 1-5-3-7-3m14 5v-4a3 3 0 0 0-1-2c4 0 6-2 6-5a6 6 0 0 0-2-4 5 5 0 0 0 0-4s-2 0-4 2a13 13 0 0 0-6 0C7 2 5 2 5 2a5 5 0 0 0 0 4 6 6 0 0 0-2 4c0 3 2 5 6 5a3 3 0 0 0-1 2v4"/>`,
		"docker":      `<path d="M3 12h15l3-3v5c0 4-4 7-9 7s-9-3-9-7v-2Z"/><path d="M6 12V8h4v4m0-4V4h4v8m0-4h4v4"/>`,
		"system":      `<path d="M3 12h4l3-8 4 16 3-8h4"/>`,
	}
	out := make(map[string]*ui.SVG, len(shapes))
	for name, body := range shapes {
		out[name] = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round">` + body + `</svg>`))
	}
	return out
}()

func panelIcon(name string) *ui.SVG { return panelIcons[name] }
