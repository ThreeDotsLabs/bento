package ui

import (
	"strconv"

	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

const needsMenuWidth unit.Dp = 420

const needsTip = "Agents that wait for you, finished or were cut off · click for the list"

const needsOverviewTip = "Agents that wait for you, finished or were cut off · click for the first card"

type needsView struct {
	pill widget.Clickable
	menu menu
	text string
	n    int
}

func (u *UI) needsPill(gtx layout.Context, v *needsView) layout.Dimensions {
	n, waiting := u.state.NeedsYouCount()
	if n == 0 {
		return layout.Dimensions{}
	}
	if v.text == "" || v.n != n {
		v.n, v.text = n, "Needs you "+strconv.Itoa(n)
	}
	v.menu.area.Activation = pointer.ButtonPrimary
	v.menu.area.AbsolutePosition = true
	v.menu.width = needsMenuWidth
	v.menu.numbered = true
	if !u.overviewOpen() {
		v.pill.Clicked(gtx)
	} else if v.pill.Clicked(gtx) {
		u.overview.openFirstWaiting(u)
	}
	pill := func(gtx layout.Context) layout.Dimensions {
		return v.pill.Layout(gtx, labelled("pill:needs-you", func(gtx layout.Context) layout.Dimensions {
			held, over := u.held(&v.pill, "pill:needs-you"), v.pill.Hovered()
			if waiting == 0 {
				bg := theme.SurfaceRaised
				return u.pill(gtx, stateFill(bg, theme.LiftOf(bg), theme.SinkOf(bg), held, over), theme.Text, v.text)
			}
			labelledBox("needs-you:waits", func(layout.Context) layout.Dimensions { return layout.Dimensions{} })(gtx)
			bg := theme.StatusColor(core.Blocked)
			return u.pill(gtx, stateFill(bg, theme.LiftOf(bg), theme.SinkOf(bg), held, over), theme.TextOnAccent, v.text)
		}))
	}
	if u.overviewOpen() {
		return u.actionTip(gtx, "needs-you", needsOverviewTip, keymap.NextBlocked, tipAbove, pill)
	}
	return v.menu.layoutLazy(u, gtx, func(gtx layout.Context) layout.Dimensions {
		if v.menu.area.Active() || u.modal() != "" {
			return pill(gtx)
		}
		return u.actionTip(gtx, "needs-you", needsTip, keymap.NextBlocked, tipAbove, pill)
	}, u.needsItems)
}

const outboxTip = "Your messages waiting to be typed into an agent · click to see them"

type outboxView struct {
	click widget.Clickable
	text  string
	n     int
}

func (u *UI) outboxPill(gtx layout.Context, v *outboxView) layout.Dimensions {
	n := u.state.OutboxTotal()
	if n == 0 {
		return layout.Dimensions{}
	}
	if v.text == "" || v.n != n {
		v.n, v.text = n, strconv.Itoa(n)+" queued"
	}
	if v.click.Clicked(gtx) {
		u.openOutboxPopup()
	}
	return layout.Inset{Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return u.tipWith(gtx, "outbox", outboxTip, u.hint(keymap.Outbox), tipAbove, func(gtx layout.Context) layout.Dimensions {
			return u.quietControl(gtx, &v.click, "badge:outbox", func(gtx layout.Context) layout.Dimensions {
				colour := theme.TextDim
				if v.click.Hovered() {
					colour = theme.Text
				}
				return u.label(theme.FontUI, theme.TextSizeSmall, colour, v.text).Layout(gtx)
			})
		})
	})
}

func (u *UI) needsItems() []menuItem {
	needs := u.state.NeedsYou()
	items := make([]menuItem, 0, len(needs))
	for _, n := range needs {
		if n.WorktreeID != "" {
			wt, ok := u.worktreeByID(n.WorktreeID)
			need, needs := u.state.PRNeedOf(n.WorktreeID)
			if !ok || !needs {
				continue
			}
			items = append(items, menuItem{id: "needs:wt:" + string(wt.ID), label: wt.Branch, hint: "PR · " + need.Words() + " · no agent · Start claude on It…",
				dot: true, status: core.Blocked, action: func() { u.startOnPR(wt) }})
			continue
		}
		if n.AgentID == "" {
			hint := waitWord(core.WaitCard)
			if c, ok := u.state.Card(n.CardID); ok {
				hint = waitWords(core.Waiting{Kind: core.WaitCard, Detail: c.Summary()})
			} else if reads := u.readsOf(core.CallerConcierge); n.For == core.WaitRead && len(reads) > 0 {
				hint = waitWords(core.Waiting{Kind: core.WaitRead, Detail: reads[0].Object()})
			}
			items = append(items, menuItem{id: "needs:concierge", label: "Concierge", hint: hint, dot: true, status: core.Blocked, action: u.showConcierge})
			continue
		}
		ag, ok := u.state.Agent(n.AgentID)
		if !ok {
			continue
		}
		items = append(items, menuItem{
			id: "needs:" + string(ag.ID), label: u.agentTitle(&ag), hint: u.needWords(&ag),
			dot: true, status: u.state.AgentStatus(&ag),
			action: func() { u.goToNeed(n) },
		})
	}
	return numberRows(items)
}

