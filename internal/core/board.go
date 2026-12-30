package core

import (
	"fmt"
	"slices"
	"strings"
	"sync/atomic"
	"time"
	"unsafe"
)

type OverviewColumn struct {
	SpaceID ID   `json:"space"`
	Panes   []ID `json:"panes"`
	Tiles   []ID `json:"tiles,omitempty"`
}

type OverviewGrid struct {
	Shape  string `json:"shape"`
	Rows   []int  `json:"rows,omitempty"`
	Cols   []int  `json:"cols,omitempty"`
	Width  int    `json:"width,omitempty"`
	Height int    `json:"height,omitempty"`
}

func (g OverviewGrid) even() bool {
	return len(g.Rows) == 0 && len(g.Cols) == 0 && g.Width == 0 && g.Height == 0
}

const maxOverviewGrids = 24

func (o Overview) GridOf(shape string) (OverviewGrid, bool) {
	for _, g := range o.Grids {
		if g.Shape == shape {
			return g, true
		}
	}
	return OverviewGrid{}, false
}

func (s *State) BoardLive(p *Pane) bool { return boardLive(s, p, s.agentByPane(p.ID)) }

func boardLive(s *State, p *Pane, ag *Agent) bool {
	if p.JoinedFrom != "" {
		return false
	}
	if p.MovingFrom != "" && s.pane(p.MovingFrom) != nil {
		return false
	}
	if ag != nil {
		return works(ag) || s.TurnOf(ag).Kind != TurnNone
	}
	return !p.Running.None() || p.Ended.Mark()
}

type OverviewDigit struct {
	Digit  int       `json:"digit"`
	PaneID ID        `json:"pane"`
	Pinned bool      `json:"pinned,omitempty"`
	Moved  time.Time `json:"moved,omitzero"`
}

const (
	DigitMarked = time.Minute
	DigitDeaf   = time.Second
)

func (d OverviewDigit) Marked(now time.Time) bool {
	return !d.Moved.IsZero() && now.Sub(d.Moved) < DigitMarked
}

func (d OverviewDigit) Deaf(now time.Time) bool {
	return !d.Moved.IsZero() && now.Sub(d.Moved) < DigitDeaf
}

type OverviewBalloon struct {
	PaneID ID        `json:"pane"`
	Sent   string    `json:"sent,omitempty"`
	At     time.Time `json:"at,omitzero"`
}

const MaxPinnedBalloons = 2

const (
	MinOverviewZoom = 50
	MaxOverviewZoom = 200
)

func (o Overview) DigitOf(pane ID) (OverviewDigit, bool) {
	for _, d := range o.Digits {
		if d.PaneID == pane {
			return d, true
		}
	}
	return OverviewDigit{}, false
}

func (o Overview) PaneOfDigit(n int) (OverviewDigit, bool) {
	for _, d := range o.Digits {
		if d.Digit == n {
			return d, true
		}
	}
	return OverviewDigit{}, false
}

func (o *Overview) ColumnOf(space ID) *OverviewColumn {
	for i := range o.Columns {
		if o.Columns[i].SpaceID == space {
			return &o.Columns[i]
		}
	}
	return nil
}

func (o Overview) BalloonPinned(pane ID) bool {
	return slices.ContainsFunc(o.Balloons, func(b OverviewBalloon) bool { return b.PaneID == pane })
}

func (s *State) boardInSight() bool {
	return s.OverviewBoardOpen() && !s.WindowAway
}

func (s *State) boardWatched() bool {
	return s.Overview.Open && !s.WindowAway
}

type (
	MoveInOverview struct {
		PaneID ID
		Before ID
		Join   bool
	}
	PinDigit struct {
		PaneID ID
		Digit  int
	}
	RestoreDigits   struct{ Digits []OverviewDigit }
	SetOverviewGrid struct{ Grid OverviewGrid }
	SetOverviewSize struct {
		Percent int
		Fit     bool
	}
	SelectInOverview struct {
		PaneID  ID
		Settled bool
	}
	PinBalloon struct {
		PaneID ID
		Sent   string
		Off    bool
	}
)

func (MoveInOverview) isCommand()   {}
func (PinDigit) isCommand()         {}
func (RestoreDigits) isCommand()    {}
func (SetOverviewGrid) isCommand()  {}
func (SetOverviewSize) isCommand()  {}
func (SelectInOverview) isCommand() {}
func (PinBalloon) isCommand()       {}

