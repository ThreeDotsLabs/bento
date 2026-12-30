package core

import (
	"cmp"
	"slices"
	"time"
)

type ShipAsk struct {
	AgentID ID        `json:"agentId"`
	Name    string    `json:"name"`
	Item    ID        `json:"item,omitempty"`
	At      time.Time `json:"at"`
	Typed   time.Time `json:"typed,omitzero"`
	Began   bool      `json:"began,omitempty"`
	EndedAt time.Time `json:"endedAt,omitzero"`
	Lost    bool      `json:"lost,omitempty"`
	GoesOn  bool      `json:"goesOn,omitempty"`
	Staged  bool      `json:"staged,omitempty"`
}

func (a ShipAsk) OutSince() time.Time {
	if a.Typed.IsZero() {
		return a.At
	}
	return a.Typed
}

type ShipAskState string

const (
	ShipAskWaits    ShipAskState = "waits"
	ShipAskHeld     ShipAskState = "held"
	ShipAskOut      ShipAskState = "out"
	ShipAskNeedsYou ShipAskState = "needs-you"
	ShipAskNoCard   ShipAskState = "no-card"
	ShipAskCut      ShipAskState = "cut"
	ShipAskExited   ShipAskState = "exited"
	ShipAskClosed   ShipAskState = "closed"
)

func (s ShipAskState) Goes() bool { return s == ShipAskWaits || s == ShipAskOut }

func (s ShipAskState) Open() bool { return s.Goes() || s == ShipAskHeld || s == ShipAskNeedsYou }

func (s *State) ShipAskOf(wt ID) (ShipAsk, ShipAskState, bool) {
	ask, ok := s.ShipAsks[wt]
	if !ok {
		return ShipAsk{}, "", false
	}
	ag := s.agent(ask.AgentID)
	if ag == nil {
		return ask, ShipAskClosed, true
	}
	kept, _ := ag.kept()
	switch {
	case ask.Item != "" && (len(kept) > 0 || ag.Exited || ag.Refused != nil || ag.Status == Interrupted || ag.Status == Blocked || ag.Prompting):
		return ask, ShipAskHeld, true
	case ask.Item != "":
		return ask, ShipAskWaits, true
	case !ask.EndedAt.IsZero():
		return ask, ShipAskNoCard, true
	case ag.Exited:
		return ask, ShipAskExited, true
	case ag.Status == Interrupted:
		return ask, ShipAskCut, true
	case ag.Status == Blocked || ag.Prompting:
		return ask, ShipAskNeedsYou, true
	case ask.Began && !ag.InTurn():
		return ask, ShipAskNoCard, true
	}
	return ask, ShipAskOut, true
}

func (a *applier) shipAsked(wt ID, ag *Agent, item OutboxItem) {
	if a.s.ShipAsks == nil {
		a.s.ShipAsks = map[ID]ShipAsk{}
	}
	a.s.ShipAsks[wt] = ShipAsk{AgentID: ag.ID, Name: ag.Name, Item: item.ID, At: item.Created}
}

func (a *applier) editShipAsks(agent ID, edit func(ask *ShipAsk) (keep bool)) {
	for wt, ask := range a.s.ShipAsks {
		if ask.AgentID != agent {
			continue
		}
		if edit(&ask) {
			a.s.ShipAsks[wt] = ask
		} else {
			delete(a.s.ShipAsks, wt)
		}
	}
}

func (a *applier) shipAskTyped(ag *Agent, items []ID) {
	a.editShipAsks(ag.ID, func(ask *ShipAsk) bool {
		if slices.Contains(items, ask.Item) {
			ask.Item, ask.Typed, ask.Began = "", a.clock(), ag.InTurn()
		}
		return true
	})
}

func (a *applier) shipAskTakenOut(ag *Agent, item ID) {
	a.editShipAsks(ag.ID, func(ask *ShipAsk) bool { return item == "" || ask.Item != item })
}

func (a *applier) retextShipAsk(c RetextShipAsk) error {
	ag := a.s.agent(c.AgentID)
	if ag == nil {
		return NotFoundError{"agent", c.AgentID}
	}
	i := slices.IndexFunc(ag.Outbox, func(it OutboxItem) bool { return it.ID == c.ItemID && it.Ship })
	if i < 0 {
		return NotFoundError{"ask to ship", c.ItemID}
	}
	ag.Outbox = slices.Clone(ag.Outbox)
	if c.Text == "" {
		ag.Outbox = slices.Delete(ag.Outbox, i, i+1)
		a.shipAskTakenOut(ag, c.ItemID)
	} else {
		ag.Outbox[i].Text = c.Text
	}
	a.emit(OutboxChanged{ag.ID})
	return nil
}

type ShipAskReads struct {
	AgentID, ItemID ID
	On, Goes        bool
}

func (ShipAskReads) isCommand() {}

func (a *applier) shipAskReads(c ShipAskReads) error {
	ag := a.s.agent(c.AgentID)
	if ag == nil {
		return NotFoundError{"agent", c.AgentID}
	}
	i := slices.IndexFunc(ag.Outbox, func(it OutboxItem) bool { return it.ID == c.ItemID })
	if i < 0 || ag.Outbox[i].Reading == c.On && ag.Outbox[i].Goes == c.Goes {
		return nil
	}
	ag.Outbox = slices.Clone(ag.Outbox)
	ag.Outbox[i].Reading, ag.Outbox[i].Goes = c.On, c.Goes
	a.emit(PaneChanged{ag.PaneID})
	return nil
}

