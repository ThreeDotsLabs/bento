package uiview

import (
	"gioui.org/widget"
)

type DidntStartCard struct {
	Retry, Fix, Close *widget.Clickable
	FixLabel          string
	FixFirst          bool
	Feedback          func()
}
