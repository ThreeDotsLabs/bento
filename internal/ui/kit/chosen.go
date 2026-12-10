package kit

import (
	"image/color"

	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

func ChosenFill(ground color.NRGBA, keyed bool) color.NRGBA {
	dark := LookDark()
	if keyed {
		if dark {
			return theme.Mix(ground, theme.Accent, 0.32)
		}
		return theme.Mix(ground, theme.Accent, 0.30)
	}
	if dark {
		return theme.Mix(ground, theme.Text, 0.07)
	}
	return theme.Mix(ground, theme.Text, 0.08)
}

func ListChosenFill(keyed bool) color.NRGBA { return ChosenFill(theme.Surface, keyed) }

func KeyTabFill() color.NRGBA { return theme.Mix(RaisedFill(), theme.Accent, 0.28) }

func TabTitleInk(keyed bool) color.NRGBA {
	if keyed {
		return theme.Text
	}
	return theme.TextDim
}

const RowLookKey = "bento.row"

type RowLook uint8

const (
	RowPlain RowLook = iota
	RowQuiet
	RowKeyed
)

type rowInks struct {
	look RowLook
	fill color.NRGBA
}

func ChosenLook(chosen, keyed bool) RowLook {
	switch {
	case !chosen:
		return RowPlain
	case keyed:
		return RowKeyed
	}
	return RowQuiet
}

func WithRowLook(gtx layout.Context, look RowLook, fill color.NRGBA) layout.Context {
	if look == RowPlain && gtx.Values[RowLookKey] == nil {
		return gtx
	}
	v := make(map[string]any, len(gtx.Values)+1)
	for k, x := range gtx.Values {
		v[k] = x
	}
	v[RowLookKey] = rowInks{look: look, fill: fill}
	gtx.Values = v
	return gtx
}

func RowLookOf(gtx layout.Context) RowLook {
	r, _ := gtx.Values[RowLookKey].(rowInks)
	return r.look
}

func RowInk(gtx layout.Context, c color.NRGBA) color.NRGBA {
	r, _ := gtx.Values[RowLookKey].(rowInks)
	switch r.look {
	case RowQuiet:
		if c == theme.Text {
			return theme.TextDim
		}
	case RowKeyed:
		return ReadableOn(c, r.fill)
	}
	return c
}

func RowWords(gtx layout.Context) color.NRGBA { return RowInk(gtx, theme.Text) }

func ReadableOn(c, ground color.NRGBA) color.NRGBA {
	if theme.Contrast(c, ground) >= 4.5 {
		return c
	}
	to := color.NRGBA{A: 0xff}
	if theme.Luminance(ground) < 0.18 {
		to = color.NRGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff}
	}
	out := c
	for t := float32(0.05); theme.Contrast(out, ground) < 4.5 && t <= 1; t += 0.05 {
		out = theme.Mix(c, to, t)
	}
	return out
}
