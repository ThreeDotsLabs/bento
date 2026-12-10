package shipview

import (
	"gioui.org/layout"
	"gioui.org/widget"
)

type PingButtons struct {
	Open, Close        widget.Clickable
	Settings           widget.Clickable
	Unmute, Show, Send widget.Clickable
	Hovered            bool
	Keyed              func(gtx layout.Context, c *widget.Clickable, bid, word string, link layout.Widget) layout.Dimensions
}

func (b *PingButtons) Link(gtx layout.Context, c *widget.Clickable, bid, word string, link layout.Widget) layout.Dimensions {
	if b.Keyed == nil {
		return link(gtx)
	}
	return b.Keyed(gtx, c, bid, word, link)
}
