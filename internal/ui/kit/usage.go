package kit

import (
	"gioui.org/layout"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

func (u *Kit) TooltipLines(gtx layout.Context, lines []TipLine) layout.Dimensions {
	children := make([]layout.FlexChild, 0, len(lines)*2)
	for i, l := range lines {
		if i > 0 {
			children = append(children, Vspace(3))
		}
		children = append(children, layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, l.C, l.Text).Layout))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}
