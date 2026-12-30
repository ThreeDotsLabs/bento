package core

import (
	"fmt"
	"math"
	"slices"
)

type SplitDir string

const (
	SplitH SplitDir = "h"
	SplitV SplitDir = "v"
)

const (
	MinSplitRatio = 0.05
	MaxSplitRatio = 0.95
)

type LayoutNode struct {
	Pane  ID           `json:"pane,omitempty"`
	Dir   SplitDir     `json:"dir,omitempty"`
	Ratio float64      `json:"ratio,omitempty"`
	Kids  []LayoutNode `json:"kids,omitempty"`
}

func (n LayoutNode) IsLeaf() bool { return len(n.Kids) == 0 }

func (n LayoutNode) Leaves() []ID {
	if n.IsLeaf() {
		return []ID{n.Pane}
	}
	var out []ID
	for _, k := range n.Kids {
		out = append(out, k.Leaves()...)
	}
	return out
}

func (n LayoutNode) PathOf(pane ID) ([]int, bool) {
	if n.IsLeaf() {
		return nil, n.Pane == pane
	}
	for i, k := range n.Kids {
		if p, ok := k.PathOf(pane); ok {
			return append([]int{i}, p...), true
		}
	}
	return nil, false
}

func (n *LayoutNode) At(path []int) *LayoutNode {
	for _, i := range path {
		if i < 0 || i >= len(n.Kids) {
			return nil
		}
		n = &n.Kids[i]
	}
	return n
}

func (n LayoutNode) clone() LayoutNode {
	if len(n.Kids) > 0 {
		kids := make([]LayoutNode, len(n.Kids))
		for i, k := range n.Kids {
			kids[i] = k.clone()
		}
		n.Kids = kids
	}
	return n
}

func (n *LayoutNode) replaceLeaf(pane, added ID, dir SplitDir) bool {
	path, ok := n.PathOf(pane)
	if !ok {
		return false
	}
	*n.At(path) = LayoutNode{Dir: dir, Ratio: 0.5, Kids: []LayoutNode{{Pane: pane}, {Pane: added}}}
	return true
}

type removedLeaf struct {
	path  []int
	dir   SplitDir
	ratio float64
}

func (n *LayoutNode) removeLeaf(pane ID) (removedLeaf, bool) {
	path, ok := n.PathOf(pane)
	if !ok || len(path) == 0 {
		return removedLeaf{}, false
	}
	parent := n.At(path[:len(path)-1])
	was := removedLeaf{path: path, dir: parent.Dir, ratio: parent.Ratio}
	sibling := parent.Kids[1-path[len(path)-1]]
	*parent = sibling
	return was, true
}

func (n *LayoutNode) insertLeaf(pane ID, was removedLeaf) {
	at, first := n, false
	if len(was.path) > 0 {
		first = was.path[len(was.path)-1] == 0
		for _, i := range was.path[:len(was.path)-1] {
			if i < 0 || i >= len(at.Kids) {
				break
			}
			at = &at.Kids[i]
		}
	}
	dir, ratio := was.dir, was.ratio
	if dir != SplitH && dir != SplitV {
		dir = SplitH
	}
	if !(ratio > 0 && ratio < 1) {
		ratio = 0.5
	}
	kids := []LayoutNode{*at, {Pane: pane}}
	if first {
		kids[0], kids[1] = kids[1], kids[0]
	}
	*at = LayoutNode{Dir: dir, Ratio: ratio, Kids: kids}
}

func Splittable(k PaneKind) bool { return k == PaneAgent || k == PaneShell }

func (t Tab) LayoutOrDefault() LayoutNode {
	if t.Layout != nil {
		return *t.Layout
	}
	if len(t.Panes) == 0 {
		return LayoutNode{}
	}
	return LayoutNode{Pane: t.Panes[0].ID}
}

func (t Tab) Pane(id ID) (Pane, bool) {
	for i := range t.Panes {
		p := &t.Panes[i]
		if p.ID == id {
			return *p, true
		}
	}
	return Pane{}, false
}

func (t Tab) ActivePane() (Pane, bool) {
	if p, ok := t.Pane(t.ActivePaneID); ok && t.ActivePaneID != "" {
		return p, true
	}
	if len(t.Panes) == 0 {
		return Pane{}, false
	}
	return t.Panes[0], true
}

func (t Tab) Active() Pane {
	p, _ := t.ActivePane()
	return p
}

