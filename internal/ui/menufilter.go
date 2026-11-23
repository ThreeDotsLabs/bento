package ui

import (
	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

func (u *UI) MenuFilterField(gtx layout.Context, ed *widget.Editor, hint string) layout.Dimensions {
	return layout.Inset{Left: theme.PadSmall, Right: theme.PadSmall, Top: theme.PadSmall, Bottom: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		focused := gtx.Source.Focused(ed)
		border, ink := theme.BorderLight, theme.TextDim
		if focused {
			border, ink = theme.Accent, theme.Accent
		}
		return u.InputBox(gtx, border, theme.Bg, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return kit.SmallIconColour(gtx, u.icons.Search, theme.IconInline, ink)
				}),
				kit.Hspace(theme.PadSmall),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Constraints.Max.X
					u.TextField(ed, u.focusArea)
					es := u.Editor(ed, hint)
					es.Font, es.TextSize, es.Color, es.HintColor, es.SelectionColor = theme.FontUI, theme.TextSize, theme.Text, theme.TextFaint, theme.TextSelection
					return u.Area("field:menu-filter", es.Layout)(gtx)
				}),
			)
		})
	})
}

func (u *UI) clearMenuFilter() bool {
	for _, m := range u.openMenus {
		if m.ClearFilter() {
			return true
		}
	}
	return false
}
