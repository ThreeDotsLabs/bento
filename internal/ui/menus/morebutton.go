package menus

import (
	"image"
	"image/color"

	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
)

const moreMark unit.Dp = 22

func (m *Menu) MoreButton(u *Menus, gtx layout.Context, c *widget.Clickable, id string, size kit.ButtonSize, build func() []MenuItem) layout.Dimensions {
	m.Area.Activation = pointer.ButtonPrimary
	m.Area.AbsolutePosition = true
	return m.LayoutLazy(u, gtx, func(gtx layout.Context) layout.Dimensions {
		return u.ButtonWith(gtx, c, id, kit.ButtonPlain, size, func(ink color.NRGBA) layout.Widget {
			return func(gtx layout.Context) layout.Dimensions {
				line := image.Pt(gtx.Dp(14), gtx.Dp(14))
				mark := gtx.Dp(moreMark)
				if size == kit.ButtonRegular {
					line.Y = gtx.Dp(17)
				}
				st := op.Offset(line.Sub(image.Pt(mark, mark)).Div(2)).Push(gtx.Ops)
				kit.SmallIconColour(gtx, u.Icons().More, moreMark, ink)
				st.Pop()
				return layout.Dimensions{Size: line}
			}
		})
	}, build)
}
