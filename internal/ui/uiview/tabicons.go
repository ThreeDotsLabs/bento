package uiview

import (
	"image/color"

	"gioui.org/widget"
)

type TabGlyph struct {
	Icon   *widget.Icon
	Colour color.NRGBA
	Name   string
}
