package uiview

import (
	"image"
	"image/color"

	"gioui.org/layout"
	"gioui.org/unit"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
)

func Vline(c color.NRGBA) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		size := image.Pt(1, gtx.Constraints.Max.Y)
		kit.FillRect(gtx, size, c)
		return layout.Dimensions{Size: size}
	}
}

func Vrule(c color.NRGBA, height unit.Dp) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		size := image.Pt(1, gtx.Dp(height))
		kit.FillRect(gtx, size, c)
		return layout.Dimensions{Size: size}
	}
}

func Truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n-1] + "…"
}
