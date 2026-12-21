package core

import (
	"fmt"
	"path"
	"slices"
)

type placeKind interface {
	describe(wt *Worktree, p *Pane, e *NavPlace) bool
	same(e, o RecentTab) bool
	open(a *applier, sp *Space, wt *Worktree, p NavPlace) error
	opens(s *State, wt *Worktree, e RecentTab) bool
	byContent() bool
	views() []string
}

var placeKinds = map[PaneKind]placeKind{
	PaneAgent:     byTab{},
	PaneShell:     shellPlace{},
	PaneEditor:    editorPlace{},
	PaneDiff:      diffPlace{},
	PanePR:        prPlace{},
	PaneShip:      shipPlace{},
	PanePushed:    pushedPlace{},
	PanePerf:      perfPlace{},
	PaneUsage:     usagePlace{},
	PaneWhatsNew:  whatsNewPlace{},
	PaneFeedback:  feedbackPlace{},
	PaneSandboxes: sandboxesPlace{},
	PaneRemEnv:    remEnvPlace{},
	PaneLogs:      logsPlace{},
	PaneGitHub:    gitHubPlace{},
	PaneCommit:    commitPlace{},
}

var notPlaces = map[PaneKind]string{
	PaneTask:      "a command's output: it closes by itself when the command succeeds, and a failed one is reached from its balloon",
	PaneRun:       "the space's run command: one per worktree, reached from the strip's Run button, as task output is never a step of Back",
	PaneSignIn:    "an older bento's sign-in tab: closed at the start, the sign-in is a sheet now",
	PaneConcierge: "never in a tab: the Concierge's chat is a tool window, and tool windows are no places (what they open is)",
}

func placeOf(k PaneKind) placeKind {
	if p, ok := placeKinds[k]; ok {
		return p
	}
	return byTab{}
}

func describePlace(h TabHome, t Tab) (NavPlace, bool) {
	p, ok := t.TitlePane()
	if !ok {
		return NavPlace{}, false
	}
	var prTab PRWindowTab
	if h.Worktree != nil {
		prTab = h.Worktree.PR.Tab
	}
	wt := h.Worktree
	e := NavPlace{RecentTab: RecentTab{
		TabID:      t.ID,
		SpaceID:    h.SpaceID(),
		WorktreeID: h.ID(),
		Title:      t.Title,
		Renamed:    t.Renamed,
		Kind:       p.Kind,
		SessionID:  p.SessionID,
		PaneID:     p.ID,
		AgentPick:  p.AgentPick,
		AgentRan:   p.AgentRan,
		Effort:     p.Effort,
		Model:      p.Model,
		Saved:      p.Saved,
	}, PRTab: prTab}
	e.LeftInSandbox, e.Fork, e.Stayed = p.LeftInSandbox.clone(), p.Fork.clone(), p.Stayed.clone()
	if p.SandboxPick != nil {
		pick := *p.SandboxPick
		e.SandboxPick = &pick
	}
	if p.SessionID != "" {
		e.Kind = PaneAgent
	}
	k, ok := placeKinds[e.Kind]
	if !ok || !k.describe(wt, &p, &e) {
		return NavPlace{}, false
	}
	if len(k.views()) > 0 {
		e.View = p.View
	}
	return e, true
}

func PaneViews(k PaneKind) []string { return slices.Clone(placeOf(k).views()) }

type SetPaneView struct {
	PaneID ID
	View   string
}

func (SetPaneView) isCommand() {}

func (a *applier) setPaneView(c SetPaneView) error {
	_, _, pane, ok := a.s.Pane(c.PaneID)
	if !ok {
		return NotFoundError{"pane", c.PaneID}
	}
	views := placeOf(pane.Kind).views()
	if c.View != "" && !slices.Contains(views, c.View) {
		return ValidationError{fmt.Sprintf("a %s tab has no view %q", pane.Kind, c.View)}
	}
	view := c.View
	if len(views) > 0 && view == views[0] {
		view = ""
	}
	a.s.pane(c.PaneID).View = view
	_, _, t := a.s.tabOfPane(c.PaneID)
	if t == nil {
		return nil
	}
	n := &a.s.Nav
	if cur, ok := n.Current(); ok {
		if here, ok := a.navPlace(t.ID); ok && cur.samePlace(here) {
			n.Places[n.Cursor].View = view
		}
	}
	return nil
}

