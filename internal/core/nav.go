package core

import "slices"

const MaxNavPlaces = 50

type NavPlace struct {
	RecentTab
	EditorViewState
	PRTab    PRWindowTab  `json:"prTab,omitempty"`
	Anchor   ID           `json:"anchor,omitempty"`
	View     string       `json:"view,omitempty"`
	InView   LineRef      `json:"inView,omitzero"`
	Overview *NavOverview `json:"overview,omitempty"`
}

type NavOverview struct {
	Card  ID     `json:"card,omitempty"`
	File  string `json:"file,omitempty"`
	Did   string `json:"did,omitempty"`
	Title string `json:"title,omitempty"`
}

type LineRef struct {
	Line int  `json:"line,omitempty"`
	Old  bool `json:"old,omitempty"`
}

func (p NavPlace) samePlace(o NavPlace) bool {
	if (p.Overview == nil) != (o.Overview == nil) {
		return false
	}
	if p.Overview != nil {
		return p.Overview.Card == o.Overview.Card && p.Overview.File == o.Overview.File
	}
	if p.Kind == PaneShip && p.Path != o.Path {
		return false
	}
	return p.sameEntry(o.RecentTab) && p.Past.Same(o.Past)
}

type Nav struct {
	Places []NavPlace `json:"places,omitempty"`
	Cursor int        `json:"cursor,omitempty"`
	Quiet  int        `json:"-"`
}

func (n Nav) Current() (NavPlace, bool) {
	if n.Cursor < 0 || n.Cursor >= len(n.Places) {
		return NavPlace{}, false
	}
	return n.Places[n.Cursor], true
}

func (n Nav) Behind(max int) []NavPlace { return n.walk(-1, max) }
func (n Nav) Ahead(max int) []NavPlace  { return n.walk(1, max) }

func (n Nav) walk(dir, max int) []NavPlace {
	var out []NavPlace
	for i := n.Cursor + dir; i >= 0 && i < len(n.Places) && len(out) < max; i += dir {
		out = append(out, n.Places[i])
	}
	return out
}

type NavigateBack struct{}
type NavigateForward struct{}

type NavigateSteps struct{ Delta int }

type NoteNavAnchor struct{ Anchor ID }

type NoteNavIn struct {
	TabID  ID
	Anchor ID
	InView LineRef
}

type ResumeNav struct{}

func (NavigateBack) isCommand()    {}
func (NavigateSteps) isCommand()   {}
func (NavigateForward) isCommand() {}
func (NoteNavAnchor) isCommand()   {}
func (NoteNavIn) isCommand()       {}
func (ResumeNav) isCommand()       {}
func (NoteOverviewDid) isCommand() {}
func (NoteShipFile) isCommand()    {}

type NoteShipFile struct {
	TabID ID
	Seg   string
	Hand  bool
}

type NoteOverviewDid struct {
	PaneID ID
	Did    string
}

type NavMoved struct{ Place NavPlace }

func (NavMoved) isEvent() {}

func (a *applier) applyNav(cmd Command) error {
	switch c := cmd.(type) {
	case NavigateBack:
		if a.leaveCreate() {
			return nil
		}
		return a.navMove(-1)
	case NavigateForward:
		return a.navMove(1)
	case NavigateSteps:
		return a.navMoveSteps(c.Delta)
	case NoteNavAnchor:
		if p, ok := a.s.Nav.Current(); ok && p.Anchor != c.Anchor {
			a.s.Nav.Places[a.s.Nav.Cursor].Anchor = c.Anchor
		}
		return nil
	case NoteNavIn:
		if _, t := a.s.tabHome(c.TabID); t == nil {
			return NotFoundError{"tab", c.TabID}
		}
		if a.atPlaceOf(c.TabID) {
			n := &a.s.Nav
			n.Places[n.Cursor].Anchor, n.Places[n.Cursor].InView = c.Anchor, c.InView
		}
		return nil
	case ResumeNav:
		a.resumeNav()
		return nil
	case NoteOverviewDid:
		n := &a.s.Nav
		for i := min(n.Cursor, len(n.Places)-1); i >= 0; i-- {
			if o := n.Places[i].Overview; o != nil && o.Card == c.PaneID {
				o.Did = c.Did
				break
			}
		}
		return nil
	case NoteShipFile:
		return a.noteShipFile(c)
	case OpenRecent:
		return a.openRecent(c)
	case SetPaneView:
		return a.setPaneView(c)
	}
	return ErrUnknownCommand
}

