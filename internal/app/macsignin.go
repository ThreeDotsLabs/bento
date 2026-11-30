package app

import (
	"context"
	"errors"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/claudestore"
	"github.com/ThreeDotsLabs/bento/internal/core"
)

type readKept struct {
	short, read error
}

func (e readKept) Error() string   { return e.short.Error() }
func (e readKept) Unwrap() []error { return []error{e.short, e.read} }

func keepRead(short, err error) error {
	var store *claudestore.Error
	var ran *ranOut
	var renew *renewFailed
	switch {
	case errors.As(err, &renew):
		return readKept{short: short, read: renew}
	case errors.As(err, &ran):
		return readKept{short: short, read: ran}
	case errors.As(err, &store):
		return readKept{short: short, read: store}
	}
	return short
}

type ranOut struct {
	at    time.Time
	place claudestore.Place
}

func (e *ranOut) Error() string { return "it ran out at " + e.at.Format(time.RFC3339) }

func macSignInTrouble(err error) core.SignInTrouble {
	var t core.SignInTrouble
	var renew *renewFailed
	if errors.As(err, &renew) {
		t.Renewal, t.RenewAgain, t.Place = renew.line, renew.again, renew.place.String()
		return t
	}
	var ran *ranOut
	if errors.As(err, &ran) {
		t.RanOut, t.Place = ran.at, ran.place.String()
		return t
	}
	var store *claudestore.Error
	if !errors.As(err, &store) {
		return t
	}
	t.Place = store.Place.String()
	t.Words = store.Why
	switch store.Kind {
	case claudestore.NoItem:
		t.Missing = true
	case claudestore.Locked:
		t.Keychain = core.KeychainLocked
	case claudestore.Denied:
		t.Keychain = core.KeychainDenied
	case claudestore.Other:
		if store.Place.Keychain() {
			t.Keychain = core.KeychainOther
		}
	}
	return t
}

type renewFailed struct {
	line  string
	again time.Time
	place claudestore.Place
}

func (e *renewFailed) Error() string { return e.line }

func (a *App) troubleOf(acc core.Account, err error) core.SignInTrouble {
	if acc.Way != core.WayTerminal || acc.Agent.Name() != string(core.AgentClaude) {
		return core.SignInTrouble{}
	}
	t := macSignInTrouble(err)
	a.keys.mu.Lock()
	t.SignedAt = a.keys.signedAt[acc.ID]
	a.keys.mu.Unlock()
	return t
}

func (a *App) readSignInAgain(id core.ID) {
	acc, ok := a.State.Account(id)
	if !ok {
		return
	}
	a.background(func() {
		_, err := a.sharedSignIn(context.Background(), acc.Agent, true)
		a.post(func() {
			now := a.clock()
			if err == nil {
				a.keys.mu.Lock()
				delete(a.keys.failed, acc.ID)
				a.lastRequestLocked(acc.ID, true, now, core.AccountKeyFailed{}, "")
				a.keys.mu.Unlock()
				a.apply(now, core.AccountKeyCame{AccountID: acc.ID})
				return
			}
			t := a.troubleOf(acc, err)
			t.ReadAgainAt = now
			a.apply(now, core.AccountKeyFailed{AccountID: acc.ID, Why: firstLine(err.Error()), Trouble: t})
		})
	})
}
