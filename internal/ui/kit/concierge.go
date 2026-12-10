package kit

import (
	"image"
	"image/color"

	"gioui.org/layout"
	"gioui.org/widget"
)

var ConciergeGlyph func() *widget.Icon

var NamedIcon func(name string) *widget.Icon

func ConciergeMark(gtx layout.Context, size int, c color.NRGBA) layout.Dimensions {
	if ConciergeGlyph == nil {
		return layout.Dimensions{Size: image.Pt(size, size)}
	}
	gtx.Constraints = layout.Exact(image.Pt(size, size))
	return DrawIcon(gtx, ConciergeGlyph(), c)
}
