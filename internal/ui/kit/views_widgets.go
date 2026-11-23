package kit

import (
	"image"
	"image/color"

	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

func (u *Kit) hintOf(act keymap.Action) string {
	if u.HintOf == nil {
		return ""
	}
	return u.HintOf(act)
}

func (u *Kit) modalOf() string {
	if u.ModalOf == nil {
		return ""
	}
	return u.ModalOf()
}

func (u *Kit) ActionTip(gtx layout.Context, id, title string, act keymap.Action, place TooltipPlace, w layout.Widget) layout.Dimensions {
	if title == "" {
		title = string(act)
		if info, ok := keymap.Lookup(act); ok {
			title = info.Label
		}
	}
	return u.TipWith(gtx, id, title, u.hintOf(act), place, w)
}

func (u *Kit) TipWith(gtx layout.Context, id, title, hint string, place TooltipPlace, w layout.Widget) layout.Dimensions {
	t := u.Tip(id)
	dims := u.HoverArea(gtx, t, w)
	if t.Showing(gtx.Now) {
		u.TooltipBox(gtx, "tooltip:"+id, dims.Size, place, 320, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.Text, title).Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if hint == "" {
						return layout.Dimensions{}
					}
					return layout.Inset{Left: 14}.Layout(gtx, u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, hint).Layout)
				}),
			)
		})
	}
	return dims
}

func (u *Kit) QuietControl(gtx layout.Context, c *widget.Clickable, id string, content layout.Widget) layout.Dimensions {
	m := op.Record(gtx.Ops)
	dims := c.Layout(gtx, Labelled(id, content))
	call := m.Stop()
	x, y := gtx.Dp(theme.PadSmall), gtx.Dp(2)
	around := image.Rect(-x, -y, dims.Size.X+x, dims.Size.Y+y)
	if held, over := u.Held(c, id), c.Hovered(); held || over {
		FillRoundRectAt(gtx, around, ToolFill(false, held), ButtonRadius(gtx))
	}
	if gtx.Source.Focused(c) {
		u.Strokes.Rrect(gtx, around.Inset(-2), ButtonRadius(gtx)+2, 2, theme.Accent)
	}
	call.Add(gtx.Ops)
	return dims
}

func (u *Kit) InputBox(gtx layout.Context, border, fill Colour, content layout.Widget) layout.Dimensions {
	h := gtx.Dp(28)
	gtx.Constraints.Min.Y, gtx.Constraints.Max.Y = h, h
	return layout.Background{}.Layout(gtx,
		func(gtx layout.Context) layout.Dimensions {
			rr := clip.RRect{Rect: image.Rectangle{Max: gtx.Constraints.Min}, SE: gtx.Dp(theme.Radius), SW: gtx.Dp(theme.Radius), NE: gtx.Dp(theme.Radius), NW: gtx.Dp(theme.Radius)}
			FillRoundRect(gtx, gtx.Constraints.Min, fill, gtx.Dp(theme.Radius))
			u.Strokes.Rrect(gtx, rr.Rect, gtx.Dp(theme.Radius), 1, border)
			return layout.Dimensions{Size: gtx.Constraints.Min}
		},
		func(gtx layout.Context) layout.Dimensions {
			return layout.W.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.Y = 0
				return layout.Inset{Left: 8, Right: 8}.Layout(gtx, content)
			})
		},
	)
}

func (u *Kit) OverlayAt(gtx layout.Context, anchor layout.Direction, inset layout.Inset, width int, id string, content layout.Widget) {
	u.overlayAt(gtx, anchor, inset, width, 6, id, content)
}

func (u *Kit) OverlayRounded(gtx layout.Context, anchor layout.Direction, top int, width int, radius unit.Dp, id string, content layout.Widget) {
	u.overlayAt(gtx, anchor, layout.Inset{Top: unit.Dp(top)}, width, gtx.Dp(radius), id, content)
}

