package core

import (
	"fmt"
	"slices"
	"strings"
	"time"
)

const TypedMoment = 30 * time.Second

const SignInFirst = "Sign in first."

func (s *State) SendNowWaits(ag *Agent, item ID, now time.Time) string {
	name := AgentKindOfName(ag.Name)
	if _, gone := s.AgentGone(ag); gone || ag.Exited {
		return name.Display() + " doesn't run"
	}
	if _, held := s.heldStart(ag.PaneID); held {
		return name.Display() + " doesn't run yet"
	}
	if p := s.pane(ag.PaneID); p != nil {
		if f, waits := s.PaneNotReached(*p); waits {
			return s.PlaceIn(f.RemEnv).Name + " doesn't answer"
		}
	}
	if ag.StartAsks != "" || ag.Held() {
		return "Answer " + Possessive(name.Name()) + " question first"
	}
	if v, ok := s.RefusedTurn(ag); ok {
		switch {
		case v.Restart:
			return "Restart " + name.Name() + " first"
		case v.ReadOut:
			return SignInFirst
		}
	}
	if until := ag.typedMoment(item); until.After(now) {
		return "It was typed a moment ago"
	}
	return ""
}

func (s *State) SendNowAgain(ag *Agent, item ID, now time.Time) (time.Time, bool) {
	until := ag.typedMoment(item)
	return until, until.After(now)
}

func (ag *Agent) typedMoment(item ID) (until time.Time) {
	for i := range ag.Outbox {
		it := &ag.Outbox[i]
		if item != "" && it.ID != item {
			continue
		}
		if !it.WaitsForWord() {
			return time.Time{}
		}
		if at := it.Typed.Add(TypedMoment); at.After(until) {
			until = at
		}
	}
	return until
}

func (s *State) OutboxNext(ag *Agent, channel bool) (next []OutboxItem) {
	if ag.Held() && !channel {
		return nil
	}
	typed := false
	for _, it := range ag.Outbox {
		typed = typed || it.WaitsForWord()
		if it.Forced {
			next = append(next, it)
			continue
		}
		switch {
		case !ag.Ready && !channel:
		case typed:
		case it.Kept():
		case !ag.atPrompt() && !it.Now:
		case ag.Unsent || ag.OutboxHeld:
		default:
			next = append(next, it)
		}
	}
	return next
}

func (ag *Agent) atPrompt() bool {
	return ag.Status == Idle || ag.Status == Done || ag.Status == Interrupted
}

func TakesNoPromptWords(agent string) string {
	return "bento can't type to " + agent + " in a shell tab"
}

func (it *OutboxItem) WaitsForWord() bool { return !it.Typed.IsZero() }

type Offered string

const (
	OfferedRefused Offered = "refused"
	OfferedMissed  Offered = "missed"
	OfferedUnsure  Offered = "unsure"
	OfferedUndone  Offered = "undone"
)

func (it *OutboxItem) Kept() bool { return it.Offered != "" && !it.WaitsForWord() }

func (ag *Agent) kept() (items []OutboxItem, why Offered) {
	for _, it := range ag.Outbox {
		if !it.Kept() {
			continue
		}
		items = append(items, it)
		if why == "" {
			why = it.Offered
		}
	}
	return items, why
}

func partway(items []OutboxItem) bool {
	return slices.ContainsFunc(items, func(it OutboxItem) bool { return it.Partway })
}

func (it *OutboxItem) untyped() {
	it.Typed, it.TypedAs, it.Reported, it.Forced = time.Time{}, "", time.Time{}, false
	it.Written = false
}

func (a *applier) writtenUnsure(ag *Agent) {
	if !slices.ContainsFunc(ag.Outbox, func(it OutboxItem) bool { return it.Written }) {
		return
	}
	ag.Outbox = slices.DeleteFunc(slices.Clone(ag.Outbox), func(it OutboxItem) bool { return it.Written && it.ownLine() })
	for i := range ag.Outbox {
		if it := &ag.Outbox[i]; it.Written {
			it.untyped()
			it.Offered = OfferedUnsure
		}
	}
	a.emit(OutboxChanged{ag.ID})
}

func (ag *Agent) sendNow(item ID, all bool) {
	kept, _ := ag.kept()
	fresh := ag.typedMoment("").IsZero()
	for i := range ag.Outbox {
		it := &ag.Outbox[i]
		press := false
		switch {
		case item != "":
			press = it.ID == item
		case !fresh:
			press = true
		case len(kept) > 0 && !all:
			press = it.Kept()
		default:
			press = !it.WaitsForWord()
		}
		if press {
			it.untyped()
			it.Forced = true
		}
	}
}

