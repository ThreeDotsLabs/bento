package uiview

import (
	"gioui.org/layout"
	"gioui.org/widget"
)

func EndedPress(gtx layout.Context, c *widget.Clickable) bool {
	h := c.History()
	return len(h) > 0 && h[len(h)-1].End.Equal(gtx.Now)
}
