package core

import (
	"time"
)

type RemEnvConversation struct {
	Session    string
	Kind       AgentKind
	Volume     string
	Files      []string
	Size       int64
	Written    time.Time
	WorktreeID ID
	Worktree   string
	Title      string
	Uncopyable string
	OnMac      bool
	Asked      bool
	Here       map[string]string
	Copy       *ConvCopyCheck
	Prompt     string
	NoOpen     string
}

type RemEnvConversations struct {
	Rows    []RemEnvConversation
	Reading bool
	At      time.Time
	Err     string
	Older   bool
	Again   int
}

func (l RemEnvConversations) Kinds() string {
	kind := ""
	for _, r := range l.Rows {
		switch {
		case kind == "":
			kind = r.Kind.Name()
		case kind != r.Kind.Name():
			return ""
		}
	}
	return kind
}

type OpenRemEnvConversation struct {
	WorktreeID ID
	Session    string
	Agent      string
	Title      string
	Background bool
}

func (OpenRemEnvConversation) isCommand() {}

func (a *applier) applyRemEnvConversation(cmd Command) error {
	c, ok := cmd.(OpenRemEnvConversation)
	if !ok {
		return ErrUnknownCommand
	}
	if c.Session == "" {
		return ValidationError{"a conversation has an id"}
	}
	if t, ok := a.s.tabRunning(c.Session); ok {
		h, _ := a.s.tabHome(t)
		a.selectTabIn(h, t)
		return nil
	}
	for _, e := range a.s.Recent {
		if e.Closed && e.Kind == PaneAgent && e.SessionID == c.Session {
			return a.reopenClosed(e.TabID)
		}
	}
	_, wt := a.s.worktree(c.WorktreeID)
	if wt == nil {
		return NotFoundError{"worktree", c.WorktreeID}
	}
	if wt.Removing {
		return ValidationError{"the worktree is being removed"}
	}
	if wt.Gone {
		return ValidationError{goneWhy}
	}
	h := a.s.homeOf(wt)
	title := c.Title
	if title == "" {
		title = a.s.newAgentName(h.Space, "")
		if c.Agent != "" {
			title = AgentKind(c.Agent).Name()
		}
	}
	tab := Tab{ID: a.s.newID("tab"), Title: title, Renamed: c.Title != ""}
	a.insertTab(h, tab, PaneAgent, "", c.Session, "", -1, nil)
	if c.Agent != "" {
		wt.Tabs[len(wt.Tabs)-1].only().AgentPick = c.Agent
	}
	if !c.Background {
		a.selectTabIn(h, tab.ID)
	}
	return nil
}

func (s *State) tabRunning(session string) (ID, bool) {
	for i := range s.Spaces {
		sp := &s.Spaces[i]
		for i := range sp.Worktrees {
			wt := &sp.Worktrees[i]
			for i := range wt.Tabs {
				t := &wt.Tabs[i]
				for i := range t.Panes {
					p := &t.Panes[i]
					if p.Kind == PaneAgent && p.SessionID == session {
						return t.ID, true
					}
				}
			}
		}
	}
	return "", false
}

func (s *State) TabOfConversation(session string) (Tab, bool) {
	id, ok := s.tabRunning(session)
	if !ok {
		return Tab{}, false
	}
	_, t := s.tabHome(id)
	if t == nil {
		return Tab{}, false
	}
	return *t, true
}

func (s *State) ClosedTabOfConversation(session string) (RecentTab, bool) {
	for _, e := range s.Recent {
		if e.Closed && e.Kind == PaneAgent && e.SessionID == session {
			return e, true
		}
	}
	return RecentTab{}, false
}