func IsPlace(k PaneKind) bool {
	_, ok := placeKinds[k]
	return ok
}

func PlaceByContent(k PaneKind) bool {
	p, ok := placeKinds[k]
	return ok && p.byContent()
}

func (s *State) CanReopen(r RecentTab) bool {
	h, ok := s.homeByID(r.WorktreeID)
	return r.Closed && ok && !PlaceByContent(r.Kind) && placeOf(r.Kind).opens(s, h.Worktree, r)
}

type OpenRecent struct{ Entry RecentTab }

func (OpenRecent) isCommand() {}

func (a *applier) openRecent(c OpenRecent) error {
	if c.Entry.WorktreeID == TerminalHome {
		return placeOf(c.Entry.Kind).open(a, nil, nil, NavPlace{RecentTab: c.Entry})
	}
	sp, wt := a.s.worktree(c.Entry.WorktreeID)
	if wt == nil {
		return NotFoundError{"worktree", c.Entry.WorktreeID}
	}
	if wt.Removing {
		return ValidationError{"the worktree is being removed"}
	}
	if wt.Gone {
		return ValidationError{goneWhy}
	}
	return placeOf(c.Entry.Kind).open(a, sp, wt, NavPlace{RecentTab: c.Entry})
}

func (s *State) OnScreen(r RecentTab) bool {
	sp, wt := s.worktree(s.ActiveWorktreeID)
	if wt == nil {
		return false
	}
	for i := range wt.Tabs {
		t := &wt.Tabs[i]
		if t.ID != wt.ActiveTabID {
			continue
		}
		here, ok := recentEntry(TabHome{Space: sp, Worktree: wt, Strip: &wt.TabStrip}, *t)
		return ok && here.sameEntry(r)
	}
	return false
}

type byTab struct{}

func (byTab) describe(*Worktree, *Pane, *NavPlace) bool { return true }

func (byTab) same(e, o RecentTab) bool { return e.TabID == o.TabID }

func (byTab) open(a *applier, _ *Space, _ *Worktree, p NavPlace) error {
	if h, t := a.s.tabHome(p.TabID); t != nil {
		a.selectTabIn(h, t.ID)
		return nil
	}
	return a.reopenClosed(p.TabID)
}

func (byTab) opens(s *State, _ *Worktree, e RecentTab) bool {
	if _, t := s.tabHome(e.TabID); t != nil {
		return true
	}
	i := s.recentIndex(e.TabID)
	return i >= 0 && s.Recent[i].Closed
}

func (byTab) byContent() bool { return false }
func (byTab) views() []string { return nil }

type shellPlace struct{ byTab }

func (shellPlace) describe(_ *Worktree, p *Pane, e *NavPlace) bool {
	e.Cwd = p.Cwd
	return true
}

type byContentPlace struct{}

func (byContentPlace) opens(*State, *Worktree, RecentTab) bool { return true }
func (byContentPlace) byContent() bool                         { return true }
func (byContentPlace) views() []string                         { return nil }

type editorPlace struct{ byContentPlace }

func (editorPlace) describe(_ *Worktree, p *Pane, e *NavPlace) bool {
	if p.Path == "" {
		return false
	}
	d := editorDestinationOf(p)
	e.Path, e.Title, e.Renamed = d.path, EditorTabTitle(d.path), false
	e.EditorViewState = d.EditorViewState
	return true
}

func (editorPlace) opens(_ *State, wt *Worktree, e RecentTab) bool {
	if editorTabOf(wt, e.Path) != nil {
		return true
	}
	d, gone := wt.deletedFile(e.Path)
	return !gone || d.Trashed != ""
}

func (editorPlace) same(e, o RecentTab) bool {
	return o.Kind == PaneEditor && e.WorktreeID == o.WorktreeID && e.Path == o.Path
}

func (editorPlace) open(a *applier, sp *Space, wt *Worktree, p NavPlace) error {
	return a.openEditor(sp, wt, editorDestination{path: p.Path, EditorViewState: p.EditorViewState}, editorOpen{restore: true})
}

type diffPlace struct{ byContentPlace }

