package core

import (
	"slices"
	"time"
)

type OverviewDeck struct {
	Front   ID         `json:"front,omitempty"`
	Up      bool       `json:"up,omitempty"`
	Behind  []ID       `json:"behind,omitempty"`
	Passed  []ID       `json:"passed,omitempty"`
	Seen    []DeckSeen `json:"seen,omitempty"`
	PutBack []DeckSeen `json:"putBack,omitempty"`
	Sent    []DeckSend `json:"-"`
}

type DeckSend struct {
	PaneID ID
	At     time.Time
}

type DeckSeen struct {
	PaneID ID        `json:"pane"`
	Since  time.Time `json:"since"`
}

const maxDeckBehind = 50

func (d OverviewDeck) IsZero() bool {
	return d.Front == "" && !d.Up && len(d.Behind) == 0 && len(d.Passed) == 0 && len(d.Seen) == 0 && len(d.PutBack) == 0
}

func (d *OverviewDeck) seen(c DeckCard) bool {
	for _, x := range d.Seen {
		if x.PaneID == c.PaneID && x.Since.Equal(c.Turn.Since) {
			return true
		}
	}
	return false
}

func (d *OverviewDeck) putBack(c DeckCard) bool {
	for _, x := range d.PutBack {
		if x.PaneID == c.PaneID && x.Since.Equal(c.Turn.Since) {
			return true
		}
	}
	return false
}

func (d *OverviewDeck) unPutBack(id ID) {
	if slices.ContainsFunc(d.PutBack, func(x DeckSeen) bool { return x.PaneID == id }) {
		d.PutBack = slices.DeleteFunc(slices.Clone(d.PutBack), func(x DeckSeen) bool { return x.PaneID == id })
	}
}

func (d *OverviewDeck) answered(c DeckCard) bool {
	for _, x := range d.Sent {
		if x.PaneID == c.PaneID && !x.At.Before(c.Turn.Since) {
			return true
		}
	}
	return false
}

func (s *State) InFront() ID {
	if s.Overview.Open && s.Overview.Deck.Up {
		return s.Overview.Deck.Front
	}
	return ""
}

func (s *State) DeckNow(out []DeckCard) []DeckCard {
	out = s.AppendDeck(out)
	d := &s.Overview.Deck
	if len(d.Sent) == 0 && len(d.PutBack) == 0 {
		return out
	}
	return slices.DeleteFunc(out, func(c DeckCard) bool { return d.answered(c) || d.putBack(c) })
}

func (s *State) PutBackCards(out []DeckCard) []DeckCard {
	d := &s.Overview.Deck
	if len(d.PutBack) == 0 {
		return out[:0]
	}
	out = s.AppendDeck(out)
	return slices.DeleteFunc(out, func(c DeckCard) bool { return !d.putBack(c) || d.answered(c) })
}

func (s *State) Pile(deck []DeckCard) []DeckCard {
	d := &s.Overview.Deck
	var out []DeckCard
	for _, c := range deck {
		if c.PaneID != d.Front && !slices.Contains(d.Passed, c.PaneID) {
			out = append(out, c)
		}
	}
	return out
}

func (s *State) DeckPlace(deck []DeckCard) (at, of int) {
	d := &s.Overview.Deck
	if !slices.ContainsFunc(deck, func(c DeckCard) bool { return c.PaneID == d.Front }) {
		return 0, len(deck)
	}
	at = 1
	for _, c := range deck {
		if c.PaneID != d.Front && slices.Contains(d.Passed, c.PaneID) {
			at++
		}
	}
	return at, len(deck)
}

func (s *State) DeckUnseen(deck []DeckCard) (DeckCard, bool) {
	for _, c := range deck {
		if c.ComesForward() && !s.Overview.Deck.seen(c) {
			return c, true
		}
	}
	return DeckCard{}, false
}

