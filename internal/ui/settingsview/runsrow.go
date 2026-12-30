package settingsview

import (
	"image"

	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type RunsRow struct {
	ID, TextID, StateID string
	Icon, Text          string
	What, State         string
	Word, Action        layout.Widget
}

func (u *SettingsView) RunsRowView(gtx layout.Context, r RunsRow) layout.Dimensions {
	return u.Area(r.ID, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return layout.Inset{Top: lookRowPadY, Bottom: lookRowPadY, Left: lookRowPadX, Right: lookRowPadX}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			end := func(w layout.Widget) layout.FlexChild {
				return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if w == nil {
						return layout.Dimensions{}
					}
					gtx.Constraints.Min = image.Point{}
					return layout.Inset{Left: 12}.Layout(gtx, w)
				})
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(thingTile), gtx.Dp(thingTile)))
					return u.IconMark(r.Icon)(gtx)
				}),
				kit.Hspace(thingGap),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					l := u.Label(theme.FontMono, theme.TextSizeMono, theme.Text, r.Text)
					l.MaxLines, l.LineHeightScale = 0, theme.Leading
					rows := []layout.FlexChild{layout.Rigid(u.Area(r.TextID, l.Layout)), kit.Vspace(2)}
					if r.What != "" {
						rows = append(rows, layout.Rigid(u.NoteColour(r.What, theme.TextDim)))
					}
					rows = append(rows, layout.Rigid(u.Area(r.StateID, u.NoteColour(r.State, theme.TextDim))))
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
				}),
				end(r.Word),
				end(r.Action),
			)
		})
	})(gtx)
}
