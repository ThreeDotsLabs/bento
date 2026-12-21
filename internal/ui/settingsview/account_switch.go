package settingsview

import (
	"gioui.org/layout"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
	"github.com/ThreeDotsLabs/bento/internal/ui/usage"
)

func (u *SettingsView) AccountChip(gtx layout.Context, c *widget.Clickable, ag core.Agent) layout.Dimensions {
	if u.State().OpencodePane(ag.PaneID) {
		return u.opencodeChip(gtx, c, ag)
	}
	if !u.State().SeveralAccounts(ag.SpaceID, core.AgentKindOfName(ag.Name)) {
		return layout.Dimensions{}
	}
	acc, ok := u.State().PaneAccount(ag.PaneID)
	if !ok || len(u.State().SwitchAccounts(ag.PaneID)) < 2 {
		return layout.Dimensions{}
	}
	if c.Clicked(gtx) {
		u.OpenUsagePopup()
	}
	_, _, pane, _ := u.State().Pane(ag.PaneID)
	text, ink := "· "+acc.Name, theme.TextDim
	want, _ := u.State().StartsOn(ag.PaneID, core.AgentKindOfName(ag.Name), true)
	if next, ok := u.State().Account(pane.AccountNext); ok {
		text += " → " + next.Name + " after this turn"
	} else if want.ID != "" && want.ID != acc.ID {
		text, ink = text+" · restart to apply", uiview.SbAmber()
	} else if u.State().TabOnlyAccount(ag.PaneID) {
		text, ink = text+" · this tab only", uiview.SbAmber()
	}
	return layout.Inset{Left: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return u.QuietControl(gtx, c, "status:account", u.Label(theme.FontUI, theme.TextSizeSmall, ink, text).Layout)
	})
}

func (u *SettingsView) AtLimit(paneID core.ID) bool {
	acc, ok := u.State().PaneAccount(paneID)
	if !ok {
		return false
	}
	model := ""
	if ag, ok := u.State().AgentForPane(paneID); ok {
		model = ag.Model
	}
	if model == "" {
		if _, _, pane, ok := u.State().Pane(paneID); ok {
			model = pane.Model
		}
	}
	for _, l := range u.State().AccountMeter(acc.ID).Limits {
		if model == "" && l.ScopeName() != "" || model != "" && !l.DrawnOnBy(model) {
			continue
		}
		if usage.LiveLimit(l, u.Now()).Percent >= 100 {
			return true
		}
	}
	return false
}

func (u *SettingsView) AccountMoveBar(pane core.Pane) uiview.SlotView {
	working := theme.StatusColor(core.Working)
	to := "another account"
	if next, ok := u.State().Account(pane.AccountNext); ok {
		to = next.Name
	}
	who := "The agent"
	if ag, ok := u.State().AgentForPane(pane.ID); ok && ag.Name != "" {
		who = ag.Name
	}
	return uiview.SlotView{
		Strip: "account-move:" + string(pane.ID), Accent: working, Icon: u.Icons().History, IconInk: working,
		TextID: "account-move-bar", Text: who + " moves to " + to + " when its turn ends", Ink: theme.Text, Note: "its conversation resumes",
		Actions: []uiview.StripAction{
			{Id: "account-move-cancel", Label: "Cancel", Do: func() { u.Sink().Push(core.CancelAccountRestart{PaneID: pane.ID}) }},
			{Id: "account-move-now", Label: "Move Now", Tip: "Stops the turn and restarts it on " + to, Do: func() {
				u.Sink().Push(core.RestartOnAccount{PaneIDs: []core.ID{pane.ID}, AccountID: pane.AccountNext, Now: []core.ID{pane.ID}, Waiting: true})
			}},
		},
	}
}

func (u *SettingsView) opencodeChip(gtx layout.Context, c *widget.Clickable, ag core.Agent) layout.Dimensions {
	any := false
	for _, p := range core.Providers {
		any = any || len(u.State().ProviderAccounts(p)) > 0
	}
	if !any {
		return layout.Dimensions{}
	}
	if c.Clicked(gtx) {
		u.OpenUsagePopup()
	}
	text := "· " + core.OpencodeOwnSignInName
	if acc, ok := u.State().PaneAccount(ag.PaneID); ok {
		text = "· " + acc.Name
	}
	return layout.Inset{Left: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return u.QuietControl(gtx, c, "status:account", u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, text).Layout)
	})
}
