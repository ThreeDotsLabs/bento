package uiview

import (
	"image"

	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

func PopLink(u *kit.Kit, gtx layout.Context, c *widget.Clickable, id, text string, size unit.Sp, chevron *widget.Icon) layout.Dimensions {
	dims := c.Layout(gtx, kit.LabelledBox(id, func(gtx layout.Context) layout.Dimensions {
		held, over := u.Held(c, id), c.Hovered()
		ink := kit.StateFill(theme.Accent, theme.Accent, theme.AccentPressed, held, over)
		var words layout.Dimensions
		d := layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				words = u.Label(theme.FontUI, size, ink, text).Layout(gtx)
				if held || over {
					y := words.Size.Y - words.Baseline + gtx.Dp(2)
					paint.FillShape(gtx.Ops, ink, clip.Rect{Min: image.Pt(0, y), Max: image.Pt(words.Size.X, y+1)}.Op())
				}
				return words
			}),
			kit.Hspace(2),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return kit.SmallIconColour(gtx, chevron, 12, ink)
			}),
		)
		top := (d.Size.Y - words.Size.Y) / 2
		d.Baseline = d.Size.Y - top - (words.Size.Y - words.Baseline)
		return d
	}))
	u.RingLine(gtx, c, dims.Size)
	return dims
}