func (a *applier) applyBoard(cmd Command) error {
	o := &a.s.Overview
	switch c := cmd.(type) {
	case MoveInOverview:
		sp, _, _ := a.s.tabOfPane(c.PaneID)
		if sp == nil {
			return NotFoundError{"pane", c.PaneID}
		}
		a.settleColumns()
		col := o.ColumnOf(sp.ID)
		if col == nil || c.Before != "" && !slices.Contains(col.Panes, c.Before) {
			return ValidationError{"a tile moves only within its space's column"}
		}
		panes := without(col.Panes, c.PaneID)
		at := len(panes)
		if c.Before != "" {
			at = slices.Index(panes, c.Before)
		}
		col.Panes = slices.Insert(panes, at, c.PaneID)
		o.Joined = without(o.Joined, c.PaneID)
		if c.Join && a.s.boardWatched() {
			o.Joined = append(slices.Clone(o.Joined), c.PaneID)
		}
		if slices.Contains(col.Tiles, c.PaneID) {
			tiles := without(col.Tiles, c.PaneID)
			at := len(tiles)
			if i := slices.Index(tiles, c.Before); i >= 0 {
				at = i
			}
			col.Tiles = slices.Insert(tiles, at, c.PaneID)
		}
	case PinDigit:
		if c.Digit < 0 || c.Digit > 9 {
			return ValidationError{fmt.Sprintf("there is no digit %d", c.Digit)}
		}
		if a.s.pane(c.PaneID) == nil {
			return NotFoundError{"pane", c.PaneID}
		}
		digits := slices.DeleteFunc(slices.Clone(o.Digits), func(d OverviewDigit) bool {
			return d.PaneID == c.PaneID || c.Digit != 0 && d.Digit == c.Digit
		})
		if c.Digit != 0 {
			digits = append(digits, OverviewDigit{Digit: c.Digit, PaneID: c.PaneID, Pinned: true})
		}
		o.Digits = digits
	case RestoreDigits:
		var digits []OverviewDigit
		for _, d := range c.Digits {
			if d.Digit < 1 || d.Digit > 9 || a.s.pane(d.PaneID) == nil {
				continue
			}
			if slices.ContainsFunc(digits, func(x OverviewDigit) bool { return x.Digit == d.Digit || x.PaneID == d.PaneID }) {
				continue
			}
			digits = append(digits, d)
		}
		o.Digits = digits
	case SetOverviewGrid:
		g := c.Grid
		if g.Shape == "" {
			return ValidationError{"a grid's split needs its shape"}
		}
		for _, list := range [][]int{g.Rows, g.Cols} {
			if slices.ContainsFunc(list, func(w int) bool { return w <= 0 }) {
				return ValidationError{"every row and column of a grid has a size"}
			}
		}
		if g.Width < 0 || g.Width > 1000 || g.Height < 0 || g.Height > 1000 {
			return ValidationError{"the tiles' edges stay within the board"}
		}
		grids := slices.DeleteFunc(slices.Clone(o.Grids), func(x OverviewGrid) bool { return x.Shape == g.Shape })
		if !g.even() {
			g.Rows, g.Cols = slices.Clone(g.Rows), slices.Clone(g.Cols)
			grids = append(grids, g)
		}
		if len(grids) > maxOverviewGrids {
			grids = grids[len(grids)-maxOverviewGrids:]
		}
		o.Grids = grids
	case SetOverviewSize:
		if c.Percent != 0 {
			c.Percent = min(max(c.Percent, MinOverviewZoom), MaxOverviewZoom)
		}
		if c.Percent == 100 {
			c.Percent = 0
		}
		o.Zoom, o.Fit, o.Grids = c.Percent, c.Fit, nil
	case SelectInOverview:
		if c.PaneID != "" && a.s.pane(c.PaneID) == nil {
			return NotFoundError{"pane", c.PaneID}
		}
		if o.Folded != "" && c.PaneID != "" && c.PaneID != o.Folded && !c.Settled {
			o.Folded = ""
		}
		if o.Selected == c.PaneID {
			return nil
		}
		o.Selected = c.PaneID
	case PinBalloon:
		pinned := o.BalloonPinned(c.PaneID)
		switch {
		case c.Off:
			o.Balloons = slices.DeleteFunc(slices.Clone(o.Balloons), func(b OverviewBalloon) bool { return b.PaneID == c.PaneID })
		case pinned:
			return nil
		case a.s.pane(c.PaneID) == nil:
			return NotFoundError{"pane", c.PaneID}
		case len(o.Balloons) >= MaxPinnedBalloons:
			return ValidationError{"two balloons are pinned already: unpin one to pin this one"}
		default:
			o.Balloons = append(slices.Clone(o.Balloons), OverviewBalloon{PaneID: c.PaneID, Sent: c.Sent, At: a.now})
		}
	default:
		return ErrUnknownCommand
	}
	a.emit(OverviewChanged{})
	return nil
}

