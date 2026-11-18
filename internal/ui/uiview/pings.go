package uiview

import (
	"image"
	"image/color"

	"gioui.org/layout"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
)

func FilledDot(gtx layout.Context, c color.NRGBA, size int) layout.Dimensions {
	pt := image.Pt(size, size)
	kit.FillEllipse(gtx, image.Rectangle{Max: pt}, c)
	return layout.Dimensions{Size: pt}
}
