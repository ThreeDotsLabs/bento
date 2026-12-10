package core

import (
	"strconv"
	"strings"
	"time"
)

const RewakeAfter = 10 * time.Second

type Rewake struct {
	Text    string    `json:"text"`
	Line    string    `json:"line"`
	Told    bool      `json:"told,omitempty"`
	ReadyAt time.Time `json:"-"`
}

func (ag Agent) RewakeDue() (time.Time, bool) {
	if ag.Rewake == nil || ag.Rewake.ReadyAt.IsZero() {
		return time.Time{}, false
	}
	return ag.Rewake.ReadyAt.Add(RewakeAfter), true
}

type RewakeTold struct{ AgentID ID }

func (RewakeTold) isCommand() {}

type RewakeMissed struct{ AgentID ID }

func (RewakeMissed) isCommand() {}

type RewakeChanged struct{ AgentID ID }

func (RewakeChanged) isEvent() {}

func (a *applier) applyRewake(cmd Command) error {
	switch c := cmd.(type) {
	case RewakeTold:
		ag := a.s.agent(c.AgentID)
		if ag == nil {
			return NotFoundError{"agent", c.AgentID}
		}
		if ag.Rewake == nil || ag.Rewake.Told {
			return nil
		}
		ag.Rewake.Told = true
		a.emit(RewakeChanged{ag.ID})
		return nil
	case RewakeMissed:
		ag := a.s.agent(c.AgentID)
		if ag == nil {
			return NotFoundError{"agent", c.AgentID}
		}
		due, ok := ag.RewakeDue()
		if !ok || a.now.Before(due) {
			return nil
		}
		if ag.Rewake.Told {
			a.dropRewake(ag)
			return nil
		}
		line := ag.Rewake.Line
		a.dropRewake(ag)
		ag.Outbox = append(ag.Outbox, OutboxItem{ID: a.s.newID("ob"), WorktreeID: ag.WorktreeID, Text: line, ByOthers: true, Created: a.now})
		a.emit(OutboxChanged{ag.ID})
		return nil
	}
	return ErrUnknownCommand
}

func (s *State) MoveGoOnHeard(paneID ID, to, from string) string {
	if s.paneKind(paneID) == AgentClaude {
		return MoveWakeWords
	}
	return MoveGoOnLine(to, from)
}

func (a *applier) rewakeAgent(ag *Agent, kind AgentKind, text, line string) {
	if line == "" {
		return
	}
	if kind != AgentClaude {
		ag.Outbox = append(ag.Outbox, OutboxItem{ID: a.s.newID("ob"), WorktreeID: ag.WorktreeID, Text: line, ByOthers: true, Created: a.now})
		a.emit(OutboxChanged{ag.ID})
		return
	}
	ag.Rewake = &Rewake{Text: cmpOr(text, MoveWakeWords), Line: line}
	a.emit(RewakeChanged{ag.ID})
}

func MoveWakeOf(pc PendingContinue, to, from string) (text, line string) {
	if !pc.Moves {
		return "", ""
	}
	card := ""
	if pc.CardRows > 0 {
		card = MoveCardWords(pc.CardRows)
	}
	if pc.Background > 0 {
		card = strings.TrimSpace(MoveBackgroundEndedWords(pc.Background) + " " + card)
	}
	switch again := MoveAskedAgain(pc.Asked, pc.AskedTool); {
	case pc.Cut:
		text, line = MoveWakeWords, MoveGoOnLine(to, from)
	case again != "" || card != "":
		text = strings.TrimSpace(again + " " + card)
		return text, MovedPart(to, from) + " " + text
	default:
		return "", ""
	}
	if card != "" {
		text, line = text+" "+card, line+" "+card
	}
	return text, line
}

func (a *applier) rewakeReady(ag *Agent) {
	if ag.Rewake != nil && ag.Rewake.ReadyAt.IsZero() {
		ag.Rewake.ReadyAt = a.now
	}
}

func (a *applier) rewakeTurn(ag *Agent, to Status) {
	if to == Working || to == Blocked || to == Done {
		a.dropRewake(ag)
	}
}

func (a *applier) dropRewake(ag *Agent) {
	if ag.Rewake == nil {
		return
	}
	ag.Rewake = nil
	a.emit(RewakeChanged{ag.ID})
}

func carriedWake(old *Rewake, to, wake, goOn string) (string, string) {
	if old == nil || old.Told {
		return wake, goOn
	}
	parts := []string{old.Text, "Then you were moved on to " + to + "."}
	if wake != "" {
		parts = append(parts, wake)
	}
	return strings.Join(parts, "\n\n"), cmpOr(goOn, old.Line)
}

func MoveBackgroundEndedWords(n int) string {
	if n == 1 {
		return "1 background agent was running when you were moved: it ended with the move."
	}
	return strconv.Itoa(n) + " background agents were running when you were moved: they ended with it."
}

func MoveBackgroundEndWords(n int) string {
	return "its " + pluralWord(n, "background agent ends", "background agents end") + " with the move"
}
