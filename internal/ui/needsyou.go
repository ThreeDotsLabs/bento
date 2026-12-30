package ui

import (
	"strconv"
	"strings"

	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/unit"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
	"github.com/ThreeDotsLabs/bento/internal/ui/windowview"
)

const needsMenuWidth unit.Dp = 420

const needsTip = "Agents waiting, finished, or interrupted"

const needsOverviewTip = "Agents waiting, finished, or interrupted"

type needsView struct {
	pill kit.ActionClick
	menu menus.Menu
	text string
	n    int
}

func (u *UI) needsPill(gtx layout.Context, v *needsView) layout.Dimensions {
	n, waiting := u.state.NeedsYouCount()
	if n == 0 {
		return kit.Labelled("pill:needs-you:none", func(gtx layout.Context) layout.Dimensions {
			return u.Pill(gtx, theme.SurfaceRaised, theme.TextDim, "Needs you 0")
		})(gtx)
	}
	if v.text == "" || v.n != n {
		v.n, v.text = n, "Needs you "+strconv.Itoa(n)
	}
	v.menu.Area.Activation = pointer.ButtonPrimary
	v.menu.Area.AbsolutePosition = true
	v.menu.Width = needsMenuWidth
	v.menu.Numbered = true
	if !u.OverviewOpen() {
		v.pill.Clickable.Clicked(gtx)
	} else if v.pill.Clicked(gtx) {
		u.ShareClick(keymap.NextBlocked)
		u.Overview.OpenFirstWaiting(&u.WindowView)
	}
	pill := func(gtx layout.Context) layout.Dimensions {
		return u.For(&v.pill, keymap.NextBlocked).Layout(gtx, kit.Labelled("pill:needs-you", func(gtx layout.Context) layout.Dimensions {
			held, over := u.Held(&v.pill.Clickable, "pill:needs-you"), v.pill.Hovered()
			if waiting == 0 {
				bg := theme.SurfaceRaised
				return u.Pill(gtx, kit.StateFill(bg, theme.LiftOf(bg), theme.SinkOf(bg), held, over), theme.Text, v.text)
			}
			kit.LabelledBox("needs-you:waits", func(layout.Context) layout.Dimensions { return layout.Dimensions{} })(gtx)
			bg := theme.StatusColor(core.Blocked)
			return u.Pill(gtx, kit.StateFill(bg, theme.LiftOf(bg), theme.SinkOf(bg), held, over), theme.TextOnAccent, v.text)
		}))
	}
	if u.OverviewOpen() {
		return u.ActionTip(gtx, "needs-you", needsOverviewTip, keymap.NextBlocked, kit.TipAbove, pill)
	}
	return v.menu.LayoutLazy(&u.Menus, gtx, func(gtx layout.Context) layout.Dimensions {
		if v.menu.Area.Active() || u.Modal() != "" {
			return pill(gtx)
		}
		return u.ActionTip(gtx, "needs-you", needsTip, keymap.NextBlocked, kit.TipAbove, pill)
	}, u.needsItems)
}

const outboxTip = "Queued messages"

type outboxView struct {
	click    kit.ActionClick
	text     string
	n        int
	notTyped int
	kept     int
}

func (u *UI) outboxPill(gtx layout.Context, v *outboxView) layout.Dimensions {
	n := u.state.OutboxTotal()
	if n == 0 {
		return layout.Dimensions{}
	}
	notTyped, kept := 0, 0
	for i := range u.state.Agents {
		ag := &u.state.Agents[i]
		if len(ag.Outbox) == 0 {
			continue
		}
		said := u.OutboxSays(*ag, u.Now())
		kept += said.Kept
		if said.Rest == "not typed" {
			notTyped += said.Waits
		}
	}
	if v.text == "" || v.n != n || v.notTyped != notTyped || v.kept != kept {
		v.n, v.notTyped, v.kept = n, notTyped, kept
		var parts []string
		for _, part := range []struct {
			n    int
			word string
		}{{n - notTyped - kept, " queued"}, {kept, " kept"}, {notTyped, " not typed"}} {
			if part.n > 0 {
				parts = append(parts, strconv.Itoa(part.n)+part.word)
			}
		}
		v.text = strings.Join(parts, " · ")
	}
	if v.click.Clicked(gtx) {
		u.ShareClick(keymap.Outbox)
		u.OpenOutboxPopup()
	}
	return layout.Inset{Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return u.TipWith(gtx, "outbox", outboxTip, u.Hint(keymap.Outbox), kit.TipAbove, func(gtx layout.Context) layout.Dimensions {
			return u.QuietControl(gtx, u.For(&v.click, keymap.Outbox), "badge:outbox", func(gtx layout.Context) layout.Dimensions {
				colour := theme.TextDim
				if v.click.Hovered() {
					colour = theme.Text
				}
				return u.Label(theme.FontUI, theme.TextSizeSmall, colour, v.text).Layout(gtx)
			})
		})
	})
}

