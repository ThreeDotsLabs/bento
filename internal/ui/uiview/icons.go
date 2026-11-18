package uiview

import (
	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

func SmallIcon(gtx layout.Context, ic *widget.Icon, size unit.Dp) layout.Dimensions {
	return kit.SmallIconColour(gtx, ic, size, theme.TextDim)
}