func (diffPlace) describe(wt *Worktree, _ *Pane, e *NavPlace) bool {
	e.Renamed = false
	switch {
	case wt.PR.Branch.History.InDiff && wt.PR.Branch.History.DiffPath != "":
		h := wt.PR.Branch.History
		e.Commit, e.Path = h.DiffOID, h.DiffPath
		e.Title = WindowCommitDiffTitle(e.Commit, e.Path)
	case wt.PR.Branch.InDiff && wt.PR.Branch.Selected != "":
		e.Branch, e.Path = true, wt.PR.Branch.Selected
		e.Title = BranchDiffTabPrefix + path.Base(e.Path)
	case wt.PR.InDiff && wt.PR.Number > 0 && wt.PR.Selected != "":
		e.PR, e.Path = wt.PR.Number, wt.PR.Selected
		e.Title = PRDiffTabPrefix(e.PR) + path.Base(e.Path)
	case SelectedFile(wt.Changes.Selected):
		e.Path = wt.Changes.Selected
		e.Title = DiffTabPrefix + path.Base(e.Path)
	default:
		return false
	}
	return true
}

func (diffPlace) same(e, o RecentTab) bool {
	return o.Kind == PaneDiff && e.WorktreeID == o.WorktreeID && e.PR == o.PR && e.Branch == o.Branch && e.Commit == o.Commit && e.Path == o.Path
}

func (diffPlace) open(a *applier, _ *Space, wt *Worktree, p NavPlace) error {
	switch {
	case p.Commit != "":
		return a.apply(SelectWindowCommitFile{WorktreeID: wt.ID, OID: p.Commit, Path: p.Path, Open: true})
	case p.Branch:
		if !wt.PR.Branch.Open {
			if err := a.apply(OpenBranchReview{WorktreeID: wt.ID}); err != nil {
				return err
			}
		}
		return a.apply(SelectBranchFile{WorktreeID: wt.ID, Path: p.Path, Open: true})
	case p.PR > 0:
		if wt.PR.Number != p.PR {
			if err := a.apply(OpenPR{WorktreeID: wt.ID, Number: p.PR, As: TabPR, Quiet: true}); err != nil {
				return err
			}
		}
		return a.apply(SelectPRFile{WorktreeID: wt.ID, Path: p.Path, Open: true})
	}
	return a.apply(SelectChange{WorktreeID: wt.ID, Path: p.Path, Open: true})
}

type prPlace struct{ byContentPlace }

func (prPlace) describe(wt *Worktree, p *Pane, e *NavPlace) bool {
	e.PR = p.PR
	if e.PR == 0 {
		e.PR = wt.PR.Number
	}
	return e.PR != 0
}

func (prPlace) same(e, o RecentTab) bool {
	return o.Kind == PanePR && e.WorktreeID == o.WorktreeID && e.PR == o.PR
}

func (prPlace) open(a *applier, _ *Space, wt *Worktree, p NavPlace) error {
	return a.apply(OpenPR{WorktreeID: wt.ID, Number: p.PR, Title: p.Title, As: TabPR})
}

type oneTab struct{ byTab }

func (oneTab) same(e, o RecentTab) bool { return o.Kind == e.Kind && o.WorktreeID == e.WorktreeID }

func (a *applier) freeTabID(id ID) ID {
	if _, _, t := a.s.tab(id); id == "" || t != nil {
		return a.s.newID("tab")
	}
	return id
}

type shipPlace struct{ oneTab }

func (shipPlace) views() []string { return shipViews }

func (shipPlace) describe(_ *Worktree, p *Pane, e *NavPlace) bool {
	e.Path = p.ShipFile
	return true
}

func (shipPlace) open(a *applier, sp *Space, wt *Worktree, p NavPlace) error {
	if shipTabOf(wt) != nil {
		if err := a.openShip(OpenShip{WorktreeID: wt.ID}, false); err != nil {
			return err
		}
	} else {
		if _, ok := a.s.ShipShown(wt.ID); !ok {
			return ValidationError{"nothing waits to ship in " + wt.Branch + " any more"}
		}
		a.addShipTab(sp, wt, a.freeTabID(p.TabID), p.View)
	}
	if t := shipTabOf(wt); t != nil {
		t.only().ShipFile = p.Path
	}
	return nil
}

func (shipPlace) opens(s *State, wt *Worktree, _ RecentTab) bool {
	_, shown := s.ShipShown(wt.ID)
	return shown || shipTabOf(wt) != nil
}

type pushedPlace struct{ oneTab }

