package ui

import (
	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (u *UI) keyListStop(gtx layout.Context) {
	e, region, ok := u.StopKey(gtx)
	if !ok || u.Modal() != "" {
		return
	}
	id := windowOfRegion(region)
	if id == uiview.TwNone {
		return
	}
	u.FocusToolWindow(gtx, id)
	u.navigate(e)
}

func windowOfRegion(region string) uiview.ToolWindowID {
	for id := uiview.TwSpaces; id < uiview.TwCount; id++ {
		if toolTabRegion(id) == region {
			return id
		}
	}
	return uiview.TwNone
}
