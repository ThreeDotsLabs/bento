package core

import (
	"slices"
	"time"
)

type StartSignIn struct {
	Account ID
	Place   SignInPlace
}

func (s *State) SignInPlaceWords(p SignInPlace) string {
	if id, ok := p.RemEnv(); ok {
		return "on " + s.PlaceIn(id).Name
	}
	if p == SignInSandboxes {
		return "for sandboxes on this Mac"
	}
	return "on this Mac"
}

func (s *State) signInAccountName(id ID) string {
	if acc, ok := s.Account(id); ok && acc.Name != "" {
		return acc.Name
	}
	return "its account"
}

func (s *State) SignInWho(id ID) string {
	if acc, ok := s.Account(id); ok && id == TerminalAccountID(AgentClaude) && acc.Name == TerminalAccountName {
		return "Claude Code"
	}
	return s.signInAccountName(id)
}

func (s *State) SignInStepWords(w StartSignIn) string {
	return "Sign in to " + s.SignInWho(w.Account) + " " + s.SignInPlaceWords(w.Place)
}

func (s *State) NotSignedInWords(w StartSignIn) string {
	return s.signInAccountName(w.Account) + " isn't signed in " + s.SignInPlaceWords(w.Place)
}

func (s *State) SignInStep(w StartSignIn) StartStep {
	return StartStep{Name: s.SignInStepWords(w), SignIn: true}
}

func (st AgentStart) ListsSignIn() bool {
	return slices.ContainsFunc(st.Steps, func(x StartStep) bool { return x.SignIn })
}

func (st AgentStart) WaitForSignIn(w StartSignIn, now time.Time) AgentStart {
	st.Steps = slices.Clone(st.Steps)
	for i := range st.Steps {
		if st.Steps[i].SignIn && st.Steps[i].State != StepWaitsForYou {
			st.Steps[i].State, st.Steps[i].Began = StepWaitsForYou, now
		}
	}
	st.SignIn = &w
	return st
}

func (st AgentStart) SignInCame(now time.Time) AgentStart {
	st.Steps = slices.Clone(st.Steps)
	for i := range st.Steps {
		if !st.Steps[i].SignIn {
			continue
		}
		if st.Steps[i].State == StepWaitsForYou {
			st.Steps[i].Took = max(now.Sub(st.Steps[i].Began), 0)
		} else {
			st.Steps[i].Began = now
		}
		st.Steps[i].State = StepDone
	}
	st.SignIn = nil
	return st
}

func (st AgentStart) WaitsForSignIn() bool { return st.SignIn != nil }

func (s *State) SignInWaitOf(paneID ID) (StartSignIn, bool) {
	_, _, _, p := s.PanePlace(paneID)
	if p == nil || p.Starting.SignIn == nil {
		return StartSignIn{}, false
	}
	return *p.Starting.SignIn, true
}

func (s *State) SignInWaitLine(paneID ID) (string, bool) {
	_, _, _, p := s.PanePlace(paneID)
	if p == nil || p.Starting.SignIn == nil || p.Starting.ListsSignIn() {
		return "", false
	}
	return s.NotSignedInWords(*p.Starting.SignIn), true
}

func (s *State) PanesWaitingForSignIn(account ID, place SignInPlace) []ID {
	var out []ID
	for i := range s.Spaces {
		sp := &s.Spaces[i]
		for i := range sp.Worktrees {
			wt := &sp.Worktrees[i]
			for i := range wt.Tabs {
				t := &wt.Tabs[i]
				for i := range t.Panes {
					p := &t.Panes[i]
					if w := p.Starting.SignIn; w != nil && w.Account == account && w.Place == place {
						out = append(out, p.ID)
					}
				}
			}
		}
	}
	return out
}

func (s *State) SignInKnownOut(account ID, place SignInPlace) bool {
	r, ok := s.SignInAt(account, place)
	return ok && !r.SignedIn
}

func (s *State) moveWaitsForSignIn(paneID ID, to Account) bool {
	if !to.SignsInItself() {
		return false
	}
	if pl, ok := s.PlaceOfPane(paneID); !ok || !pl.PlansSignInHere() {
		return false
	}
	place, ok := s.SignInPlaceOfPane(paneID)
	return ok && s.SignInKnownOut(to.ID, place)
}

func (a *applier) signedInMoves(account ID, place SignInPlace) {
	if !a.s.SignedIn(account, place) {
		return
	}
	var waiting []ID
	for i := range a.s.Spaces {
		sp := &a.s.Spaces[i]
		for i := range sp.Worktrees {
			wt := &sp.Worktrees[i]
			for i := range wt.Tabs {
				t := &wt.Tabs[i]
				for i := range t.Panes {
					p := &t.Panes[i]
					if p.AccountNextSignIn && p.AccountNext == account {
						waiting = append(waiting, p.ID)
					}
				}
			}
		}
	}
	for _, id := range waiting {
		if pl, ok := a.s.SignInPlaceOfPane(id); !ok || pl != place {
			continue
		}
		p := a.s.pane(id)
		p.AccountNextSignIn = false
		a.emit(PaneAccountChanged{PaneID: id})
		if ag := a.s.agentByPane(id); ag != nil && (ag.Status == Working || ag.Status == Blocked) {
			continue
		}
		to, asked := p.AccountNext, p.AccountNextFrom
		a.switchPane(p, to)
		a.movedAsked(id, asked, false)
		if acc, ok := a.s.Account(to); ok {
			a.movedNotice(id, acc, false)
		}
	}
}

func (s *State) MoveSignInThereWords(paneID, to ID, agent string) string {
	_, _, p, ok := s.Pane(paneID)
	if !ok || p.Kind != PaneAgent || to == "" {
		return ""
	}
	acc, known := s.Account(p.AccountRan)
	if !known {
		acc, _, known = s.AccountFor(paneID, AgentClaude)
	}
	if !known || acc.Agent.Name() != AgentClaude.Name() || !acc.SignsInItself() || !s.PlaceIn(to).PlansSignInHere() {
		return ""
	}
	if !s.SignInKnownOut(acc.ID, SignInOnRemEnv(to)) {
		return ""
	}
	return agent + "'s plan isn't signed in on " + s.PlaceIn(to).Name + ": it starts there once you sign in"
}