func waitWord(k core.WaitKind) string {
	switch k {
	case core.WaitPermission:
		return "permission"
	case core.WaitQuestion:
		return "asks"
	case core.WaitPlan:
		return "plan"
	case core.WaitCard:
		return "to approve"
	case core.WaitSignIn:
		return "sign-in"
	case core.WaitRead:
		return "to allow"
	case core.WaitPR:
		return "PR"
	case core.WaitStart:
		return "asks"
	}
	return ""
}

func waitingWord(w core.Waiting) string {
	if w.Kind == core.WaitCard && w.Ship && w.Commit {
		return "to commit"
	}
	if w.Kind == core.WaitCard && w.Ship {
		return "to ship"
	}
	return waitWord(w.Kind)
}

func (u *UI) waitWordOf(pane core.ID, k core.WaitKind) string {
	if c, ok := u.state.CardOf(pane); k == core.WaitCard && ok && c.Open() && c.IsShip() {
		return shipToWord(c)
	}
	return waitWord(k)
}

func waitWords(w core.Waiting) string {
	word := waitingWord(w)
	if w.Detail == "" || word == "" {
		return word
	}
	return word + " · " + w.Detail
}

func (u *UI) needWords(ag *core.Agent) string {
	if w := u.state.WaitingFor(ag); w.Kind != core.WaitNone {
		return waitWords(w)
	}
	switch {
	case ag.Status == core.Done && ag.Verdict == core.VerdictAsks && ag.LeftLine != "":
		return "asks · " + ag.LeftLine
	case ag.Status == core.Done && ag.Verdict == core.VerdictFailed:
		if ag.LeftLine != "" {
			return "failed · " + ag.LeftLine
		}
		return "failed"
	case ag.Status == core.Done:
		return "finished"
	case ag.Status == core.Interrupted:
		return "interrupted by the restart"
	}
	return ""
}

func (u *UI) goToNeed(n core.Need) {
	if n.WorktreeID != "" {
		if wt, ok := u.worktreeByID(n.WorktreeID); ok {
			u.startOnPR(wt)
		}
		return
	}
	if n.AgentID == "" {
		u.showConcierge()
		return
	}
	if ag, ok := u.state.Agent(n.AgentID); ok {
		if c, ok := u.state.CardOf(ag.PaneID); ok && c.Open() && c.IsShip() {
			u.sink.Push(core.OpenShip{WorktreeID: c.ShipFor()})
			return
		}
	}
	u.goToAgent(n.AgentID)
}

func (u *UI) needNeighbour(forward bool) (core.Need, bool) {
	needs := u.state.NeedsYou()
	if len(needs) == 0 {
		return core.Need{}, false
	}
	at := -1
	if u.focusArea == areaConcierge {
		for i, n := range needs {
			if n.AgentID == "" {
				at = i
			}
		}
	} else if tab, ok := u.state.ActiveTab(); ok && len(tab.Panes) > 0 {
		for i, n := range needs {
			if ag, ok := u.state.Agent(n.AgentID); ok && n.AgentID != "" && ag.PaneID == tab.Active().ID {
				at = i
			}
		}
	}
	switch {
	case at < 0 && forward:
		return needs[0], true
	case at < 0:
		return needs[len(needs)-1], true
	case forward:
		return needs[(at+1)%len(needs)], true
	}
	return needs[(at-1+len(needs))%len(needs)], true
}

func (u *UI) startOnPR(wt core.Worktree) {
	need, ok := u.state.PRNeedOf(wt.ID)
	if !ok {
		return
	}
	if active, ok := u.state.ActiveWorktree(); !ok || active.ID != wt.ID {
		u.sink.Push(core.OpenWorktree{ID: wt.ID})
	}
	u.sink.Push(core.OpenPR{WorktreeID: wt.ID, Number: need.Number, Title: need.Title, As: core.TabBranch})
	u.openPRSend(wt.ID, "", prSendFromNeed(need))
	u.prTab.scrollChecks = true
}
