package uiview

import (
	"gioui.org/unit"

	"github.com/ThreeDotsLabs/bento/internal/ui/asksheet"
)

const (
	AskMaxWidth unit.Dp = 600
	AskSide     unit.Dp = 12
)

type AskHeadParts struct {
	Fold         func()
	Small        bool
	Shrink, Grow func()
	Then         []asksheet.Then
	Pick         func(id string)
}

func (h *AskHeadParts) Apply(a *asksheet.Ask) {
	if h == nil {
		return
	}
	a.Fold = h.Fold != nil
	a.Small = h.Small && a.Fold
	a.Then = h.Then
}

func (h *AskHeadParts) Answer(press asksheet.Press) bool {
	if h == nil {
		return false
	}
	var do func()
	switch press.Kind {
	case asksheet.PressFold:
		do = h.Fold
	case asksheet.PressShrink:
		do = h.Shrink
	case asksheet.PressGrow:
		do = h.Grow
	case asksheet.PressThen:
		if h.Pick != nil {
			h.Pick(press.ID)
		}
		return true
	default:
		return false
	}
	if do != nil {
		do()
	}
	return true
}
