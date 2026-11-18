package kit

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

type LoaderSize struct {
	Box  unit.Dp
	Text unit.Sp
}

var MarkBubbles = [3]struct{ x, y, r float32 }{
	{98.6, 62.3, 8.7},
	{125.7, 39.4, 10.7},
	{101.5, 22.6, 5.8},
}

const MarkSpan = 54.2

var MarkMid = f32.Pt(113.15, 43.9)

const (
	RiseCycle  = 1500 * time.Millisecond
	RiseFrames = 45
	RiseLag    = 160 * time.Millisecond
	RiseUp     = 280 * time.Millisecond
	RiseDown   = 550 * time.Millisecond
	RiseFloor  = 0.32
)

var RiseLevels = func() (lv [RiseFrames][3]float32) {
	for f := range RiseFrames {
		t := RiseCycle * time.Duration(f) / RiseFrames
		for i := range MarkBubbles {
			u := (t - RiseLag*time.Duration(i) + RiseCycle) % RiseCycle
			switch {
			case u < RiseUp:
				lv[f][i] = float32(CubicBezier(0.23, 1, 0.32, 1, float64(u)/float64(RiseUp)))
			case u < RiseUp+RiseDown:
				lv[f][i] = float32(1 - CubicBezier(0.77, 0, 0.175, 1, float64(u-RiseUp)/float64(RiseDown)))
			}
		}
	}
	return lv
}()

func CubicBezier(x1, y1, x2, y2, x float64) float64 {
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

func (u *Kit) Loader(c Colour, sz LoaderSize) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		box := gtx.Dp(sz.Box)
		DrawMark(gtx, box, c, RiseLevels[Tick(gtx, RiseCycle/RiseFrames, RiseFrames)])
		size := gtx.Constraints.Constrain(image.Pt(box, box))
		capHalf := int(float32(gtx.Sp(sz.Text))*0.364 + 0.5)
		return layout.Dimensions{Size: size, Baseline: size.Y - box/2 - capHalf}
	}
}

func DrawMark(gtx layout.Context, box int, c Colour, lit [3]float32) {
	s := float32(box) * 0.9 / MarkSpan
	top, bottom := theme.Mix(c, color.NRGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff}, 0.12), theme.Mix(c, color.NRGBA{A: 0xff}, 0.10)
	for i, b := range MarkBubbles {
		d := max(2, int(math.Round(float64(2*b.r*s))))
		x := int(math.Round(float64(float32(box)/2 + (b.x-MarkMid.X)*s - float32(d)/2)))
		y := int(math.Round(float64(float32(box)/2 + (b.y-MarkMid.Y)*s - float32(d)/2)))
		a := BubbleAlpha(c, lit[i])
		top.A, bottom.A = a, a
		FillEllipseLit(gtx, image.Rect(x, y, x+d, y+d), top, bottom)
	}
}

func BubbleAlpha(c Colour, level float32) uint8 {
	power := 0.68
	if Luma(c) > 0.5 {
		power = 1.8
	}
	return uint8(float64(c.A)*math.Pow(float64(RiseFloor+(1-RiseFloor)*level), power) + 0.5)
}

func Luma(c Colour) float32 {
	return (0.2126*float32(c.R) + 0.7152*float32(c.G) + 0.0722*float32(c.B)) / 255
}