func (s *State) NextCard(pile []DeckCard) (DeckCard, bool) {
	if c, ok := s.DeckUnseen(pile); ok {
		return c, true
	}
	if len(pile) == 0 {
		return DeckCard{}, false
	}
	return pile[0], true
}

type (
	DeckOpen            struct{ PaneID ID }
	DeckNext            struct{ To ID }
	DeckBack            struct{}
	DeckFold            struct{}
	DeckPickUp          struct{}
	DeckPutBack         struct{ PaneID ID }
	DeckSent            struct{ PaneID ID }
	DeckDone            struct{ PaneID ID }
	DeckLeave           struct{ PaneID ID }
	DoneWithAllFinished struct{}
	RestoreDeck         struct{ Deck OverviewDeck }
)

func (DeckOpen) isCommand()            {}
func (DeckNext) isCommand()            {}
func (DeckBack) isCommand()            {}
func (DeckFold) isCommand()            {}
func (DeckPickUp) isCommand()          {}
func (DeckPutBack) isCommand()         {}
func (DeckSent) isCommand()            {}
func (DeckDone) isCommand()            {}
func (DeckLeave) isCommand()           {}
func (DoneWithAllFinished) isCommand() {}
func (RestoreDeck) isCommand()         {}

type DeckChanged struct{}

func (DeckChanged) isEvent() {}

func (a *applier) applyDeck(cmd Command) error {
	d := &a.s.Overview.Deck
	switch c := cmd.(type) {
	case DeckOpen:
		if !a.s.inFront(c.PaneID) {
			return NotFoundError{"pane", c.PaneID}
		}
		if !a.s.Overview.Open {
			return ValidationError{"the Overview is not open"}
		}
		a.deckTo(c.PaneID)
	case DeckNext:
		deck := a.s.DeckNow(nil)
		pile := a.s.Pile(deck)
		if len(pile) == 0 {
			return nil
		}
		next, _ := a.s.NextCard(pile)
		to := next.PaneID
		if c.To != "" {
			if !slices.ContainsFunc(pile, func(x DeckCard) bool { return x.PaneID == c.To }) {
				return NotFoundError{"card of the pile", c.To}
			}
			to = c.To
		}
		if front := d.Front; slices.ContainsFunc(deck, func(c DeckCard) bool { return c.PaneID == front }) && !slices.Contains(d.Passed, front) {
			d.Passed = append(slices.Clone(d.Passed), front)
		}
		a.deckTo(to)
	case DeckBack:
		for len(d.Behind) > 0 {
			back := d.Behind[len(d.Behind)-1]
			d.Behind = d.Behind[:len(d.Behind)-1]
			if !a.s.inFront(back) || back == d.Front {
				continue
			}
			d.Front, d.Up = back, true
			d.Passed = without(d.Passed, back)
			d.unPutBack(back)
			a.emit(DeckChanged{})
			return nil
		}
		return nil
	case DeckFold:
		if d.Up && d.Front != CallerConcierge {
			a.s.Overview.Folded = d.Front
		}
		deck := a.s.DeckNow(nil)
		if !slices.ContainsFunc(deck, func(c DeckCard) bool { return c.PaneID == d.Front }) {
			d.Front = ""
		}
		d.Up = false
	case DeckPickUp:
		deck := a.s.DeckNow(nil)
		if len(deck) == 0 {
			return ValidationError{"nothing waits for you"}
		}
		if !slices.ContainsFunc(deck, func(c DeckCard) bool { return c.PaneID == d.Front }) {
			d.Front = a.deckFirst(deck)
		}
		d.Up = true
	case DeckPutBack:
		i := slices.IndexFunc(a.s.DeckNow(nil), func(x DeckCard) bool { return x.PaneID == c.PaneID })
		if i < 0 {
			return ValidationError{"the card waits for nothing: nothing to put back"}
		}
		t, _ := a.s.turnOfPane(c.PaneID)
		d.unPutBack(c.PaneID)
		d.PutBack = append(d.PutBack, DeckSeen{PaneID: c.PaneID, Since: t.Since})
		a.deckAfter(c.PaneID)
		if !d.Up && c.PaneID != CallerConcierge {
			a.s.Overview.Folded = c.PaneID
		}
	case DeckSent:
		sent := slices.DeleteFunc(slices.Clone(d.Sent), func(x DeckSend) bool { return x.PaneID == c.PaneID })
		d.Sent = append(sent, DeckSend{PaneID: c.PaneID, At: a.now})
		if d.Up {
			a.deckAfter(c.PaneID)
		}
	case DeckDone:
		ag := a.s.agentByPane(c.PaneID)
		if ag == nil {
			if p := a.s.pane(c.PaneID); p != nil && p.Ended.Mark() {
				p.Ended.Unread = false
				a.emit(PaneChanged{c.PaneID})
				a.deckAfter(c.PaneID)
				break
			}
			return NotFoundError{"agent of pane", c.PaneID}
		}
		a.doneWith(ag)
		a.deckAfter(c.PaneID)
	case DeckLeave:
		a.deckAfter(c.PaneID)
	case DoneWithAllFinished:
		for _, card := range a.s.DeckNow(nil) {
			if card.Turn.Kind != TurnResult {
				continue
			}
			if ag := a.s.agent(card.AgentID); ag != nil {
				a.doneWith(ag)
			}
		}
		if d.Up && !a.s.inDeck(d.Front) {
			a.deckAfter(d.Front)
		}
	case RestoreDeck:
		sent, seen := d.Sent, d.Seen
		*d = c.Deck
		d.Sent, d.Seen = sent, seen
		d.Behind = slices.Clone(c.Deck.Behind)
		d.Passed = slices.Clone(c.Deck.Passed)
		d.PutBack = slices.Clone(c.Deck.PutBack)
	default:
		return ErrUnknownCommand
	}
	a.emit(DeckChanged{})
	return nil
}