func (u *Kit) overlayAt(gtx layout.Context, anchor layout.Direction, inset layout.Inset, width, radius int, id string, content layout.Widget) {
	macro := op.Record(gtx.Ops)
	size := gtx.Constraints.Max
	stack := clip.Rect{Max: size}.Push(gtx.Ops)
	u.Area(id+":scrim", func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{Size: size} })(gtx)
	inset.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return anchor.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			w := min(gtx.Dp(unit.Dp(width)), gtx.Constraints.Max.X-2*gtx.Dp(theme.Pad))
			gtx.Constraints.Min.X, gtx.Constraints.Max.X = w, w
			gtx.Constraints.Min.Y = 0
			return u.Surface(gtx, radius, u.Area(id, content))
		})
	})
	stack.Pop()
	Defer(gtx, macro.Stop())
}

func (u *Kit) Overlay(gtx layout.Context, anchor layout.Direction, top int, width int, id string, content layout.Widget) {
	u.OverlayAt(gtx, anchor, layout.Inset{Top: unit.Dp(top)}, width, id, content)
}

func (u *Kit) TextTip(gtx layout.Context, id, text string, w layout.Widget) layout.Dimensions {
	t := u.Tip(id)
	dims := u.HoverArea(gtx, t, w)
	if t.Showing(gtx.Now) && u.modalOf() == "" {
		u.TooltipBox(gtx, "tooltip:"+id, dims.Size, TipAbove, 320, u.Label(theme.FontUI, theme.TextSizeSmall, theme.Text, text).Layout)
	}
	return dims
}

func (u *Kit) ClickRow(gtx layout.Context, c *widget.Clickable, id string, selected bool, height unit.Dp, content layout.Widget) layout.Dimensions {
	return u.ClickRowFill(gtx, c, id, selected, theme.Selected, height, content)
}

func (u *Kit) ClickRowFill(gtx layout.Context, c *widget.Clickable, id string, selected bool, selectedFill color.NRGBA, height unit.Dp, content layout.Widget) layout.Dimensions {
	return u.ClickRowBase(gtx, c, id, selected, selectedFill, Colour{}, height, content)
}

func (u *Kit) ClickRowBase(gtx layout.Context, c *widget.Clickable, id string, selected bool, selectedFill, base color.NRGBA, height unit.Dp, content layout.Widget) layout.Dimensions {
	return c.Layout(gtx, Labelled(id, func(gtx layout.Context) layout.Dimensions {
		size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(height))
		gtx.Constraints = layout.Exact(size)
		switch {
		case selected:
			FillRect(gtx, size, selectedFill)
		case u.Held(c, id):
			FillRect(gtx, size, theme.Pressed)
		case c.Hovered():
			FillRect(gtx, size, theme.Hover)
		case base.A > 0:
			FillRect(gtx, size, base)
		}
		return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return content(gtx)
		})
	}))
}

func (u *Kit) TreeRowFillAt(gtx layout.Context, c *widget.Clickable, id string, lead, multi, focused bool, height unit.Dp, content layout.Widget) layout.Dimensions {
	return u.TreeRowQuietAt(gtx, c, id, lead, multi, focused, Colour{}, height, content)
}

func (u *Kit) TreeRowQuietAt(gtx layout.Context, c *widget.Clickable, id string, lead, multi, focused bool, quiet Colour, height unit.Dp, content layout.Widget) layout.Dimensions {
	fill := theme.SelectedInactive
	if focused {
		fill = theme.Selected
	}
	if multi && !lead {
		fill = theme.MultiSelected
	}
	return u.ClickRowBase(gtx, c, id, lead || multi, fill, quiet, height, func(gtx layout.Context) layout.Dimensions {
		semantic.SelectedOp(lead || multi).Add(gtx.Ops)
		return content(gtx)
	})
}

func (u *Kit) ClickRowInAt(gtx layout.Context, c *widget.Clickable, id string, selected, focused bool, height unit.Dp, content layout.Widget) layout.Dimensions {
	fill := theme.SelectedInactive
	if focused {
		fill = theme.Selected
	}
	return u.ClickRowFill(gtx, c, id, selected, fill, height, content)
}