func (t Tab) Kind() PaneKind {
	if len(t.Panes) == 0 {
		return ""
	}
	return t.Panes[0].Kind
}

func (t *Tab) only() *Pane { return &t.Panes[0] }

func (t Tab) TitlePane() (Pane, bool) {
	active, ok := t.ActivePane()
	if !ok || active.AgentID != "" || len(t.Panes) == 1 {
		return active, ok
	}
	for _, id := range t.LayoutOrDefault().Leaves() {
		if p, ok := t.Pane(id); ok && p.AgentID != "" {
			return p, true
		}
	}
	return active, true
}

func (t Tab) CheckLayout() error {
	if len(t.Panes) > 1 {
		if t.Layout == nil {
			return fmt.Errorf("tab %s: %d panes without a layout", t.ID, len(t.Panes))
		}
		for i := range t.Panes {
			p := &t.Panes[i]
			if !Splittable(p.Kind) {
				return fmt.Errorf("tab %s: a %s pane shares the tab", t.ID, p.Kind)
			}
		}
	}
	if len(t.Panes) == 0 {
		if t.Layout != nil {
			return fmt.Errorf("tab %s: a layout without panes", t.ID)
		}
		return nil
	}
	layout := t.LayoutOrDefault()
	if err := layout.check(); err != nil {
		return fmt.Errorf("tab %s: %w", t.ID, err)
	}
	leaves := layout.Leaves()
	seen := map[ID]bool{}
	for _, id := range leaves {
		if seen[id] {
			return fmt.Errorf("tab %s: pane %s is in the layout twice", t.ID, id)
		}
		seen[id] = true
		if _, ok := t.Pane(id); !ok {
			return fmt.Errorf("tab %s: the layout's pane %s is not in the tab", t.ID, id)
		}
	}
	panes := map[ID]bool{}
	for i := range t.Panes {
		p := &t.Panes[i]
		if panes[p.ID] {
			return fmt.Errorf("tab %s: pane %s is in the tab twice", t.ID, p.ID)
		}
		panes[p.ID] = true
		if !seen[p.ID] {
			return fmt.Errorf("tab %s: pane %s is not in the layout", t.ID, p.ID)
		}
	}
	if t.ActivePaneID != "" && !panes[t.ActivePaneID] {
		return fmt.Errorf("tab %s: the active pane %s is not in the tab", t.ID, t.ActivePaneID)
	}
	if t.LastPaneID != "" && !panes[t.LastPaneID] {
		return fmt.Errorf("tab %s: the last pane %s is not in the tab", t.ID, t.LastPaneID)
	}
	if t.Zoomed && len(t.Panes) < 2 {
		return fmt.Errorf("tab %s: zoomed with one pane", t.ID)
	}
	return nil
}

func (n LayoutNode) check() error {
	if n.IsLeaf() {
		if n.Pane == "" {
			return fmt.Errorf("a leaf without a pane")
		}
		if n.Dir != "" || n.Ratio != 0 {
			return fmt.Errorf("leaf %s has a split's direction or ratio", n.Pane)
		}
		return nil
	}
	switch {
	case n.Pane != "":
		return fmt.Errorf("a split holds pane %s", n.Pane)
	case len(n.Kids) != 2:
		return fmt.Errorf("a split with %d children", len(n.Kids))
	case n.Dir != SplitH && n.Dir != SplitV:
		return fmt.Errorf("a split with direction %q", n.Dir)
	case !(n.Ratio > 0 && n.Ratio < 1):
		return fmt.Errorf("a split with ratio %v", n.Ratio)
	}
	for _, k := range n.Kids {
		if err := k.check(); err != nil {
			return err
		}
	}
	return nil
}

func (s *State) CheckLayouts() error {
	for i := range s.Spaces {
		sp := &s.Spaces[i]
		for i := range sp.Worktrees {
			wt := &sp.Worktrees[i]
			for i := range wt.Tabs {
				t := &wt.Tabs[i]
				if err := t.CheckLayout(); err != nil {
					return err
				}
			}
		}
	}
	for i := range s.Terminal.Tabs {
		t := &s.Terminal.Tabs[i]
		if err := t.CheckLayout(); err != nil {
			return err
		}
		for i := range t.Panes {
			p := &t.Panes[i]
			if p.Kind != PaneShell || p.AgentID != "" || p.InSandbox {
				return fmt.Errorf("the Terminal window's tab %s holds a %s pane (agent %q, sandbox %v): shells on the Mac only", t.ID, p.Kind, p.AgentID, p.InSandbox)
			}
		}
	}
	for _, ag := range s.Agents {
		t, ok := s.TabOfPane(ag.PaneID)
		if !ok {
			return fmt.Errorf("agent %s: its pane %s is in no tab", ag.ID, ag.PaneID)
		}
		if t.ID != ag.TabID {
			return fmt.Errorf("agent %s: tab %s, but its pane is in %s", ag.ID, ag.TabID, t.ID)
		}
	}
	return nil
}

