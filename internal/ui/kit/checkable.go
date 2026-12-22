package kit

import (
	"image"
	"image/color"

	"gioui.org/font"
	"gioui.org/io/event"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

type Checkable struct {
	Label     string
	Color     color.NRGBA
	Font      font.Font
	TextSize  unit.Sp
	IconColor color.NRGBA
	Size      unit.Dp
	shaper    *text.Shaper
	kit       *Kit
	round     bool
}

type CheckBoxStyle struct {
	Checkable
	CheckBox *widget.Bool
	Some     bool
}

func (u *Kit) MaterialCheckBox(th *material.Theme, b *widget.Bool, label string) CheckBoxStyle {
	return CheckBoxStyle{CheckBox: b, Checkable: u.checkableOf(th, label, false)}
}

func (c CheckBoxStyle) Layout(gtx layout.Context) layout.Dimensions {
	c.kit.noteRinged(c.CheckBox)
	focused := gtx.Source.Focused(c.CheckBox)
	return c.CheckBox.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		semantic.CheckBox.Add(gtx.Ops)
		return c.layout(gtx, c.CheckBox, c.CheckBox.Value, c.Some, c.CheckBox.Hovered(), focused)
	})
}

type RadioStyle struct {
	Checkable
	Click  *widget.Clickable
	Chosen bool
}

func (u *Kit) MaterialRadio(th *material.Theme, c *widget.Clickable, chosen bool, label string) RadioStyle {
	return RadioStyle{Click: c, Chosen: chosen, Checkable: u.checkableOf(th, label, true)}
}

func (r RadioStyle) Layout(gtx layout.Context) layout.Dimensions {
	r.kit.noteRinged(r.Click)
	focused := gtx.Source.Focused(r.Click)
	return r.Click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		semantic.RadioButton.Add(gtx.Ops)
		return r.layout(gtx, r.Click, r.Chosen, false, r.Click.Hovered(), focused)
	})
}

func (u *Kit) checkableOf(th *material.Theme, label string, round bool) Checkable {
	c := Checkable{
		kit:       u,
		round:     round,
		Label:     label,
		Color:     th.Palette.Fg,
		IconColor: th.Palette.ContrastBg,
		TextSize:  th.TextSize * 14.0 / 16.0,
		Size:      26,
		shaper:    th.Shaper,
	}
	c.Font.Typeface = th.Face
	return c
}

func (c *Checkable) layout(gtx layout.Context, tag event.Tag, checked, some, hovered, focused bool) layout.Dimensions {
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Stack{Alignment: layout.Center}.Layout(gtx,
				layout.Stacked(func(gtx layout.Context) layout.Dimensions {
					size := gtx.Dp(c.Size) * 4 / 3
					return layout.Dimensions{Size: image.Point{X: size, Y: size}}
				}),
				layout.Stacked(func(gtx layout.Context) layout.Dimensions {
					return layout.UniformInset(2).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						size := gtx.Dp(c.Size)
						face := gtx.Dp(MarkSize)
						st := op.Offset(image.Pt((size-face)/2, (size-face)/2)).Push(gtx.Ops)
						if c.round {
							c.kit.RadioFaceOver(gtx, checked, hovered, !gtx.Enabled())
						} else {
							c.kit.checkFace(gtx, nil, checked, some, hovered, !gtx.Enabled())
						}
						st.Pop()
						if focused {
							box := image.Rect((size-face)/2, (size-face)/2, (size+face)/2, (size+face)/2)
							r := gtx.Dp(4)
							if c.round {
								r = face / 2
							}
							c.kit.Ring(gtx, tag, box, r)
						}
						return layout.Dimensions{Size: image.Point{X: size, Y: size}}
					})
				}),
			)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.UniformInset(2).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				colMacro := op.Record(gtx.Ops)
				paint.ColorOp{Color: c.Color}.Add(gtx.Ops)
				return widget.Label{}.Layout(gtx, c.shaper, c.Font, c.TextSize, c.Label, colMacro.Stop())
			})
		}),
	)
}

type TickBoxStyle struct {
	Click    *widget.Clickable
	ID       string
	On, Some bool
	Words    TickWords
	Gap      unit.Dp
	Room     unit.Dp
	Align    layout.Alignment
	kit      *Kit
}

type TickWords struct {
	after     layout.Widget
	elsewhere bool
	why       string
}

func Words(w layout.Widget) TickWords { return TickWords{after: w} }

func WordsElsewhere() TickWords { return TickWords{elsewhere: true} }

func NoWords(why string) TickWords { return TickWords{why: why} }

func TickPress(c *widget.Clickable, w layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions { return c.Layout(gtx, w) }
}

func (u *Kit) TickBox(c *widget.Clickable, id string, on bool, words TickWords) TickBoxStyle {
	return TickBoxStyle{Click: c, ID: id, On: on, Words: words, kit: u}
}

func (t TickBoxStyle) Layout(gtx layout.Context) layout.Dimensions {
	t.kit.noteRinged(t.Click)
	return t.Click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		semantic.CheckBox.Add(gtx.Ops)
		if t.ID != "" {
			semantic.LabelOp(t.ID).Add(gtx.Ops)
		}
		box := func(gtx layout.Context) layout.Dimensions { return t.box(gtx) }
		if t.Words.after == nil {
			return box(gtx)
		}
		gap := t.Gap
		if gap == 0 {
			gap = 8
		}
		align := t.Align
		if align == 0 {
			align = layout.Middle
		}
		return layout.Flex{Axis: layout.Horizontal, Alignment: align}.Layout(gtx,
			layout.Rigid(box),
			layout.Rigid(layout.Spacer{Width: gap}.Layout),
			layout.Rigid(t.Words.after),
		)
	})
}

func (t TickBoxStyle) box(gtx layout.Context) layout.Dimensions {
	room := t.Room
	if room == 0 {
		room = MarkSize
	}
	side, face := gtx.Dp(room), gtx.Dp(MarkSize)
	at := image.Pt((side-face)/2, (side-face)/2)
	st := op.Offset(at).Push(gtx.Ops)
	t.kit.checkFace(gtx, nil, t.On, t.Some, t.Click.Hovered(), !gtx.Enabled())
	st.Pop()
	if gtx.Source.Focused(t.Click) {
		t.kit.Ring(gtx, t.Click, image.Rectangle{Min: at, Max: at.Add(image.Pt(face, face))}, (face*4+7)/14)
	}
	return layout.Dimensions{Size: image.Pt(side, side)}
}
