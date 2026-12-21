package windowview

import (
	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (v *TermPane) fileWaitsCard(u *WindowView, gtx layout.Context, st *TermTag, pane core.Pane) layout.Dimensions {
	sp, _, _, _ := u.State().Pane(pane.ID)
	id := string(pane.ID)
	head, start := "No agent here yet.", "+ New Agent"
	switch pane.Kind {
	case core.PaneRun:
		head, start = "Nothing runs here yet.", "Run"
	case core.PaneShell:
		head, start = "No shell here yet.", "Open the Shell"
	}
	waits := u.State().StartStops(sp.ID)
	row := []layout.Widget{
		func(gtx layout.Context) layout.Dimensions {
			if waits != nil {
				return u.DisabledButton(gtx, "btn:retry:"+id, start, waits.Error())
			}
			return u.Button(gtx, &st.restart, "btn:retry:"+id, start, true)
		},
	}
	if waits != nil {
		row = append(row,
			u.Area("file-waits:"+id, func(gtx layout.Context) layout.Dimensions {
				l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, waits.Error())
				l.MaxLines = 0
				return l.Layout(gtx)
			}),
			func(gtx layout.Context) layout.Dimensions {
				return u.Button(gtx, &st.fix, "btn:start-fix:"+id, "Review…", false)
			},
		)
	}
	return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Max.X -= gtx.Dp(2 * theme.Pad)
		return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(u.Area("file-waits-head:"+id, u.Label(theme.FontUI, theme.TextSize, theme.TextDim, head).Layout)),
			kit.Vspace(10),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return uiview.FlowRowMiddle(gtx, 8, 8, row...)
			}),
		)
	})
}
