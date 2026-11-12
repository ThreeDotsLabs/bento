package core

import (
	"fmt"
	"slices"
	"strings"
	"time"
)

type PRWait struct {
	Number       int
	Title        string
	Since        time.Time
	Failed       []string
	ChecksUnread string
}

type PRHandled struct {
	Number int      `json:"number,omitempty"`
	Failed []string `json:"failed,omitempty"`
	News   string   `json:"news,omitempty"`
	Sent   bool     `json:"sent,omitempty"`
}

type PRNeed struct {
	Worktree     ID
	Number       int
	Title        string
	Failed       []string
	News         string
	ChecksUnread string
}

func (n PRNeed) Words() string {
	var parts []string
	if len(n.Failed) > 0 {
		if names := strings.Join(n.Failed, ", "); names == "" && n.ChecksUnread != "" {
			parts = append(parts, "checks failed; which block the merge is unknown ("+n.ChecksUnread+")")
		} else if names == "" {
			parts = append(parts, "checks failed")
		} else if len(n.Failed) == 1 {
			parts = append(parts, "1 check failed ("+names+")")
		} else {
			parts = append(parts, fmt.Sprintf("%d checks failed (%s)", len(n.Failed), names))
		}
	}
	if n.News != "" {
		parts = append(parts, n.News)
	}
	return fmt.Sprintf("#%d: %s", n.Number, strings.Join(parts, " · "))
}

type SetPRWaits struct {
	SpaceID ID
	Waits   map[ID]PRWait
}

type HandlePR struct {
	WorktreeID ID
	Sent       bool
}

func (SetPRWaits) isCommand() {}
func (HandlePR) isCommand()   {}

type PRWaitChanged struct{}

func (PRWaitChanged) isEvent() {}

func (a *applier) applyPRWait(cmd Command) error {
	switch c := cmd.(type) {
	case SetPRWaits:
		if c.SpaceID == "" {
			a.s.PRWaits = nil
			a.emit(PRWaitChanged{})
			return nil
		}
		sp := a.s.space(c.SpaceID)
		if sp == nil {
			return NotFoundError{"space", c.SpaceID}
		}
		if a.s.PRWaits == nil {
			a.s.PRWaits = map[ID]PRWait{}
		}
		changed := false
		for i := range sp.Worktrees {
			wt := &sp.Worktrees[i]
			w, ok := c.Waits[wt.ID]
			was, had := a.s.PRWaits[wt.ID]
			if ok {
				w.Since = a.now
				if had && w.Number == was.Number && slices.Equal(w.Failed, was.Failed) && w.ChecksUnread == was.ChecksUnread {
					w.Since = was.Since
				}
				a.s.PRWaits[wt.ID] = w
			} else {
				delete(a.s.PRWaits, wt.ID)
			}
			changed = changed || ok != had || ok && (w.Number != was.Number || w.Title != was.Title || !slices.Equal(w.Failed, was.Failed) || w.ChecksUnread != was.ChecksUnread)
			if h, answered := a.s.PRHandled[wt.ID]; answered && (!ok || w.Number != h.Number) {
				delete(a.s.PRHandled, wt.ID)
				changed = true
			} else if answered && len(w.Failed) == 0 && len(h.Failed) > 0 {
				h.Failed = nil
				a.s.PRHandled[wt.ID] = h
				changed = true
			}
		}
		for id := range a.s.PRHandled {
			if _, wt := a.s.worktree(id); wt == nil {
				delete(a.s.PRHandled, id)
			}
		}
		if changed {
			a.emit(PRWaitChanged{})
		}
		return nil
	case HandlePR:
		_, wt := a.s.worktree(c.WorktreeID)
		if wt == nil {
			return NotFoundError{"worktree", c.WorktreeID}
		}
		n, ok := a.s.prNeedRaw(wt)
		if !ok {
			return nil
		}
		if a.s.PRHandled == nil {
			a.s.PRHandled = map[ID]PRHandled{}
		}
		a.s.PRHandled[wt.ID] = PRHandled{Number: n.Number, Failed: slices.Clone(n.Failed), News: n.News, Sent: c.Sent}
		a.emit(PRWaitChanged{})
		return nil
	}
	return ErrUnknownCommand
}

func (s *State) PRNeedOf(wt ID) (PRNeed, bool) {
	if _, ok := s.PRWaits[wt]; !ok {
		return PRNeed{}, false
	}
	_, w := s.worktree(wt)
	if w == nil {
		return PRNeed{}, false
	}
	n, ok := s.prNeedRaw(w)
	if h, done := s.PRHandled[wt]; !ok || done && answered(n, h) {
		return PRNeed{}, false
	}
	return n, true
}

func (s *State) PRNeedAsIs(wt ID) (PRNeed, bool) {
	_, w := s.worktree(wt)
	if w == nil {
		return PRNeed{}, false
	}
	return s.prNeedRaw(w)
}

func (s *State) prNeedRaw(wt *Worktree) (PRNeed, bool) {
	w, ok := s.PRWaits[wt.ID]
	if !ok {
		return PRNeed{}, false
	}
	n := PRNeed{Worktree: wt.ID, Number: w.Number, Title: w.Title, Failed: w.Failed, ChecksUnread: w.ChecksUnread}
	if news, ok := s.NewsOf(s.PRKeyOf(wt.ID, w.Number)); ok {
		n.News = news.NeedText()
	}
	return n, len(n.Failed) > 0 || n.News != ""
}

func answered(n PRNeed, h PRHandled) bool {
	if h.Number != n.Number {
		return false
	}
	for _, f := range n.Failed {
		if !slices.Contains(h.Failed, f) {
			return false
		}
	}
	return n.News == "" || n.News == h.News
}

func (s *State) prWaitsOn(ag *Agent) bool {
	if ag.WorktreeID == "" {
		return false
	}
	if _, ok := s.PRWaits[ag.WorktreeID]; !ok {
		return false
	}
	if _, ok := s.PRNeedOf(ag.WorktreeID); !ok {
		return false
	}
	return s.prPane(ag.WorktreeID) == ag.PaneID
}

func (s *State) prPane(wt ID) ID {
	_, w := s.worktree(wt)
	if w == nil {
		return ""
	}
	first := ID("")
	for _, tab := range w.Tabs {
		for _, p := range tab.Panes {
			if p.Kind != PaneAgent {
				continue
			}
			ag := s.agentByPane(p.ID)
			if ag == nil {
				continue
			}
			if ag.Status == Working || s.ownWaitKind(ag) != WaitNone {
				return ""
			}
			if first == "" {
				first = p.ID
			}
		}
	}
	return first
}
