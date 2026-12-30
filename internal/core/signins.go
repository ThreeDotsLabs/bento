package core

import (
	"strings"
	"time"
)

type SignInPlace string

const (
	SignInThisMac   SignInPlace = "mac"
	SignInSandboxes SignInPlace = "sandboxes"
)

const signInRemEnv = "remote/"

func SignInOnRemEnv(remEnv ID) SignInPlace { return SignInPlace(signInRemEnv + string(remEnv)) }

func (p SignInPlace) RemEnv() (ID, bool) {
	id, ok := strings.CutPrefix(string(p), signInRemEnv)
	return ID(id), ok && id != ""
}

type SignInReading struct {
	SignedIn     bool      `json:"signedIn,omitempty"`
	Email        string    `json:"email,omitempty"`
	OrgID        string    `json:"orgId,omitempty"`
	OrgName      string    `json:"orgName,omitempty"`
	Subscription string    `json:"subscription,omitempty"`
	At           time.Time `json:"at,omitzero"`
}

func (r SignInReading) sameAs(o SignInReading) bool {
	r.At, o.At = time.Time{}, time.Time{}
	return r == o
}

func (a Account) SignsInItself() bool {
	return a.Agent.Name() == AgentClaude.Name() && a.Kind == AccountPlan
}

type ReportSignIn struct {
	AccountID ID
	Place     SignInPlace
	Reading   SignInReading
	Cause     SignInCause
	Pane      ID
}

type SignInChanged struct {
	AccountID ID
	Place     SignInPlace
}

func (ReportSignIn) isCommand() {}
func (SignInChanged) isEvent()  {}

func (a *applier) applySignIns(cmd Command) error {
	switch c := cmd.(type) {
	case ReportSignIn:
		a.reportSignIn(c)
		return nil
	}
	return ErrUnknownCommand
}

func (a *applier) reportSignIn(c ReportSignIn) {
	acc, ok := a.s.Account(c.AccountID)
	if !ok || !acc.SignsInItself() || c.Place == "" {
		return
	}
	old, had := a.s.SignInAt(c.AccountID, c.Place)
	if a.s.SignIns == nil {
		a.s.SignIns = map[ID]map[SignInPlace]SignInReading{}
	}
	places := a.s.SignIns[c.AccountID]
	if places == nil {
		places = map[SignInPlace]SignInReading{}
		a.s.SignIns[c.AccountID] = places
	}
	places[c.Place] = c.Reading
	if _, trouble := a.s.SignInTroubleAt(c.AccountID, c.Place); trouble {
		delete(a.s.SignInTroubles[c.AccountID], c.Place)
		if had && old.sameAs(c.Reading) {
			a.emit(SignInChanged{AccountID: c.AccountID, Place: c.Place})
		}
	}
	if !had || !old.sameAs(c.Reading) {
		a.emit(SignInChanged{AccountID: c.AccountID, Place: c.Place})
		a.signInChanged(acc, c, old, had)
	}
	a.signedInMoves(c.AccountID, c.Place)
	a.refusedRead(c)
}

func (s *State) SignInAt(account ID, p SignInPlace) (SignInReading, bool) {
	r, ok := s.SignIns[account][p]
	return r, ok
}

func (s *State) SignedIn(account ID, p SignInPlace) bool {
	r, _ := s.SignInAt(account, p)
	return r.SignedIn
}

func (s *State) SignInPlaceOfPane(paneID ID) (SignInPlace, bool) {
	sp, wt, p, ok := s.Pane(paneID)
	if !ok {
		return "", false
	}
	if pl := s.WorktreePlace(wt); pl.remote() {
		return SignInOnRemEnv(pl.remEnv), true
	}
	sandboxed := s.RunsSandboxed(paneID)
	if p.Kind == PaneShell {
		sandboxed = p.InSandbox && sp.Sandbox.On()
	}
	if sandboxed {
		return SignInSandboxes, true
	}
	return SignInThisMac, true
}

func (s *State) PlanName(id ID) string {
	if p := s.AccountMeter(id).Plan; p != "" {
		return p
	}
	for _, place := range []SignInPlace{SignInThisMac, SignInSandboxes} {
		if r, _ := s.SignInAt(id, place); r.SignedIn {
			if sub := strings.TrimSpace(r.Subscription); sub != "" {
				return strings.ToUpper(sub[:1]) + sub[1:]
			}
		}
	}
	return ""
}
