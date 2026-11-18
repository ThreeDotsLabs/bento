package menus

import (
	"image"

	"gioui.org/font"
	"gioui.org/io/event"
	"gioui.org/layout"
	"gioui.org/unit"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
)

type Menus struct {
	*kit.Kit
	Host
}

type Host interface {
	DotWidget(s core.Status, none bool) layout.Widget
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