func (pushedPlace) open(a *applier, sp *Space, wt *Worktree, _ NavPlace) error {
	t := pushedTabOf(wt)
	if t == nil {
		return ValidationError{"the screen after that push was closed: it is not kept"}
	}
	a.setSelection(sp.ID, wt.ID, t.ID)
	return nil
}

func (pushedPlace) opens(_ *State, wt *Worktree, _ RecentTab) bool { return pushedTabOf(wt) != nil }

type perfPlace struct{ oneTab }

func (perfPlace) open(a *applier, sp *Space, wt *Worktree, p NavPlace) error {
	t := perfTabOf(wt)
	if t == nil {
		a.insertTab(a.s.homeOf(wt), Tab{ID: a.freeTabID(p.TabID), Title: PerfTabTitle}, PanePerf, "", "", "", -1, nil)
		t = perfTabOf(wt)
	}
	a.setSelection(sp.ID, wt.ID, t.ID)
	return nil
}

func (perfPlace) opens(*State, *Worktree, RecentTab) bool { return true }

type sandboxesPlace struct{ oneTab }

func (sandboxesPlace) describe(_ *Worktree, p *Pane, e *NavPlace) bool {
	e.ShowsSpace = p.ShowsSpace
	return true
}

func (sandboxesPlace) open(a *applier, sp *Space, wt *Worktree, p NavPlace) error {
	shown := p.ShowsSpace != "" && a.s.space(p.ShowsSpace) != nil
	t := sandboxesTabOf(wt)
	if t == nil {
		if !shown {
			return NotFoundError{"space", p.ShowsSpace}
		}
		a.insertTab(a.s.homeOf(wt), Tab{ID: a.freeTabID(p.TabID), Title: SandboxesTabTitle}, PaneSandboxes, "", "", "", -1, nil)
		t = sandboxesTabOf(wt)
	}
	if shown {
		t.only().ShowsSpace = p.ShowsSpace
	}
	a.setSelection(sp.ID, wt.ID, t.ID)
	return nil
}

func (sandboxesPlace) opens(s *State, wt *Worktree, e RecentTab) bool {
	return sandboxesTabOf(wt) != nil || e.ShowsSpace != "" && s.space(e.ShowsSpace) != nil
}

type remEnvPlace struct{ byTab }

func (remEnvPlace) describe(_ *Worktree, p *Pane, e *NavPlace) bool {
	e.ShowsRemEnv = p.ShowsRemEnv
	return p.ShowsRemEnv != ""
}

func (remEnvPlace) open(a *applier, sp *Space, wt *Worktree, p NavPlace) error {
	if a.s.remEnv(p.ShowsRemEnv) == nil {
		return NotFoundError{"remote environment", p.ShowsRemEnv}
	}
	t := remEnvTabOf(wt, p.ShowsRemEnv)
	if t == nil {
		h := a.s.remEnv(p.ShowsRemEnv)
		a.insertTab(a.s.homeOf(wt), Tab{ID: a.freeTabID(p.TabID), Title: h.Name}, PaneRemEnv, "", "", "", -1, nil)
		t = &wt.Tabs[len(wt.Tabs)-1]
		t.only().ShowsRemEnv = p.ShowsRemEnv
	}
	a.setSelection(sp.ID, wt.ID, t.ID)
	return nil
}

func (remEnvPlace) opens(s *State, _ *Worktree, e RecentTab) bool {
	return e.ShowsRemEnv != "" && s.remEnv(e.ShowsRemEnv) != nil
}

func (remEnvPlace) same(e, o RecentTab) bool {
	return o.Kind == e.Kind && o.ShowsRemEnv == e.ShowsRemEnv && o.WorktreeID == e.WorktreeID
}

type logsPlace struct{ byContentPlace }

func (logsPlace) describe(_ *Worktree, p *Pane, e *NavPlace) bool {
	if p.Compose == "" {
		return false
	}
	e.Path, e.Service = p.Compose, p.Service
	e.Title, e.Renamed = ComposeLogsTitle(p.Compose, p.Service), false
	return true
}

func (logsPlace) same(e, o RecentTab) bool {
	return o.Kind == PaneLogs && e.WorktreeID == o.WorktreeID && e.Path == o.Path && e.Service == o.Service
}

func (logsPlace) open(a *applier, _ *Space, wt *Worktree, p NavPlace) error {
	return a.apply(OpenComposeLogs{WorktreeID: wt.ID, File: p.Path, Service: p.Service})
}
