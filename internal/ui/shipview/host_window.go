package shipview

import (
	"gioui.org/layout"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (w *CardWidgets) Home(k uiview.HomeKind) *uiview.CardHome {
	h := &w.Homes[k]
	h.List.Axis = layout.Vertical
	return h
}
