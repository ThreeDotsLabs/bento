package ui

import (
	"image"

	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

func shipMarkWords(f shipFile) (who, why string) {
	if f.marked.Mark.Level == "" {
		return "", ""
	}
	return f.markBy + ":", f.marked.Mark.Why
}

func (u *UI) shipMarkStrip(gtx layout.Context, f shipFile) layout.Dimensions {
	who, why := shipMarkWords(f)
	if who == "" {
		return layout.Dimensions{}
	}
	return labelled("ship-mark:"+f.file.Path, func(gtx layout.Context) layout.Dimensions {
		return layout.Background{}.Layout(gtx,
			func(gtx layout.Context) layout.Dimensions {
				fillRect(gtx, gtx.Constraints.Min, theme.Surface)
				fillRectAt(gtx, image.Rect(0, gtx.Constraints.Min.Y-1, gtx.Constraints.Min.X, gtx.Constraints.Min.Y), theme.Border)
				return layout.Dimensions{Size: gtx.Constraints.Min}
			},
			func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: theme.Pad, Right: theme.Pad, Top: 6, Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.importanceBar(gtx, f.marked) }),
						hspace(theme.Pad),
						layout.Rigid(u.label(theme.FontUI, theme.TextSize, theme.TextDim, who).Layout),
						hspace(theme.PadSmall),
						layout.Flexed(1, u.label(theme.FontUI, theme.TextSize, theme.Text, why).Layout),
					)
				})
			},
		)
	})(gtx)
}
