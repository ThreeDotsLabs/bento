package core

import (
	"slices"
	"time"
)

const VerdictDone = "done"

type TurnWork struct {
	Files     []string       `json:"files,omitempty"`
	More      int            `json:"more,omitempty"`
	Commits   int            `json:"commits,omitempty"`
	Pushed    int            `json:"pushed,omitempty"`
	Head      string         `json:"head,omitempty"`
	Committed *TurnCommitted `json:"committed,omitempty"`
}

type TurnCommitted struct {
	Files   int    `json:"files"`
	OID     string `json:"oid"`
	Short   string `json:"short"`
	Subject string `json:"subject"`
}

const MaxTurnFiles = 200

func (w TurnWork) count() int { return len(w.Files) + w.More }

func (w TurnWork) and(turn TurnWork) TurnWork {
	files := slices.Concat(w.Files, turn.Files)
	slices.Sort(files)
	files = slices.Compact(files)
	w.Files, w.More, w.Commits, w.Pushed = files, w.More+turn.More, w.Commits+turn.Commits, w.Pushed+turn.Pushed
	if n := len(files); n > MaxTurnFiles {
		w.Files, w.More = slices.Clone(files[:MaxTurnFiles]), w.More+n-MaxTurnFiles
	}
	if turn.Head != "" {
		w.Head = turn.Head
	}
	w.Committed = turn.Committed
	return w
}

func (w TurnWork) left(paths []string) TurnWork {
	left := make([]string, 0, len(w.Files))
	for _, p := range w.Files {
		if slices.Contains(paths, p) {
			left = append(left, p)
		}
	}
	w.Files, w.More = left, min(w.More, max(len(paths)-len(left), 0))
	if len(left) == 0 {
		w.More = 0
	}
	return w
}

func (ag Agent) ToCommit(files int, out []string) int {
	if ag.TurnWork == nil {
		return files
	}
	return ag.TurnWork.toCommit(files, out)
}

func (w TurnWork) toCommit(files int, out []string) int {
	return min(w.count()-len(w.among(out)), files)
}

func (w TurnWork) among(paths []string) (of []string) {
	for _, p := range paths {
		if slices.Contains(w.Files, p) {
			of = append(of, p)
		}
	}
	return of
}

func (w TurnWork) orNil() *TurnWork {
	if w.count() == 0 && w.Commits == 0 && w.Pushed == 0 && w.Committed == nil {
		return nil
	}
	return &w
}

type WorkLeft struct {
	Files, Commits, NoPR int
	Out                  []string
	PRUnread             bool
}

func (w WorkLeft) nothing() bool { return w.Files <= 0 && w.Commits <= 0 && w.NoPR <= 0 }

type TurnBar struct {
	WorkLeft
	Yours, Running bool
	Asked          ShipAskState
	Leads          bool
	Fact           bool
	Committed      *TurnCommitted
}

func (b TurnBar) Acts() bool { return b.Yours || !b.Asked.Open() }

func (b TurnBar) Offers() bool { return !b.Fact && !b.Yours && !b.Asked.Open() }

func (s *State) TurnBarOf(ag Agent, left WorkLeft) (TurnBar, bool) {
	if ag.WorktreeID == "" || s.ownCardStands(ag) {
		return TurnBar{}, false
	}
	bar := TurnBar{}
	if ask, state, ok := s.ShipAskOf(ag.WorktreeID); ok && ask.AgentID == ag.ID {
		bar.Asked = state
	}
	card, ships := s.ShipCardOf(ag.WorktreeID)
	bar.Yours = ships && IsShipCaller(card.Caller)
	bar.Running = bar.Yours && card.Running()
	if bar.Asked.Open() {
		return bar, true
	}
	if bar.Asked == ShipAskExited || bar.Asked == ShipAskCut {
		if bar.Yours {
			return bar, true
		}
		if ships || left.nothing() {
			return TurnBar{}, false
		}
		bar.WorkLeft = left
		return bar, true
	}
	if ag.TurnBarAt.IsZero() || ag.Status != Done && ag.Status != Idle || ag.TurnEndFailed && !ag.TurnEndRefused {
		return TurnBar{}, false
	}
	bar.Leads = ag.Verdict == VerdictDone && !ag.TurnEndFailed
	if ag.TurnWork == nil {
		return TurnBar{}, false
	}
	if bar.Yours {
		return bar, true
	}
	if ships {
		return TurnBar{}, false
	}
	w := ag.TurnWork
	left = WorkLeft{Files: w.toCommit(left.Files, left.Out), Out: w.among(left.Out), Commits: min(w.Commits, left.Commits), NoPR: min(w.Commits+w.Pushed, left.NoPR), PRUnread: left.PRUnread}
	if left.nothing() {
		if w.Committed == nil && len(left.Out) == 0 {
			return TurnBar{}, false
		}
		return TurnBar{WorkLeft: WorkLeft{Out: left.Out}, Fact: true, Committed: w.Committed}, true
	}
	bar.WorkLeft = left
	return bar, true
}

