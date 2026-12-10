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
	Weak         []string
	Head         string
	PRWords      PRWords
}

type PRHandled struct {
	Number int       `json:"number,omitempty"`
	Failed []string  `json:"failed,omitempty"`
	News   string    `json:"news,omitempty"`
	Head   string    `json:"head,omitempty"`
	Sent   bool      `json:"sent,omitempty"`
	To     ID        `json:"to,omitempty"`
	At     time.Time `json:"at,omitempty"`
}

type PRNeed struct {
	Worktree          ID
	Number            int
	Title             string
	Failed            []string
	Weak              []string
	News              string
	ChecksUnread      string
	Head              string
	PRWords           PRWords
	Approved, Written bool
}

func (n PRNeed) ToFix() bool {
	return len(n.Failed)+len(n.Weak) > 0 || n.Written
}

func (n PRNeed) Words() string {
	var parts []string
	if c := n.checksWords(); c != "" {
		parts = append(parts, c)
	}
	if n.News != "" {
		parts = append(parts, n.News)
	}
	return n.PRWords.Ref(n.Number) + ": " + strings.Join(parts, " · ")
}

func (n PRNeed) checksWords() string {
	names := strings.Join(n.Failed, ", ")
	switch {
	case len(n.Failed) > 0 && names == "" && n.ChecksUnread != "":
		return "checks failed; which block the merge is unknown"
	case len(n.Failed) > 0 && names == "":
		return "checks failed"
	case len(n.Failed)+len(n.Weak) == 0:
		return ""
	}
	count := "1 check failed"
	if total := len(n.Failed) + len(n.Weak); total > 1 {
		count = fmt.Sprintf("%d checks failed", total)
	}
	switch {
	case len(n.Weak) == 0:
		return count + " (" + names + ")"
	case len(n.Failed) == 0:
		return count + " (none blocks the merge)"
	case len(n.Failed) == 1:
		return count + " (" + names + " blocks the merge)"
	}
	return count + " (" + names + " block the merge)"
}

type SetPRWaits struct {
	SpaceID ID
	Waits   map[ID]PRWait
}

type HandlePR struct {
	WorktreeID ID
	Sent       bool
	To         ID
}

type UnhandlePR struct {
	WorktreeID ID
	Was        *PRHandled
}

func (SetPRWaits) isCommand() {}
func (HandlePR) isCommand()   {}
func (UnhandlePR) isCommand() {}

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
				if had && w.Number == was.Number && slices.Equal(w.Failed, was.Failed) && w.ChecksUnread == was.ChecksUnread && w.Head == was.Head {
					w.Since = was.Since
				}
				a.s.PRWaits[wt.ID] = w
			} else {
				delete(a.s.PRWaits, wt.ID)
			}
			changed = changed || ok != had || ok && (w.Number != was.Number || w.Title != was.Title || !slices.Equal(w.Failed, was.Failed) || !slices.Equal(w.Weak, was.Weak) || w.ChecksUnread != was.ChecksUnread || w.Head != was.Head)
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
		h := PRHandled{Number: n.Number, Failed: slices.Clone(n.Failed), News: n.News, Head: n.Head, Sent: c.Sent}
		if c.Sent {
			h.To, h.At = c.To, a.now
		}
		a.s.PRHandled[wt.ID] = h
		a.emit(PRWaitChanged{})
		return nil
	case UnhandlePR:
		if _, wt := a.s.worktree(c.WorktreeID); wt == nil {
			return NotFoundError{"worktree", c.WorktreeID}
		}
		if c.Was == nil {
			delete(a.s.PRHandled, c.WorktreeID)
		} else {
			if a.s.PRHandled == nil {
				a.s.PRHandled = map[ID]PRHandled{}
			}
			h := *c.Was
			h.Failed = slices.Clone(h.Failed)
			a.s.PRHandled[c.WorktreeID] = h
		}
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
	n, ok := s.PRNeedOfKey(s.PRKeyOf(wt.ID, w.Number), w)
	n.Worktree = wt.ID
	return n, ok
}

func (s *State) PRNeedOfKey(k PRKey, w PRWait) (PRNeed, bool) {
	n := PRNeed{Number: w.Number, Title: w.Title, Failed: w.Failed, Weak: w.Weak, ChecksUnread: w.ChecksUnread, Head: w.Head, PRWords: w.PRWords}
	if news, ok := s.NewsOf(k); ok {
		n.News = news.NeedText()
		n.Approved, n.Written = news.Verdict()
	}
	return n, len(n.Failed) > 0 || n.News != ""
}

func answered(n PRNeed, h PRHandled) bool {
	if h.Number != n.Number {
		return false
	}
	if len(n.Failed) > 0 && h.Head != "" && n.Head != "" && n.Head != h.Head {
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
	for i := range w.Tabs {
		tab := &w.Tabs[i]
		for i := range tab.Panes {
			p := &tab.Panes[i]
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

func (a *applier) unsentPR(ag *Agent, it OutboxItem) {
	if it.PR == 0 {
		return
	}
	h, ok := a.s.PRHandled[it.WorktreeID]
	if !ok || !h.Sent || h.Number != it.PR || h.To != ag.ID || h.At.Before(it.Created) {
		return
	}
	newer := slices.ContainsFunc(ag.Outbox, func(o OutboxItem) bool {
		return o.ID != it.ID && o.PR == it.PR && o.Created.After(it.Created)
	})
	if newer {
		return
	}
	delete(a.s.PRHandled, it.WorktreeID)
	a.emit(PRWaitChanged{})
}
