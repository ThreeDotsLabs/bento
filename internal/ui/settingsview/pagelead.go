package settingsview

import (
	"fmt"

	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func NeedYouLead(bad, waits, n int, one, many string) (string, kit.Colour) {
	need := bad + waits
	if need == 0 {
		return "", theme.TextDim
	}
	ink := StateWaits()
	if bad > 0 {
		ink = StateBad()
	}
	switch {
	case n == 1:
		return "This " + one + " needs you.", ink
	case need == 1:
		return fmt.Sprintf("1 of %d %s needs you.", n, many), ink
	}
	return fmt.Sprintf("%d of %d %s need you.", need, n, many), ink
}

func (u *SettingsView) appPageLead() (string, kit.Colour) {
	switch u.Settings.Page {
	case uiview.PageMCP:
		waits, all := 0, u.mcpKeptURLs()
		for _, k := range all {
			if u.mcpNeedsYou(k) {
				waits++
			}
		}
		return NeedYouLead(0, waits, len(all), "server", "servers")
	case uiview.PageAccounts:
		return u.accountsLead()
	case uiview.PageGitLab:
		return u.gitlabLead()
	case uiview.PageRemovedWorktrees:
		return u.RemovedLead()
	case uiview.PageRemEnvs:
		return u.RemEnvsLead()
	case uiview.PagePermissions:
		return u.permissionsLead()
	}
	return "", theme.TextDim
}

func (u *SettingsView) pageLead(gtx layout.Context, words string, ink kit.Colour) layout.Dimensions {
	if words == "" {
		return layout.Dimensions{}
	}
	return layout.Inset{Top: 1}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		l := u.Label(theme.FontUI, theme.TextSize, ink, words)
		l.MaxLines = 0
		return u.Area("settings-page-lead", l.Layout)(gtx)
	})
}
