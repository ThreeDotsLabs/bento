package shipview

import (
	"image"

	"gioui.org/layout"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func ShipMarkWords(f uiview.ShipFile) (who, why string) {
	if f.Marked.Mark.Level == "" {
		return "", ""
	}
	return f.MarkBy + ":", f.Marked.Mark.Why
}

func (u *ShipView) ShipMarkStrip(gtx layout.Context, f uiview.ShipFile) layout.Dimensions {
	who, why := ShipMarkWords(f)
	if who == "" {
		return layout.Dimensions{}
	}
	return kit.Labelled("ship-mark:"+f.File.Path, func(gtx layout.Context) layout.Dimensions {
		return layout.Background{}.Layout(gtx,
			func(gtx layout.Context) layout.Dimensions {
				kit.FillRect(gtx, gtx.Constraints.Min, theme.Surface)
				kit.FillRectAt(gtx, image.Rect(0, gtx.Constraints.Min.Y-1, gtx.Constraints.Min.X, gtx.Constraints.Min.Y), theme.Border)
				return layout.Dimensions{Size: gtx.Constraints.Min}
			},
			func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: theme.Pad, Right: theme.Pad, Top: 6, Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					words := u.Label(theme.FontUI, theme.TextSize, theme.Text, why)
					words.MaxLines = 0
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.importanceBar(gtx, f.Marked) }),
						kit.Hspace(theme.Pad),
						layout.Rigid(u.Label(theme.FontUI, theme.TextSize, theme.TextDim, who).Layout),
						kit.Hspace(theme.PadSmall),
						layout.Flexed(1, words.Layout),
					)
				})
			},
		)
	})(gtx)
}