type OutboxNotSent struct {
	AgentID   ID
	Unwritten ID
}

func (OutboxNotSent) isCommand() {}

type AgentMissedTask struct{ AgentID ID }

func (AgentMissedTask) isCommand() {}

func (a *applier) typedEarly(ag *Agent, c OutboxDelivered) bool {
	if c.Early == "" || len(c.ItemIDs) != 1 || ag.HeardPromptAt.After(ag.StartedAt) && TookWords(c.Early, ag.HeardPrompt) {
		return false
	}
	for i := range ag.Outbox {
		it := &ag.Outbox[i]
		if it.ID != c.ItemIDs[0] || it.Note {
			continue
		}
		it.untyped()
		it.Typed, it.TypedAs, it.Delivering = a.now, c.Early, false
		it.Sends++
		a.emit(PaneChanged{ag.PaneID})
		return true
	}
	return false
}

func (a *applier) missedTask(ag *Agent, upTo time.Time) {
	for i := range ag.Outbox {
		if it := &ag.Outbox[i]; it.WaitsForWord() && it.Typed.Before(upTo) {
			it.untyped()
			it.Offered = OfferedMissed
			a.emit(PaneChanged{ag.PaneID})
		}
	}
}

func (s *State) KeptNeedsUser(ag *Agent) (since time.Time, ok bool) {
	kept, _ := ag.kept()
	if len(kept) == 0 || ag.Exited || ag.Asleep || ag.Status == Working || ag.Status == Blocked {
		return time.Time{}, false
	}
	return kept[0].Created, true
}

func (s *State) StuckWords(ag *Agent) string {
	if v, ok := s.RefusedTurn(ag); ok {
		return v.Word()
	}
	if words := s.KeptWords(ag); words != "" {
		return words
	}
	if s.TaskHeld(ag) {
		return "hasn't taken " + itemsWords(ag.Outbox) + " yet"
	}
	return ""
}

func (s *State) KeptWords(ag *Agent) string {
	kept, why := ag.kept()
	switch {
	case len(kept) == 0:
		return ""
	case partway(kept):
		return "stopped partway"
	case why == OfferedMissed:
		return "didn't take " + itemsWords(kept)
	case why == OfferedUnsure:
		return "may have taken " + itemsWords(kept)
	case why == OfferedUndone:
		return "didn't get " + itemsWords(kept)
	}
	return "didn't answer"
}

func (s *State) KeptSays(ag *Agent) string {
	kept, _ := ag.kept()
	if len(kept) == 0 {
		return ""
	}
	words, has := s.KeptWords(ag), itemsWords(kept)
	switch {
	case !strings.HasSuffix(words, has):
	case len(kept) > 1:
		has = "them"
	default:
		has = "it"
	}
	return AgentKindOfName(ag.Name).Name() + " " + words + ". bento still has " + has + "."
}

func itemsWords(items []OutboxItem) string {
	if len(items) == 1 && items[0].Ship {
		return "the ask to ship"
	}
	return OutboxItemsWords(items)
}

func OutboxItemsWords(items []OutboxItem) string {
	one, many := OutboxNoun(items)
	switch {
	case len(items) > 1:
		return fmt.Sprintf("the %d %s", len(items), many)
	case len(items) == 1 && items[0].FirstTask:
		return "your task"
	}
	return "the " + one
}

func (a *applier) outboxDelivered(ag *Agent, items []ID) {
	for _, it := range ag.Outbox {
		if slices.Contains(items, it.ID) {
			a.setThreadStates(it.WorktreeID, it.ThreadIDs, ThreadSent, ag.ID)
			noteOthersPrompt(ag, it)
			ag.Sent = append(slices.Clone(ag.Sent), SentWords{OutboxItem: it, InTurn: ag.InTurn()})
			if it.FirstTask && !ag.InTurn() {
				ag.TaskTaken = &it
			}
			if card := a.s.card(it.CardID); card != nil {
				card.Delivered = true
				a.emit(ApprovalsChanged{card.ID})
			}
		}
	}
	ag.Outbox = slices.DeleteFunc(ag.Outbox, func(it OutboxItem) bool { return slices.Contains(items, it.ID) })
	a.shipAskTyped(ag, items)
}

func (a *applier) deliversNow(ag *Agent, match func(OutboxItem) bool) {
	var went []ID
	for _, it := range ag.Outbox {
		if (it.Delivering || it.Written) && !it.Note && match(it) {
			went = append(went, it.ID)
		}
	}
	if len(went) > 0 {
		a.outboxDelivered(ag, went)
	}
}
