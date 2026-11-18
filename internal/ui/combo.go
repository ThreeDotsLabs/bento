package ui

import (
	"image"

	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"

	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/settingsview"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

const comboRows = 8

func (u *UI) ComboField(id, label string, c *kit.Combo, hint string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		if label == "" {
			return u.ComboBox(id, c, hint)(gtx)
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, label).Layout),
			kit.Vspace(4),
			layout.Rigid(u.ComboBox(id, c, hint)),
		)
	}
}

func (u *UI) ComboBox(id string, c *kit.Combo, hint string) layout.Widget {
	return u.comboBoxSized(id, c, hint, comboDialog)
}

func (u *UI) comboSmall(id string, c *kit.Combo, hint string) layout.Widget {
	return u.comboBoxSized(id, c, hint, comboSmall)
}

func (u *UI) ComboRow(id string, c *kit.Combo, hint string) layout.Widget {
	return u.comboBoxSized(id, c, hint, comboRow)
}

type comboLook uint8

const (
	comboDialog comboLook = iota
	comboSmall
	comboRow
)

func (u *UI) comboBoxSized(id string, c *kit.Combo, hint string, look comboLook) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		border := theme.BorderLight
		switch {
		case c.Invalid:
			border = theme.Danger
		case gtx.Source.Focused(&c.Ed):
			border = theme.Accent
		}
		small := look == comboSmall
		frame, size, chevron := u.InputBox, theme.TextSize, 20
		switch look {
		case comboSmall:
			frame = func(gtx layout.Context, border, fill kit.Colour, content layout.Widget) layout.Dimensions {
				return u.BoxPadded(gtx, border, fill, 2, func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: 3}.Layout(gtx, content)
				})
			}
			size, chevron = theme.TextSizeSmall, 16
		case comboRow:
			frame = u.rowFieldFrame
			size = theme.TextSizeMono
		}
		dims := frame(gtx, border, theme.Bg, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Constraints.Max.X
					es := u.Editor(&c.Ed, hint)
					es.Font = theme.FontMono
					es.TextSize = size
					es.Color = theme.Text
					es.HintColor = theme.TextFaint
					es.SelectionColor = theme.TextSelection
					return u.Area("field:"+id, es.Layout)(gtx)
				}),
				kit.Hspace(4),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					size := image.Pt(gtx.Dp(unit.Dp(chevron)), gtx.Constraints.Max.Y)
					if small {
						size.Y = gtx.Dp(unit.Dp(chevron))
					}
					if len(c.Options) == 0 {
						return layout.Dimensions{Size: size}
					}
					defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
					event.Op(gtx.Ops, &c.Toggle)
					pointer.CursorPointer.Add(gtx.Ops)
					gtx.Constraints = layout.Exact(size)
					return kit.Labelled("combo-toggle:"+id, func(gtx layout.Context) layout.Dimensions {
						return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return uiview.SmallIcon(gtx, u.icons.Dropdown, theme.IconChevron)
						})
					})(gtx)
				}),
			)
		})
		if c.Open && len(c.Shown) > 0 {
			u.ComboList(gtx, id, c, dims.Size)
		}
		return dims
	}
}

func (u *UI) rowFieldFrame(gtx layout.Context, border, fill kit.Colour, content layout.Widget) layout.Dimensions {
	h := gtx.Dp(settingsview.LookLine)
	gtx.Constraints.Min.Y, gtx.Constraints.Max.Y = h, h
	return layout.Background{}.Layout(gtx,
		func(gtx layout.Context) layout.Dimensions {
			r := gtx.Dp(6)
			kit.FillRoundRect(gtx, gtx.Constraints.Min, fill, r)
			u.Strokes.Rrect(gtx, image.Rectangle{Max: gtx.Constraints.Min}, r, 1, border)
			return layout.Dimensions{Size: gtx.Constraints.Min}
		},
		func(gtx layout.Context) layout.Dimensions {
			return layout.W.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.Y = 0
				return layout.Inset{Left: 8, Right: 4}.Layout(gtx, content)
			})
		},
	)
}

func (u *UI) ComboList(gtx layout.Context, id string, c *kit.Combo, field image.Point) {
	m := op.Record(gtx.Ops)
	far := 1 << 20
	st := clip.Rect{Min: image.Pt(-far, -far), Max: image.Pt(far, far)}.Push(gtx.Ops)
	event.Op(gtx.Ops, &c.Dismiss)
	st.Pop()
	op.Defer(gtx.Ops, m.Stop())

	m = op.Record(gtx.Ops)
	op.Offset(image.Pt(0, field.Y+gtx.Dp(2))).Add(gtx.Ops)
	rowH := gtx.Dp(theme.MenuRowHeight)
	gtx.Constraints.Min = image.Point{}
	width := max(field.X, gtx.Dp(c.ListWidth))
	gtx.Constraints.Max = image.Pt(width, min(len(c.Shown), comboRows)*rowH+2*gtx.Dp(theme.PadSmall))
	gtx.Constraints.Min.X = width
	u.Surface(gtx, 6, u.Area("combo:"+id, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: theme.PadSmall, Bottom: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			c.List.Axis = layout.Vertical
			return kit.LayoutList(gtx, &c.List.List, len(c.Shown), func(gtx layout.Context, i int) layout.Dimensions {
				o := c.Shown[i]
				return u.ClickRow(gtx, &c.Clicks[i], "combo:"+id+":"+o, i == c.Sel, theme.MenuRowHeight, func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: 8, Right: 8}.Layout(gtx, u.Label(theme.FontMono, theme.TextSize, theme.Text, o).Layout)
				})
			})
		})
	}))
	op.Defer(gtx.Ops, m.Stop())
}
