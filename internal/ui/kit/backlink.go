package kit

import (
	"image"

	"gioui.org/layout"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

func (u *Kit) BackLink(gtx layout.Context, c *widget.Clickable, id, text string, chevron *widget.Icon) layout.Dimensions {
	gtx.Constraints.Min = image.Point{}
	dims := c.Layout(gtx, LabelledBox(id, func(gtx layout.Context) layout.Dimensions {
		held, over := u.Held(c, id), c.Hovered()
		colour := StateFill(theme.TextDim, theme.Text, theme.Text, held, over)
		dims := layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return SmallIconColour(gtx, chevron, theme.IconInline, colour)
			}),
			Hspace(2),
			layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, colour, text).Layout),
		)
		LinkCursor(gtx.Ops)
		return dims
	}))
	u.RingLine(gtx, c, dims.Size)
	return dims
}
