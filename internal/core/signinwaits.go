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

func (a Account) SignInName() string {
	if a.ID == TerminalAccountID(a.Agent) && a.Name == TerminalAccountName {
		return a.Agent.Display()
	}
	return a.Name
}

func (s *State) SignInWho(id ID) string {
	if acc, ok := s.Account(id); ok && acc.Name != "" {
		return acc.SignInName()
	}
	return "its account"
}

func (s *State) SignInStepWords(w StartSignIn) string {
	return "Sign in to " + s.SignInWho(w.Account) + " " + s.SignInPlaceWords(w.Place)
}

func (s *State) NotSignedInWords(w StartSignIn) string {
	return s.SignInWho(w.Account) + " isn't signed in " + s.SignInPlaceWords(w.Place)
}

type SignInNeed struct {
	Words string
	Now   bool
}

func (s *State) SignInNeedOf(acc Account, p SignInPlace) (SignInNeed, bool) {
	if p == SignInThisMac || !acc.SignsInItself() || s.SignedIn(acc.ID, p) {
		return SignInNeed{}, false
	}
	if id, remote := p.RemEnv(); remote && (!s.PlaceIn(id).PlansSignInHere() || !s.SignInKnownOut(acc.ID, p)) {
		return SignInNeed{}, false
	}
	step, off := s.SignInStepWords(StartSignIn{Account: acc.ID, Place: p}), s.SignInPlaceOff(p) != ""
	if off {
		step = "The start asks you to s" + step[1:]
	}
	why := "A plan signs in once in each place."
	switch {
	case p != SignInSandboxes:
	case acc.Way == WayTerminal:
		why = s.sandboxLacksMacSignIn(acc)
	default:
		why = "One sign-in covers every sandbox on this Mac."
	}
	looked := p != SignInSandboxes || s.SandboxSignIn != SandboxSignInWhere{}
	return SignInNeed{Words: step + ". " + why, Now: looked && !off}, true
}

func (s *State) SignInStep(w StartSignIn) StartStep {
	return StartStep{Name: s.SignInStepWords(w), SignIn: true}
}

func (s *State) SignInReadWords(p SignInPlace) string {
	return "Checking the sign-in " + s.SignInPlaceWords(p)
}

func (st AgentStart) ReadSignIn(words string, began time.Time) AgentStart {
	at := slices.IndexFunc(st.Steps, func(x StartStep) bool { return x.State == StepTodo })
	if at < 0 {
		at = len(st.Steps)
	}
	st.Steps = slices.Insert(slices.Clone(st.Steps), at, StartStep{Name: words, State: StepNow, Began: began})
	return st
}

func (st AgentStart) SignInWasRead(words string, now time.Time) AgentStart {
	st.Steps = slices.Clone(st.Steps)
	for i := range st.Steps {
		if st.Steps[i].Name == words && st.Steps[i].State == StepNow {
			st.Steps[i].State, st.Steps[i].Took = StepDone, max(now.Sub(st.Steps[i].Began), 0)
		}
	}
	return st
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
