package uiview

import (
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
)

type ScopeCombo struct {
	Menu menus.Menu
	Btn  widget.Clickable
}
