package core

import (
	"slices"

	"github.com/ThreeDotsLabs/bento/internal/oswords"
)

type SignInRow struct {
	Place      SignInPlace
	Words      string
	Read       bool
	Reading    SignInReading
	Differs    bool
	Want       string
	Answers    []SignInAnswer
	Known      ID
	Waiting    []ID
	Running    []ID
	Trouble    SignInReadTrouble
	HasTrouble bool
	SignIn     PlanSignIn
	SigningIn  bool
	Unreached  bool
}

func (r SignInRow) SignedIn() bool { return r.Reading.SignedIn }

func (r SignInRow) Needed() bool { return len(r.Waiting) > 0 || len(r.Running) > 0 }

func (s *State) signInPlaceRowWords(p SignInPlace) string {
	switch p {
	case SignInThisMac:
		return "This Mac"
	case SignInSandboxes:
		return "Sandboxes on this Mac"
	}
	if id, ok := p.RemEnv(); ok {
		return s.PlaceIn(id).Name
	}
	return string(p)
}

func (s *State) SignInRows(account ID) []SignInRow {
	acc, ok := s.Account(account)
	if !ok || !acc.SignsInItself() {
		return nil
	}
	var out []SignInRow
	for _, p := range s.SignInPlaces() {
		row := s.signInRow(acc, p)
		if row.SignedIn() || row.Needed() || row.SigningIn {
			out = append(out, row)
		}
	}
	return out
}

func (s *State) signInRow(acc Account, p SignInPlace) SignInRow {
	r, read := s.SignInAt(acc.ID, p)
	row := SignInRow{Place: p, Words: s.signInPlaceRowWords(p), Read: read, Reading: r}
	row.Want, row.Differs = s.SignInDiffers(acc.ID, p)
	row.Answers, row.Known = s.signInAnswers(acc, p)
	row.Trouble, row.HasTrouble = s.SignInTroubleAt(acc.ID, p)
	if id, remote := p.RemEnv(); remote {
		row.Unreached = s.signInUnreached(id)
	}
	row.Waiting = s.PanesWaitingForSignIn(acc.ID, p)
	row.Running = slices.DeleteFunc(s.PanesOnIn(acc.ID, p), func(id ID) bool { return slices.Contains(row.Waiting, id) })
	for _, x := range s.PlanSignIns {
		if x.Account == acc.ID && x.Place == p && (x.Running() || !x.SignOut) {
			row.SignIn, row.SigningIn = x, true
		}
	}
	return row
}

func (s *State) SignInPlaces() []SignInPlace {
	out := []SignInPlace{SignInThisMac, SignInSandboxes}
	for _, h := range s.Settings.RemEnvs {
		out = append(out, SignInOnRemEnv(h.ID))
	}
	return out
}

func (s *State) SignInSomewhereElse(account ID) []SignInPlace {
	rows := s.SignInRows(account)
	var out []SignInPlace
	for _, p := range s.SignInPlaces() {
		if !slices.ContainsFunc(rows, func(r SignInRow) bool { return r.Place == p }) {
			out = append(out, p)
		}
	}
	return out
}

func (s *State) SignInPlaceOff(p SignInPlace) string {
	if why := s.signInPlaceRefused(p); why != "" {
		return why
	}
	if p == SignInSandboxes {
		return s.SandboxSignIn.Off
	}
	return ""
}

func (s *State) SignInOff(acc Account, p SignInPlace) string {
	if why := s.SignInPlaceOff(p); why != "" || p != SignInThisMac {
		return why
	}
	return s.ProgramMissing(acc.Agent)
}

func (s *State) ProgramMissing(kind AgentKind) string {
	f, known := s.FoundAgentOf(kind.Name())
	if !known || f.Path != "" {
		return ""
	}
	why := oswords.Say(kind.Display() + " isn't installed on this Mac.")
	if line := AgentInstallLine(kind.Name()); line != "" {
		why += " Install it with " + line + ", then come back to bento."
	}
	return why
}
