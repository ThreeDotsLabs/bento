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
		label := u.Label(theme.FontUI, theme.TextSizeSmall, l.C, l.Text)
		if l.Wrap {
			label.MaxLines = 4
		}
		children = append(children, layout.Rigid(label.Layout))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}
