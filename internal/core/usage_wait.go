package core

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"
)

const holdRetryGrace = 90 * time.Second

type HoldRequestWaits struct {
	PaneID ID
	At     time.Time
}

type HoldWaitBroke struct {
	PaneID ID
	At     time.Time
}

type HoldRequestRefused struct {
	PaneID ID
	At     time.Time
}

type ResumeHeld struct{ AgentIDs []ID }

type AnswerAndResume struct {
	AgentID ID
	Answer  Command
}

type KeepHolding struct{ AgentID ID }

func (HoldRequestWaits) isCommand()   {}
func (HoldWaitBroke) isCommand()      {}
func (HoldRequestRefused) isCommand() {}
func (ResumeHeld) isCommand()         {}
func (AnswerAndResume) isCommand()    {}
func (KeepHolding) isCommand()        {}

func (a *applier) applyHolds(cmd Command) error {
	switch c := cmd.(type) {
	case HoldRequestWaits:
		ag := a.s.agentByPane(c.PaneID)
		if ag == nil || !ag.Hold.Holds() {
			return nil
		}
		if h := ag.Hold; h.Phase != HoldWaits || !h.Broke.IsZero() {
			if h.Phase != HoldWaits {
				h.WaitsSince = cmp.Or(c.At, a.now)
			}
			h.to(HoldWaits)
			h.Broke = time.Time{}
			a.holdChanged(ag)
		}
		return nil
	case HoldRequestRefused:
		ag := a.s.agentByPane(c.PaneID)
		if ag == nil || !ag.Hold.Holds() || !ag.InTurn() {
			return nil
		}
		h := ag.Hold
		if h.Phase != HoldWaits {
			h.WaitsSince = cmp.Or(c.At, a.now)
		}
		h.to(HoldWaits)
		h.Broke = c.At
		if c.At.IsZero() {
			h.Broke = a.now
		}
		a.holdChanged(ag)
		return nil
	case HoldWaitBroke:
		ag := a.s.agentByPane(c.PaneID)
		if ag == nil || !ag.Hold.Holds() || ag.Hold.Phase != HoldWaits {
			return nil
		}
		ag.Hold.Broke = c.At
		if c.At.IsZero() {
			ag.Hold.Broke = a.now
		}
		a.holdChanged(ag)
		return nil
	case ResumeHeld:
		for _, id := range c.AgentIDs {
			if a.s.agent(id) == nil {
				return NotFoundError{"agent", id}
			}
		}
		for _, id := range c.AgentIDs {
			a.resumeHeld(a.s.agent(id))
		}
		return nil
	case AnswerAndResume:
		if a.s.agent(c.AgentID) == nil {
			return NotFoundError{"agent", c.AgentID}
		}
		switch c.Answer.(type) {
		case AllowBudgetMore, SetBudget, RemoveBudget, AllowPaceMore, DontHoldAtPace, LetGoOn:
		default:
			return ValidationError{fmt.Sprintf("%T is no answer to a held agent's ask", c.Answer)}
		}
		if err := a.apply(c.Answer); err != nil {
			return err
		}
		a.resumeHeld(a.s.agent(c.AgentID))
		return nil
	case KeepHolding:
		ag := a.s.agent(c.AgentID)
		if ag == nil {
			return NotFoundError{"agent", c.AgentID}
		}
		if ag.Hold.Asks() && !ag.Hold.Kept {
			ag.Hold.Kept = true
			a.holdChanged(ag)
		}
		return nil
	}
	return ErrUnknownCommand
}

func (h *UsageHold) to(phase HoldPhase) {
	if h.Phase != phase {
		h.Phase, h.Kept = phase, false
	}
}

func (a *applier) holdChanged(ag *Agent) {
	a.emit(holdEvent(ag))
}

func (a *applier) resumeHeld(ag *Agent) {
	h := ag.Hold
	if h == nil || h.Phase != HoldFree {
		return
	}
	if ag.Status == Interrupted {
		ag.Resuming = true
	}
	ag.Outbox = append(ag.Outbox, OutboxItem{ID: a.s.newID("ob"), WorktreeID: ag.WorktreeID, Text: h.Line, ByOthers: true, Bentos: true, Created: a.now})
	ag.Hold = nil
	a.emit(OutboxChanged{ag.ID})
	a.emit(PaneChanged{ag.PaneID})
	a.holdChanged(ag)
}

func (a *applier) holdTurnEnded(ag *Agent, from, to Status) {
	h := ag.Hold
	switch {
	case h == nil:
	case to == Working && h.Phase == HoldFree:
		ag.Hold = nil
		a.holdChanged(ag)
	case !h.Holds() || (from != Working && from != Blocked) || (to != Done && to != Idle && to != Interrupted):
	case ag.TurnStopped:
		if h.Phase == HoldWaits {
			h.to(HoldOver)
			h.Broke = time.Time{}
			a.holdChanged(ag)
		}
	case h.Phase == HoldWaits:
		h.to(HoldEnded)
		h.Broke = time.Time{}
		a.holdChanged(ag)
	}
}