func (a *applier) navPlace(tabID ID) (NavPlace, bool) {
	h, t := a.s.tabHome(tabID)
	if t == nil {
		return NavPlace{}, false
	}
	place, ok := describePlace(h, *t)
	place.Closed = false
	return place, ok
}

func (a *applier) noteNav(tabID ID, browse bool) {
	place, ok := a.navPlace(tabID)
	if !ok {
		return
	}
	how := navGo
	if browse {
		how = navBrowse
	}
	a.recordNav(place, how)
}

func (a *applier) keepNavNames(t *Tab) {
	titled, _ := t.TitlePane()
	for i := range a.s.Nav.Places {
		p := &a.s.Nav.Places[i]
		if p.Overview == nil && p.TabID == t.ID && p.Kind != PaneDiff && p.Kind != PanePR && p.Kind != PaneEditor {
			p.Title = a.s.closedName(t, titled.ID)
		}
	}
	for i := range t.Panes {
		pane := &t.Panes[i]
		a.keepCardNames(t, pane.ID)
	}
}

func (a *applier) keepCardNames(t *Tab, pane ID) {
	for i := range a.s.Nav.Places {
		if o := a.s.Nav.Places[i].Overview; o != nil && o.Card == pane {
			o.Title = a.s.closedName(t, pane)
		}
	}
}

func (s *State) closedName(t *Tab, pane ID) string {
	if ag := s.agentByPane(pane); ag != nil {
		return s.agentTitle(ag)
	}
	return t.Title
}

func (a *applier) noteShipFile(c NoteShipFile) error {
	how := navBrowse
	if c.Hand {
		how = navGo
	}
	if c.TabID == "" {
		card := a.s.InFront()
		if card == "" {
			return nil
		}
		a.s.Overview.File = c.Seg
		o := NavOverview{Card: card}
		if cur, ok := a.s.Nav.Current(); ok && cur.Overview != nil && cur.Overview.Card == card {
			o = *cur.Overview
		}
		o.File = c.Seg
		a.recordNav(NavPlace{Overview: &o}, how)
		return nil
	}
	_, _, t := a.s.tab(c.TabID)
	if t == nil {
		return NotFoundError{"tab", c.TabID}
	}
	if t.Kind() != PaneShip {
		return ValidationError{"not a Ship tab"}
	}
	t.only().ShipFile = c.Seg
	if !a.s.Overview.Open && a.s.ShownTab() == t.ID {
		if place, ok := a.navPlace(t.ID); ok {
			a.recordNav(place, how)
		}
	}
	return nil
}

func (a *applier) noteOverviewNav() {
	if !a.s.Overview.Open {
		return
	}
	a.visitCard()
	if a.navMoving {
		return
	}
	a.recordNav(a.overviewPlace(), navGo)
}

func (a *applier) visitCard() {
	card := a.s.InFront()
	if card == "" || card == CallerConcierge {
		return
	}
	_, _, t := a.s.tabOfPane(card)
	if t == nil {
		return
	}
	if r := a.s.Recent; len(r) > 0 && r[0].TabID == t.ID && !PlaceByContent(r[0].Kind) {
		return
	}
	a.visitRecent(t.ID)
}

type navHow uint8

const (
	navGo navHow = iota
	navBrowse
	navJumped
)

