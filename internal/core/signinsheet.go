package core

import (
	"strings"
	"time"
)

const PaneSignIn PaneKind = "sign-in"

type SignInAgain struct {
	AccountID ID
	From      SignInFrom
}

type SignInFrom int

const (
	SignInFromUnsaid SignInFrom = iota
	SignInFromAccounts
	SignInFromBalloon
	SignInFromNewSpace
	SignInFromConcierge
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
	From      SignInFrom
	SignOut   bool
	RemEnv    ID
}

const SignInTermID ID = "sign-in-sheet"

type SignInClosed struct{ AccountID ID }

type SignInView struct {
	Account    Account
	Program    string
	Mac        bool
	Adding     bool
	State      SignInState
	Running    bool
	Started    time.Time
	Link       string
	Email      string
	Concierge  bool
	Agents     []string
	CloseAt    time.Time
	Why        string
	Phase      SignInPhase
	ClaudeLine string
	Ending     SignInEnding
	EndedAt    time.Time
	FlashAt    time.Time
	SignOut    bool
	Connected  []string
	Terminal   bool
	RemEnv     string
}

type SignInPhase int

const (
	PhaseStarting SignInPhase = iota
	PhaseOpened
	PhasePasted
	PhaseBadCode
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
	SignInStopped
	SignInTimedOut
	SignInNoProgram
)

func (a *applier) applySignIn(cmd Command) error {
	switch c := cmd.(type) {
	case SignInAgain:
		return a.signInAgain(c)
	case SignOutOwnSignIn:
		return a.signOutOwnSignIn(c)
	case SignInToAdd:
		return a.signInToAdd(c)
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
	if acc.SignsInItself() {
		return ValidationError{claudePlanSignsIn(acc.Name)}
	}
	if _, own := OwnProviderSignInOf(acc.ID); !acc.BrowserSignIn() && !own {
		return ValidationError{acc.Name + " has no browser sign-in: its key comes " + string(acc.Way)}
	}
	for i := range a.s.Notices {
		if n := &a.s.Notices[i]; n.Kind == AccountKeyNotice && n.AccountID == acc.ID {
			n.Hidden = true
			a.emit(NoticesChanged{})
		}
	}
	a.openSignIn(acc.ID, c.From)
	return nil
}

func claudePlanSignsIn(name string) string {
	return name + " is a Claude plan: it signs in with claude, from Settings › Accounts"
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
	if acc.Agent.Name() == string(AgentClaude) {
		return ValidationError{claudePlanSignsIn(acc.Name)}
	}
	if acc.Way != WayBrowser || !acc.BrowserSignIn() {
		return ValidationError{acc.Name + " has no browser sign-in: its key comes " + string(acc.Way)}
	}
	if err := a.s.ValidateAccount(acc); err != nil {
		return err
	}
	a.openSignIn(acc.ID, c.From)
	return nil
}

func (a *applier) openSignIn(id ID, from SignInFrom) {
	a.openSignInSheet(SignInOpened{AccountID: id, From: from})
}

func (a *applier) openSignInSheet(ev SignInOpened) {
	if old := a.s.SignIn; old != "" && old != ev.AccountID {
		a.s.SignIn = ""
		a.emit(SignInClosed{AccountID: old})
	}
	a.s.SignIn = ev.AccountID
	a.emit(ev)
}

type SignOutOwnSignIn struct {
	AccountID ID
}

func (SignOutOwnSignIn) isCommand() {}

func (a *applier) signOutOwnSignIn(c SignOutOwnSignIn) error {
	if _, own := OwnProviderSignInOf(c.AccountID); !own {
		return ValidationError{"only an agent's own sign-in on this Mac signs out here"}
	}
	a.openSignInSheet(SignInOpened{AccountID: c.AccountID, From: SignInFromAccounts, SignOut: true})
	return nil
}

func (SignInOpened) isEvent() {}
func (SignInClosed) isEvent() {}
