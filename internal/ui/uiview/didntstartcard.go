package uiview

import (
	"gioui.org/layout"
	"gioui.org/widget"
)

type DidntStartCard struct {
	Retry, Fix, Close *widget.Clickable
	FixLabel          string
	Feedback          layout.Widget
}