func (a *applier) settleBoard() {
	if a.boardStill {
		boardSkips.Add(1)
		return
	}
	boardSettles.Add(1)
	a.s.boardOwed = false
	a.board = newBoardIndex(a.s)
	defer func() { a.board = nil }()
	a.settleColumns()
	a.settleTiles()
	a.settleDigits()
	o := &a.s.Overview
	if len(o.Balloons) > 0 {
		front := a.s.InFront()
		back := func(b OverviewBalloon) bool {
			ag := a.agentByPane(b.PaneID)
			return a.pane(b.PaneID) == nil || b.PaneID == front || ag != nil && a.s.TurnOf(ag).Kind != TurnNone
		}
		if slices.ContainsFunc(o.Balloons, back) {
			o.Balloons = slices.DeleteFunc(slices.Clone(o.Balloons), back)
		}
	}
	if o.Selected != "" && a.pane(o.Selected) == nil {
		o.Selected = ""
	}
}

type boardIndex struct {
	panes  []*Pane
	agents []*Agent
}

func newBoardIndex(s *State) *boardIndex {
	n := 0
	for i := range s.Spaces {
		for j := range s.Spaces[i].Worktrees {
			for k := range s.Spaces[i].Worktrees[j].Tabs {
				n += len(s.Spaces[i].Worktrees[j].Tabs[k].Panes)
			}
		}
	}
	ix := &boardIndex{panes: make([]*Pane, 0, n), agents: make([]*Agent, 0, len(s.Agents))}
	for i := range s.Spaces {
		for j := range s.Spaces[i].Worktrees {
			for k := range s.Spaces[i].Worktrees[j].Tabs {
				panes := s.Spaces[i].Worktrees[j].Tabs[k].Panes
				for l := range panes {
					ix.panes = append(ix.panes, &panes[l])
				}
			}
		}
	}
	for i := range s.Agents {
		ix.agents = append(ix.agents, &s.Agents[i])
	}
	slices.SortStableFunc(ix.panes, func(x, y *Pane) int { return strings.Compare(string(x.ID), string(y.ID)) })
	slices.SortStableFunc(ix.agents, func(x, y *Agent) int { return strings.Compare(string(x.PaneID), string(y.PaneID)) })
	return ix
}

func (ix *boardIndex) pane(id ID) *Pane {
	i, ok := slices.BinarySearchFunc(ix.panes, id, func(p *Pane, id ID) int { return strings.Compare(string(p.ID), string(id)) })
	if !ok {
		return nil
	}
	return ix.panes[i]
}

func (ix *boardIndex) agentByPane(id ID) *Agent {
	i, ok := slices.BinarySearchFunc(ix.agents, id, func(ag *Agent, id ID) int { return strings.Compare(string(ag.PaneID), string(id)) })
	if !ok {
		return nil
	}
	return ix.agents[i]
}

func (a *applier) pane(id ID) *Pane {
	if a.board != nil {
		return a.board.pane(id)
	}
	return a.s.pane(id)
}

func (a *applier) agentByPane(paneID ID) *Agent {
	if a.board != nil {
		return a.board.agentByPane(paneID)
	}
	return a.s.agentByPane(paneID)
}

func boardPane(p *Pane) bool { return p.Kind == PaneAgent || p.Kind == PaneShell }

func (a *applier) settleColumns() {
	o := &a.s.Overview
	closing := !a.s.boardInSight()
	stale := false
	for i := range a.s.Spaces {
		sp := &a.s.Spaces[i]
		col := o.ColumnOf(sp.ID)
		for j := range sp.Worktrees {
			for k := range sp.Worktrees[j].Tabs {
				for l := range sp.Worktrees[j].Tabs[k].Panes {
					p := &sp.Worktrees[j].Tabs[k].Panes[l]
					if boardPane(p) && (col == nil || !slices.Contains(col.Panes, p.ID)) {
						stale = true
					}
				}
			}
		}
		if col != nil && closing && slices.ContainsFunc(col.Panes, func(id ID) bool { return a.pane(id) == nil }) {
			stale = true
		}
	}
	for _, col := range o.Columns {
		if a.s.space(col.SpaceID) == nil {
			stale = true
		}
	}
	if !stale {
		return
	}
	var cols []OverviewColumn
	for i := range a.s.Spaces {
		sp := &a.s.Spaces[i]
		var panes []ID
		if old := o.ColumnOf(sp.ID); old != nil {
			for _, id := range old.Panes {
				if !closing || a.pane(id) != nil {
					panes = append(panes, id)
				}
			}
		}
		for j := range sp.Worktrees {
			for k := range sp.Worktrees[j].Tabs {
				for l := range sp.Worktrees[j].Tabs[k].Panes {
					if p := &sp.Worktrees[j].Tabs[k].Panes[l]; boardPane(p) && !slices.Contains(panes, p.ID) {
						panes = append(panes, p.ID)
					}
				}
			}
		}
		if len(panes) > 0 {
			col := OverviewColumn{SpaceID: sp.ID, Panes: panes}
			if old := o.ColumnOf(sp.ID); old != nil {
				col.Tiles = old.Tiles
			}
			cols = append(cols, col)
		}
	}
	o.Columns = cols
}

