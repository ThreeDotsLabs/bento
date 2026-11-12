package ui

import (
	"image"
	"image/color"
	"math"
	"time"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/unit"

	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type loaderSize struct {
	box  unit.Dp
	text unit.Sp
}

var (
	loaderSmall   = loaderSize{12, theme.TextSizeSmall}
	loaderRegular = loaderSize{14, theme.TextSize}
)

var markBubbles = [3]struct{ x, y, r float32 }{
	{98.6, 62.3, 8.7},
	{125.7, 39.4, 10.7},
	{101.5, 22.6, 5.8},
}

const markSpan = 54.2

var markMid = f32.Pt(113.15, 43.9)

const (
	riseCycle  = 1500 * time.Millisecond
	riseFrames = 45
	riseLag    = 160 * time.Millisecond
	riseUp     = 280 * time.Millisecond
	riseDown   = 550 * time.Millisecond
	riseFloor  = 0.32
)

var riseLevels = func() (lv [riseFrames][3]float32) {
	for f := range riseFrames {
		t := riseCycle * time.Duration(f) / riseFrames
		for i := range markBubbles {
			u := (t - riseLag*time.Duration(i) + riseCycle) % riseCycle
			switch {
			case u < riseUp:
				lv[f][i] = float32(cubicBezier(0.23, 1, 0.32, 1, float64(u)/float64(riseUp)))
			case u < riseUp+riseDown:
				lv[f][i] = float32(1 - cubicBezier(0.77, 0, 0.175, 1, float64(u-riseUp)/float64(riseDown)))
			}
		}
	}
	return lv
}()

func cubicBezier(x1, y1, x2, y2, x float64) float64 {
	if x <= 0 {
		return 0
	}
	if x >= 1 {
		return 1
	}
	cx := 3 * x1
	bx := 3*(x2-x1) - cx
	ax := 1 - cx - bx
	cy := 3 * y1
	by := 3*(y2-y1) - cy
	ay := 1 - cy - by
	lo, hi, t := 0.0, 1.0, x
	for range 30 {
		t = (lo + hi) / 2
		if ((ax*t+bx)*t+cx)*t < x {
			lo = t
		} else {
			hi = t
		}
	}
	return ((ay*t+by)*t + cy) * t
}

func (u *UI) loader(c colour, sz loaderSize) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		box := gtx.Dp(sz.box)
		drawMark(gtx, box, c, riseLevels[tick(gtx, riseCycle/riseFrames, riseFrames)])
		size := gtx.Constraints.Constrain(image.Pt(box, box))
		capHalf := int(float32(gtx.Sp(sz.text))*0.364 + 0.5)
		return layout.Dimensions{Size: size, Baseline: size.Y - box/2 - capHalf}
	}
}

func drawMark(gtx layout.Context, box int, c colour, lit [3]float32) {
	s := float32(box) * 0.9 / markSpan
	top, bottom := theme.Mix(c, color.NRGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff}, 0.12), theme.Mix(c, color.NRGBA{A: 0xff}, 0.10)
	for i, b := range markBubbles {
		d := max(2, int(math.Round(float64(2*b.r*s))))
		x := int(math.Round(float64(float32(box)/2 + (b.x-markMid.X)*s - float32(d)/2)))
		y := int(math.Round(float64(float32(box)/2 + (b.y-markMid.Y)*s - float32(d)/2)))
		a := bubbleAlpha(c, lit[i])
		top.A, bottom.A = a, a
		fillEllipseLit(gtx, image.Rect(x, y, x+d, y+d), top, bottom)
	}
}

func bubbleAlpha(c colour, level float32) uint8 {
	power := 0.68
	if luma(c) > 0.5 {
		power = 1.8
	}
	return uint8(float64(c.A)*math.Pow(float64(riseFloor+(1-riseFloor)*level), power) + 0.5)
}

func luma(c colour) float32 {
	return (0.2126*float32(c.R) + 0.7152*float32(c.G) + 0.0722*float32(c.B)) / 255
}