func (a *applier) recordNav(place NavPlace, how navHow) {
	if a.navMoving {
		return
	}
	if a.navLanding && a.s.Overview.Open && place.Overview == nil && place.WorktreeID != TerminalHome {
		return
	}
	n := &a.s.Nav
	cur, ok := n.Current()
	if !ok {
		n.Places, n.Cursor = []NavPlace{place}, 0
		return
	}
	switch {
	case how == navJumped && cur.samePlace(place) && cur.Line == place.Line && cur.Anchor == place.Anchor:
		return
	case how == navJumped:
	case cur.samePlace(place):
		a.refreshNav(n.Cursor, place)
		return
	case how == navBrowse:
		n.Places[n.Cursor] = place
		return
	case n.Cursor+1 < len(n.Places) && n.Places[n.Cursor+1].samePlace(place):
		n.Cursor++
		a.refreshNav(n.Cursor, place)
		return
	}
	n.Places = append(n.Places[:n.Cursor+1], place)
	n.Cursor = len(n.Places) - 1
	a.trimNav()
}

func (a *applier) refreshNav(i int, place NavPlace) {
	e := &a.s.Nav.Places[i]
	e.RecentTab, e.PRTab, e.View = place.RecentTab, place.PRTab, place.View
	e.EditorViewState = place.EditorViewState
}

func (a *applier) atPlaceOf(tabID ID) bool {
	cur, ok := a.s.Nav.Current()
	if !ok {
		return false
	}
	here, ok := a.navPlace(tabID)
	return ok && cur.samePlace(here)
}

func (a *applier) landSelection(spaceID, worktreeID, tabID ID) {
	a.navLanding = true
	a.setSelection(spaceID, worktreeID, tabID)
	a.navLanding = false
	a.s.Nav.Quiet++
}

func (a *applier) notePRTab(wt *Worktree) {
	n := &a.s.Nav
	if cur, ok := n.Current(); ok && cur.WorktreeID == wt.ID {
		n.Places[n.Cursor].PRTab = wt.PR.Tab
	}
}

func (a *applier) trimNav() {
	n := &a.s.Nav
	if len(n.Places) <= MaxNavPlaces {
		return
	}
	drop := len(n.Places) - MaxNavPlaces
	n.Places = slices.Delete(n.Places, 0, drop)
	n.Cursor = max(n.Cursor-drop, 0)
}

func (a *applier) forgetNav(match func(NavPlace) bool) {
	n := &a.s.Nav
	kept := n.Places[:0]
	cursor := 0
	for i, p := range n.Places {
		if match(p) {
			continue
		}
		if i <= n.Cursor {
			cursor = len(kept)
		}
		kept = append(kept, p)
	}
	n.Places, n.Cursor = kept, cursor
	if len(n.Places) == 0 {
		n.Cursor = 0
	}
	a.mergeNav()
}

func (a *applier) mergeNav() {
	n := &a.s.Nav
	if len(n.Places) < 2 {
		return
	}
	kept := n.Places[:1]
	cursor := 0
	for i := 1; i < len(n.Places); i++ {
		p := n.Places[i]
		if !kept[len(kept)-1].samePlace(p) {
			kept = append(kept, p)
		} else if i == n.Cursor {
			kept[len(kept)-1] = p
		}
		if i == n.Cursor {
			cursor = len(kept) - 1
		}
	}
	n.Places, n.Cursor = kept, cursor
}

func (a *applier) navTarget(dir int) (int, bool) {
	return a.s.navTargetFrom(a.s.Nav.Cursor, dir)
}

func (s *State) navTargetFrom(from, dir int) (int, bool) {
	n := s.Nav
	for i := from + dir; i >= 0 && i < len(n.Places); i += dir {
		if s.Reachable(n.Places[i]) {
			return i, true
		}
	}
	return 0, false
}

func (s *State) NavSteps(i int) (int, bool) {
	n := s.Nav
	if i < 0 || i >= len(n.Places) || !s.Reachable(n.Places[i]) {
		return 0, false
	}
	dir := 1
	if i < n.Cursor {
		dir = -1
	}
	steps := 0
	for at := n.Cursor; at != i; {
		next, ok := s.navTargetFrom(at, dir)
		if !ok {
			return 0, false
		}
		at, steps = next, steps+dir
	}
	return steps, true
}

