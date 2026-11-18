package shipview

import (
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
)

type shipNotesWidgets struct {
	Prev, Next, Discard, CancelMove widget.Clickable
	Cursor                          core.ID
}
