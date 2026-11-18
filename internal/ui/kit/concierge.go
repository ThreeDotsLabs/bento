package kit

import (
	"image"
	"image/color"

	"gioui.org/layout"
)

func HatIcon(gtx layout.Context, size int, c color.NRGBA) layout.Dimensions {
	px := func(f float64) int { return int(float64(size)*f + 0.5) }
	fill := func(x0, y0, x1, y1, r int) {
		FillRoundRectAt(gtx, image.Rect(x0, y0, x1, y1), c, r)
	}
	brimH := max(px(0.11), 2)
	band := max(px(0.07), 1)
	foot := max(px(0.08), 1)
	brimTop := size - brimH - px(0.05)
	crownL, crownR := px(0.25), px(0.75)
	fill(crownL, px(0.14), crownR, brimTop-band-foot, max(px(0.07), 1))
	fill(crownL, brimTop-foot, crownR, brimTop, 0)
	fill(px(0.02), brimTop, size-px(0.02), brimTop+brimH, max(px(0.05), 1))
	return layout.Dimensions{Size: image.Pt(size, size)}
}
