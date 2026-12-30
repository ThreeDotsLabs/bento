package core

import (
	"fmt"
	"slices"
	"time"
)

const (
	MaxRecentTabs  = 50
	MaxRecentFiles = 20
)

type RecentTab struct {
	TabID         ID                `json:"tabId"`
	SpaceID       ID                `json:"spaceId"`
	WorktreeID    ID                `json:"worktreeId"`
	Title         string            `json:"title"`
	Renamed       bool              `json:"renamed,omitempty"`
	Kind          PaneKind          `json:"kind"`
	SessionID     string            `json:"sessionId,omitempty"`
	Saved         bool              `json:"saved,omitempty"`
	LeftInSandbox *LeftConversation `json:"leftInSandbox,omitempty"`
	Fork          *ForkOf           `json:"fork,omitempty"`
	Stayed        *Stayed           `json:"stayed,omitempty"`
	Cwd           string            `json:"cwd,omitempty"`
	AgentPick     string            `json:"agentPick,omitempty"`
	SandboxPick   *SandboxType      `json:"sandboxPick,omitempty"`
	AgentRan      AgentKind         `json:"agentRan,omitempty"`
	Effort        string            `json:"effort,omitempty"`
	Model         string            `json:"model,omitempty"`
	Closed        bool              `json:"closed,omitempty"`
	WentOnIn      string            `json:"wentOnIn,omitempty"`
	At            time.Time         `json:"at"`
	PaneID        ID                `json:"paneId,omitempty"`
	Index         int               `json:"index,omitempty"`
	ParkedUntil   time.Time         `json:"-"`
	Agents        []Agent           `json:"-"`
	Ends          []PaneEnd         `json:"-"`
	Path          string            `json:"path,omitempty"`
	PR            int               `json:"pr,omitempty"`
	Branch        bool              `json:"branch,omitempty"`
	Commit        string            `json:"commit,omitempty"`
	Service       string            `json:"service,omitempty"`
	ShowsSpace    ID                `json:"showsSpace,omitempty"`
	ShowsRemEnv   ID                `json:"showsRemoteEnvironment,omitempty"`
	FromTabID     ID                `json:"fromTabId,omitempty"`
	LayoutPath    []int             `json:"layoutPath,omitempty"`
	SplitDir      SplitDir          `json:"splitDir,omitempty"`
	SplitRatio    float64           `json:"splitRatio,omitempty"`
	Split         *ClosedSplit      `json:"split,omitempty"`
}

func (r RecentTab) paneIDs() []ID {
	if r.Split == nil {
		return []ID{r.PaneID}
	}
	ids := make([]ID, 0, len(r.Split.Panes))
	for i := range r.Split.Panes {
		p := &r.Split.Panes[i]
		ids = append(ids, p.ID)
	}
	return ids
}

func (r RecentTab) keptAgent(paneID ID) *Agent {
	for i := range r.Agents {
		if r.Agents[i].PaneID == paneID {
			return &r.Agents[i]
		}
	}
	return nil
}

func (r RecentTab) sameEntry(o RecentTab) bool { return placeOf(r.Kind).same(r, o) }

type ReopenTab struct {
	ID    ID
	Agent string
}

func (ReopenTab) isCommand() {}

func recentEntry(h TabHome, t Tab) (RecentTab, bool) {
	place, ok := describePlace(h, t)
	return place.RecentTab, ok
}

func (s *State) recentIndex(tabID ID) int {
	return slices.IndexFunc(s.Recent, func(r RecentTab) bool {
		return r.TabID == tabID && !PlaceByContent(r.Kind)
	})
}

func (a *applier) visitRecent(tabID ID) {
	h, t := a.s.tabHome(tabID)
	if t == nil {
		return
	}
	entry, ok := recentEntry(h, *t)
	if !ok {
		return
	}
	entry.At = a.now
	a.s.Recent = slices.DeleteFunc(a.s.Recent, entry.sameEntry)
	a.s.Recent = slices.Insert(a.s.Recent, 0, entry)
	a.trimRecent()
}

func (a *applier) trimRecent() {
	parked := 0
	for _, r := range a.s.Recent {
		if !r.ParkedUntil.IsZero() {
			parked++
		}
	}
	room := max(0, MaxRecentTabs-parked)
	files := 0
	a.s.Recent = slices.DeleteFunc(a.s.Recent, func(r RecentTab) bool {
		if !r.ParkedUntil.IsZero() {
			return false
		}
		if PlaceByContent(r.Kind) {
			files++
			if files > MaxRecentFiles {
				return true
			}
		}
		room--
		return room < 0
	})
}