func (s *State) Reachable(p NavPlace) bool {
	if o := p.Overview; o != nil {
		if o.Card == "" || o.Card == CallerConcierge || s.pane(o.Card) != nil {
			return true
		}
		_, _, ok := s.closedCard(o.Card)
		return ok
	}
	if p.WorktreeID == TerminalHome {
		return placeOf(p.Kind).opens(s, nil, p.RecentTab)
	}
	_, wt := s.worktree(p.WorktreeID)
	return wt != nil && !wt.Removing && placeOf(p.Kind).opens(s, wt, p.RecentTab)
}

func (s *State) NavNext(dir int) (NavPlace, bool) {
	a := &applier{s: s}
	i, ok := a.navTarget(dir)
	if !ok {
		return NavPlace{}, false
	}
	return s.Nav.Places[i], true
}

func (s *State) CanNavigate(dir int) bool {
	a := &applier{s: s}
	_, ok := a.navTarget(dir)
	return ok
}

func (a *applier) navMoveSteps(delta int) error {
	dir, n := 1, delta
	if n < 0 {
		dir, n = -1, -n
	}
	at, found := a.s.Nav.Cursor, false
	for range n {
		next, ok := a.s.navTargetFrom(at, dir)
		if !ok {
			break
		}
		at, found = next, true
	}
	if !found {
		return nil
	}
	return a.navMoveTo(at, dir)
}

func (a *applier) navMove(dir int) error {
	i, ok := a.navTarget(dir)
	if !ok {
		return nil
	}
	return a.navMoveTo(i, dir)
}

func (a *applier) navMoveTo(i, dir int) error {
	place := a.s.Nav.Places[i]
	a.navMoving = true
	defer func() { a.navMoving = false }()
	if err := a.navOpen(place); err != nil {
		a.s.Nav.Places = slices.Delete(a.s.Nav.Places, i, i+1)
		if i <= a.s.Nav.Cursor && a.s.Nav.Cursor > 0 {
			a.s.Nav.Cursor--
		}
		a.mergeNav()
		a.navMoving = false
		return a.navMove(dir)
	}
	a.s.Nav.Cursor = i
	a.s.Nav.Quiet++
	a.emit(NavMoved{Place: place})
	return nil
}

func (a *applier) navOpen(p NavPlace) error {
	if p.Overview != nil {
		return a.navOpenOverview(*p.Overview)
	}
	if p.WorktreeID == TerminalHome {
		return placeOf(p.Kind).open(a, nil, nil, p)
	}
	sp, wt := a.s.worktree(p.WorktreeID)
	if wt == nil {
		return NotFoundError{"worktree", p.WorktreeID}
	}
	if o := &a.s.Overview; o.Open {
		o.Open = false
		a.emit(OverviewChanged{})
	}
	if a.wentOn(p) {
		a.setSelection(sp.ID, wt.ID, wt.ActiveTabID)
		return nil
	}
	k := placeOf(p.Kind)
	if err := k.open(a, sp, wt, p); err != nil {
		return err
	}
	if len(k.views()) > 0 {
		if _, _, t := a.s.tab(wt.ActiveTabID); t != nil && t.Kind() == p.Kind {
			t.only().View = p.View
		}
	}
	if p.PRTab != TabAuto && wt.PR.Tab != p.PRTab {
		wt.PR.Tab = p.PRTab
		a.emit(PRChanged{wt.ID})
	}
	return nil
}

func (a *applier) wentOn(p NavPlace) bool {
	if _, _, t := a.s.tab(p.TabID); t != nil || PlaceByContent(p.Kind) {
		return false
	}
	i := a.s.recentIndex(p.TabID)
	return i >= 0 && a.s.Recent[i].WentOnIn != ""
}

