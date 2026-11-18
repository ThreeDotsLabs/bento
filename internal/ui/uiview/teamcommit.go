package uiview

import "gioui.org/widget"

type teamCommitWidgets struct {
	Review, UseIt, Yours, OpenOutput widget.Clickable
	Own                              widget.Bool
}
