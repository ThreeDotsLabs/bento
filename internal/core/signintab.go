package core

import (
	"slices"
	"strings"
	"time"
)

const PaneSignIn PaneKind = "sign-in"

func SignInTabTitle(acc Account) string { return "Sign in · " + acc.Name }

func (s *State) SignInTabOf(accountID ID) (Worktree, Tab, bool) {
	for _, sp := range s.Spaces {
		for _, wt := range sp.Worktrees {
			for _, t := range wt.Tabs {
				if len(t.Panes) == 1 && t.Panes[0].Kind == PaneSignIn && t.Panes[0].SignIn == accountID {
					return wt, t, true
				}
			}
		}
	}
	return Worktree{}, Tab{}, false
}

type SignInEnded struct {
	AccountID ID
	Signed    bool
}

func (SignInEnded) isCommand() {}

type SignInToAdd struct{ Account Account }

func (SignInToAdd) isCommand() {}

type SignInTabView struct {
	Account      Account
	Program      string
	Mac          bool
	Adding       bool
	State        SignInTabState
	Started      time.Time
	Link         string
	Email, Org   string
	Agents       []string
	CloseAt      time.Time
	Why, Details string
}

type SignInTabState int

const (
	SignInWaiting SignInTabState = iota
	SignInDone
	SignInOther
	SignInStopped
	SignInUnread
)

func (a *applier) applySignInTab(cmd Command) error {
	switch c := cmd.(type) {
	case SignInAgain:
		return a.signInAgain(c)
	case SignInToAdd:
		return a.signInToAdd(c)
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
	return a.openSignInTab(acc)
}

func (a *applier) signInToAdd(c SignInToAdd) error {
	acc := c.Account
	acc.Name = strings.TrimSpace(acc.Name)
	if acc.ID == "" {
		return ValidationError{"the account to add has no id for its sign-in tab"}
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
	return a.openSignInTab(acc)
}

func (a *applier) openSignInTab(acc Account) error {
	if wt, t, ok := a.s.SignInTabOf(acc.ID); ok {
		sp, _ := a.s.worktree(wt.ID)
		a.setSelection(sp.ID, wt.ID, t.ID)
		return nil
	}
	sp, wt, at := a.signInPlace()
	if wt == nil {
		return ValidationError{"open a space first: the sign-in runs in a tab"}
	}
	tab := Tab{ID: a.s.newID("tab"), Title: SignInTabTitle(acc), Renamed: true}
	a.insertTab(wt, tab, PaneSignIn, "", "", "", at, nil)
	for i := range wt.Tabs {
		if wt.Tabs[i].ID == tab.ID {
			wt.Tabs[i].Panes[0].SignIn = acc.ID
		}
	}
	a.setSelection(sp.ID, wt.ID, tab.ID)
	return nil
}

func (a *applier) signInPlace() (*Space, *Worktree, int) {
	if sp, wt, t := a.s.tab(a.s.ShownTab()); t != nil {
		return sp, wt, slices.IndexFunc(wt.Tabs, func(x Tab) bool { return x.ID == t.ID }) + 1
	}
	if w, ok := a.s.ActiveWorktree(); ok {
		sp, wt := a.s.worktree(w.ID)
		return sp, wt, -1
	}
	return nil, nil, -1
}
