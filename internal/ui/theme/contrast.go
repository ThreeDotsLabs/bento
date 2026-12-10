package theme

import (
	"image/color"
	"math"
)

var iconColours = map[color.NRGBA]color.NRGBA{}

func IconColour(c color.NRGBA) color.NRGBA {
	if current != Light {
		return c
	}
	if out, ok := iconColours[c]; ok {
		return out
	}
	out := c
	black := color.NRGBA{A: 0xff}
	for t := float32(0); contrast(out, Bg) < 3 && t < 1; t += 0.05 {
		out = Mix(c, black, t)
	}
	iconColours[c] = out
	return out
}

func contrast(a, b color.NRGBA) float64 {
	la, lb := luminance(a), luminance(b)
	return (math.Max(la, lb) + 0.05) / (math.Min(la, lb) + 0.05)
}

func luminance(c color.NRGBA) float64 {
	ch := func(v uint8) float64 {
		x := float64(v) / 255
		if x <= 0.03928 {
			return x / 12.92
		}
		return math.Pow((x+0.055)/1.055, 2.4)
	}
	return 0.2126*ch(c.R) + 0.7152*ch(c.G) + 0.0722*ch(c.B)
}

func Contrast(a, b color.NRGBA) float64 { return contrast(a, b) }

func Luminance(c color.NRGBA) float64 { return luminance(c) }

func LightnessL(c color.NRGBA) float64 {
	y := luminance(c)
	if y > 216.0/24389 {
		return 116*math.Cbrt(y) - 16
	}
	return y * 24389 / 27
}
