package core

import "strings"

const PaneCommit PaneKind = "commit"

type OpenCommit struct {
	WorktreeID ID
	OID        string
	Short      string
	Subject    string
	Background bool
	Path       string
	By         ID
}

func (OpenCommit) isCommand() {}

type SelectCommitFile struct {
	WorktreeID ID
	OID        string
	Path       string
}

func (SelectCommitFile) isCommand() {}

func (wt Worktree) CommitTabFile(oid string) string {
	for i := range wt.Tabs {
		if t := &wt.Tabs[i]; t.Kind() == PaneCommit && len(t.Panes) > 0 && t.Panes[0].Commit == oid {
			return t.Panes[0].Path
		}
	}
	return ""
}

func CommitTabTitle(short, subject string) string {
	return strings.TrimSpace(short + " " + strings.TrimSpace(subject))
}

func CommitScopeOf(oid string, merge bool) CommitScope {
	return CommitScope{From: oid + "^", To: oid, Count: 1, Remerge: merge}
}

func commitTabOf(wt *Worktree, oid string) *Tab {
	for i := range wt.Tabs {
		if t := &wt.Tabs[i]; t.Kind() == PaneCommit && t.only().Commit == oid {
			return t
		}
	}
	return nil
}

func (s *State) CommitTabs(wtID ID) []Tab {
	_, wt := s.worktree(wtID)
	if wt == nil {
		return nil
	}
	var tabs []Tab
	for i := range wt.Tabs {
		if t := &wt.Tabs[i]; t.Kind() == PaneCommit {
			tabs = append(tabs, *t)
		}
	}
	return tabs
}

func (a *applier) applyCommitTab(cmd Command) error {
	if c, ok := cmd.(SelectCommitFile); ok {
		return a.selectCommitFile(c)
	}
	c, ok := cmd.(OpenCommit)
	if !ok {
		return ErrUnknownCommand
	}
	oid := strings.ToLower(strings.TrimSpace(c.OID))
	if oid == "" {
		return ValidationError{"no commit to show"}
	}
	sp, wt := a.s.worktree(c.WorktreeID)
	if wt == nil {
		return NotFoundError{"worktree", c.WorktreeID}
	}
	if wt.Removing {
		return ValidationError{"the worktree is being removed"}
	}
	if wt.Gone {
		return ValidationError{goneWhy}
	}
	short := cmpOr(strings.TrimSpace(c.Short), shortSHA(oid))
	if t := commitTabOf(wt, oid); t != nil {
		if c.Path != "" && t.only().Path != c.Path {
			t.only().Path = c.Path
			a.emit(PaneChanged{t.only().ID})
		}
		if c.Background {
			if t.ID != a.s.visibleTab() {
				t.only().Unseen = true
				a.emit(PaneChanged{t.only().ID})
			}
			return nil
		}
		a.setSelection(sp.ID, wt.ID, t.ID)
		return nil
	}
	a.addCommitTab(sp, wt, Tab{ID: a.s.newID("tab"), Title: CommitTabTitle(short, c.Subject)}, oid, c.Background)
	p := commitTabOf(wt, oid).only()
	p.Path, p.OpenedBy = c.Path, c.By
	return nil
}

func (a *applier) selectCommitFile(c SelectCommitFile) error {
	_, wt := a.s.worktree(c.WorktreeID)
	if wt == nil {
		return NotFoundError{"worktree", c.WorktreeID}
	}
	t := commitTabOf(wt, strings.ToLower(strings.TrimSpace(c.OID)))
	if t == nil {
		return ValidationError{"no tab of commit " + shortSHA(c.OID) + " in this worktree"}
	}
	if p := t.only(); p.Path != c.Path {
		p.Path = c.Path
		a.emit(PaneChanged{p.ID})
	}
	return nil
}

func (a *applier) addCommitTab(sp *Space, wt *Worktree, tab Tab, oid string, background bool) {
	id := tab.ID
	a.insertTab(a.s.homeOf(wt), tab, PaneCommit, "", "", "", -1, nil)
	t := commitTabOfID(wt, id)
	p := t.only()
	p.Commit = oid
	switch {
	case background && wt.ActiveTabID != "":
		p.Unseen = true
	case background:
		p.Unseen = true
		a.setSelectionIfActive(sp.ID, wt.ID, id)
	default:
		a.setSelection(sp.ID, wt.ID, id)
	}
}

func commitTabOfID(wt *Worktree, id ID) *Tab {
	for i := range wt.Tabs {
		if wt.Tabs[i].ID == id {
			return &wt.Tabs[i]
		}
	}
	return nil
}

func (a *applier) seeCommitTabs(tabID ID) {
	_, tab := a.s.tabHome(tabID)
	if tab == nil {
		return
	}
	for i := range tab.Panes {
		if p := &tab.Panes[i]; p.Unseen {
			p.Unseen = false
			a.emit(PaneChanged{p.ID})
		}
	}
}

func (s *State) unseenDue(tabID ID) bool {
	_, _, tab := s.tab(tabID)
	if tab == nil {
		return false
	}
	for i := range tab.Panes {
		if tab.Panes[i].Unseen {
			return true
		}
	}
	return false
}

type commitPlace struct{ byTab }

func (commitPlace) describe(_ *Worktree, p *Pane, e *NavPlace) bool {
	if p.Commit == "" {
		return false
	}
	e.Path = p.Commit
	return true
}

func (commitPlace) same(e, o RecentTab) bool {
	return o.Kind == PaneCommit && e.WorktreeID == o.WorktreeID && e.Path == o.Path
}

func (commitPlace) open(a *applier, sp *Space, wt *Worktree, p NavPlace) error {
	if t := commitTabOf(wt, p.Path); t != nil {
		a.setSelection(sp.ID, wt.ID, t.ID)
		return nil
	}
	if p.Path == "" {
		return ValidationError{"the commit of that tab is not kept"}
	}
	tab := Tab{ID: a.freeTabID(p.TabID), Title: cmpOr(p.Title, shortSHA(p.Path)), Renamed: p.Renamed}
	a.addCommitTab(sp, wt, tab, p.Path, false)
	return nil
}

func (commitPlace) opens(_ *State, _ *Worktree, e RecentTab) bool { return e.Path != "" }
