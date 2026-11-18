package kit

import (
	"image"
	"image/color"

	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type ButtonKind int

const (
	ButtonPlain ButtonKind = iota
	ButtonPrimary
	ButtonDanger
	ButtonGitHub
	ButtonTintWork
	ButtonTintClose
	ButtonTintOpen
)

func ButtonTone(kind ButtonKind) (color.NRGBA, bool) {
	switch kind {
	case ButtonTintWork:
		return theme.StatusColor(core.Working), true
	case ButtonTintClose:
		return theme.Danger, true
	case ButtonTintOpen:
		return theme.Accent, true
	}
	return color.NRGBA{}, false
}

func TintFill(tone color.NRGBA, held, over bool) color.NRGBA {
	t := float32(0.15)
	switch {
	case held:
		t = 0.30
	case over:
		t = 0.22
	}
	return theme.Mix(theme.Surface, tone, t)
}

type ButtonSize int

const (
	ButtonRegular ButtonSize = iota
	ButtonSmall
)

const (
	ButtonPadX      unit.Dp = 14
	ButtonPadY      unit.Dp = 6
	ButtonSmallPadX unit.Dp = 8
	ButtonSmallPadY unit.Dp = 3
)

type TintedButton struct {
	Id   string
	Kind ButtonKind
}

func ButtonInset(size ButtonSize) layout.Inset {
	if size == ButtonSmall {
		return layout.Inset{Left: ButtonSmallPadX, Right: ButtonSmallPadX, Top: ButtonSmallPadY, Bottom: ButtonSmallPadY}
	}
	return layout.Inset{Left: ButtonPadX, Right: ButtonPadX, Top: ButtonPadY, Bottom: ButtonPadY}
}

func ButtonText(size ButtonSize) unit.Sp {
	if size == ButtonSmall {
		return theme.TextSizeSmall
	}
	return theme.TextSize
}

func ButtonInk(kind ButtonKind) color.NRGBA {
	if tone, ok := ButtonTone(kind); ok {
		return tone
	}
	if kind == ButtonPlain {
		return theme.Text
	}
	return theme.TextOnAccent
}

func ButtonRadius(gtx layout.Context) int { return gtx.Dp(theme.Radius) }

func (u *Kit) ButtonFace(gtx layout.Context, c *widget.Clickable, id string, kind ButtonKind) layout.Dimensions {
	size := gtx.Constraints.Min
	r := ButtonRadius(gtx)
	held, over := u.Held(c, id), c.Hovered()
	if tone, ok := ButtonTone(kind); ok {
		FillRoundRect(gtx, size, TintFill(tone, held, over), r)
		return layout.Dimensions{Size: size}
	}
	switch kind {
	case ButtonPrimary:
		FillRoundRect(gtx, size, StateFill(theme.Accent, theme.AccentHover, theme.AccentPressed, held, over), r)
	case ButtonDanger:
		FillRoundRect(gtx, size, StateFill(theme.Danger, theme.DangerHover, theme.DangerPressed, held, over), r)
	case ButtonGitHub:
		FillRoundRect(gtx, size, StateFill(theme.PROpen, theme.PROpenHover, theme.PROpenPressed, held, over), r)
	default:
		if held || over {
			FillRoundRect(gtx, size, StateFill(theme.Hover, theme.Hover, theme.Pressed, held, over), r)
		}
		u.Strokes.Rrect(gtx, image.Rectangle{Max: size}, r, 1, theme.BorderLight)
	}
	return layout.Dimensions{Size: size}
}

func (u *Kit) ButtonWith(gtx layout.Context, c *widget.Clickable, id string, kind ButtonKind, size ButtonSize, content func(ink color.NRGBA) layout.Widget) layout.Dimensions {
	if kind == ButtonPrimary {
		u.PrimaryIDs = append(u.PrimaryIDs, id)
	}
	if _, ok := ButtonTone(kind); ok {
		u.Tinted = append(u.Tinted, TintedButton{Id: id, Kind: kind})
	}
	return u.Ringed(gtx, c, ButtonRadius(gtx), func(gtx layout.Context) layout.Dimensions {
		return c.Layout(gtx, Labelled(id, func(gtx layout.Context) layout.Dimensions {
			return layout.Background{}.Layout(gtx,
				func(gtx layout.Context) layout.Dimensions { return u.ButtonFace(gtx, c, id, kind) },
				func(gtx layout.Context) layout.Dimensions {
					return ButtonInset(size).Layout(gtx, content(ButtonInk(kind)))
				},
			)
		}))
	})
}

func (u *Kit) ButtonLabel(size ButtonSize, label string) func(color.NRGBA) layout.Widget {
	return func(ink color.NRGBA) layout.Widget {
		return u.Label(theme.FontUIMedium, ButtonText(size), ink, label).Layout
	}
}

func ToolFill(on, held bool) color.NRGBA {
	switch {
	case on:
		return theme.Selected
	case held:
		return theme.Pressed
	}
	return theme.SurfaceRaised
}

func (u *Kit) LinkWith(gtx layout.Context, c *widget.Clickable, id, text string, size unit.Sp, ink, hover, pressed color.NRGBA) layout.Dimensions {
	return u.Ringed(gtx, c, ButtonRadius(gtx), func(gtx layout.Context) layout.Dimensions {
		return c.Layout(gtx, LabelledBox(id, func(gtx layout.Context) layout.Dimensions {
			held, over := u.Held(c, id), c.Hovered()
			colour := StateFill(ink, hover, pressed, held, over)
			dims := u.Label(theme.FontUI, size, colour, text).Layout(gtx)
			if held || over {
				y := dims.Size.Y - dims.Baseline + gtx.Dp(2)
				paint.FillShape(gtx.Ops, colour, clip.Rect{Min: image.Pt(0, y), Max: image.Pt(dims.Size.X, y+1)}.Op())
			}
			return dims
		}))
	})
}

func (u *Kit) LinkSized(gtx layout.Context, c *widget.Clickable, id, text string, size unit.Sp) layout.Dimensions {
	return u.LinkWith(gtx, c, id, text, size, theme.Accent, theme.Accent, theme.AccentPressed)
}