func (a *applier) holdsBroke(now time.Time) {
	for i := range a.s.Agents {
		ag := &a.s.Agents[i]
		if h := ag.Hold; h != nil && h.Phase == HoldWaits && !h.Broke.IsZero() && now.Sub(h.Broke) >= holdRetryGrace {
			if ag.InTurn() {
				h.to(HoldEnded)
			} else {
				h.to(HoldOver)
			}
			h.Broke = time.Time{}
			a.holdChanged(ag)
		}
	}
}

func (s *State) holdPhases() map[ID]HoldPhase {
	var out map[ID]HoldPhase
	for i := range s.Agents {
		if h := s.Agents[i].Hold; h != nil {
			if out == nil {
				out = map[ID]HoldPhase{}
			}
			out[s.Agents[i].ID] = h.Phase
		}
	}
	return out
}

func (a *applier) holdsRestarted() {
	for i := range a.s.Agents {
		ag := &a.s.Agents[i]
		h := ag.Hold
		if !h.Holds() {
			continue
		}
		phase := h.Phase
		switch {
		case ag.InTurn():
			phase = HoldEnded
		case h.Phase == HoldWaits:
			phase = HoldOver
		}
		if phase != h.Phase || !h.Broke.IsZero() || h.Kept {
			h.Phase, h.Broke, h.Kept = phase, time.Time{}, false
			a.holdChanged(ag)
		}
	}
}

func (a *applier) sayReset(run *judgeRun) {
	var accounts []ID
	for i := range a.s.Agents {
		for _, r := range run.reset[a.s.Agents[i].ID] {
			if !slices.Contains(accounts, r.AccountID) {
				accounts = append(accounts, r.AccountID)
			}
		}
	}
	for _, account := range accounts {
		budgets, went := false, 0
		var ended []*Agent
		for i := range a.s.Agents {
			ag := &a.s.Agents[i]
			mine := false
			for _, r := range run.reset[ag.ID] {
				if r.AccountID == account {
					mine, budgets = true, budgets || r.Kind == HoldBudget
				}
			}
			switch {
			case !mine:
			case ag.Hold == nil && run.was[ag.ID] == HoldWaits:
				went++
			case ag.Hold != nil && ag.Hold.Phase == HoldFree && run.was[ag.ID] == HoldEnded:
				ended = append(ended, ag)
			}
		}
		if went == 0 && len(ended) == 0 {
			continue
		}
		a.s.Usage.quietReset(a.s, account, run.reset)
		var body []string
		if budgets {
			body = append(body, "Budgets of each week start again.")
		}
		if went > 0 {
			body = append(body, fmt.Sprintf("%d held %s went on by %s.", went, forCount(went, "agent", "agents"), forCount(went, "itself", "themselves")))
		}
		n := Notice{Kind: UsageBudgetNotice, Info: true, AccountID: account,
			Title: "The week reset on " + a.s.accountName(account), Body: strings.Join(body, " ")}
		a.resumeOffer(&n, ended)
		n.Actions = append(n.Actions,
			NoticeAction{Label: "Open Usage", Cmd: OpenUsageTab{}, Plain: true},
			NoticeAction{Label: "Not Now", Cmd: NotNow{}, Quiet: true})
		_ = a.apply(AddNotice{Notice: n})
	}
}

func (s *State) holdsSayReset(account ID, week time.Time) bool {
	for i := range s.Agents {
		h := s.Agents[i].Hold
		if !h.Holds() || (h.Phase != HoldWaits && h.Phase != HoldEnded) {
			continue
		}
		for _, r := range h.Reasons {
			if r.AccountID == account && !r.Week.IsZero() && sameCycle(r.Week, week) {
				return true
			}
		}
	}
	return false
}

func (u *Usage) quietReset(s *State, account ID, reset map[ID][]HoldReason) {
	for _, reasons := range reset {
		for _, r := range reasons {
			if r.AccountID != account {
				continue
			}
			for _, l := range s.AccountMeter(account).Limits {
				key := firedKey(account, l.Key())
				if f, ok := u.Fired[key]; ok && l.Weekly() && sameCycle(f.ResetsAt, r.Week) {
					f.Thresholds, f.Pace = nil, false
					u.Fired[key] = f
				}
			}
		}
	}
}

func (a *applier) resumeOffer(n *Notice, ended []*Agent) {
	if len(ended) == 0 {
		return
	}
	var names []string
	var ids []ID
	for _, ag := range ended {
		names, ids = append(names, a.s.agentTitle(ag)), append(ids, ag.ID)
		n.PaneIDs = append(n.PaneIDs, ag.PaneID)
	}
	label := "Resume It"
	if len(ended) == 1 {
		n.Body += " " + names[0] + "'s turn had ended while it waited: it stands at its prompt."
		n.Body += "\nResume It types: " + fmt.Sprintf("%q", ended[0].Hold.Line)
	} else {
		label = "Resume Them"
		n.Body += " The turns of " + namesUpTo(names, 4) + " had ended while they waited: they stand at their prompts."
		n.Body += "\nResume Them types a line into each, as its bar shows it: " + fmt.Sprintf("%q", ended[0].Hold.Line)
	}
	n.Body = strings.TrimSpace(n.Body)
	n.Actions = append(n.Actions, NoticeAction{Label: label, Cmd: ResumeHeld{AgentIDs: ids}})
}