type Rect struct{ X, Y, W, H float64 }

func (n LayoutNode) Rects(bounds Rect) map[ID]Rect {
	out := map[ID]Rect{}
	n.rects(bounds, out)
	return out
}

func SplitDirFor(w, h float64) SplitDir {
	if h > w {
		return SplitV
	}
	return SplitH
}

func (t Tab) SplitDirIn(area Rect, pane ID) SplitDir {
	r, ok := t.LayoutOrDefault().Rects(area)[pane]
	if !ok || r.W <= 0 || r.H <= 0 {
		return SplitH
	}
	return SplitDirFor(r.W, r.H)
}

func (n LayoutNode) rects(r Rect, out map[ID]Rect) {
	if n.IsLeaf() {
		out[n.Pane] = r
		return
	}
	a, b := r, r
	if n.Dir == SplitV {
		a.H = r.H * n.Ratio
		b.Y, b.H = r.Y+a.H, r.H-a.H
	} else {
		a.W = r.W * n.Ratio
		b.X, b.W = r.X+a.W, r.W-a.W
	}
	n.Kids[0].rects(a, out)
	n.Kids[1].rects(b, out)
}

type Direction int

const (
	Left Direction = iota
	Right
	Up
	Down
)

func Neighbour(tree LayoutNode, rects map[ID]Rect, pane ID, dir Direction, prefer ID) (ID, bool) {
	from, ok := rects[pane]
	if !ok {
		return "", false
	}
	const eps = 1e-6
	best, found := ID(""), false
	var bestGap, bestOverlap float64
	for _, id := range tree.Leaves() {
		r, ok := rects[id]
		if !ok || id == pane {
			continue
		}
		var gap, overlap float64
		switch dir {
		case Left:
			gap, overlap = from.X-(r.X+r.W), shared(from.Y, from.H, r.Y, r.H)
		case Right:
			gap, overlap = r.X-(from.X+from.W), shared(from.Y, from.H, r.Y, r.H)
		case Up:
			gap, overlap = from.Y-(r.Y+r.H), shared(from.X, from.W, r.X, r.W)
		case Down:
			gap, overlap = r.Y-(from.Y+from.H), shared(from.X, from.W, r.X, r.W)
		}
		if gap < -eps || overlap <= eps {
			continue
		}
		better := !found
		if found {
			switch {
			case math.Abs(gap-bestGap) > eps:
				better = gap < bestGap
			case math.Abs(overlap-bestOverlap) > eps:
				better = overlap > bestOverlap
			default:
				better = id == prefer
			}
		}
		if better {
			best, bestGap, bestOverlap, found = id, gap, overlap, true
		}
	}
	return best, found
}

func shared(a, alen, b, blen float64) float64 {
	return math.Min(a+alen, b+blen) - math.Max(a, b)
}

type SplitPane struct {
	PaneID ID
	Dir    SplitDir
	Kind   PaneKind
}

type FocusPane struct{ PaneID ID }

type ResizeSplit struct {
	TabID ID
	Path  []int
	Ratio float64
}

type ClosePane struct {
	PaneID ID
	Now    bool
	Exited bool
}

type ToggleZoom struct{ TabID ID }

func (SplitPane) isCommand()   {}
func (FocusPane) isCommand()   {}
func (ResizeSplit) isCommand() {}
func (ClosePane) isCommand()   {}
func (ToggleZoom) isCommand()  {}

func (s *State) tabOfPane(paneID ID) (*Space, *Worktree, *Tab) {
	at, ok := s.idxPane(paneID)
	if !ok {
		return s.tryTabOfPane(paneID)
	}
	wt := &s.Spaces[at.sp].Worktrees[at.wt]
	return &s.Spaces[at.sp], wt, &wt.Tabs[at.tab]
}

func (t *Tab) pane(id ID) *Pane {
	for i := range t.Panes {
		if t.Panes[i].ID == id {
			return &t.Panes[i]
		}
	}
	return nil
}

