package ui

import (
	"image"
	"slices"

	"gioui.org/io/event"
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

func (u *UI) ComboBar(id string, c *kit.Combo, hint string) layout.Widget {
	return u.comboBoxSized(id, c, hint, comboBar)
}

type comboLook uint8

const (
	comboDialog comboLook = iota
	comboSmall
	comboRow
	comboBar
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
			frame = u.taskFieldFrame
			size, chevron = theme.TextSizeMono, 16
		case comboRow:
			frame = u.rowFieldFrame
			size = theme.TextSizeMono
		case comboBar:
			frame = u.barFieldFrame
			size, chevron = kit.ControlBar.Words(), 16
		}
		dims := frame(gtx, border, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Constraints.Max.X
					es := u.Editor(&c.Ed, hint)
					es.TextSize = size
					es.Color = theme.Text
					es.HintColor = theme.TextFaint
					es.SelectionColor = theme.TextSelection
					holds := kit.FieldCode
					if c.HintWords {
						holds = kit.FieldCodeAsked
					}
					field := u.Area("field:"+id, u.FieldEditor(es, holds))
					if c.Tail == "" || gtx.Source.Focused(&c.Ed) {
						return field(gtx)
					}
					return u.comboTail(gtx, c, size, field)
				}),
				kit.Hspace(4),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					size := image.Pt(gtx.Dp(unit.Dp(chevron)), gtx.Constraints.Max.Y)
					if small {
						size.Y = gtx.Dp(unit.Dp(chevron))
					}
					if len(c.Options) == 0 {
						return layout.Dimensions{Size: size, Baseline: size.Y}
					}
					if c.ToggleOver.Update(gtx.Source) {
						side, out := size.X+gtx.Dp(4), gtx.Dp(2)
						top := (size.Y - side) / 2
						kit.FillRoundRectAt(gtx, image.Rect(-out, top, size.X+out, top+side), kit.ToolFill(false, false), kit.ButtonRadius(gtx))
					}
					defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
					event.Op(gtx.Ops, &c.Toggle)
					c.ToggleOver.Add(gtx.Ops)
					gtx.Constraints = layout.Exact(size)
					dims := kit.Labelled("combo-toggle:"+id, func(gtx layout.Context) layout.Dimensions {
						return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return uiview.SmallIcon(gtx, u.icons.Dropdown, theme.IconChevron)
						})
					})(gtx)
					dims.Baseline = dims.Size.Y
					return dims
				}),
			)
		})
		if c.Open && len(c.Shown) > 0 {
			u.ComboList(gtx, id, c, dims.Size)
		}
		return dims
	}
}

const comboTailMin unit.Dp = 30

func (u *UI) comboTail(gtx layout.Context, c *kit.Combo, size unit.Sp, field layout.Widget) layout.Dimensions {
	mg := gtx.Disabled()
	mg.Constraints.Min = image.Point{}
	mg.Constraints.Max.X = 1 << 20
	m := op.Record(gtx.Ops)
	text := u.Label(theme.FontMono, size, theme.Text, c.Ed.Text()).Layout(mg)
	m.Stop()
	dims := field(gtx)
	x := text.Size.X + gtx.Dp(theme.PadSmall)
	room := dims.Size.X - x
	if room < gtx.Dp(comboTailMin) {
		return dims
	}
	mg.Constraints.Max.X = room
	m = op.Record(gtx.Ops)
	l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, c.Tail)
	l.MaxLines = 1
	tail := l.Layout(mg)
	call := m.Stop()
	off := op.Offset(image.Pt(x, dims.Size.Y-dims.Baseline-(tail.Size.Y-tail.Baseline))).Push(gtx.Ops)
	call.Add(gtx.Ops)
	off.Pop()
	return dims
}

func (u *UI) rowFieldFrame(gtx layout.Context, border kit.Colour, content layout.Widget) layout.Dimensions {
	h := gtx.Dp(settingsview.LookLine)
	gtx.Constraints.Min.Y, gtx.Constraints.Max.Y = h, h
	return layout.Background{}.Layout(gtx,
		func(gtx layout.Context) layout.Dimensions {
			u.FieldFace(gtx, gtx.Constraints.Min, border)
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

func (u *UI) barFieldFrame(gtx layout.Context, border kit.Colour, content layout.Widget) layout.Dimensions {
	h := gtx.Dp(kit.ControlBar.Height())
	gtx.Constraints.Min.Y, gtx.Constraints.Max.Y = h, h
	return layout.Background{}.Layout(gtx,
		func(gtx layout.Context) layout.Dimensions {
			u.FieldFace(gtx, gtx.Constraints.Min, border)
			return layout.Dimensions{Size: gtx.Constraints.Min}
		},
		func(gtx layout.Context) layout.Dimensions {
			return layout.W.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.Y = 0
				return layout.Inset{Left: 6, Right: 2}.Layout(gtx, content)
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
	kit.Defer(gtx, m.Stop())

	m = op.Record(gtx.Ops)
	op.Offset(image.Pt(0, field.Y+gtx.Dp(2))).Add(gtx.Ops)
	rowH := gtx.Dp(theme.MenuRowHeight)
	rows := comboRows
	if c.Rows > 0 {
		rows = c.Rows
	}
	lineH := gtx.Dp(theme.MenuRowHeight)
	extra := 0
	if c.Head != "" {
		extra += lineH
	}
	if c.Foot != "" {
		extra += lineH
	}
	gtx.Constraints.Min = image.Point{}
	width := max(field.X, gtx.Dp(c.ListWidth))
	gtx.Constraints.Max = image.Pt(width, min(len(c.Shown), rows)*rowH+extra+2*gtx.Dp(theme.PadSmall))
	gtx.Constraints.Min.X = width
	typedRow := len(c.Shown) - 1
	if !c.OfferTyped || !c.Typed() || len(c.Shown) == 0 || slices.Contains(c.Options, c.Shown[typedRow]) {
		typedRow = -1
	}
	line := func(text string) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if text == "" {
				return layout.Dimensions{}
			}
			gtx.Constraints.Min.Y, gtx.Constraints.Max.Y = lineH, lineH
			return layout.W.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 10, Right: 10}.Layout(gtx, u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, text).Layout)
			})
		})
	}
	u.Surface(gtx, surfaceList(), u.Area("combo:"+id, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: theme.PadSmall, Bottom: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			c.List.Axis = layout.Vertical
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				line(c.Head),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return kit.LayoutList(gtx, &c.List.List, len(c.Shown), func(gtx layout.Context, i int) layout.Dimensions {
						o := c.Shown[i]
						return u.ClickRow(gtx, &c.Clicks[i], "combo:"+id+":"+o, i == c.Sel, theme.MenuRowHeight, func(gtx layout.Context) layout.Dimensions {
							if c.Render != nil {
								return c.Render(gtx, i, o, i == typedRow)
							}
							return layout.Inset{Left: 8, Right: 8}.Layout(gtx, u.Label(theme.FontMono, theme.TextSize, theme.Text, o).Layout)
						})
					})
				}),
				line(c.Foot),
			)
		})
	}))
	kit.Defer(gtx, m.Stop())
}
