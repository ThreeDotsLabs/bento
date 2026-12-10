package core

import (
	"strings"
	"time"
)

type SignInTrouble struct {
	Place      string
	RanOut     time.Time
	Renewal    string
	RenewAgain time.Time
	Missing    bool
	SignedAt   time.Time
}

type troubleStep int

const (
	stepSignIn troubleStep = iota
	stepRenew
	stepNotReached
)

func (t SignInTrouble) step() troubleStep {
	switch {
	case t.Renewal != "":
		return stepRenew
	case !t.SignedAt.IsZero() && !t.RanOut.IsZero() && t.SignedAt.After(t.RanOut):
		return stepNotReached
	}
	return stepSignIn
}

func (t SignInTrouble) NotReached() bool { return t.step() == stepNotReached }

func DayOf(t time.Time) string { return t.Local().Format("2 Jan") }

func ClockOf(t time.Time) string { return t.Local().Format("15:04") }

func (t SignInTrouble) RefusedWhy(why string) string {
	switch t.step() {
	case stepNotReached:
		return "you signed in at " + ClockOf(t.SignedAt) + ", but bento still reads a sign-in that ran out on " + DayOf(t.RanOut)
	}
	return why
}

func (t SignInTrouble) Step() string {
	switch t.step() {
	case stepNotReached:
		return "bento read " + t.Place + ". Settings › Accounts says what to do."
	}
	return ""
}

func (t SignInTrouble) AgentLine(name, why string) string {
	why = strings.TrimSuffix(why, ".")
	switch t.step() {
	case stepRenew:
		return "bento couldn't renew " + name + ". " + strings.TrimSuffix(t.Renewal, ".") + ". bento tries again in a minute; Sign In Again… is on bento's balloon, or Settings › Accounts."
	case stepNotReached:
		return "You signed in at " + ClockOf(t.SignedAt) + ", but bento still reads a sign-in that ran out on " + DayOf(t.RanOut) + " (" + t.Place + "). Settings › Accounts says what to do."
	}
	return name + " can't work: " + why + ". Sign in on bento's balloon, or Settings › Accounts."
}