func (a *applier) deckTo(id ID) {
	d := &a.s.Overview.Deck
	if d.Front != id {
		a.s.Overview.File = ""
	}
	if d.Front != "" && d.Front != id {
		d.Behind = append(without(d.Behind, d.Front), d.Front)
		if len(d.Behind) > maxDeckBehind {
			d.Behind = d.Behind[len(d.Behind)-maxDeckBehind:]
		}
	}
	d.Passed = without(d.Passed, id)
	d.unPutBack(id)
	d.Front, d.Up = id, true
}

func (a *applier) deckAfter(id ID) {
	d := &a.s.Overview.Deck
	if d.Front != id {
		return
	}
	deck := a.s.DeckNow(nil)
	deck = slices.DeleteFunc(deck, func(c DeckCard) bool { return c.PaneID == id })
	pile := a.s.Pile(deck)
	if len(pile) == 0 && len(d.Passed) > 0 {
		d.Passed = nil
		pile = a.s.Pile(deck)
	}
	if len(pile) == 0 {
		d.Behind = append(without(d.Behind, id), id)
		d.Front, d.Up = "", false
		return
	}
	next, _ := a.s.NextCard(pile)
	a.deckTo(next.PaneID)
}

func (a *applier) deckFirst(deck []DeckCard) ID {
	if pile := a.s.Pile(deck); len(pile) > 0 {
		return pile[0].PaneID
	}
	return deck[0].PaneID
}

func (s *State) inDeck(id ID) bool {
	return slices.ContainsFunc(s.DeckNow(nil), func(c DeckCard) bool { return c.PaneID == id })
}

func (a *applier) openDeck() {
	d := &a.s.Overview.Deck
	if here := a.s.agentHere(); here != "" {
		a.s.Overview.Selected = here
	}
	if d.Up && a.s.inFront(d.Front) {
		return
	}
	d.Up = false
	ask, ok := a.s.DeckUnseen(a.s.DeckNow(nil))
	if !ok {
		return
	}
	d.Passed = nil
	a.deckTo(ask.PaneID)
}