func (a *applier) splitPane(c SplitPane) error {
	h, t := a.s.paneHome(c.PaneID)
	if t == nil {
		return NotFoundError{"pane", c.PaneID}
	}
	src := *t.pane(c.PaneID)
	if !Splittable(src.Kind) {
		return ValidationError{fmt.Sprintf("a %s tab does not split", src.Kind)}
	}
	kind := c.Kind
	if kind == "" {
		kind = PaneShell
	}
	if !Splittable(kind) {
		return ValidationError{fmt.Sprintf("a split opens a shell or an agent, not %q", kind)}
	}
	if c.Dir != SplitH && c.Dir != SplitV {
		return ValidationError{fmt.Sprintf("unknown split direction %q", c.Dir)}
	}
	if h.IsWindow() && !slices.Contains(terminalKinds, kind) {
		return ValidationError{"the Terminal window holds shells only: a split there opens a shell"}
	}
	t.keepTitle()
	pane, resume := a.newPane(h, t.ID, kind, "", "", "", nil)
	if kind == PaneShell && src.Kind == PaneShell {
		pane.Cwd = src.Cwd
	}
	if kind == PaneAgent && src.Kind == PaneAgent {
		pane.AgentPick, pane.SandboxPick, pane.Effort, pane.Model = src.AgentPick, src.SandboxPick, src.Effort, src.Model
	}
	layout := t.LayoutOrDefault().clone()
	layout.replaceLeaf(src.ID, pane.ID, c.Dir)
	t.Layout = &layout
	t.Panes = append(t.Panes, pane)
	a.focusPane(t, pane.ID)
	a.emit(PaneOpened{TabID: t.ID, PaneID: pane.ID, Kind: kind, AgentID: pane.AgentID, Resume: resume})
	a.retitle(t)
	return nil
}

func (a *applier) focusPane(t *Tab, id ID) bool {
	cur, _ := t.ActivePane()
	if cur.ID == id && t.ActivePaneID == id {
		return false
	}
	if cur.ID != id {
		t.LastPaneID, t.Zoomed = cur.ID, false
	}
	t.ActivePaneID = id
	return true
}

func (a *applier) focusPaneCmd(c FocusPane) error {
	_, t := a.s.paneHome(c.PaneID)
	if t == nil {
		return NotFoundError{"pane", c.PaneID}
	}
	if len(t.Panes) > 1 && a.focusPane(t, c.PaneID) {
		a.emit(LayoutChanged{t.ID})
		a.retitle(t)
	}
	return nil
}

func (a *applier) resizeSplit(c ResizeSplit) error {
	_, t := a.s.tabHome(c.TabID)
	if t == nil {
		return NotFoundError{"tab", c.TabID}
	}
	if math.IsNaN(c.Ratio) {
		return ValidationError{"a split ratio must be a number"}
	}
	layout := t.LayoutOrDefault().clone()
	node := layout.At(c.Path)
	if node == nil || node.IsLeaf() {
		return ValidationError{fmt.Sprintf("tab %q has no split at %v", c.TabID, c.Path)}
	}
	ratio := ClampSplitRatio(c.Ratio)
	if node.Ratio == ratio {
		return nil
	}
	node.Ratio = ratio
	t.Layout = &layout
	a.emit(LayoutChanged{t.ID})
	return nil
}

func (a *applier) toggleZoom(c ToggleZoom) error {
	_, t := a.s.tabHome(c.TabID)
	if t == nil {
		return NotFoundError{"tab", c.TabID}
	}
	if len(t.Panes) < 2 {
		return nil
	}
	t.Zoomed = !t.Zoomed
	a.emit(LayoutChanged{t.ID})
	return nil
}

