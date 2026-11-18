package kit

import (
	"image"

	"gioui.org/layout"
)

func ScrollLane(gtx layout.Context, size image.Point) image.Rectangle {
	return image.Rect(size.X-gtx.Dp(13), 0, size.X-gtx.Dp(9), size.Y)
}
