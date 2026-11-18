package uiview

import (
	"image"
	"time"

	"gioui.org/layout"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type LiveRow struct {
	Lit, Bar, Removed bool
	Start             time.Time
	Quiet             bool
	Seen              bool
	Frame             int
}

func PaintLit(gtx layout.Context, width, height int, alpha float32) {
	c := theme.Accent
	c.A = uint8(0x55 * alpha)
	kit.FillRectAt(gtx, image.Rect(0, 0, width, height), c)
}

func PaintLiveBar(gtx layout.Context, height int) {
	kit.FillRectAt(gtx, image.Rect(0, 0, gtx.Dp(2), height), theme.Accent)
}