func (a *applier) closePane(c ClosePane) error {
	h, t := a.s.paneHome(c.PaneID)
	if t == nil {
		return NotFoundError{"pane", c.PaneID}
	}
	exited := a.exitedOf(c)
	a.exit = exited
	defer func() { a.exit = nil }()
	if len(t.Panes) <= 1 {
		id := t.ID
		if err := a.closeTabsOf(h, func(x Tab) bool { return x.ID == id }, c.Now); err != nil {
			return err
		}
		a.exitBalloon(h, id, exited)
		return nil
	}
	a.keepClosedMove(t.pane(c.PaneID), t.ID)
	pane := *t.pane(c.PaneID)
	layout := t.LayoutOrDefault().clone()
	was, ok := layout.removeLeaf(pane.ID)
	if !ok {
		return fmt.Errorf("pane %q is not in its tab's layout", pane.ID)
	}
	grace := a.s.Settings.CloseGraceFor()
	if c.Now {
		grace = 0
	}
	entry := closedPaneEntry(h.SpaceID(), h.ID(), pane)
	entry.TabID = a.s.newID("tab")
	entry.FromTabID, entry.LayoutPath, entry.SplitDir, entry.SplitRatio = t.ID, was.path, was.dir, was.ratio
	ev := PaneClosed{TabID: t.ID, PaneID: pane.ID, AgentID: pane.AgentID}
	closed := closedTab{tab: Tab{ID: entry.TabID, Title: entry.Title}, agent: entry.Kind == PaneAgent, pane: true}
	if grace > 0 {
		entry.ParkedUntil = a.now.Add(grace)
		ev.Parked = true
		if ag := a.s.agentByPane(pane.ID); ag != nil {
			entry.Agents = []Agent{*ag}
			if ag.Status == Working {
				closed.working, closed.activity = true, ag.Activity
				if a.s.Settings.InterruptWorking {
					closed.interrupted = true
					ev.Interrupt = true
				}
			}
		}
	}
	a.keepCardNames(t, pane.ID)
	if !movesAway(&pane) {
		of := func(ag Agent) bool { return ag.PaneID == pane.ID }
		closed.waited = a.waitedFor(of)
		a.tasksToDraft(of)
		a.commentsToBatch(of)
	}
	a.removeAgents(func(ag Agent) bool { return ag.PaneID == pane.ID })

	if active, _ := t.ActivePane(); active.ID == pane.ID {
		next := t.LastPaneID
		if _, ok := t.Pane(next); !ok || next == pane.ID {
			next = layout.At(was.path[:len(was.path)-1]).Leaves()[0]
		}
		t.ActivePaneID = next
	}
	if t.LastPaneID == pane.ID || t.LastPaneID == t.ActivePaneID {
		t.LastPaneID = ""
	}
	t.Panes = slices.DeleteFunc(slices.Clone(t.Panes), func(p Pane) bool { return p.ID == pane.ID })
	t.Layout, t.Zoomed = &layout, false
	t.normalise()

	a.s.Recent = slices.Insert(a.s.Recent, 0, entry)
	if len(a.s.Recent) > MaxRecentTabs {
		a.s.Recent = a.s.Recent[:MaxRecentTabs]
	}
	a.emit(ev)
	if ev.Parked {
		a.closeBalloon(h, []closedTab{closed}, entry.ParkedUntil, 1)
	} else {
		a.sayWent(h, entry.Title, "the pane", closed.waited)
	}
	a.exitBalloon(h, entry.TabID, exited)
	a.retitle(t)
	return nil
}

func (t *Tab) keepTitle() {
	if len(t.Panes) == 1 && !t.Renamed && t.only().Title == "" {
		t.only().Title = t.Title
	}
}

func (t *Tab) normalise() {
	if len(t.Panes) <= 1 {
		t.Layout, t.ActivePaneID, t.LastPaneID, t.Zoomed = nil, "", "", false
	}
}

func closedPaneEntry(spaceID, worktreeID ID, p Pane) RecentTab {
	entry := RecentTab{
		SpaceID:    spaceID,
		WorktreeID: worktreeID,
		Title:      p.Title,
		Kind:       p.Kind,
		SessionID:  p.SessionID,
		PaneID:     p.ID,
		Closed:     true,
		AgentPick:  p.AgentPick,
		AgentRan:   p.AgentRan,
		Effort:     p.Effort,
		Model:      p.Model,
		Saved:      p.Saved,
	}
	entry.LeftInSandbox, entry.Fork, entry.Stayed = p.LeftInSandbox.clone(), p.Fork.clone(), p.Stayed.clone()
	if p.SandboxPick != nil {
		pick := *p.SandboxPick
		entry.SandboxPick = &pick
	}
	if entry.Title == "" {
		entry.Title = p.Name
	}
	switch {
	case p.SessionID != "":
		entry.Kind = PaneAgent
	case p.Kind == PaneShell:
		entry.Cwd = p.Cwd
	}
	return entry
}