func (s *State) AskReads(ag *Agent) string {
	if !slices.ContainsFunc(ag.Outbox, func(it OutboxItem) bool { return it.Reading }) || !s.takesPrompt(ag) {
		return ""
	}
	place := ""
	if wt, ok := s.Worktree(ag.WorktreeID); ok {
		place = wt.WorkPlace()
	}
	return "bento has read " + cmp.Or(place, "the worktree")
}

func (a *applier) shipAskRefused(ag *Agent) {
	a.editShipAsks(ag.ID, func(*ShipAsk) bool { return false })
	if had := len(ag.Outbox); had > 0 {
		ag.Outbox = slices.DeleteFunc(slices.Clone(ag.Outbox), func(it OutboxItem) bool { return it.Ship })
		if len(ag.Outbox) != had {
			a.emit(OutboxChanged{ag.ID})
		}
	}
}

func (a *applier) shipAskFollows(ag *Agent, from, to Status) {
	a.editShipAsks(ag.ID, func(ask *ShipAsk) bool {
		ends := (to == Done || to == Idle) && (from == Working || from == Blocked)
		switch {
		case ask.Item != "":
		case ends && (!ask.EndedAt.IsZero() || a.shippedByHandSince(ag.WorktreeID, *ask)):
			return false
		case !ask.EndedAt.IsZero():
		case to == Working || to == Blocked:
			ask.Began, ask.GoesOn = true, false
		case ends:
			ask.EndedAt = a.clock()
		}
		return true
	})
}

func (a *applier) shipAskLost(ag *Agent) {
	a.editShipAsks(ag.ID, func(ask *ShipAsk) bool {
		switch {
		case ask.GoesOn || ask.Item != "" || !ask.EndedAt.IsZero() || ask.Began && ag.Status == Interrupted:
		default:
			ask.EndedAt, ask.Lost = a.clock(), true
		}
		return true
	})
}

func (a *applier) stopsForRestart(ag *Agent) {
	cut := ag.InTurn()
	a.setStatus(ag, Idle)
	a.taskTyped(ag, OfferedMissed)
	if !cut {
		return
	}
	a.editShipAsks(ag.ID, func(ask *ShipAsk) bool {
		if ask.Item == "" && ask.EndedAt.Equal(a.clock()) {
			ask.Lost = true
		}
		return true
	})
}

func (a *applier) shipAskGoesOn(ag *Agent) {
	a.editShipAsks(ag.ID, func(ask *ShipAsk) bool {
		if ask.Began && ask.EndedAt.Equal(a.clock()) {
			ask.Began, ask.EndedAt, ask.Lost, ask.Typed, ask.GoesOn = false, time.Time{}, false, a.clock(), true
		}
		return true
	})
}

func (a *applier) restartCutTurn(p *Pane, ag *Agent) {
	a.rewakeAgent(ag, a.s.paneKind(p.ID), RestartCutWakeWords)
	a.shipAskGoesOn(ag)
}

func (a *applier) shippedByHandSince(wt ID, ask ShipAsk) bool {
	return slices.ContainsFunc(a.s.Approvals, func(c ApprovalCard) bool {
		return c.ShipFor() == wt && IsShipCaller(c.Caller) && c.Created.After(ask.At)
	})
}

func (a *applier) shipAskStaged(wt, pane ID) {
	if ask, ok := a.s.ShipAsks[wt]; ok {
		if ag := a.s.agentByPane(pane); ag != nil && ag.ID == ask.AgentID {
			ask.Staged = true
			a.s.ShipAsks[wt] = ask
		}
	}
}

func (a *applier) settleShipAsks() {
	for wt, ask := range a.s.ShipAsks {
		if !ask.Staged {
			continue
		}
		ag := a.s.agent(ask.AgentID)
		if ag == nil || !ag.InTurn() || !slices.ContainsFunc(a.s.Approvals, func(c ApprovalCard) bool {
			return c.Caller == ag.PaneID && c.ShipFor() == wt && c.Open() && !c.Waiting && !c.Away
		}) {
			delete(a.s.ShipAsks, wt)
		}
	}
}

func (a *applier) shipAskMoves(from, to *Agent, waiting bool) {
	for wt, ask := range a.s.ShipAsks {
		if ask.AgentID != from.ID || waiting && ask.Item == "" {
			continue
		}
		delete(a.s.ShipAsks, wt)
		ask.AgentID, ask.Name = to.ID, to.Name
		if ask.Item == "" && !ask.Began && ask.EndedAt.IsZero() {
			ask.EndedAt, ask.Lost = a.clock(), true
		}
		a.s.ShipAsks[to.WorktreeID] = ask
		return
	}
}

func (a *applier) shipByHand(wt *Worktree) error {
	ask, state, ok := a.s.ShipAskOf(wt.ID)
	if !ok || state.Open() && ask.Item == "" {
		return nil
	}
	delete(a.s.ShipAsks, wt.ID)
	ag := a.s.agent(ask.AgentID)
	if ag == nil || ask.Item == "" {
		return nil
	}
	i := slices.IndexFunc(ag.Outbox, func(it OutboxItem) bool { return it.ID == ask.Item })
	if i < 0 {
		return nil
	}
	if ag.Outbox[i].Delivering {
		a.s.ShipAsks[wt.ID] = ask
		return nil
	}
	ag.Outbox = slices.Delete(slices.Clone(ag.Outbox), i, i+1)
	a.emit(OutboxChanged{ag.ID})
	return a.putNotice(Notice{Title: "Took back what " + ask.Name + " was asked", Body: ask.Name + " hadn't been told to ship" + Placed(" ", wt.WorkPlace()) + " yet. You ship it by hand.", Info: true},
		func(Notice) bool { return false })
}
