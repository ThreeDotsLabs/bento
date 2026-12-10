package menus

import (
	"image"

	"gioui.org/font"
	"gioui.org/io/event"
	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
)

type Menus struct {
	*kit.Kit
	Host
}

type Host interface {
	ChoseAction(a keymap.Action)
	CountByHand(a keymap.Action)
	DotWidget(s core.Status, none bool) layout.Widget
	MenuFilterField(gtx layout.Context, ed *widget.Editor, hint string) layout.Dimensions
	FileIcon(label string, p string, size unit.Dp) layout.Widget
	Icons() kit.IconSet
	LastPress() image.Point
	NoteMenu(m *Menu)
	Progress(gtx layout.Context, a *Arrival) (p float32, scale float32)
	RadioDot(gtx layout.Context, on bool) layout.Dimensions
	RootFocusTag() event.Tag
	SetRefocus()
	TextWidth(gtx layout.Context, f font.Font, size unit.Sp, text string) int
}
