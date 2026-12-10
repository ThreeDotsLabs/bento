package ui

import (
	"image/color"

	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (u *UI) keyboardArea() (uiview.FocusArea, bool) {
	if m := u.Modal(); m != "" && m != "rename" {
		return 0, false
	}
	return u.focusArea, true
}

func (u *UI) hasKeyboard(area uiview.FocusArea) bool {
	at, ok := u.keyboardArea()
	return ok && at == area
}

func (u *UI) OverviewHasKeyboard() bool {
	area, ok := u.keyboardArea()
	return ok && u.OverviewOpen() && (area == uiview.AreaOverview || area == uiview.AreaPane)
}

func regionInk() color.NRGBA { return kit.RingInkOn(theme.Hover) }
