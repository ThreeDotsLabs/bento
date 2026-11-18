package uiview

import "gioui.org/widget"

type FootButton struct {
	Name, Label, Tip string
	Why              string
	Primary          bool
	Approves         bool
	Chord            bool
	Click            *widget.Clickable
	Do               func()
}