func (a *applier) reopenPane(entry RecentTab, parked bool) {
	h, t := a.s.tabHome(entry.FromTabID)
	a.s.Recent = slices.DeleteFunc(a.s.Recent, func(r RecentTab) bool { return r.TabID == entry.TabID && r.FromTabID != "" })
	t.keepTitle()
	paneID, kept := ID(""), (*Agent)(nil)
	if parked {
		paneID, kept = entry.PaneID, entry.keptAgent(entry.PaneID)
	}
	pane, resume := a.newPane(h, t.ID, entry.Kind, "", entry.SessionID, paneID, kept)
	pane.Cwd, pane.AgentPick, pane.SandboxPick, pane.Effort, pane.Model = entry.Cwd, entry.AgentPick, entry.SandboxPick, entry.Effort, entry.Model
	pane.Saved, pane.LeftInSandbox, pane.Fork, pane.Stayed = entry.Saved, entry.LeftInSandbox.clone(), entry.Fork.clone(), entry.Stayed.clone()
	if entry.Title != pane.Name {
		pane.Title = entry.Title
	}
	layout := t.LayoutOrDefault().clone()
	layout.insertLeaf(pane.ID, removedLeaf{path: entry.LayoutPath, dir: entry.SplitDir, ratio: entry.SplitRatio})
	t.Layout = &layout
	t.Panes = append(t.Panes, pane)
	a.focusPane(t, pane.ID)
	a.emit(PaneOpened{TabID: t.ID, PaneID: pane.ID, Kind: entry.Kind, AgentID: pane.AgentID, Resume: resume, Parked: parked})
	a.retitle(t)
	a.selectTabIn(h, t.ID)
}

type ClosedSplit struct {
	Panes        []Pane     `json:"panes"`
	Layout       LayoutNode `json:"layout"`
	ActivePaneID ID         `json:"activePaneId,omitempty"`
	Zoomed       bool       `json:"zoomed,omitempty"`
}

func (a *applier) reopenSplit(h TabHome, entry RecentTab, parked bool) {
	split := entry.Split
	tab := Tab{ID: entry.TabID, Title: entry.Title, Renamed: entry.Renamed, Zoomed: split.Zoomed}
	ids := map[ID]ID{}
	var events []Event
	for i, old := range split.Panes {
		kind, paneID, kept := old.Kind, ID(""), (*Agent)(nil)
		if old.SessionID != "" {
			kind = PaneAgent
		}
		if parked {
			paneID, kept = old.ID, entry.keptAgent(old.ID)
		}
		pane, resume := a.newPane(h, tab.ID, kind, "", old.SessionID, paneID, kept)
		pane.Title, pane.Cwd, pane.AgentDir = old.Title, old.Cwd, old.AgentDir
		pane.InSandbox, pane.SandboxPick, pane.AgentPick, pane.Effort, pane.Model = old.InSandbox, old.SandboxPick, old.AgentPick, old.Effort, old.Model
		pane.Saved, pane.LeftInSandbox, pane.Stayed = old.Saved, old.LeftInSandbox.clone(), old.Stayed.clone()
		ids[old.ID] = pane.ID
		tab.Panes = append(tab.Panes, pane)
		if i == 0 {
			events = append(events, TabOpened{ID: tab.ID, PaneID: pane.ID, Kind: kind, AgentID: pane.AgentID, Resume: resume, Parked: parked})
		} else {
			events = append(events, PaneOpened{TabID: tab.ID, PaneID: pane.ID, Kind: kind, AgentID: pane.AgentID, Resume: resume, Parked: parked})
		}
	}
	layout := split.Layout.clone()
	layout.rename(ids)
	tab.Layout, tab.ActivePaneID = &layout, ids[split.ActivePaneID]
	st := h.Strip
	index := len(st.Tabs)
	if parked && entry.Index >= 0 && entry.Index <= len(st.Tabs) {
		index = entry.Index
	}
	st.Tabs = slices.Insert(st.Tabs, index, tab)
	for _, ev := range events {
		a.emit(ev)
	}
	a.selectTabIn(h, tab.ID)
}

func (n *LayoutNode) rename(ids map[ID]ID) {
	if n.IsLeaf() {
		n.Pane = ids[n.Pane]
		return
	}
	for i := range n.Kids {
		n.Kids[i].rename(ids)
	}
}

func (a *applier) retitle(t *Tab) {
	if t.Renamed {
		return
	}
	p, ok := t.TitlePane()
	if !ok {
		return
	}
	title := p.Title
	if p.AgentID != "" && a.s.Settings.FixedAgentTitles {
		if ag := a.s.agent(p.AgentID); ag != nil {
			title = ag.Name
		}
	}
	if title == "" || title == t.Title {
		return
	}
	t.Title = title
	a.emit(Renamed{t.ID})
}