func (a *applier) navOpenOverview(p NavOverview) error {
	o := &a.s.Overview
	if p.Card != "" && !a.s.inFront(p.Card) {
		card, err := a.reopenCard(p.Card)
		if err != nil {
			return err
		}
		p.Card = card
	}
	if !o.Open {
		o.Open = true
		a.emit(OverviewChanged{})
	}
	if p.Card == "" {
		if o.Deck.Up {
			o.Deck.Up = false
			a.emit(DeckChanged{})
		}
		return nil
	}
	a.deckTo(p.Card)
	a.s.Overview.File = p.File
	a.emit(DeckChanged{})
	return nil
}

func (s *State) closedCard(pane ID) (RecentTab, int, bool) {
	for _, r := range s.Recent {
		if !r.Closed || r.WentOnIn != "" {
			continue
		}
		at := slices.Index(r.paneIDs(), pane)
		if at < 0 {
			continue
		}
		if _, wt := s.worktree(r.WorktreeID); wt == nil || wt.Removing {
			continue
		}
		return r, at, true
	}
	return RecentTab{}, 0, false
}

func (a *applier) reopenCard(old ID) (ID, error) {
	entry, at, ok := a.s.closedCard(old)
	if !ok {
		return "", NotFoundError{"pane", old}
	}
	h, ok := a.s.homeByID(entry.WorktreeID)
	if !ok {
		return "", NotFoundError{"worktree", entry.WorktreeID}
	}
	if err := placeOf(entry.Kind).open(a, h.Space, h.Worktree, NavPlace{RecentTab: entry}); err != nil {
		return "", err
	}
	pane := old
	if a.s.pane(old) == nil {
		_, t := a.s.tabHome(entry.TabID)
		if t == nil && entry.FromTabID != "" {
			_, t = a.s.tabHome(entry.FromTabID)
		}
		if t == nil {
			return "", NotFoundError{"tab", entry.TabID}
		}
		if entry.Split != nil && at < len(t.Panes) {
			pane = t.Panes[at].ID
		} else {
			active, _ := t.ActivePane()
			pane = active.ID
		}
	}
	for i := range a.s.Nav.Places {
		if o := a.s.Nav.Places[i].Overview; o != nil && o.Card == old {
			o.Card, o.Title = pane, ""
		}
	}
	return pane, nil
}

func (a *applier) placeOnScreen() (NavPlace, bool) {
	if a.s.Overview.Open {
		return a.overviewPlace(), true
	}
	_, wt := a.s.worktree(a.s.ActiveWorktreeID)
	if wt == nil {
		return NavPlace{}, false
	}
	return a.navPlace(wt.ActiveTabID)
}

func (a *applier) overviewPlace() NavPlace {
	card := a.s.InFront()
	file := ""
	if card != "" {
		file = a.s.Overview.File
	}
	return NavPlace{Overview: &NavOverview{Card: card, File: file}}
}

func (a *applier) resumeNav() {
	a.forgetNav(func(p NavPlace) bool {
		if o := p.Overview; o != nil {
			return !a.s.Reachable(p)
		}
		_, ok := a.s.homeByID(p.WorktreeID)
		return !ok
	})
	if len(a.s.Nav.Places) == 0 {
		a.s.Nav.Cursor = 0
		return
	}
	here, ok := a.placeOnScreen()
	if !ok {
		a.s.Nav.Cursor = min(a.s.Nav.Cursor, len(a.s.Nav.Places)-1)
		return
	}
	if cur, ok := a.s.Nav.Current(); ok && cur.samePlace(here) {
		return
	}
	for i := len(a.s.Nav.Places) - 1; i >= 0; i-- {
		if a.s.Nav.Places[i].samePlace(here) {
			a.s.Nav.Cursor = i
			return
		}
	}
	a.s.Nav.Places = append(a.s.Nav.Places, here)
	a.s.Nav.Cursor = len(a.s.Nav.Places) - 1
	a.trimNav()
}