func (a *applier) settleTiles() {
	o := &a.s.Overview
	watched := a.s.boardWatched()
	var cols []OverviewColumn
	for i := range o.Columns {
		col := &o.Columns[i]
		if a.tilesHold(col, watched) {
			continue
		}
		if cols == nil {
			cols = slices.Clone(o.Columns)
		}
		cols[i].Tiles = a.tilesOf(col, watched)
		if !watched {
			continue
		}
		for _, id := range cols[i].Tiles {
			if !slices.Contains(col.Tiles, id) && !slices.Contains(o.Joined, id) {
				o.Joined = append(slices.Clone(o.Joined), id)
			}
		}
	}
	if cols != nil {
		o.Columns = cols
	}
	if len(o.Joined) == 0 {
		return
	}
	tile := func(id ID) bool {
		return slices.ContainsFunc(o.Columns, func(c OverviewColumn) bool { return slices.Contains(c.Tiles, id) })
	}
	if !watched {
		o.Joined = nil
	} else if slices.ContainsFunc(o.Joined, func(id ID) bool { return !tile(id) }) {
		o.Joined = slices.DeleteFunc(slices.Clone(o.Joined), func(id ID) bool { return !tile(id) })
	}
}

func (a *applier) liveIn(id ID) bool {
	p := a.pane(id)
	return p != nil && boardLive(a.s, p, a.agentByPane(p.ID))
}

func (a *applier) keepsTile(col *OverviewColumn, id ID, watched bool) bool {
	if !slices.Contains(col.Panes, id) {
		return false
	}
	if a.pane(id) == nil {
		return true
	}
	return watched || a.liveIn(id)
}

func (a *applier) tilesHold(col *OverviewColumn, watched bool) bool {
	if !watched {
		n := 0
		for _, id := range col.Panes {
			if !a.liveIn(id) {
				continue
			}
			if n >= len(col.Tiles) || col.Tiles[n] != id {
				return false
			}
			n++
		}
		return n == len(col.Tiles)
	}
	for _, id := range col.Tiles {
		if !a.keepsTile(col, id, watched) {
			return false
		}
	}
	for _, id := range col.Panes {
		if !slices.Contains(col.Tiles, id) && a.liveIn(id) {
			return false
		}
	}
	return true
}

func (a *applier) tilesOf(col *OverviewColumn, watched bool) []ID {
	var tiles []ID
	if watched {
		for _, id := range col.Tiles {
			if a.keepsTile(col, id, watched) {
				tiles = append(tiles, id)
			}
		}
	}
	for _, id := range col.Panes {
		if !slices.Contains(tiles, id) && a.liveIn(id) {
			tiles = append(tiles, id)
		}
	}
	return tiles
}

func (a *applier) settleDigits() {
	o := &a.s.Overview
	if slices.ContainsFunc(o.Digits, func(d OverviewDigit) bool { return a.pane(d.PaneID) == nil }) {
		o.Digits = slices.DeleteFunc(slices.Clone(o.Digits), func(d OverviewDigit) bool { return a.pane(d.PaneID) == nil })
	}
	for {
		ag := a.newestWorkingWithoutDigit(true)
		if ag == nil {
			return
		}
		if n := a.freeDigit(); n > 0 {
			o.Digits = append(slices.Clone(o.Digits), OverviewDigit{Digit: n, PaneID: ag.PaneID})
			continue
		}
		if a.s.boardInSight() {
			return
		}
		at := a.longestResting()
		if at < 0 {
			return
		}
		newest := a.newestWorkingWithoutDigit(false)
		digits := slices.Clone(o.Digits)
		digits[at].PaneID, digits[at].Moved = newest.PaneID, a.now
		o.Digits = digits
	}
}

func works(ag *Agent) bool { return ag.Status == Working || ag.Status == Blocked }

