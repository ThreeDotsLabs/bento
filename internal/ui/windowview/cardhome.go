package windowview

import (
	"strconv"
	"strings"

	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

func newerWords(newer core.ApprovalCard) string {
	text := "Proposal " + strconv.Itoa(newer.Proposal) + " arrived"
	if parts := changedParts(newer); len(parts) > 0 {
		return text + " · " + strings.Join(parts, " · ")
	}
	return text + " · nothing changed since " + strconv.Itoa(newer.Proposal-1)
}

func (u *WindowView) ProposalBar(gtx layout.Context, id, showID string, newer core.ApprovalCard, show *widget.Clickable, side unit.Dp) layout.Dimensions {
	label := "Show Proposal " + strconv.Itoa(newer.Proposal)
	gtx.Constraints.Min.Y = 0
	return layout.Background{}.Layout(gtx,
		func(gtx layout.Context) layout.Dimensions {
			kit.FillRect(gtx, gtx.Constraints.Min, theme.WarnTint)
			return layout.Dimensions{Size: gtx.Constraints.Min}
		},
		func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return layout.Inset{Left: side, Right: side, Top: 8, Bottom: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return kit.SmallIconColour(gtx, u.Icons().Info, 15, theme.Batch)
					}),
					kit.Hspace(theme.PadSmall+2),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						l := u.Label(theme.FontUI, theme.TextSizeNote, theme.Text, newerWords(newer))
						l.MaxLines = 3
						return u.Area(id, l.Layout)(gtx)
					}),
					kit.Hspace(theme.PadSmall),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.Button(gtx, show, showID, label, true)
					}),
				)
			})
		},
	)
}
