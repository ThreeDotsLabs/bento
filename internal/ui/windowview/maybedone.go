package windowview

import (
	"image"
	"time"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

const MayBeDoneWord = "may be done"

type mayBeDoneState struct {
	idle widget.Clickable
}

func (u *WindowView) mayBeDonePlace(gtx layout.Context, id string) layout.Dimensions {
	return layout.E.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: 2 * theme.Pad, Right: theme.Pad}.Layout(gtx, kit.LabelledBox(id,
			u.Label(theme.FontUI, theme.TextSizeNote, theme.StatusColor(core.Working), MayBeDoneWord).Layout))
	})
}

func (u *WindowView) TabMayBeDoneNote(gtx layout.Context, tab core.Tab) layout.Dimensions {
	titled, ok := tab.TitlePane()
	if !ok || !u.State().MayBeDone(u.State().AgentPtr(titled.ID)) {
		return layout.Dimensions{}
	}
	return layout.Inset{Left: 6}.Layout(gtx, kit.LabelledBox("tab-may-be-done:"+string(titled.ID),
		u.Label(theme.FontUI, theme.TextSizeSmall, theme.StatusColor(core.Working), MayBeDoneWord).Layout))
}

func (v *TermPane) MayBeDoneBar(u *WindowView, gtx layout.Context, pane core.Pane) layout.Dimensions {
	ag, ok := u.State().AgentForPane(pane.ID)
	if !ok || !u.State().MayBeDone(&ag) {
		return layout.Dimensions{}
	}
	st := v.State(pane.ID)
	id := string(ag.ID)
	if st.MayBeDone.idle.Clicked(gtx) {
		u.Sink().Push(core.DismissInterrupted{AgentID: ag.ID})
		gtx.Execute(key.FocusCmd{Tag: &st.Tag})
	}
	still := gtx.Now.Sub(ag.StillSince)
	gtx.Execute(op.InvalidateCmd{At: ag.StillSince.Add((still/time.Minute + 1) * time.Minute)})
	text := core.MayBeDoneWords(ag.Name, ag.StillSince, gtx.Now)
	return u.Area("may-be-done:"+id, func(gtx layout.Context) layout.Dimensions {
		return layout.Background{}.Layout(gtx,
			func(gtx layout.Context) layout.Dimensions {
				kit.FillRect(gtx, gtx.Constraints.Min, theme.Surface)
				kit.FillRectAt(gtx, image.Rect(0, 0, gtx.Constraints.Min.X, 1), theme.BorderLight)
				return layout.Dimensions{Size: gtx.Constraints.Min}
			},
			func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return layout.Inset{Left: theme.Pad + theme.PadSmall, Right: theme.Pad, Top: 6, Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Flexed(1, kit.LabelledBox("may-be-done-text:"+id, u.Label(theme.FontUI, theme.TextSizeNote, theme.Text, text).Layout)),
						kit.Hspace(theme.Pad),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.Button(gtx, &st.MayBeDone.idle, "btn:may-be-done-idle:"+id, "Mark as Idle", false)
						}),
					)
				})
			},
		)
	})(gtx)
}
