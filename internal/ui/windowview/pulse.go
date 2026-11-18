package windowview

import (
	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (u *WindowView) pulsedDot(s core.Status, none bool, of uiview.PulseOf) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions { return u.PulsedDot(gtx, s, none, of) }
}
