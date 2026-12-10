package ui

import (
	"cmp"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
)

func (u *UI) forkWhy(pane core.ID) string {
	sp, wt, p, ok := u.state.Pane(pane)
	ag, _ := u.state.AgentForPane(pane)
	why := u.state.ForkRefused(pane, u.now)
	if why == "" && ok {
		why = u.continueLaunchWhy(sp, p, cmp.Or(p.AgentRan, core.AgentKindOfName(ag.Name)))
	}
	return whySentence(why, ag.Name, wt.DisplayName(), sp.Name)
}

func (u *UI) ForkMenuItem(pane core.ID) menus.MenuItem {
	item := menus.MenuItem{Id: "agent-fork", Label: "Fork Conversation", Hint: u.Hint(keymap.AgentFork), Of: keymap.AgentFork, Action: func() {
		u.sink.Push(core.ForkConversation{PaneID: pane, Open: true})
	}}
	if why := u.forkWhy(pane); why != "" {
		item.Disabled, item.Line, item.Action = true, why, nil
	}
	return item
}

func (u *UI) forkKey() {
	ag, _, ok := u.ActiveAgent()
	if !ok {
		u.sink.Push(core.AddNotice{Notice: core.Notice{Title: "Fork Conversation", Body: "No agent in view: open an agent's tab first"}})
		return
	}
	item := u.ForkMenuItem(ag.PaneID)
	u.pressEntry([]menus.MenuItem{item}, item.Id, "Fork Conversation", item.Line)
}