func (a *applier) closeRecent(h TabHome, t Tab, index int, parkedUntil time.Time) {
	if PlaceByContent(t.Kind()) {
		return
	}
	i := a.s.recentIndex(t.ID)
	entry, ok := recentEntry(h, t)
	if !ok {
		if i >= 0 {
			a.s.Recent = slices.Delete(a.s.Recent, i, i+1)
		}
		return
	}
	entry.Closed = true
	entry.At = a.now
	entry.Index = index
	entry.ParkedUntil = parkedUntil
	for i := range t.Panes {
		p := &t.Panes[i]
		if p.Ended != nil && !parkedUntil.IsZero() {
			entry.Ends = append(entry.Ends, PaneEnd{PaneID: p.ID, End: *p.Ended})
		}
	}
	if len(t.Panes) > 1 {
		active, _ := t.ActivePane()
		entry.Split = &ClosedSplit{Panes: slices.Clone(t.Panes), Layout: t.LayoutOrDefault().clone(), ActivePaneID: active.ID, Zoomed: t.Zoomed}
	}
	if i < 0 {
		a.s.Recent = slices.Insert(a.s.Recent, 0, entry)
		a.trimRecent()
	} else {
		a.s.Recent[i] = entry
	}
}

func (a *applier) restoreEnds(ends []PaneEnd) {
	for _, x := range ends {
		if p := a.s.pane(x.PaneID); p != nil && p.Ended == nil {
			end := x.End
			p.Ended = &end
			a.emit(PaneChanged{x.PaneID})
		}
	}
}

func (a *applier) forgetRecent(match func(RecentTab) bool) {
	a.s.Recent = slices.DeleteFunc(a.s.Recent, match)
}

func (a *applier) reopenTab(c ReopenTab) error {
	if c.Agent != "" {
		if _, t := a.s.tabHome(c.ID); t != nil {
			return a.apply(SelectTab{ID: c.ID})
		}
		if i := a.s.recentIndex(c.ID); i < 0 {
			return ValidationError{c.Agent + "'s tab is no longer in Recent Tabs."}
		}
	}
	entry, h, err := a.closedEntry(c.ID)
	if err != nil {
		return err
	}
	return placeOf(entry.Kind).open(a, h.Space, h.Worktree, NavPlace{RecentTab: entry})
}

func (a *applier) closedEntry(id ID) (RecentTab, TabHome, error) {
	i := a.s.recentIndex(id)
	if i < 0 {
		return RecentTab{}, TabHome{}, NotFoundError{"recent tab", id}
	}
	entry := a.s.Recent[i]
	if !entry.Closed {
		return RecentTab{}, TabHome{}, ValidationError{fmt.Sprintf("tab %q is still open", id)}
	}
	h, ok := a.s.homeByID(entry.WorktreeID)
	if !ok {
		return RecentTab{}, TabHome{}, NotFoundError{"worktree", entry.WorktreeID}
	}
	return entry, h, nil
}

func (a *applier) reopenClosed(id ID) error {
	entry, h, err := a.closedEntry(id)
	if err != nil {
		return err
	}
	defer a.keptBack(h, entry)
	i := a.s.recentIndex(id)
	tab := Tab{ID: entry.TabID, Title: entry.Title, Renamed: entry.Renamed}
	parked := a.s.parked(id, a.now)
	if parked {
		a.s.Recent[i].ParkedUntil = time.Time{}
		a.s.Recent[i].Agents, a.s.Recent[i].Ends = nil, nil
		a.forgetInBalloons([]ID{id})
		defer a.restoreEnds(entry.Ends)
	} else {
		a.forgetInBalloons([]ID{id})
	}
	fromOpen := false
	if entry.FromTabID != "" {
		_, from := a.s.tabHome(entry.FromTabID)
		fromOpen = from != nil
	}
	switch {
	case fromOpen:
		a.reopenPane(entry, parked)
		a.takeBackMove(entry.PaneID)
		return nil
	case entry.Split != nil:
		a.reopenSplit(h, entry, parked)
		for _, pid := range entry.paneIDs() {
			a.takeBackMove(pid)
		}
		return nil
	case parked && entry.FromTabID != "":
		a.s.Recent[i].FromTabID, a.s.Recent[i].LayoutPath = "", nil
		a.addTabAt(h, tab, entry.Kind, "", entry.SessionID, entry.PaneID, -1, entry.keptAgent(entry.PaneID))
	case parked:
		a.addTabAt(h, tab, entry.Kind, "", entry.SessionID, entry.PaneID, entry.Index, entry.keptAgent(entry.PaneID))
	case a.s.closedMoveOf(id) != nil || slices.ContainsFunc(a.s.StopsClosed, func(c ClosedStop) bool { return c.Pane == entry.PaneID }):
		a.addTabAt(h, tab, entry.Kind, "", entry.SessionID, entry.PaneID, -1, nil)
	default:
		a.addTab(h, tab, entry.Kind, "", entry.SessionID)
	}
	for _, pid := range entry.paneIDs() {
		a.takeBackMove(pid)
	}
	if _, t := a.s.tabHome(tab.ID); t != nil {
		t.only().AgentPick, t.only().SandboxPick, t.only().Effort, t.only().Model = entry.AgentPick, entry.SandboxPick, entry.Effort, entry.Model
		t.only().Saved, t.only().LeftInSandbox, t.only().Fork = entry.Saved, entry.LeftInSandbox.clone(), entry.Fork.clone()
		t.only().Stayed = entry.Stayed.clone()
	}
	if entry.Kind == PaneShell {
		a.setNewPaneCwd(h, entry.Cwd)
	}
	return nil
}
