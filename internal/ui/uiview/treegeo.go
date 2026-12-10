package uiview

import (
	"gioui.org/f32"
)

type TreeGeo struct {
	RowAt  func(y int) (TreeRow, bool)
	InList func(p f32.Point) bool
	Scroll func(dy int)
	ListH  int
}
