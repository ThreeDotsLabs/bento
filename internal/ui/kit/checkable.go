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
}

func (u *Kit) MaterialCheckBox(th *material.Theme, b *widget.Bool, label string) CheckBoxStyle {
	return CheckBoxStyle{CheckBox: b, Checkable: u.checkableOf(th, label, false)}
}

func (c CheckBoxStyle) Layout(gtx layout.Context) layout.Dimensions {
	c.kit.noteRinged(c.CheckBox)
	focused := gtx.Source.Focused(c.CheckBox)
	return c.CheckBox.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		semantic.CheckBox.Add(gtx.Ops)
		return c.layout(gtx, c.CheckBox, c.CheckBox.Value, c.CheckBox.Hovered(), focused)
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
		return r.layout(gtx, r.Click, r.Chosen, r.Click.Hovered(), focused)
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

func (c *Checkable) layout(gtx layout.Context, tag event.Tag, checked, hovered, focused bool) layout.Dimensions {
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
							c.kit.CheckFace(gtx, nil, checked, hovered, !gtx.Enabled())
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
