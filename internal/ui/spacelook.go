package ui

import (
	"gioui.org/layout"
	"gioui.org/unit"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/asksheet"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/shipview"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (u *UI) spaceSettingsLook(it core.ApprovalItem, r *uiview.ApprovalRow, row *asksheet.Row, cw *shipview.CardWidgets, id string) {
	row.Kind = ""
	folder := u.Area(id+":value", u.lookWords(row.Value, row.Mono, it.Off))
	if cw.LookTicks {
		folder = kit.TickPress(&r.Tick, folder)
	}
	row.Field = folder
	lines := shipview.SpaceSettings(it)
	if len(lines) == 0 {
		return
	}
	col := cw.SpaceKindW
	row.Below = func(gtx layout.Context) layout.Dimensions {
		children := make([]layout.FlexChild, 0, 2*len(lines))
		for _, l := range lines {
			lid := id + ":setting:" + l.ID
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				f := asksheet.Fact{Kind: l.Label, Value: l.Value, Caution: l.Caution}
				return layout.Inset{Top: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return asksheet.DrawFact(u.MenusOf(), gtx, &f, lid, it.Off, col)
				})
			}))
			if l.Reach == "" {
				continue
			}
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				left := unit.Dp(float32(col)/gtx.Metric.PxPerDp) + asksheet.KindGap + reachIndent
				ink := theme.TextDim
				if it.Off {
					ink = theme.TextFaint
				}
				return layout.Inset{Top: 1, Left: left}.Layout(gtx, u.Area(lid+":reach", u.NoteColour(l.Reach, ink)))
			}))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	}
}

const reachIndent unit.Dp = 18
