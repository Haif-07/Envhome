package desktop

import (
	"slices"
	"strings"

	"envhome/internal/core"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type dashboardPreferences struct {
	DashboardCards, DashboardDraft          *ui.Signal[[]string]
	DashboardColumns, DashboardDraftColumns *ui.Signal[int]
	EditingDashboard                        *ui.Signal[bool]
}

func (a *App) initDashboard(p core.PanelPreferences) {
	a.DashboardCards = ui.NewSignalFunc(core.ExpandDashboardCards(p.DashboardCards), nil)
	a.DashboardDraft = ui.NewSignalFunc([]string{}, nil)
	a.DashboardColumns = ui.NewSignal(p.DashboardColumns)
	a.DashboardDraftColumns = ui.NewSignal(0)
	a.EditingDashboard = ui.NewSignal(false)
}
func (a *App) openDashboardEditor() {
	a.DashboardDraft.Set(slices.Clone(a.DashboardCards.Peek()))
	a.DashboardDraftColumns.Set(a.DashboardColumns.Peek())
	a.EditingDashboard.Set(true)
}
func (a *App) toggleDashboardDraft(id string, on bool) {
	cards := slices.Clone(a.DashboardDraft.Peek())
	if on && !slices.Contains(cards, id) {
		cards = append(cards, id)
	}
	if !on {
		cards = slices.DeleteFunc(cards, func(v string) bool { return v == id })
	}
	a.DashboardDraft.Set(cards)
}
func (a *App) moveDashboardDraft(id string, delta int) {
	cards := slices.Clone(a.DashboardDraft.Peek())
	index := slices.Index(cards, id)
	next := index + delta
	if index < 0 || next < 0 || next >= len(cards) {
		return
	}
	cards[index], cards[next] = cards[next], cards[index]
	a.DashboardDraft.Set(cards)
}

type dashboardDrag struct{ ID string }

func (a *App) dropDashboardDraft(id, target string, after bool) {
	cards := slices.Clone(a.DashboardDraft.Peek())
	from, to := slices.Index(cards, id), slices.Index(cards, target)
	if from < 0 || to < 0 || from == to {
		return
	}
	cards = slices.Delete(cards, from, from+1)
	to = slices.Index(cards, target)
	if after {
		to++
	}
	cards = slices.Insert(cards, to, id)
	a.DashboardDraft.Set(cards)
}
func (a *App) dashboardColumnCount(width float32) int {
	if cols := a.DashboardColumns.Get(); cols != 0 {
		return cols
	}
	available := width
	if !a.SidebarCollapsed.Get() {
		available -= sidebarWidth
	}
	if available < 960 {
		return 2
	}
	return 3
}
func (a *App) dashboardDialog() {
	ui.Dialog(a.EditingDashboard, func(panel ui.Element) {
		panel.Label("自定义总览").Style(s.Width(480), s.Height(620), s.Padding(20), s.Gap(16), s.Radius(12))
		ui.Text("自定义总览").Style(s.FontSize(18), s.FontWeight(s.Semibold))
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.NoShrink(true)).Children(func() {
			ui.Text("布局").Style(s.Grow(1), s.FontSize(13))
			for _, item := range []struct {
				count int
				label string
			}{{0, "自动"}, {2, "两列"}, {3, "三列"}} {
				ui.Button(item.label).Style(s.Height(30), s.Radius(7), s.When(func() bool { return a.DashboardDraftColumns.Get() == item.count }, s.Background(s.Palette.Accent.Alpha(.15)), s.TextColor(s.Palette.Accent))).OnClick(func() { a.DashboardDraftColumns.Set(item.count) })
			}
		})
		ui.Text("勾选要展示的模块，拖动左侧手柄调整顺序。").Style(muted, s.FontSize(12))
		order := ui.NewMemoFunc(func() []string {
			ids := slices.Clone(a.DashboardDraft.Get())
			for _, id := range core.DefaultDashboardCards() {
				if !slices.Contains(ids, id) {
					ids = append(ids, id)
				}
			}
			return ids
		}, func(x, y []string) bool { return slices.Equal(x, y) })
		ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0)).Children(func() {
			ui.For(order, func(id string) string { return id }, func(id string) {
				over := ui.NewSignal(false)
				var row ui.Element
				ui.Row().Ref(&row).Key("dashboard-order-"+id).Label("总览模块 · "+dashboardName(id)).Style(s.Width(s.Fill), s.Padding(10, 4), s.Gap(8), s.Align(s.Center), s.BorderWidth(0, 0, 1, 0), s.BorderColor(s.Palette.Border), s.When(over, s.Background(s.Palette.Accent.Alpha(.12)))).OnDrop(func(v dashboardDrag, at ui.Point) { a.dropDashboardDraft(v.ID, id, at.Y >= row.Bounds().Center().Y) }).OnDragOver(func(_ dashboardDrag, entered bool) { over.Set(entered) }).Children(func() {
					ui.Box().Label("拖动"+dashboardName(id)).Key("dashboard-drag-"+id).Style(s.Width(24), s.Height(28), s.Align(s.Center), s.Justify(s.Center)).DragFrom(func() any {
						if !slices.Contains(a.DashboardDraft.Peek(), id) {
							return nil
						}
						return dashboardDrag{ID: id}
					}).Children(func() { ui.Text("⠿").Style(muted, s.FontSize(22)) })
					on := ui.NewSignal(slices.Contains(a.DashboardDraft.Peek(), id))
					ui.Watch(func() bool { return slices.Contains(a.DashboardDraft.Get(), id) }, func(v, _ bool) { on.Set(v) })
					available := func() bool {
						if metric, ok := strings.CutPrefix(id, "system-"); ok {
							return a.systemMetricEnabled(metric)
						}
						return a.enabled(core.DashboardModule(id))
					}
					ui.Checkbox(on, dashboardName(id)).Label("显示"+dashboardName(id)+"卡片").Key("dashboard-card-"+id).Style(s.Grow(1), s.FontSize(13)).Disabled(func() bool { return !available() }).OnChange(func() { a.toggleDashboardDraft(id, on.Peek()) })
					ui.Show(func() bool { return !available() }, func() { ui.Text("设置中已关闭").Style(muted, s.FontSize(11)) })
					iconButton("上移"+dashboardName(id), "up", func() { a.moveDashboardDraft(id, -1) }).Disabled(func() bool { return slices.Index(a.DashboardDraft.Get(), id) <= 0 })
					iconButton("下移"+dashboardName(id), "down", func() { a.moveDashboardDraft(id, 1) }).Disabled(func() bool {
						index := slices.Index(a.DashboardDraft.Get(), id)
						return index < 0 || index == len(a.DashboardDraft.Get())-1
					})
				})
			})
		})
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.NoShrink(true)).Children(func() {
			ui.Button("恢复默认").Style(s.Height(30), s.Radius(7)).OnClick(func() { a.DashboardDraft.Set(core.DefaultDashboardCards()); a.DashboardDraftColumns.Set(0) })
			ui.Box().Style(s.Grow(1))
			ui.Button("取消").Style(s.Height(30), s.Radius(7)).OnClick(func() { a.EditingDashboard.Set(false) })
			ui.PrimaryButton("完成").Style(s.Height(30), s.Radius(7)).OnClick(func() {
				a.DashboardCards.Set(slices.Clone(a.DashboardDraft.Peek()))
				a.DashboardColumns.Set(a.DashboardDraftColumns.Peek())
				a.EditingDashboard.Set(false)
				a.savePreferences(ui.Current())
			})
		})
	})
}
