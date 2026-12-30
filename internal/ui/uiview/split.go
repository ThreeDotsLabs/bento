package uiview

import (
	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
)

type Split struct {
	Main, Arrow *widget.Clickable
	Menu        *menus.Menu
	ID          string
	Lead        layout.Widget
	Label, Hint string
	Primary     bool
	Busy        bool
	Tip         func(gtx layout.Context, half layout.Widget) layout.Dimensions
	Items       []menus.MenuItem
}
