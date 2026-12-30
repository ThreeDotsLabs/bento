package settingsview

import (
	"strings"

	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/usage"
)

func (u *SettingsView) budgetWhileRows(b *PageRows) {
	b.Group("budget-while", "A budget for a while", nil)
	b.Row(LookRow{ID: "settings:usage-budget-while", Label: "All agents together", Named: "A budget for a while",
		Line: "Until a time you pick: before you leave them for the evening.",
		Control: func(gtx layout.Context) layout.Dimensions {
			btn := u.WhileSettingsButton()
			if btn.Clicked(gtx) {
				u.CloseDialog()
				u.OpenWhileSheet()
			}
			words, reached, runs := usage.WhileStatusWords(u.State(), gtx.Now)
			label, ink := "None running", theme.TextDim
			if runs {
				label, ink = strings.ToUpper(words[:1])+words[1:], theme.Text
				if reached {
					ink = theme.Danger
				}
			}
			return controls(
				u.Area("settings:usage-budget-while:state", u.Label(theme.FontUI, theme.TextSize, ink, label).Layout),
				func(gtx layout.Context) layout.Dimensions {
					return u.rowButton(gtx, btn, "settings:usage-budget-while", "Budget for a While…")
				},
			)(gtx)
		}}, "For all agents together, until a time you pick.")
}
