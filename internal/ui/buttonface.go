package ui

import (
	"image"
	"image/color"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type buttonKind int

const (
	buttonPlain buttonKind = iota
	buttonPrimary
	buttonDanger
	buttonGitHub
	buttonTintWork
	buttonTintClose
	buttonTintOpen
)

func buttonTone(kind buttonKind) (color.NRGBA, bool) {
	switch kind {
	case buttonTintWork:
		return theme.StatusColor(core.Working), true
	case buttonTintClose:
		return theme.Danger, true
	case buttonTintOpen:
		return theme.Accent, true
	}
	return color.NRGBA{}, false
}

func tintFill(tone color.NRGBA, held, over bool) color.NRGBA {
	t := float32(0.15)
	switch {
	case held:
		t = 0.30
	case over:
		t = 0.22
	}
	return theme.Mix(theme.Surface, tone, t)
}

type buttonSize int

const (
	buttonRegular buttonSize = iota
	buttonSmall
)

const (
	buttonPadX      unit.Dp = 14
	buttonPadY      unit.Dp = 6
	buttonSmallPadX unit.Dp = 8
	buttonSmallPadY unit.Dp = 3
)

type tintedButton struct {
	id   string
	kind buttonKind
}

func buttonInset(size buttonSize) layout.Inset {
	if size == buttonSmall {
		return layout.Inset{Left: buttonSmallPadX, Right: buttonSmallPadX, Top: buttonSmallPadY, Bottom: buttonSmallPadY}
	}
	return layout.Inset{Left: buttonPadX, Right: buttonPadX, Top: buttonPadY, Bottom: buttonPadY}
}

func (u *UI) buttonHeight(gtx layout.Context, size buttonSize) int {
	m := op.Record(gtx.Ops)
	g := gtx
	g.Constraints = layout.Constraints{Max: image.Pt(1<<20, 1<<20)}
	dims := u.label(theme.FontUIMedium, buttonText(size), theme.Text, "Ag").Layout(g)
	m.Stop()
	in := buttonInset(size)
	return dims.Size.Y + g.Dp(in.Top) + g.Dp(in.Bottom)
}

func buttonText(size buttonSize) unit.Sp {
	if size == buttonSmall {
		return theme.TextSizeSmall
	}
	return theme.TextSize
}

func buttonInk(kind buttonKind) color.NRGBA {
	if tone, ok := buttonTone(kind); ok {
		return tone
	}
	if kind == buttonPlain {
		return theme.Text
	}
	return theme.TextOnAccent
}

func buttonRadius(gtx layout.Context) int { return gtx.Dp(theme.Radius) }

func (u *UI) buttonFace(gtx layout.Context, c *widget.Clickable, id string, kind buttonKind) layout.Dimensions {
	size := gtx.Constraints.Min
	r := buttonRadius(gtx)
	held, over := u.held(c, id), c.Hovered()
	if tone, ok := buttonTone(kind); ok {
		fillRoundRect(gtx, size, tintFill(tone, held, over), r)
		return layout.Dimensions{Size: size}
	}
	switch kind {
	case buttonPrimary:
		fillRoundRect(gtx, size, stateFill(theme.Accent, theme.AccentHover, theme.AccentPressed, held, over), r)
	case buttonDanger:
		fillRoundRect(gtx, size, stateFill(theme.Danger, theme.DangerHover, theme.DangerPressed, held, over), r)
	case buttonGitHub:
		fillRoundRect(gtx, size, stateFill(theme.PROpen, theme.PROpenHover, theme.PROpenPressed, held, over), r)
	default:
		if held || over {
			fillRoundRect(gtx, size, stateFill(theme.Hover, theme.Hover, theme.Pressed, held, over), r)
		}
		u.strokes.rrect(gtx, image.Rectangle{Max: size}, r, 1, theme.BorderLight)
	}
	return layout.Dimensions{Size: size}
}

func (u *UI) buttonWith(gtx layout.Context, c *widget.Clickable, id string, kind buttonKind, size buttonSize, content func(ink color.NRGBA) layout.Widget) layout.Dimensions {
	if kind == buttonPrimary {
		u.primaryIDs = append(u.primaryIDs, id)
	}
	if _, ok := buttonTone(kind); ok {
		u.tinted = append(u.tinted, tintedButton{id: id, kind: kind})
	}
	return u.ringed(gtx, c, buttonRadius(gtx), func(gtx layout.Context) layout.Dimensions {
		return c.Layout(gtx, labelled(id, func(gtx layout.Context) layout.Dimensions {
			return layout.Background{}.Layout(gtx,
				func(gtx layout.Context) layout.Dimensions { return u.buttonFace(gtx, c, id, kind) },
				func(gtx layout.Context) layout.Dimensions {
					return buttonInset(size).Layout(gtx, content(buttonInk(kind)))
				},
			)
		}))
	})
}

func (u *UI) buttonLabel(size buttonSize, label string) func(color.NRGBA) layout.Widget {
	return func(ink color.NRGBA) layout.Widget {
		return u.label(theme.FontUIMedium, buttonText(size), ink, label).Layout
	}
}

func (u *UI) smallButtonKind(gtx layout.Context, c *widget.Clickable, id, label string, kind buttonKind) layout.Dimensions {
	return u.buttonWith(gtx, c, id, kind, buttonSmall, u.buttonLabel(buttonSmall, label))
}

func (u *UI) smallButton(gtx layout.Context, c *widget.Clickable, id, label string, primary bool) layout.Dimensions {
	kind := buttonPlain
	if primary {
		kind = buttonPrimary
	}
	return u.buttonWith(gtx, c, id, kind, buttonSmall, u.buttonLabel(buttonSmall, label))
}

func disabledFace(u *UI) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		u.strokes.rrect(gtx, image.Rectangle{Max: gtx.Constraints.Min}, buttonRadius(gtx), 1, theme.Border)
		return layout.Dimensions{Size: gtx.Constraints.Min}
	}
}

