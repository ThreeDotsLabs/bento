package app

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/analytics"
	"github.com/ThreeDotsLabs/bento/internal/core"
)

type addDraft struct {
	account core.Account
}

func (a *App) AddAccountSignIn(now time.Time, acc core.Account) error {
	acc.Name = strings.TrimSpace(acc.Name)
	acc.ID = ""
	for id, d := range a.addDrafts {
		if open := a.signIn != nil && a.signIn.draft == id; open && d.account.Agent.Name() == acc.Agent.Name() && strings.EqualFold(d.account.Name, acc.Name) {
			acc.ID = id
		}
	}
	fresh := acc.ID == ""
	if fresh {
		acc.ID = core.ID(fmt.Sprintf("adding-%d", now.UnixNano()))
		for _, taken := a.addDrafts[acc.ID]; taken; _, taken = a.addDrafts[acc.ID] {
			acc.ID += "x"
		}
		if a.addDrafts == nil {
			a.addDrafts = map[core.ID]addDraft{}
		}
		a.addDrafts[acc.ID] = addDraft{account: acc}
	}
	if err := a.Dispatch(now, core.SignInToAdd{Account: acc, From: core.SignInFromAccounts}); err != nil {
		if fresh {
			delete(a.addDrafts, acc.ID)
		}
		return err
	}
	return nil
}

func (a *App) addAccountOf(id core.ID) (acc core.Account, adding, ok bool) {
	if acc, ok := a.State.Account(id); ok {
		return acc, false, true
	}
	d, ok := a.addDrafts[id]
	return d.account, ok, ok
}

func (a *App) addSignedIn(now time.Time, r *sheetRun, keep func(core.Account) error) (core.Account, error) {
	defer a.acting(analytics.You)()
	draft := r.view.Account
	add := draft
	add.ID = ""
	if err := a.Dispatch(now, core.AddAccount{Account: add}); err != nil {
		return core.Account{}, fmt.Errorf("bento couldn't add %s: %w", draft.Name, err)
	}
	acc, ok := a.State.AccountNamed("", draft.Agent, draft.Name)
	if !ok {
		return core.Account{}, fmt.Errorf("bento couldn't find %s after adding it", draft.Name)
	}
	if err := keep(acc); err != nil {
		_ = a.Dispatch(now, core.RemoveAccount{ID: acc.ID})
		return core.Account{}, err
	}
	r.view.Account = acc
	return acc, nil
}

func (a *App) adoptCodexDraft(draft string, id core.ID) error {
	home := filepath.Join(a.Accounts.CodexHomes, string(id))
	if err := a.Files.Rename(draft, home); err != nil {
		return fmt.Errorf("bento couldn't keep Codex's sign-in: %w", err)
	}
	return a.linkCodexHome(home)
}

func signInNotKept(err error) string {
	var refused *storeRefused
	if errors.As(err, &refused) {
		return secretFailed("bento couldn't keep the sign-in in the Keychain", err)
	}
	return errLine(err) + " · nothing kept"
}
