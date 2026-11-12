package ui

import (
	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

func (u *UI) accountChip(gtx layout.Context, c *widget.Clickable, ag core.Agent) layout.Dimensions {
	if !u.state.SeveralAccounts(ag.SpaceID, core.AgentKindOfName(ag.Name)) {
		return layout.Dimensions{}
	}
	acc, ok := u.state.PaneAccount(ag.PaneID)
	if !ok || len(u.state.SwitchAccounts(ag.PaneID)) < 2 {
		return layout.Dimensions{}
	}
	if c.Clicked(gtx) {
		u.openUsagePopup()
	}
	_, _, pane, _ := u.state.Pane(ag.PaneID)
	text, ink := "· "+acc.Name, theme.TextDim
	want, _, _ := u.state.AccountFor(ag.PaneID, core.AgentKindOfName(ag.Name))
	if next, ok := u.state.Account(pane.AccountNext); ok {
		text += " → " + next.Name + " after this turn"
	} else if want.ID != "" && want.ID != acc.ID {
		text, ink = text+" · restart to apply", sbAmber()
	} else if u.state.TabOnlyAccount(ag.PaneID) {
		text, ink = text+" · this tab only", sbAmber()
	}
	return layout.Inset{Left: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return u.quietControl(gtx, c, "status:account", u.label(theme.FontUI, theme.TextSizeSmall, ink, text).Layout)
	})
}

func (u *UI) atLimit(paneID core.ID) bool {
	acc, ok := u.state.PaneAccount(paneID)
	if !ok {
		return false
	}
	for _, l := range u.state.AccountMeter(acc.ID).Limits {
		if liveLimit(l, u.now).Percent >= 100 {
			return true
		}
	}
	return false
}

func (u *UI) accountMoveBar(pane core.Pane) slotView {
	working := theme.StatusColor(core.Working)
	to := "another account"
	if next, ok := u.state.Account(pane.AccountNext); ok {
		to = next.Name
	}
	return slotView{
		strip: "account-move:" + string(pane.ID), accent: working, icon: u.icons.history, iconInk: working,
		textID: "account-move-bar", text: "Moves to " + to + " when its turn ends", ink: theme.Text, note: "the conversation resumes",
		actions: []stripAction{
			{id: "account-move-now", label: "Now", tip: "Stops the turn and restarts it on " + to, do: func() {
				u.sink.Push(core.RestartOnAccount{PaneIDs: []core.ID{pane.ID}, AccountID: pane.AccountNext, Now: []core.ID{pane.ID}})
			}},
			{id: "account-move-cancel", label: "Cancel", do: func() { u.sink.Push(core.CancelAccountRestart{PaneID: pane.ID}) }},
		},
	}
}
