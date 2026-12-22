package settingsview

import (
	"image"

	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

const sidebarHelp = "Unticked, a window's button shows on its strip only while it is open; its key and Search still open it."

const sidebarPerLine = 3

const sidebarColumn unit.Dp = 150

type sidebarTick struct {
	key, title string
	on         bool
	click      widget.Clickable
}

func (s *SettingsState) seedSidebar(st core.Settings) {
	if len(s.sidebar) == 0 {
		for _, w := range core.SidebarOrder() {
			s.sidebar = append(s.sidebar, &sidebarTick{key: w.Key, title: w.Title})
		}
	}
	for _, t := range s.sidebar {
		t.on = st.InSidebar(t.key)
	}
}

func (u *SettingsView) sidebarTicks(gtx layout.Context) layout.Dimensions {
	ticks := u.Settings.sidebar
	for _, t := range ticks {
		if t.click.Clicked(gtx) {
			t.on = !t.on
		}
	}
	col := min(gtx.Dp(sidebarColumn), gtx.Constraints.Max.X/sidebarPerLine)
	var lines []layout.FlexChild
	for i := 0; i < len(ticks); i += sidebarPerLine {
		line := ticks[i:min(i+sidebarPerLine, len(ticks))]
		lines = append(lines, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			var cells []layout.FlexChild
			for _, t := range line {
				cells = append(cells, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min = image.Pt(col, gtx.Dp(theme.ControlRowH))
					gtx.Constraints.Max.X = col
					return layout.W.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min = image.Point{}
						return u.TickBox(&t.click, "settings:sidebar-tick:"+t.key, t.on, kit.Words(u.Label(theme.FontUI, theme.TextSize, theme.Text, t.title).Layout)).Layout(gtx)
					})
				}))
			}
			return layout.Flex{Axis: layout.Horizontal}.Layout(gtx, cells...)
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, lines...)
}