func (s *State) agentHere() ID {
	tab, ok := s.ActiveTab()
	if !ok {
		return ""
	}
	p, ok := tab.ActivePane()
	if !ok {
		return ""
	}
	ag := s.agentByPane(p.ID)
	o := &s.Overview
	if ag == nil || slices.Contains(o.Hidden, p.ID) || o.Space != "" && ag.SpaceID != o.Space {
		return ""
	}
	return p.ID
}

func (a *applier) settleDeck() {
	d := &a.s.Overview.Deck
	a.settleSeen()
	a.settlePutBack()
	if d.Front == "" && len(d.Behind) == 0 && len(d.Passed) == 0 && len(d.Sent) == 0 {
		return
	}
	gone := func(id ID) bool { return !a.s.inFront(id) }
	if slices.ContainsFunc(d.Behind, gone) {
		d.Behind = slices.DeleteFunc(slices.Clone(d.Behind), gone)
	}
	if len(d.Passed) > 0 || len(d.Sent) > 0 {
		deck := a.s.AppendDeck(nil)
		waits := func(id ID) bool { return slices.ContainsFunc(deck, func(c DeckCard) bool { return c.PaneID == id }) }
		if slices.ContainsFunc(d.Passed, func(id ID) bool { return !waits(id) }) {
			d.Passed = slices.DeleteFunc(slices.Clone(d.Passed), func(id ID) bool { return !waits(id) })
		}
		moved := func(x DeckSend) bool {
			i := slices.IndexFunc(deck, func(c DeckCard) bool { return c.PaneID == x.PaneID })
			return i < 0 || deck[i].Turn.Since.After(x.At)
		}
		if slices.ContainsFunc(d.Sent, moved) {
			d.Sent = slices.DeleteFunc(slices.Clone(d.Sent), moved)
		}
	}
	if d.Front != "" && gone(d.Front) {
		if d.Up {
			a.deckAfter(d.Front)
			d.Behind = slices.DeleteFunc(slices.Clone(d.Behind), gone)
		} else {
			d.Front = ""
		}
	}
}

func (a *applier) settleSeen() {
	d := &a.s.Overview.Deck
	moved := func(x DeckSeen) bool {
		t, ok := a.s.turnOfPane(x.PaneID)
		return !ok || t.Kind == TurnNone || !t.Since.Equal(x.Since)
	}
	if slices.ContainsFunc(d.Seen, moved) {
		d.Seen = slices.DeleteFunc(slices.Clone(d.Seen), moved)
	}
	front := a.s.InFront()
	if front == "" {
		return
	}
	t, ok := a.s.turnOfPane(front)
	if !ok || t.Kind == TurnNone {
		return
	}
	if !d.seen(DeckCard{PaneID: front, Turn: t}) {
		d.Seen = append(slices.Clone(d.Seen), DeckSeen{PaneID: front, Since: t.Since})
	}
}

func (a *applier) settlePutBack() {
	d := &a.s.Overview.Deck
	moved := func(x DeckSeen) bool {
		t, ok := a.s.turnOfPane(x.PaneID)
		return !ok || t.Kind == TurnNone || !t.Since.Equal(x.Since)
	}
	if slices.ContainsFunc(d.PutBack, moved) {
		d.PutBack = slices.DeleteFunc(slices.Clone(d.PutBack), moved)
	}
}

func (s *State) turnOfPane(id ID) (Turn, bool) {
	if id == CallerConcierge {
		return s.conciergeTurn()
	}
	ag := s.agentByPane(id)
	if ag == nil {
		if p := s.pane(id); p != nil && p.Ended.Mark() {
			return shellTurn(p), true
		}
		return Turn{}, false
	}
	return s.TurnOf(ag), true
}

func without(ids []ID, id ID) []ID {
	if !slices.Contains(ids, id) {
		return ids
	}
	out := make([]ID, 0, len(ids)-1)
	for _, x := range ids {
		if x != id {
			out = append(out, x)
		}
	}
	return out
}