func (u *UI) needsItems() []menus.MenuItem {
	needs := u.state.NeedsYou()
	items := make([]menus.MenuItem, 0, len(needs))
	for _, n := range needs {
		if n.WorktreeID != "" {
			wt, ok := u.WorktreeByID(n.WorktreeID)
			need, needs := u.state.PRNeedOf(n.WorktreeID)
			if !ok || !needs {
				continue
			}
			items = append(items, menus.MenuItem{Id: "needs:wt:" + string(wt.ID), Label: wt.Branch, Hint: core.WaitWord(core.WaitPR) + " · " + need.Words() + " · no agent · Start claude on It…",
				Dot: true, Status: core.Blocked, Action: func() { u.SendPRToAgent(wt) }})
			continue
		}
		if n.AgentID == "" {
			hint := waitWord(core.WaitCard)
			if c, ok := u.state.Card(n.CardID); ok {
				hint = waitWords(core.Waiting{Kind: core.WaitCard, Detail: c.Summary()})
			} else if reads := u.ReadsOf(core.CallerConcierge); n.For == core.WaitRead && len(reads) > 0 {
				hint = waitWords(core.Waiting{Kind: core.WaitRead, Detail: reads[0].Object()})
			}
			items = append(items, menus.MenuItem{Id: "needs:concierge", Label: "Concierge", Hint: hint, Dot: true, Status: core.Blocked, Action: u.ShowConcierge})
			continue
		}
		ag, ok := u.state.Agent(n.AgentID)
		if !ok {
			continue
		}
		items = append(items, menus.MenuItem{
			Id: "needs:" + string(ag.ID), Label: u.AgentTitle(&ag), Hint: u.needWords(&ag),
			Dot: true, Status: u.state.AgentStatus(&ag),
			Action: func() { u.goToNeed(n) },
		})
	}
	return menus.NumberRows(items)
}

func waitWord(k core.WaitKind) string { return core.WaitWord(k) }

func (u *UI) WaitWordOf(pane core.ID, k core.WaitKind) string {
	if c, ok := u.state.CardOf(pane); k == core.WaitCard && ok && c.Open() && c.IsShip() {
		return uiview.ShipToWord(c)
	}
	return waitWord(k)
}

func waitWords(w core.Waiting) string {
	word := windowview.WaitingWord(w)
	if w.Detail == "" || word == "" {
		return word
	}
	return word + " · " + w.Detail
}

func (u *UI) needWords(ag *core.Agent) string {
	if w := u.state.WaitingFor(ag); w.Kind != core.WaitNone {
		return waitWords(w)
	}
	if v, ok := u.state.RefusedTurn(ag); ok {
		return strings.TrimSuffix(v.Says, ".")
	}
	if why, _, ok := u.state.TaskStopped(ag); ok {
		return why.Head
	}
	if words := u.state.StuckWords(ag); words != "" {
		return words
	}
	switch {
	case ag.Status == core.Done && ag.Verdict == core.VerdictAsks && ag.LeftLine != "":
		return core.WaitWord(core.WaitQuestion) + " · " + ag.LeftLine
	case ag.Status == core.Done && ag.Verdict == core.VerdictFailed:
		if ag.LeftLine != "" {
			return "failed · " + ag.LeftLine
		}
		return "failed"
	case ag.Status == core.Done:
		return "finished"
	case ag.Status == core.Interrupted:
		return "interrupted" + ag.InterruptedBy()
	}
	return ""
}

func (u *UI) goToNeed(n core.Need) {
	if n.WorktreeID != "" {
		if wt, ok := u.WorktreeByID(n.WorktreeID); ok {
			u.SendPRToAgent(wt)
		}
		return
	}
	if n.AgentID == "" {
		u.ShowConcierge()
		return
	}
	if ag, ok := u.state.Agent(n.AgentID); ok {
		if c, ok := u.state.CardOf(ag.PaneID); ok && c.Open() && c.IsShip() {
			u.sink.Push(core.OpenShip{WorktreeID: c.ShipFor()})
			return
		}
	}
	u.GoToAgent(n.AgentID)
}

func (u *UI) needNeighbour(forward bool) (core.Need, bool) {
	needs := u.state.NeedsYou()
	if len(needs) == 0 {
		return core.Need{}, false
	}
	at := -1
	if u.focusArea == uiview.AreaConcierge {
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