func (a *applier) newestWorkingWithoutDigit(oldest bool) *Agent {
	var pick *Agent
	for i := range a.s.Agents {
		ag := &a.s.Agents[i]
		if !works(ag) || a.pane(ag.PaneID) == nil {
			continue
		}
		if _, ok := a.s.Overview.DigitOf(ag.PaneID); ok {
			continue
		}
		if pick == nil || oldest && ag.TurnAt.Before(pick.TurnAt) || !oldest && ag.TurnAt.After(pick.TurnAt) {
			pick = ag
		}
	}
	return pick
}

func (a *applier) freeDigit() int {
	for n := 1; n <= 9; n++ {
		if _, ok := a.s.Overview.PaneOfDigit(n); !ok {
			return n
		}
	}
	return 0
}

func (a *applier) longestResting() int {
	at := -1
	var since time.Time
	for i, d := range a.s.Overview.Digits {
		if d.Pinned {
			continue
		}
		ag := a.agentByPane(d.PaneID)
		if ag == nil || works(ag) || a.s.TurnOf(ag).Kind != TurnNone {
			continue
		}
		if at < 0 || ag.OrderAt().Before(since) {
			at, since = i, ag.OrderAt()
		}
	}
	return at
}

var boardSkips, boardSettles atomic.Int64

var boardAlwaysSettles bool

type boardKey struct {
	found, works, live bool
	status             Status
	turn               TurnKind
	wait               WaitKind
}

func (a *applier) agentBoardKey(id ID) boardKey {
	ag := a.s.agent(id)
	if ag == nil {
		return boardKey{}
	}
	t := a.s.TurnOf(ag)
	k := boardKey{found: true, works: works(ag), status: ag.Status, turn: t.Kind, wait: t.For}
	if p := a.s.pane(ag.PaneID); p != nil {
		k.live = boardLive(a.s, p, ag)
	}
	return k
}

func boardAgentOf(cmd Command) (ID, bool) {
	switch c := cmd.(type) {
	case AgentHeard:
		return c.AgentID, true
	case AgentSetActivity:
		return c.AgentID, true
	case AgentSetWaiting:
		return c.AgentID, true
	case AgentSetStatus:
		return c.AgentID, true
	}
	return "", false
}

func (s *State) boardInputs() uint64 {
	h := uint64(14695981039346656037)
	mix := func(v uint64) { h = (h ^ v) * 1099511628211 }
	str := func(v string) {
		mix(uint64(len(v)))
		mix(uint64(uintptr(unsafe.Pointer(unsafe.StringData(v)))))
	}
	flag := func(b bool) {
		if b {
			mix(1)
		} else {
			mix(2)
		}
	}
	tm := func(t time.Time) { mix(uint64(t.UnixNano())) }
	o := &s.Overview
	flag(o.Open)
	flag(o.Deck.Up)
	flag(s.WindowAway)
	str(string(o.Deck.Front))
	str(string(o.Selected))
	mix(uint64(len(o.Columns)))
	mix(uint64(len(o.Digits)))
	mix(uint64(len(o.Balloons)))
	mix(uint64(len(o.Joined)))
	mix(uint64(len(s.Approvals)))
	for i := range s.Approvals {
		flag(s.Approvals[i].Waiting)
	}
	mix(uint64(len(s.MCP.Asks)))
	mix(uint64(len(s.MCP.Requests)))
	mix(uint64(len(s.MCP.GitHubReads)))
	mix(uint64(len(s.PRWaits)))
	mix(uint64(len(s.Spaces)))
	for i := range s.Spaces {
		sp := &s.Spaces[i]
		str(string(sp.ID))
		for j := range sp.Worktrees {
			for k := range sp.Worktrees[j].Tabs {
				panes := sp.Worktrees[j].Tabs[k].Panes
				mix(uint64(len(panes)))
				for l := range panes {
					p := &panes[l]
					str(string(p.ID))
					str(string(p.Kind))
					str(string(p.JoinedFrom))
					flag(p.Running.None())
					flag(p.Ended.Mark())
				}
			}
		}
	}
	mix(uint64(len(s.Agents)))
	for i := range s.Agents {
		ag := &s.Agents[i]
		str(string(ag.PaneID))
		mix(uint64(ag.Status))
		str(ag.Verdict)
		mix(uint64(ag.Waiting.Kind))
		tm(ag.TurnAt)
		tm(ag.ResultAt)
		tm(ag.DoneAt)
		flag(ag.TurnStopped)
		flag(ag.Prompting)
		flag(ag.StartHeld)
		flag(ag.Asleep)
		flag(ag.Hold != nil)
	}
	return h
}
