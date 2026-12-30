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

func (u *Kit) KeyOf(act keymap.Action) string { return u.hintOf(act) }

func (u *Kit) KeyHere(act keymap.Action) string {
	if u.KeyHereOf == nil {
		return u.hintOf(act)
	}
	return u.KeyHereOf(act)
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
	dims := u.TipWith(gtx, id, title, u.hintOf(act), place, w)
	if u.KeysHeld {
		u.HeldKey(gtx, id, act, dims.Size, KeyOnCorner)
	}
	return dims
}

func (u *Kit) TipWith(gtx layout.Context, id, title, hint string, place TooltipPlace, w layout.Widget) layout.Dimensions {
	t := u.Tip(id)
	dims := u.HoverArea(gtx, t, w)
	if t.Showing(gtx.Now) {
		u.TipWithBox(gtx, id, title, hint, place, dims.Size)
	}
	return dims
}

func (u *Kit) TipWithBox(gtx layout.Context, id, title, hint string, place TooltipPlace, anchor image.Point) {
	u.TooltipBox(gtx, "tooltip:"+id, anchor, place, 320, func(gtx layout.Context) layout.Dimensions {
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

func (u *Kit) QuietControl(gtx layout.Context, c *widget.Clickable, id string, content layout.Widget) layout.Dimensions {
	m := op.Record(gtx.Ops)
	dims := c.Layout(gtx, Labelled(id, content))
	call := m.Stop()
	x, y := QuietRoom(gtx)
	around := image.Rect(-x, -y, dims.Size.X+x, dims.Size.Y+y)
	if held, over := u.Held(c, id), c.Hovered(); held || over {
		FillRoundRectAt(gtx, around, ToolFill(false, held), ButtonRadius(gtx))
	}
	if gtx.Source.Focused(c) {
		u.RingHere(gtx, c, around, ButtonRadius(gtx))
	}
	call.Add(gtx.Ops)
	return dims
}

func QuietRoom(gtx layout.Context) (x, y int) {
	return gtx.Dp(theme.PadSmall), gtx.Dp(2)
}

func (u *Kit) QuietButton(gtx layout.Context, c *widget.Clickable, id string, content layout.Widget) layout.Dimensions {
	return u.Ringed(gtx, c, ButtonRadius(gtx), func(gtx layout.Context) layout.Dimensions {
		return c.Layout(gtx, Labelled(id, func(gtx layout.Context) layout.Dimensions {
			x, y := QuietRoom(gtx)
			m := op.Record(gtx.Ops)
			off := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
			dims := content(gtx)
			off.Pop()
			call := m.Stop()
			dims.Size = dims.Size.Add(image.Pt(2*x, 2*y))
			dims.Baseline += y
			if held, over := u.Held(c, id), c.Hovered(); held || over {
				FillRoundRect(gtx, dims.Size, ToolFill(false, held), ButtonRadius(gtx))
			}
			call.Add(gtx.Ops)
			return dims
		}))
	})
}

func (u *Kit) InputBox(gtx layout.Context, border Colour, content layout.Widget) layout.Dimensions {
	return u.InputBoxSized(gtx, ControlRegular, border, content)
}

func (u *Kit) InputBoxSized(gtx layout.Context, size ControlSize, border Colour, content layout.Widget) layout.Dimensions {
	h := gtx.Dp(size.Height())
	gtx.Constraints.Min.Y, gtx.Constraints.Max.Y = h, h
	return layout.Background{}.Layout(gtx,
		func(gtx layout.Context) layout.Dimensions {
			u.FieldFace(gtx, gtx.Constraints.Min, border)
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
			return u.TabScoped(gtx, id, func(gtx layout.Context) layout.Dimensions {
				return u.Surface(gtx, radius, u.Area(id, content))
			})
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
		u.TooltipBox(gtx, "tooltip:"+id, dims.Size, TipAbove, 320, u.TipText(text))
	}
	return dims
}

func (u *Kit) TipText(text string) layout.Widget {
	l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.Text, text)
	l.MaxLines, l.LineHeightScale = 0, theme.Leading
	return l.Layout
}

func (u *Kit) ClickRow(gtx layout.Context, c *widget.Clickable, id string, selected bool, height unit.Dp, content layout.Widget) layout.Dimensions {
	return u.ClickRowFill(gtx, c, id, selected, theme.Selected, height, content)
}

func (u *Kit) ClickRowKeyed(gtx layout.Context, c *widget.Clickable, id string, selected bool, ground color.NRGBA, height unit.Dp, content layout.Widget) layout.Dimensions {
	fill, look := ChosenFill(ground, true), ChosenLook(selected, true)
	return u.ClickRowFill(gtx, c, id, selected, fill, height, func(gtx layout.Context) layout.Dimensions {
		return content(WithRowLook(gtx, look, fill))
	})
}

func (u *Kit) ClickRowFill(gtx layout.Context, c *widget.Clickable, id string, selected bool, selectedFill color.NRGBA, height unit.Dp, content layout.Widget) layout.Dimensions {
	return u.ClickRowBase(gtx, c, id, selected, selectedFill, Colour{}, height, content)
}

func (u *Kit) ClickRowBase(gtx layout.Context, c *widget.Clickable, id string, selected bool, selectedFill, base color.NRGBA, height unit.Dp, content layout.Widget) layout.Dimensions {
	if selected {
		u.NoteChosenRow(c)
	}
	return u.RingedRow(gtx, c, selected && selectedFill.A > 0, func(gtx layout.Context) layout.Dimensions {
		return u.clickRowFace(gtx, c, id, selected, selectedFill, base, height, theme.PadSmall, content)
	})
}

func (u *Kit) ClickRowFillIn(gtx layout.Context, c *widget.Clickable, id string, selected bool, selectedFill color.NRGBA, height, in unit.Dp, content layout.Widget) layout.Dimensions {
	if selected {
		u.NoteChosenRow(c)
	}
	return u.RingedRow(gtx, c, selected && selectedFill.A > 0, func(gtx layout.Context) layout.Dimensions {
		return u.clickRowFace(gtx, c, id, selected, selectedFill, Colour{}, height, in, content)
	})
}

func (u *Kit) clickRowFace(gtx layout.Context, c *widget.Clickable, id string, selected bool, selectedFill, base color.NRGBA, height, fillIn unit.Dp, content layout.Widget) layout.Dimensions {
	return c.Layout(gtx, Labelled(id, func(gtx layout.Context) layout.Dimensions {
		size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(height))
		gtx.Constraints = layout.Exact(size)
		fillRow := func(c color.NRGBA) {
			in, r := gtx.Dp(fillIn), gtx.Dp(6)
			FillRoundRectAt(gtx, image.Rect(in, 0, size.X-in, size.Y), c, r)
		}
		switch {
		case selected:
			fillRow(selectedFill)
		case u.Held(c, id):
			fillRow(theme.Pressed)
		case c.Hovered():
			fillRow(theme.Hover)
		case base.A > 0:
			FillRect(gtx, size, base)
		}
		return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return layout.Inset{Left: 4, Right: 4}.Layout(gtx, content)
		})
	}))
}

