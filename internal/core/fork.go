package core

import (
	"cmp"
	"maps"
	"slices"
	"strconv"
	"time"
)

type ForkConversation struct {
	PaneID ID
	Open   bool
}

func (ForkConversation) isCommand() {}

const ForkWaitsWords = "a fork already waits for this turn"

const WholeTurnsWords = ": copying mid-turn would take half an answer"

func (s *State) ForkRefused(paneID ID, now time.Time) string {
	return s.ForkRefusedFor(paneID, "", "", now)
}

func (s *State) ForkRefusedFor(paneID, cardID, rowID ID, now time.Time) string {
	_, wt, p, ok := s.Pane(paneID)
	_, found := s.AgentForPane(paneID)
	switch {
	case !ok || !found || p.Kind != PaneAgent:
		return "only an agent's conversation forks"
	case wt.Removing:
		return wt.DisplayName() + " is being removed"
	case wt.Gone:
		return wt.DisplayName() + " was removed outside bento"
	case wt.RemEnv != "":
		ag, _ := s.AgentForPane(paneID)
		kind := cmp.Or(p.AgentRan, AgentKindOfName(ag.Name))
		if kind == AgentOpencode {
			return OpencodeCrossWhy
		}
	}
	if why := s.moveBegunWhy(paneID); why != "" {
		return why
	}
	if why := s.conversationRefused(paneID, cardID, rowID, now); why != "" {
		return why
	}
	return s.ForkApart(paneID)
}

func (s *State) ForkApart(paneID ID) string {
	if why := s.apartWhy(paneID); why != "" {
		return "can't fork: " + why
	}
	return ""
}

func ForkWentWords(agent, tab string) string {
	return agent + " forked into “" + tab + "”"
}

func (a *applier) forkConversation(c ForkConversation) error {
	_, own, _, ok := a.s.Pane(c.PaneID)
	if !ok {
		return NotFoundError{"pane", c.PaneID}
	}
	return a.waitToContinue(WaitToContinue{PaneID: c.PaneID, Continue: PendingContinue{WorktreeID: own.ID, Fork: true, Open: c.Open}})
}

func (a *applier) waitToFork(c WaitToContinue) error {
	if why := a.s.ForkRefusedFor(c.PaneID, c.Continue.CardID, c.Continue.RowID, a.now); why != "" {
		return a.s.refusedWith(c.PaneID, a.now, "", why)
	}
	_, own, _, _ := a.s.Pane(c.PaneID)
	if c.Continue.WorktreeID != own.ID {
		return ValidationError{"a fork stays in " + own.DisplayName() + ", the agent's worktree"}
	}
	next := c.Continue.clone()
	next.Files = nil
	a.putContinue(c.PaneID, next, own.DisplayName())
	return nil
}

func (a *applier) openFork(c OpenContinue, next *PendingContinue) error {
	p := a.s.pane(c.PaneID)
	ag := a.s.agentByPane(c.PaneID)
	_, wt := a.s.worktree(next.WorktreeID)
	switch {
	case wt == nil:
		return ValidationError{next.Name + " is gone: no fork started"}
	case wt.Removing:
		return ValidationError{wt.DisplayName() + " is being removed: no fork started"}
	}
	at := slices.IndexFunc(wt.Tabs, func(t Tab) bool {
		_, ok := t.Pane(c.PaneID)
		return ok
	})
	if at < 0 {
		return ValidationError{a.s.agentTitle(ag) + " isn't in " + wt.DisplayName() + " any more: no fork started"}
	}
	from := *p
	kind := cmp.Or(from.AgentRan, AgentKindOfName(ag.Name))
	title := forkTitle(wt.Tabs, wt.Tabs[at].Title)
	a.insertTab(a.s.homeOf(wt), Tab{ID: a.s.newID("tab"), Title: title, Renamed: true}, PaneAgent, "", "", "", at+1, nil)
	np := wt.Tabs[at+1].only()
	np.Name, np.Renamed = title, true
	np.Fork = &ForkOf{Session: next.Session, Dir: c.Dir}
	np.AgentRan, np.AgentPick, np.Effort, np.Model = kind, from.AgentPick, from.Effort, from.Model
	np.AccountPick, np.ProviderPicks = from.AccountPick, maps.Clone(from.ProviderPicks)
	next.Pane = np.ID
	a.emit(PaneChanged{c.PaneID})
	return nil
}

func forkTitle(tabs []Tab, of string) string {
	base := "Fork of " + of
	taken := func(title string) bool {
		return slices.ContainsFunc(tabs, func(t Tab) bool { return t.Title == title })
	}
	title := base
	for n := 2; taken(title); n++ {
		title = base + " " + strconv.Itoa(n)
	}
	return title
}

func (a *applier) forkTook(c ForkTook) {
	p := a.s.pane(c.PaneID)
	if p == nil || p.ContinueNext == nil || !p.ContinueNext.Fork || !p.ContinueNext.Starting || p.ContinueNext.Took {
		return
	}
	next := p.ContinueNext.clone()
	next.Took = true
	p.ContinueNext = &next
	a.emit(PaneChanged{p.ID})
	if ag := a.s.agentByPane(p.ID); ag != nil && len(ag.Outbox) > 0 {
		a.emit(OutboxChanged{ag.ID})
	}
}
