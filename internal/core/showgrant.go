package core

import (
	"slices"
	"strconv"
	"time"
)

const ShowGrantLabel = "Approve, and Allow Until You Close This Tab"

const ShowGrantWhat = "shows you commits and pull requests in background tabs without asking"

const ShowParamAsks = "asks"

const CommitParamBy = "by"

type ShowAllowOffer struct {
	Label string
	Words PermWords
}

func (s *State) ShowAllowOffer(card ApprovalCard) (ShowAllowOffer, bool) {
	if card.Caller == CallerConcierge || s.pane(card.Caller) == nil || s.ShowsWithoutAsking(card.Caller) {
		return ShowAllowOffer{}, false
	}
	n := 0
	for _, it := range card.Items {
		if it.Off {
			continue
		}
		if !ShowsInBackground(it) {
			return ShowAllowOffer{}, false
		}
		n++
	}
	if n == 0 {
		return ShowAllowOffer{}, false
	}
	return ShowAllowOffer{Label: ShowGrantLabel, Words: s.showGrantWords(card.Caller, true)}, true
}

func (s *State) showGrantWords(pane ID, menu bool) PermWords {
	who, space, where := "the agent", "", ""
	if ag, ok := s.AgentForPane(pane); ok && ag.Name != "" {
		who = ag.Name
	}
	if t, ok := s.TabOfPane(pane); ok && t.Title != "" {
		who = t.Title
	}
	if sp, wt, _, ok := s.Pane(pane); ok {
		space, where = sp.Name, wt.DisplayName()
	}
	if !menu && where != "" {
		who += " in " + where
	}
	w := PermWords{Who: who, What: ShowGrantWhat, Until: "until you close its tab",
		Not: "showing only: it can't change anything there"}
	if menu {
		w.Until += " or revoke it in " + PermissionsPage(space)
		return w
	}
	w.Where = "in " + cmpOr(space, "its space")
	return w
}

func (s *State) ShowsWithoutAsking(pane ID) bool {
	p := s.pane(pane)
	return p != nil && slices.ContainsFunc(p.Grants, func(g PaneGrant) bool { return g.Show })
}

func (s *State) ShowRevoked(pane ID) bool {
	p := s.pane(pane)
	return p != nil && p.ShowRevoked
}

type ShowRevokedTold struct{ PaneID ID }

func (ShowRevokedTold) isCommand() {}

func (s *State) CommitTabsOpenedBy(pane ID) int {
	n := 0
	for i := range s.Spaces {
		for j := range s.Spaces[i].Worktrees {
			tabs := s.Spaces[i].Worktrees[j].Tabs
			for k := range tabs {
				if t := &tabs[k]; t.Kind() == PaneCommit && len(t.Panes) > 0 && t.Panes[0].OpenedBy == pane {
					n++
				}
			}
		}
	}
	return n
}

func (s *State) CommitTabOpen(wtID ID, oid string) bool {
	_, wt := s.worktree(wtID)
	return wt != nil && commitTabOf(wt, oid) != nil
}

func ShowGrantTooMany(open int) string {
	return strconv.Itoa(open) + " commit tabs of this agent are open already"
}

func (a *applier) giveShow(pane ID, at time.Time) {
	p := a.s.pane(pane)
	if p == nil || slices.ContainsFunc(p.Grants, func(g PaneGrant) bool { return g.Show }) {
		return
	}
	p.Grants = append(p.Grants, PaneGrant{Show: true, At: at, Where: "on its card"})
	p.ShowRevoked = false
	a.grantMade(GrantRef{Scope: ScopeSession, Caller: pane, Show: true}, true, "on its card")
	a.emit(MCPChanged{})
}

func (a *applier) dropShow(pane ID) bool {
	p := a.s.pane(pane)
	if p == nil {
		return false
	}
	n := len(p.Grants)
	p.Grants = slices.DeleteFunc(p.Grants, func(g PaneGrant) bool { return g.Show })
	return len(p.Grants) != n
}
