package codeview

import (
	"image"
	"image/color"

	"gioui.org/layout"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
)

func fillTriangle(gtx layout.Context, size image.Point, dir uint8, c color.NRGBA) {
	kit.FillCached(gtx, kit.FillKey{Size: size, Tri: dir}, c)
}