func toolFill(on, held bool) color.NRGBA {
	switch {
	case on:
		return theme.Selected
	case held:
		return theme.Pressed
	}
	return theme.SurfaceRaised
}

func (u *UI) linkWith(gtx layout.Context, c *widget.Clickable, id, text string, size unit.Sp, ink, hover, pressed color.NRGBA) layout.Dimensions {
	return u.ringed(gtx, c, buttonRadius(gtx), func(gtx layout.Context) layout.Dimensions {
		return c.Layout(gtx, labelledBox(id, func(gtx layout.Context) layout.Dimensions {
			held, over := u.held(c, id), c.Hovered()
			colour := stateFill(ink, hover, pressed, held, over)
			dims := u.label(theme.FontUI, size, colour, text).Layout(gtx)
			if held || over {
				y := dims.Size.Y - dims.Baseline + gtx.Dp(2)
				paint.FillShape(gtx.Ops, colour, clip.Rect{Min: image.Pt(0, y), Max: image.Pt(dims.Size.X, y+1)}.Op())
			}
			return dims
		}))
	})
}

func (u *UI) linkSized(gtx layout.Context, c *widget.Clickable, id, text string, size unit.Sp) layout.Dimensions {
	return u.linkWith(gtx, c, id, text, size, theme.Accent, theme.Accent, theme.AccentPressed)
}

func (u *UI) quietControl(gtx layout.Context, c *widget.Clickable, id string, content layout.Widget) layout.Dimensions {
	m := op.Record(gtx.Ops)
	dims := c.Layout(gtx, labelled(id, content))
	call := m.Stop()
	x, y := gtx.Dp(theme.PadSmall), gtx.Dp(2)
	around := image.Rect(-x, -y, dims.Size.X+x, dims.Size.Y+y)
	if held, over := u.held(c, id), c.Hovered(); held || over {
		fillRoundRectAt(gtx, around, toolFill(false, held), buttonRadius(gtx))
	}
	if gtx.Source.Focused(c) {
		u.strokes.rrect(gtx, around.Inset(-2), buttonRadius(gtx)+2, 2, theme.Accent)
	}
	call.Add(gtx.Ops)
	return dims
}
