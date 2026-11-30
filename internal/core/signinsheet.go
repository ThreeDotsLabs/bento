package core

import (
	"strings"
	"time"
)

const PaneSignIn PaneKind = "sign-in"

type SignInAgain struct {
	AccountID ID
	Typed     bool
	From      SignInFrom
}

type SignInFrom int

const (
	SignInFromUnsaid SignInFrom = iota
	SignInFromAccounts
	SignInFromBalloon
	SignInFromNewSpace
	SignInFromConcierge
	SignInFromConciergeLogin
	SignInFromAgentLogin
	SignInFromStartScreen
)

func (SignInAgain) isCommand() {}

type SignInToAdd struct {
	Account Account
	From    SignInFrom
}

func (SignInToAdd) isCommand() {}

type CloseSignIn struct{}

func (CloseSignIn) isCommand() {}

type SignInEnded struct {
	AccountID ID
	Signed    bool
}

func (SignInEnded) isCommand() {}

type SignInOpened struct {
	AccountID ID
	Typed     bool
	From      SignInFrom
}

type SignInClosed struct{ AccountID ID }

type SignInView struct {
	Account          Account
	Program          string
	Mac              bool
	Adding           bool
	State            SignInState
	Running          bool
	Started          time.Time
	Link             string
	Email, Org, Plan string
	Outside          bool
	Concierge        bool
	Agents           []string
	CloseAt          time.Time
	Why, Details     string
	Checked          SignInChecked
	Limit            string
	LimitResets      time.Time
	Trouble          SignInTrouble
	SignedAt         time.Time
	Phase            SignInPhase
	ClaudeLine       string
	Ending           SignInEnding
	EndedAt          time.Time
	FlashAt          time.Time
	ConfigDir        string
	Alone            bool
}

type SignInPhase int

const (
	PhaseStarting SignInPhase = iota
	PhaseOpened
	PhasePasted
	PhaseBadCode
	PhaseKeychainWait
	PhaseStopping
)

type SignInEnding int

const (
	EndedPlain SignInEnding = iota
	EndedAnthropic
	EndedError
	EndedBento
)

type SignInState int

const (
	SignInWaiting SignInState = iota
	SignInDone
	SignInOther
	SignInStopped
	SignInUnread
	SignInChecking
	SignInAlready
	SignInTimedOut
	SignInNoProgram
	SignInKeychain
	SignInVerifying
	SignInNotReached
)

func (a *applier) applySignIn(cmd Command) error {
	switch c := cmd.(type) {
	case SignInAgain:
		return a.signInAgain(c)
	case SignInToAdd:
		return a.signInToAdd(c)
	case ReadSignInAgain:
		if _, ok := a.s.Account(c.AccountID); !ok {
			return NotFoundError{"account", c.AccountID}
		}
		a.emit(SignInReadAsked{AccountID: c.AccountID})
		return nil
	case CloseSignIn:
		if id := a.s.SignIn; id != "" {
			a.s.SignIn = ""
			a.emit(SignInClosed{AccountID: id})
		}
		return nil
	case SignInEnded:
		for i := range a.s.Notices {
			if n := &a.s.Notices[i]; n.Kind == AccountKeyNotice && n.AccountID == c.AccountID {
				n.Hidden = false
			}
		}
		if c.Signed {
			return a.apply(AccountKeyCame{AccountID: c.AccountID})
		}
		a.emit(NoticesChanged{})
		return nil
	}
	return ErrUnknownCommand
}

func (a *applier) signInAgain(c SignInAgain) error {
	acc, ok := a.s.Account(c.AccountID)
	if !ok {
		return NotFoundError{"account", c.AccountID}
	}
	if !acc.BrowserSignIn() {
		return ValidationError{acc.Name + " has no browser sign-in: its key comes " + string(acc.Way)}
	}
	for i := range a.s.Notices {
		if n := &a.s.Notices[i]; n.Kind == AccountKeyNotice && n.AccountID == acc.ID {
			n.Hidden = true
			a.emit(NoticesChanged{})
		}
	}
	a.openSignIn(acc.ID, c.Typed, c.From)
	return nil
}

func (a *applier) signInToAdd(c SignInToAdd) error {
	acc := c.Account
	acc.Name = strings.TrimSpace(acc.Name)
	if acc.ID == "" {
		return ValidationError{"the account to add has no id for its sign-in"}
	}
	if old, ok := a.s.Account(acc.ID); ok {
		return ValidationError{old.Name + " is added already"}
	}
	if acc.Way != WayBrowser || !acc.BrowserSignIn() {
		return ValidationError{acc.Name + " has no browser sign-in: its key comes " + string(acc.Way)}
	}
	if err := a.s.ValidateAccount(acc); err != nil {
		return err
	}
	a.openSignIn(acc.ID, false, c.From)
	return nil
}

func (a *applier) openSignIn(id ID, typed bool, from SignInFrom) {
	if old := a.s.SignIn; old != "" && old != id {
		a.s.SignIn = ""
		a.emit(SignInClosed{AccountID: old})
	}
	a.s.SignIn = id
	a.emit(SignInOpened{AccountID: id, Typed: typed, From: from})
}

func (SignInOpened) isEvent() {}
func (SignInClosed) isEvent() {}
