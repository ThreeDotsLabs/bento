package windowview

import (
	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

func (u *WindowView) stayedNote(tip *kit.Tooltip, label, words, whole string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		dims := u.HoverArea(gtx, tip, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: theme.PadSmall}.Layout(gtx, kit.LabelledBox(label, func(gtx layout.Context) layout.Dimensions {
				l := u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, words)
				l.MaxLines = 1
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return kit.SmallIconColour(gtx, u.Icons().Compare, theme.IconInline, kit.Colour(theme.TextDim))
					}),
					kit.Hspace(theme.PadSmall/2),
					layout.Rigid(l.Layout),
				)
			}))
		})
		if whole != "" && tip.Showing(gtx.Now) && u.Modal() == "" {
			l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.Text, whole)
			l.MaxLines = 4
			u.TooltipBox(gtx, "tooltip:"+label, dims.Size, kit.TipRight, 360, l.Layout)
		}
		return dims
	}
}