func (s *State) ownCardStands(ag Agent) bool {
	for i := range s.Approvals {
		c := &s.Approvals[i]
		if c.Caller != ag.PaneID || s.cardPreparing(c, &ag) {
			continue
		}
		if c.Open() || c.Running() || c.State == CardRevising || c.State == CardInterrupted ||
			!ag.TurnBarAt.IsZero() && !c.Created.Before(ag.TurnBarAt) {
			return true
		}
	}
	return false
}

type SetTurnWork struct {
	AgentID ID
	Work    TurnWork
}

type TurnFilesLeft struct {
	WorktreeID ID
	Paths      []string
	Head       string
	Since      map[string]int
}

type TurnCommitsLeft struct {
	WorktreeID ID
	Head       string
	Unpushed   int
	OnOrigin   int
}

type CloseTurnBar struct{ AgentID ID }

func (SetTurnWork) isCommand()     {}
func (TurnFilesLeft) isCommand()   {}
func (TurnCommitsLeft) isCommand() {}
func (CloseTurnBar) isCommand()    {}

func (a *applier) setTurnWork(c SetTurnWork) error {
	ag := a.s.agent(c.AgentID)
	if ag == nil {
		return NotFoundError{"agent", c.AgentID}
	}
	if ag.TurnBarShut {
		return nil
	}
	var had TurnWork
	if ag.TurnWork != nil {
		had = *ag.TurnWork
	}
	ag.TurnWork = had.and(c.Work).orNil()
	a.emit(PaneChanged{ag.PaneID})
	return nil
}

func (a *applier) turnFilesLeft(c TurnFilesLeft) error {
	for i := range a.s.Agents {
		ag := &a.s.Agents[i]
		if ag.WorktreeID != c.WorktreeID || ag.TurnWork == nil {
			continue
		}
		had := *ag.TurnWork
		w := had.left(c.Paths)
		if !ag.InTurn() && c.Head != "" && had.Head != "" {
			if w.count() < had.count() {
				w.Commits += c.Since[had.Head]
			}
			w.Head = c.Head
		}
		a.keepTurnWork(ag, w)
	}
	return nil
}

func (a *applier) turnCommitsLeft(c TurnCommitsLeft) error {
	for i := range a.s.Agents {
		ag := &a.s.Agents[i]
		if ag.WorktreeID != c.WorktreeID || ag.TurnWork == nil || ag.TurnWork.Head != c.Head {
			continue
		}
		w := *ag.TurnWork
		mine := w.Commits + w.Pushed
		w.Commits = min(w.Commits, c.Unpushed)
		w.Pushed = min(mine-w.Commits, c.OnOrigin)
		a.keepTurnWork(ag, w)
	}
	return nil
}

func (a *applier) keepTurnWork(ag *Agent, w TurnWork) {
	if had := ag.TurnWork; w.count() == had.count() && w.Commits == had.Commits && w.Pushed == had.Pushed && w.Head == had.Head {
		return
	}
	ag.TurnWork = w.orNil()
	a.emit(PaneChanged{ag.PaneID})
}

func (a *applier) closeTurnBar(c CloseTurnBar) error {
	ag := a.s.agent(c.AgentID)
	if ag == nil {
		return NotFoundError{"agent", c.AgentID}
	}
	if ask, state, ok := a.s.ShipAskOf(ag.WorktreeID); ok && ask.AgentID == ag.ID && ask.Item == "" && state.Open() {
		if _, yours := a.s.ShipCardOf(ag.WorktreeID); !yours {
			delete(a.s.ShipAsks, ag.WorktreeID)
			a.emit(PaneChanged{ag.PaneID})
			return nil
		}
	}
	over := false
	if ask, state, ok := a.s.ShipAskOf(ag.WorktreeID); ok && ask.AgentID == ag.ID && (state == ShipAskExited || state == ShipAskCut || state == ShipAskNoCard) {
		delete(a.s.ShipAsks, ag.WorktreeID)
		over = true
	}
	if ag.TurnBarAt.IsZero() && !over {
		return nil
	}
	ag.TurnBarAt, ag.TurnBarShut, ag.TurnWork = time.Time{}, true, nil
	a.emit(PaneChanged{ag.PaneID})
	return nil
}

func (a *applier) turnBarFollows(ag *Agent, to Status) {
	switch to {
	case Working:
		ag.TurnBarAt, ag.TurnBarShut = time.Time{}, false
	case Done, Idle:
		if ag.InTurn() || ag.TurnBarAt.IsZero() && ag.TurnWork != nil {
			ag.TurnBarAt = a.now
		}
	}
}
