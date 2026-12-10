package kit

import (
	"image/color"

	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

func (u *Kit) Box(gtx layout.Context, border, fill color.NRGBA, content layout.Widget) layout.Dimensions {
	return u.BoxPadded(gtx, border, fill, theme.Pad, content)
}

func (u *Kit) BoxPadded(gtx layout.Context, border, fill color.NRGBA, pad unit.Dp, content layout.Widget) layout.Dimensions {
	return layout.Background{}.Layout(gtx,
		func(gtx layout.Context) layout.Dimensions {
			u.BoxFace(gtx, gtx.Constraints.Min, border, fill)
			return layout.Dimensions{Size: gtx.Constraints.Min}
		},
		func(gtx layout.Context) layout.Dimensions {
			return layout.UniformInset(pad).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				if fill.A == 0xff && fill != theme.Bg {
					gtx = OnSurface(gtx)
				}
				return content(gtx)
			})
		},
	)
}

func (u *Kit) Button(gtx layout.Context, c *widget.Clickable, id, label string, primary bool) layout.Dimensions {
	kind := ButtonPlain
	if primary {
		kind = ButtonPrimary
	}
	return u.ButtonWith(gtx, c, id, kind, ButtonRegular, u.ButtonLabel(ButtonRegular, label))
}
