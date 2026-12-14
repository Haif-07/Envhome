package desktop

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var developerButton = s.Of(s.Height(28), s.Padding(0, 9), s.Radius(7), s.FontSize(11), s.NoWrap(true))

func developerPage(content func()) {
	ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Padding(12, pageInset, 24), s.Gap(14)).Children(content)
}

// One panel contains the page's controls, list and optional expanded details.
func developerPanel(icon, title string, content func()) {
	developerPage(func() {
		color := moduleColor(icon)
		ui.Column().Label(title+"内容卡片").Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.MinWidth(0), s.Padding(16), s.Gap(12), s.Radius(16), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(color.Alpha(.2)), s.Overflow(s.Clip)).Children(content)
	})
}
func developerTableStyle() s.Attr {
	return s.Of(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Radius(0), s.BorderWidth(0), s.Background(s.Transparent), s.FontSize(12))
}
func developerSelection[T any, K comparable](rows *ui.ListElement[T, K]) {
	rows.SelectionColor(s.Palette.Accent.Alpha(.16)).SelectionTextColor(s.Palette.Text)
}
func developerRowName(icon, name string, color s.Color) {
	ui.Row().Style(s.Gap(8), s.MinWidth(0), s.Width(s.Fill), s.Align(s.Center)).Children(func() {
		ui.Box().Style(s.Width(24), s.Height(24), s.NoShrink(true), s.Radius(6), s.Background(color.Alpha(.11)), s.Align(s.Center), s.Justify(s.Center)).Children(func() { ui.Icon(panelIcon(icon)).Style(s.Width(14), s.Height(14), s.TextColor(color)) })
		ui.Text(name).Style(s.MinWidth(0), s.FontSize(12), s.FontWeight(s.Medium), s.NoWrap(true)).Tooltip(name)
	})
}
func developerExpanded(title string, close func(), body func()) {
	ui.Column().Style(s.Width(s.Fill), s.NoShrink(true), s.Gap(8), s.Padding(12, 4, 0), s.BorderWidth(1, 0, 0), s.BorderColor(s.Palette.Border)).Children(func() {
		developerListHeader(func() {
			ui.Text(title).Style(s.Grow(1), s.FontWeight(s.Medium))
			ui.Button("收起详情").Style(developerButton).OnClick(close)
		})
		ui.ScrollView().Style(s.Width(s.Fill), s.MaxHeight(140)).Children(func() { ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(body) })
	})
}
func developerListHeader(content func()) {
	ui.Row().Style(s.Width(s.Fill), s.NoShrink(true), s.MinHeight(32), s.Align(s.Center), s.Gap(8)).Children(content)
}
func developerBadge(label string, color s.Color) {
	ui.Text(label).Style(s.FontSize(11), s.FontWeight(s.Medium), s.TextColor(color), s.Background(color.Alpha(.1)), s.Padding(4, 7), s.Radius(6), s.NoWrap(true))
}
func developerField(label, value string) {
	ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(4)).Children(func() {
		ui.Text(label).Style(labelStyle)
		ui.Text(value).Selectable().Style(s.Width(s.Fill), s.FontSize(12), s.NoWrap(true)).Tooltip(value)
	})
}
func developerColor(name string) s.Color {
	switch name {
	case "Go", "GOPATH", "GOROOT":
		return s.Hex("#269caf")
	case "Node.js", "NODE_HOME", "npm", "pnpm":
		return s.Hex("#46946d")
	case "Java / JDK", "JAVA_HOME", "Gradle", "Maven":
		return s.Hex("#ce8545")
	case "Python", "PYTHONPATH":
		return s.Hex("#527dc5")
	case "Rust", "Cargo", "CARGO_HOME":
		return s.Hex("#bc755a")
	case "Android SDK", "Android ADB", "ANDROID_HOME", "ANDROID_SDK_ROOT":
		return s.Hex("#499b81")
	case "PATH":
		return s.Hex("#8874cc")
	}
	return moduleColor("environment")
}
