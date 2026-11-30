package core

import (
	"strings"
	"time"
)

type SignInTrouble struct {
	Keychain    KeychainReason
	Words       string
	Place       string
	RanOut      time.Time
	Renewal     string
	RenewAgain  time.Time
	Missing     bool
	SignedAt    time.Time
	ReadAgainAt time.Time
}

type KeychainReason int

const (
	KeychainRead KeychainReason = iota
	KeychainLocked
	KeychainDenied
	KeychainOther
)

type SignInChecked int

const (
	CheckNotYet SignInChecked = iota
	CheckWorks
	CheckAtLimit
	CheckRefused
	CheckCouldnt
)

type troubleStep int

const (
	stepSignIn troubleStep = iota
	stepUnlock
	stepAllow
	stepKeychainOther
	stepRenew
	stepNotReached
)

func (t SignInTrouble) step() troubleStep {
	switch {
	case t.Keychain == KeychainLocked:
		return stepUnlock
	case t.Keychain == KeychainDenied:
		return stepAllow
	case t.Keychain == KeychainOther:
		return stepKeychainOther
	case t.Renewal != "":
		return stepRenew
	case !t.SignedAt.IsZero() && !t.RanOut.IsZero() && t.SignedAt.After(t.RanOut):
		return stepNotReached
	}
	return stepSignIn
}

func (t SignInTrouble) TryAgain() bool {
	s := t.step()
	return s == stepUnlock || s == stepAllow || s == stepKeychainOther
}

func (t SignInTrouble) NotReached() bool { return t.step() == stepNotReached }

func DayOf(t time.Time) string { return t.Local().Format("2 Jan") }

func ClockOf(t time.Time) string { return t.Local().Format("15:04") }

func (t SignInTrouble) RefusedWhy(why string) string {
	switch t.step() {
	case stepUnlock:
		return "the login Keychain is locked"
	case stepAllow:
		return "the Keychain was told Deny"
	case stepKeychainOther:
		return "bento couldn't read it from the Keychain"
	case stepNotReached:
		return "you signed in at " + ClockOf(t.SignedAt) + ", but bento still reads a sign-in that ran out on " + DayOf(t.RanOut)
	}
	return why
}

func (t SignInTrouble) Step() string {
	switch t.step() {
	case stepUnlock:
		return "Unlock the login Keychain (Keychain Access, or log out and in again), then Try Again."
	case stepAllow:
		return "The Keychain asked whether bento may read Claude Code's sign-in and was told Deny: Try Again and choose Always Allow."
	case stepKeychainOther:
		return "The Keychain said: " + strings.TrimSuffix(t.Words, ".") + ". Sign In Again… writes a new one."
	case stepNotReached:
		return "bento read " + t.Place + ". Settings › Accounts says what to do."
	}
	return ""
}

func (t SignInTrouble) AgentLine(name, why string) string {
	why = strings.TrimSuffix(why, ".")
	switch t.step() {
	case stepUnlock:
		return name + " can't work: the login Keychain is locked. Unlock it (Keychain Access, or log out and in again), then Try Again on bento's balloon, or Settings › Accounts."
	case stepAllow:
		return name + " can't work: the Keychain asked whether bento may read Claude Code's sign-in and was told Deny. Try Again on bento's balloon and choose Always Allow, or Settings › Accounts."
	case stepKeychainOther:
		return name + " can't work: " + why + ". Sign In Again… on bento's balloon writes a new one, or Settings › Accounts."
	case stepRenew:
		return "bento couldn't renew " + name + ": " + strings.TrimSuffix(t.Renewal, ".") + ". bento tries again in a minute; Sign In Again… is on bento's balloon, or Settings › Accounts."
	case stepNotReached:
		return "You signed in at " + ClockOf(t.SignedAt) + ", but bento still reads a sign-in that ran out on " + DayOf(t.RanOut) + " (" + t.Place + "). Settings › Accounts says what to do."
	}
	return name + " can't work: " + why + ". Sign in on bento's balloon, or Settings › Accounts."
}

type SignInLast struct {
	At      time.Time
	Works   bool
	Why     string
	Trouble SignInTrouble
	Waiting []ID
}

type ClaudeAuth struct {
	LoggedIn          bool
	Method, KeySource string
	Email             string
	ConfigDir         string
	ConfigSet         bool
}
