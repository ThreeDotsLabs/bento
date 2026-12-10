package kit

import (
	"image"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

const (
	SurfaceMenu = -1
	SurfaceTip  = -2
)

func surfaceRadius(gtx layout.Context, radius int, size image.Point) int {
	switch {
	case radius == 0:
		return 0
	case radius == SurfaceMenu:
		return gtx.Dp(theme.RadiusMenu)
	case radius == SurfaceTip, min(size.X, size.Y) < gtx.Dp(40):
		return gtx.Dp(theme.RadiusTip)
	}
	return gtx.Dp(theme.RadiusWindow)
}

func (u *Kit) Surface(gtx layout.Context, radius int, content layout.Widget) layout.Dimensions {
	rec := op.Record(gtx.Ops)
	dims := content(OnSurface(gtx))
	call := rec.Stop()
	size := image.Pt(max(dims.Size.X, gtx.Constraints.Min.X), max(dims.Size.Y, gtx.Constraints.Min.Y))
	r := image.Rectangle{Max: size}
	kind := radius
	radius = min(surfaceRadius(gtx, radius, size), min(size.X, size.Y)/2)
	depth := shadowWindow
	switch {
	case kind == SurfaceMenu:
		depth = shadowMenu
	case radius <= gtx.Dp(theme.RadiusTip):
		depth = shadowTip
	}
	SoftShadow(gtx, r, radius, depth)
	FillRoundRectAt(gtx, r, theme.Popup, radius)
	if radius > 0 {
		c := clip.UniformRRect(r, radius).Push(gtx.Ops)
		call.Add(gtx.Ops)
		c.Pop()
	} else {
		call.Add(gtx.Ops)
	}
	u.Strokes.Rrect(gtx, r, radius, 1, SurfaceEdge())
	return layout.Dimensions{Size: size, Baseline: dims.Baseline}
}
