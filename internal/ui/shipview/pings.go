package shipview

import "gioui.org/widget"

type PingButtons struct {
	Open, Close        widget.Clickable
	Settings           widget.Clickable
	Unmute, Show, Send widget.Clickable
	Hovered            bool
}
