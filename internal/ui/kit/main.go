package kit

import (
	"image"
	"image/color"

	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

const RingPill = -1

func (u *Kit) Ringed(gtx layout.Context, c *widget.Clickable, r int, w layout.Widget) layout.Dimensions {
	dims := w(gtx)
	if r == RingPill {
		r = dims.Size.Y / 2
	}
	if gtx.Source.Focused(c) {
		u.Strokes.Rrect(gtx, image.Rectangle{Max: dims.Size}.Inset(-2), r+2, 2, theme.Accent)
	}
	return dims
}

func (u *Kit) Box(gtx layout.Context, border, fill color.NRGBA, content layout.Widget) layout.Dimensions {
	return u.BoxPadded(gtx, border, fill, theme.Pad, content)
}

func (u *Kit) BoxPadded(gtx layout.Context, border, fill color.NRGBA, pad unit.Dp, content layout.Widget) layout.Dimensions {
	return layout.Background{}.Layout(gtx,
		func(gtx layout.Context) layout.Dimensions {
			r := image.Rectangle{Max: gtx.Constraints.Min}
			rr := clip.RRect{Rect: r, SE: gtx.Dp(theme.Radius), SW: gtx.Dp(theme.Radius), NE: gtx.Dp(theme.Radius), NW: gtx.Dp(theme.Radius)}
			if fill.A != 0 {
				FillRoundRectAt(gtx, r, fill, gtx.Dp(theme.Radius))
			}
			u.Strokes.Rrect(gtx, rr.Rect, gtx.Dp(theme.Radius), 1, border)
			return layout.Dimensions{Size: gtx.Constraints.Min}
		},
		func(gtx layout.Context) layout.Dimensions {
			return layout.UniformInset(pad).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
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
