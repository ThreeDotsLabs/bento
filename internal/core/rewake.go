package core

import (
	"strconv"
	"strings"
	"time"
)

const RewakeAfter = 10 * time.Second

const bentoSign = "bento: "

func WakeLine(words string) string {
	words = strings.TrimSpace(words)
	if words == "" || strings.HasPrefix(words, bentoSign) {
		return words
	}
	return bentoSign + words
}

type Rewake struct {
	Text    string    `json:"text"`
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
		text := ag.Rewake.Text
		a.dropRewake(ag)
		a.typeWake(ag, text)
		return nil
	}
	return ErrUnknownCommand
}

func (a *applier) rewakeAgent(ag *Agent, kind AgentKind, words string) {
	f, _ := FactsOf(kind)
	a.wakeAgent(ag, f.WakesByHook, words)
}

func (a *applier) wakeAgent(ag *Agent, byHook bool, words string) {
	line := WakeLine(words)
	if line == "" {
		return
	}
	if !byHook {
		a.typeWake(ag, line)
		return
	}
	ag.Rewake = &Rewake{Text: line}
	a.emit(RewakeChanged{ag.ID})
}

func (a *applier) typeWake(ag *Agent, words string) {
	ag.Outbox = append(ag.Outbox, OutboxItem{ID: a.s.newID("ob"), WorktreeID: ag.WorktreeID, Text: WakeLine(words), ByOthers: true, Created: a.now})
	a.emit(OutboxChanged{ag.ID})
}

func MoveWakeOf(pc PendingContinue) string {
	if !pc.Moves {
		return ""
	}
	card := ""
	if pc.CardRows > 0 {
		card = MoveCardWords(pc.CardRows)
	}
	if pc.Background > 0 {
		card = strings.TrimSpace(MoveBackgroundEndedWords(pc.Background) + " " + card)
	}
	if pc.Cut {
		return strings.TrimSpace(MoveWakeWords + " " + card)
	}
	return strings.TrimSpace(MoveAskedAgain(pc.Asked, pc.AskedTool) + " " + card)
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

func carriedWake(old *Rewake, to, wake string) string {
	if old == nil || old.Told {
		return wake
	}
	parts := []string{strings.TrimPrefix(old.Text, bentoSign), "Then you were moved on to " + to + "."}
	if wake != "" {
		parts = append(parts, wake)
	}
	return strings.Join(parts, "\n\n")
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
