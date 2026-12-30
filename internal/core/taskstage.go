package core

import (
	"slices"
	"time"
)

type TaskStage struct {
	Runs       bool
	For, Where string
	You        bool
	SignIn     bool
	Says       string
	Asks       string
	Held       bool
	Typed      bool
	Kept       string
}

func (st TaskStage) Words() string { return "Waiting for " + st.For }

func (s *State) heldStart(paneID ID) (TaskStage, bool) {
	_, _, _, p := s.PanePlace(paneID)
	if p == nil {
		return TaskStage{}, false
	}
	answer := func(on string) (TaskStage, bool) { return TaskStage{For: "your answer " + on, You: true}, true }
	if f, ok := s.EngineOfPane(paneID); ok && f.Down() {
		return TaskStage{For: f.Name + " to start"}, true
	}
	if w := p.Starting.SignIn; w != nil {
		st := TaskStage{For: Possessive(s.SignInWho(w.Account)) + " sign-in", You: true, SignIn: true}
		if w.Place != SignInThisMac {
			st.Where = s.SignInPlaceWords(w.Place)
		}
		return st, true
	}
	if p.HeldCommand != "" {
		return answer("on its command")
	}
	if ask, ok := s.ScriptHolding(paneID); ok {
		return answer("on " + Possessive(ask.Script.Name) + " key script")
	}
	if p.Sandbox.Phase == PhaseNeedsGrant {
		return answer("in its tab")
	}
	if host := p.Starting.Waits; host != "" {
		return TaskStage{For: host + " to answer"}, true
	}
	if p.Starting.WaitsItsTurn() {
		return TaskStage{For: "its turn"}, true
	}
	return TaskStage{}, false
}

func (s *State) TaskStageOf(paneID ID) TaskStage {
	_, _, _, p := s.PanePlace(paneID)
	if p == nil {
		return TaskStage{}
	}
	if st, held := s.heldStart(paneID); held {
		return st
	}
	if ag := s.agentByPane(paneID); ag != nil && ag.StartAsks == "" {
		if v, ok := s.RefusedTurn(ag); ok {
			st := TaskStage{For: "a key that works", You: true, Says: v.Says}
			switch {
			case v.Removed:
				st.For = "a restart"
			case v.SignIn:
				st.For, st.SignIn = Possessive(v.name(ag))+" sign-in", v.Known && v.Account.SignsInItself()
			}
			return st
		}
	}
	if ag := s.agentByPane(paneID); ag != nil && ag.StartAsks == "" {
		if words := s.KeptWords(ag); words != "" {
			return TaskStage{Runs: true, Kept: words, You: true}
		}
	}
	if ag, ok := s.AgentForPane(paneID); ok && ag.Ready && ag.Status != Interrupted {
		return TaskStage{Runs: true}
	}
	preparing := p.Sandbox.Phase == PhasePreparing || p.Sandbox.Phase == PhaseBuilding
	st := TaskStage{Runs: !p.Starting.Active() && !preparing}
	if ag := s.agentByPane(paneID); st.Runs && ag != nil {
		st.Asks, st.Held, st.Typed = ag.StartAsks, s.TaskHeld(ag), ag.typedTask()
		st.You = st.Asks != "" || st.Held
	}
	return st
}

func (s *State) TaskHeld(ag *Agent) bool {
	return !ag.Ready && !ag.Exited && !ag.Asleep && ag.StartAsks == "" && ag.HasTask() && ag.TaskHeldAt.After(ag.HeldFrom())
}

func (s *State) SilentStart(ag *Agent, now time.Time) bool {
	return ag.Silent(now) && s.TaskStageOf(ag.PaneID).For == ""
}

func (ag *Agent) typedTask() bool {
	return slices.ContainsFunc(ag.Outbox, func(it OutboxItem) bool { return it.WaitsForWord() })
}

func (ag *Agent) HasTask() bool {
	return slices.ContainsFunc(ag.Outbox, func(it OutboxItem) bool { return it.Movable() && !it.Resume })
}
