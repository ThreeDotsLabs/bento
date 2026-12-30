package kit

import (
	"image"
	"image/color"
	"math"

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
	ButtonPadX      unit.Dp = 12
	ButtonPadY      unit.Dp = 6
	ButtonSmallPadX unit.Dp = 6
	ButtonSmallPadY unit.Dp = 3
)

type TintedButton struct {
	Id   string
	Kind ButtonKind
}

func ButtonInset(size ButtonSize) layout.Inset {
	padX, smallPadX := ButtonPadX, ButtonSmallPadX
	if size == ButtonRegular {
		const line unit.Dp = 17
		top := unit.Dp(math.Floor(float64(theme.ControlSheetH-line) / 2))
		return layout.Inset{Left: padX, Right: padX, Top: top, Bottom: theme.ControlSheetH - line - top}
	}
	if size == ButtonSmall {
		return layout.Inset{Left: smallPadX, Right: smallPadX, Top: ButtonSmallPadY, Bottom: ButtonSmallPadY}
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

func ButtonRadius(gtx layout.Context) int {
	if r, ok := gtx.Values[nestedCornerKey].(int); ok {
		return r
	}
	return gtx.Dp(theme.ControlCorner)
}

func (u *Kit) ButtonFace(gtx layout.Context, c *widget.Clickable, id string, kind ButtonKind) layout.Dimensions {
	size := gtx.Constraints.Min
	r := ButtonCorner(gtx, size.Y)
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
		PlainFace(gtx, size, over, held)
	}
	return layout.Dimensions{Size: size}
}

func PlainFace(gtx layout.Context, size image.Point, over, held bool) {
	a := plainFillAlpha()
	if over {
		a += 0x0a
	}
	if held {
		a += 0x14
	}
	fill := theme.Text
	fill.A = a
	FillRoundRect(gtx, size, fill, ButtonCorner(gtx, size.Y))
}

func PrimaryFace(gtx layout.Context, size image.Point) {
	FillRoundRect(gtx, size, theme.Accent, ButtonCorner(gtx, size.Y))
}

func plainFillAlpha() uint8 {
	if theme.Current() == theme.Light {
		return 0x19
	}
	return 0x0e
}

func BusyButtonFace(gtx layout.Context, primary bool) layout.Dimensions {
	size := gtx.Constraints.Min
	if !primary {
		PlainFace(gtx, size, false, false)
		return layout.Dimensions{Size: size}
	}
	fill := theme.Accent
	fill.A = 0x99
	FillRoundRect(gtx, size, fill, ButtonCorner(gtx, size.Y))
	return layout.Dimensions{Size: size}
}

func GreyedButtonFace(gtx layout.Context) layout.Dimensions {
	size := gtx.Constraints.Min
	fill := theme.Text
	fill.A = 0x08
	if theme.Current() == theme.Light {
		fill.A = 0x0a
	}
	FillRoundRect(gtx, size, fill, ButtonCorner(gtx, size.Y))
	return layout.Dimensions{Size: size}
}

func GreyedInk() color.NRGBA {
	if theme.Current() == theme.Light {
		return theme.Mix(theme.TextFaint, theme.Popup, 0.35)
	}
	return theme.TextFaint
}

func (u *Kit) ButtonWith(gtx layout.Context, c *widget.Clickable, id string, kind ButtonKind, size ButtonSize, content func(ink color.NRGBA) layout.Widget) layout.Dimensions {
	if kind == ButtonPrimary {
		u.PrimaryIDs = append(u.PrimaryIDs, id)
	}
	if _, ok := ButtonTone(kind); ok {
		u.Tinted = append(u.Tinted, TintedButton{Id: id, Kind: kind})
	}
	return u.Ringed(gtx, c, RingButton, func(gtx layout.Context) layout.Dimensions {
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
		l := u.Label(theme.FontUIMedium, ButtonText(size), ink, label)
		return func(gtx layout.Context) layout.Dimensions {
			in := ButtonInset(size)
			below := float32(gtx.Dp(in.Bottom)-gtx.Dp(in.Top)) / 2
			return onXMiddle(gtx, l, 0, below, l.Layout)
		}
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
	gtx.Constraints.Min = image.Point{}
	dims := c.Layout(gtx, LabelledBox(id, func(gtx layout.Context) layout.Dimensions {
		held, over := u.Held(c, id), c.Hovered()
		colour := StateFill(ink, hover, pressed, held, over)
		dims := u.Label(theme.FontUI, size, colour, text).Layout(gtx)
		LinkCursor(gtx.Ops)
		if held || over {
			y := dims.Size.Y - dims.Baseline + gtx.Dp(2)
			paint.FillShape(gtx.Ops, colour, clip.Rect{Min: image.Pt(0, y), Max: image.Pt(dims.Size.X, y+1)}.Op())
		}
		return dims
	}))
	u.RingLine(gtx, c, dims.Size)
	return dims
}

func (u *Kit) LinkSized(gtx layout.Context, c *widget.Clickable, id, text string, size unit.Sp) layout.Dimensions {
	return u.LinkWith(gtx, c, id, text, size, theme.Accent, theme.Accent, theme.AccentPressed)
}

const nestedCornerKey = "bento.nestedCorner"

func InCapsule(gtx layout.Context, outer, gap int) layout.Context {
	v := make(map[string]any, len(gtx.Values)+1)
	for k, x := range gtx.Values {
		v[k] = x
	}
	v[nestedCornerKey] = max(outer-gap, 0)
	gtx.Values = v
	return gtx
}
