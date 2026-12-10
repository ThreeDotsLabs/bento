package core

import (
	"slices"
	"time"
)

const PanePushed PaneKind = "pushed"

type Pushed struct {
	Branch    string         `json:"branch"`
	Upstream  string         `json:"upstream"`
	Commits   []PushedCommit `json:"commits,omitempty"`
	Uncounted bool           `json:"uncounted,omitempty"`
	At        time.Time      `json:"at"`
	Took      time.Duration  `json:"took,omitempty"`
}

type PushedCommit struct {
	OID     string `json:"oid"`
	Short   string `json:"short"`
	Subject string `json:"subject"`
	Files   int    `json:"files,omitempty"`
	Added   int    `json:"added,omitempty"`
	Deleted int    `json:"deleted,omitempty"`
}

func (p Pushed) Scope() CommitScope {
	if len(p.Commits) == 0 {
		return CommitScope{}
	}
	return CommitScope{From: p.Commits[len(p.Commits)-1].OID + "^", To: p.Commits[0].OID, Count: len(p.Commits)}
}

func PushedTabTitle(branch string) string { return "Pushed: " + branch }

type ShowPushed struct {
	WorktreeID ID
	Pushed     Pushed
}

type ShowPushedPR struct {
	TabID  ID
	Number int
	Title  string
}

func (ShowPushed) isCommand()   {}
func (ShowPushedPR) isCommand() {}

func pushedTabOf(wt *Worktree) *Tab {
	for i := range wt.Tabs {
		if t := &wt.Tabs[i]; t.Kind() == PanePushed {
			return t
		}
	}
	return nil
}

func (a *applier) applyPushed(cmd Command) error {
	switch c := cmd.(type) {
	case ShowPushed:
		sp, wt := a.s.worktree(c.WorktreeID)
		if wt == nil {
			return NotFoundError{"worktree", c.WorktreeID}
		}
		pushed := c.Pushed
		tab := pushedTabOf(wt)
		if tab == nil {
			id := a.s.newID("tab")
			a.insertTab(a.s.homeOf(wt), Tab{ID: id, Title: PushedTabTitle(pushed.Branch)}, PanePushed, "", "", "", -1, nil)
			pushedTabOf(wt).only().Pushed = &pushed
			a.setSelectionIfActive(sp.ID, wt.ID, id)
			return nil
		}
		tab.only().Pushed = &pushed
		tab.Title, tab.Renamed = PushedTabTitle(pushed.Branch), false
		a.emit(Renamed{tab.ID})
		a.emit(PaneChanged{tab.only().ID})
		a.setSelectionIfActive(sp.ID, wt.ID, tab.ID)
		return nil
	case ShowPushedPR:
		_, wt, tab := a.s.tab(c.TabID)
		if tab == nil {
			return NotFoundError{"tab", c.TabID}
		}
		if tab.Kind() != PanePushed {
			return ValidationError{"not the screen after a push"}
		}
		if c.Number <= 0 {
			return ValidationError{"no pull request number"}
		}
		if pr := prTabOf(wt); pr != nil {
			a.movePRTabTo(wt, pr.ID, tab.ID)
		} else {
			p := tab.only()
			p.Kind, p.PR, p.Pushed, p.Name = PanePR, c.Number, nil, ""
			tab.Title, tab.Renamed = PRTabTitle(c.Number, c.Title), false
			a.emit(Renamed{tab.ID})
			a.emit(PaneChanged{p.ID})
		}
		return a.apply(OpenPR{WorktreeID: wt.ID, Number: c.Number, Title: c.Title, As: TabBranch})
	}
	return ErrUnknownCommand
}

func (a *applier) movePRTabTo(wt *Worktree, prID, pushedID ID) {
	at := slices.IndexFunc(wt.Tabs, func(t Tab) bool { return t.ID == pushedID })
	from := slices.IndexFunc(wt.Tabs, func(t Tab) bool { return t.ID == prID })
	if from < at {
		at--
	}
	_ = a.closeTabsOf(a.s.homeOf(wt), func(t Tab) bool { return t.ID == pushedID }, true)
	from = slices.IndexFunc(wt.Tabs, func(t Tab) bool { return t.ID == prID })
	if moveTab(wt.Tabs, prID, at-from) {
		a.emit(Reordered{prID})
	}
}
