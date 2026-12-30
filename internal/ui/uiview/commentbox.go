package uiview

import (
	"gioui.org/layout"
)

type CommentBox struct {
	ID      string
	Preview *WritePreview
	Text    string
	Field   layout.Widget
	Open    func(link string)
	Ask     layout.Widget
	Refused layout.Widget
	Buttons []layout.FlexChild
}
