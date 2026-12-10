package uiview

import (
	"image"

	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type DiskFix struct {
	Grow, Clean, CleanOK, CleanNo, Cont widget.Clickable
	Size                                widget.Editor
	Sized, Asking                       bool
	Err                                 string
	Open, Copy                          widget.Clickable
}

func HairlineW(gtx layout.Context) layout.Dimensions {
	h := gtx.Dp(1)
	paint.FillShape(gtx.Ops, theme.Border, clip.Rect(image.Rect(0, 0, gtx.Constraints.Max.X, h)).Op())
	return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, h)}
}
