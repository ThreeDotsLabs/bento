package ui

import (
	"image"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

func (u *UI) ButtonHeight(gtx layout.Context, size kit.ButtonSize) int {
	m := op.Record(gtx.Ops)
	g := gtx
	g.Constraints = layout.Constraints{Max: image.Pt(1<<20, 1<<20)}
	dims := u.Label(theme.FontUIMedium, kit.ButtonText(size), theme.Text, "Ag").Layout(g)
	m.Stop()
	in := kit.ButtonInset(size)
	return dims.Size.Y + g.Dp(in.Top) + g.Dp(in.Bottom)
}

func (u *UI) SmallButtonKind(gtx layout.Context, c *widget.Clickable, id, label string, kind kit.ButtonKind) layout.Dimensions {
	return u.ButtonWith(gtx, c, id, kind, kit.ButtonSmall, u.ButtonLabel(kit.ButtonSmall, label))
}

func (u *UI) SmallButton(gtx layout.Context, c *widget.Clickable, id, label string, primary bool) layout.Dimensions {
	kind := kit.ButtonPlain
	if primary {
		kind = kit.ButtonPrimary
	}
	return u.ButtonWith(gtx, c, id, kind, kit.ButtonSmall, u.ButtonLabel(kit.ButtonSmall, label))
}

func disabledFace(u *UI) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		u.Strokes.Rrect(gtx, image.Rectangle{Max: gtx.Constraints.Min}, kit.ButtonRadius(gtx), 1, theme.Border)
		return layout.Dimensions{Size: gtx.Constraints.Min}
	}
}