func (u *Kit) TreeRowFillAt(gtx layout.Context, c *widget.Clickable, id string, lead, multi, focused bool, height unit.Dp, content layout.Widget) layout.Dimensions {
	return u.TreeRowQuietAt(gtx, c, id, lead, multi, focused, Colour{}, height, content)
}

func (u *Kit) TreeRowQuietAt(gtx layout.Context, c *widget.Clickable, id string, lead, multi, focused bool, quiet Colour, height unit.Dp, content layout.Widget) layout.Dimensions {
	keyed := u.keyedRow(gtx, c, focused)
	fill := ListChosenFill(keyed)
	look := ChosenLook(lead, keyed)
	if multi && !lead {
		fill, look = theme.MultiSelected, RowPlain
	}
	if lead && focused {
		u.NoteKeyRow()
	}
	return u.ClickRowBase(gtx, c, id, lead || multi, fill, quiet, height, func(gtx layout.Context) layout.Dimensions {
		semantic.SelectedOp(lead || multi).Add(gtx.Ops)
		return content(WithRowLook(gtx, look, fill))
	})
}

func (u *Kit) keyedRow(gtx layout.Context, c *widget.Clickable, focused bool) bool {
	if gtx.Source.Focused(c) {
		return true
	}
	if !focused {
		return false
	}
	if on, _ := gtx.Values[OverlayListKey].(bool); on {
		return true
	}
	m := u.modalOf()
	return m == "" || m == "rename"
}

const OverlayListKey = "bento.overlay-list"

func InOverlay(gtx layout.Context) layout.Context {
	v := make(map[string]any, len(gtx.Values)+1)
	for k, x := range gtx.Values {
		v[k] = x
	}
	v[OverlayListKey] = true
	gtx.Values = v
	return gtx
}

func (u *Kit) ClickRowInAt(gtx layout.Context, c *widget.Clickable, id string, selected, focused bool, height unit.Dp, content layout.Widget) layout.Dimensions {
	keyed := u.keyedRow(gtx, c, focused)
	fill, look := ListChosenFill(keyed), ChosenLook(selected, keyed)
	if selected && focused {
		u.NoteKeyRow()
	}
	return u.ClickRowFill(gtx, c, id, selected, fill, height, func(gtx layout.Context) layout.Dimensions {
		return content(WithRowLook(gtx, look, fill))
	})
}
