package kit

import (
	"image"
	"image/color"
	"math"

	"gioui.org/layout"
	"gioui.org/unit"
)

const BarGap unit.Dp = 12

const CapsuleInkRoom unit.Dp = 12

func CapsuleAt(gtx layout.Context, h, pad unit.Dp, left, right int, fill color.NRGBA, content layout.Widget) layout.Dimensions {
	return layout.Background{}.Layout(gtx,
		func(gtx layout.Context) layout.Dimensions {
			RimFace(gtx, image.Rectangle{Max: gtx.Constraints.Min}, gtx.Constraints.Min.Y, fill)
			return layout.Dimensions{Size: gtx.Constraints.Min}
		},
		func(gtx layout.Context) layout.Dimensions {
			gtx = InCapsule(gtx, gtx.Dp(h)/2, gtx.Dp(pad))
			in := layout.Inset{Left: gtx.Metric.PxToDp(left), Right: gtx.Metric.PxToDp(right), Top: pad, Bottom: pad}
			return in.Layout(gtx, content)
		},
	)
}

func InkPads(room int, first, last float32) (left, right int) {
	left = room - int(math.Round(float64(first)))
	right = room - int(math.Round(float64(last)))
	return max(left, 0), max(right, 0)
}

func CapsuleButtonFace(gtx layout.Context, size image.Point, on, over, held bool) {
	r := ButtonCorner(gtx, size.Y)
	switch {
	case on:
		FillRoundRect(gtx, size, ChipOnFill(), r)
	case held || over:
		FillRoundRect(gtx, size, ToolFill(false, held), r)
	}
}
