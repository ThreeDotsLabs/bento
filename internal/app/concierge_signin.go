package app

import (
	"errors"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/concierge"
	"github.com/ThreeDotsLabs/bento/internal/core"
)

const conciergeLookEvery = 5 * time.Second

func (a *App) conciergeSignedIn(now time.Time, fresh bool) bool {
	if a.conc.signedIn {
		a.conc.signedIn = false
		return true
	}
	acc, err := a.conciergeAccount()
	if err != nil || !acc.BrowserSignIn() && !acc.SignsInItself() {
		return true
	}
	a.lookAtConciergeSignIn(now, fresh)
	return false
}

func (a *App) lookAtConciergeSignIn(now time.Time, fresh bool) {
	a.conc.signInFresh = a.conc.signInFresh || fresh
	if a.conc.signInLooking {
		return
	}
	if _, own := core.OwnProviderSignInOf(a.conc.signInAccount); own && a.conc.state == concierge.NoSignIn {
		a.lookAtProviderSignInConcierge(now)
		return
	}
	acc, err := a.conciergeAccount()
	if err != nil {
		return
	}
	a.conc.signInLooking = true
	if a.conc.state != concierge.NoSignIn {
		a.conc.state, a.conc.detail = concierge.Checking, ""
	}
	a.background(func() {
		err := a.signInWorks(acc)
		a.post(func() {
			a.conc.signInLooking = false
			if a.conc.session != nil {
				return
			}
			now := a.now()
			if cur, cerr := a.conciergeAccount(); cerr != nil || cur.ID != acc.ID {
				a.conc.state = ""
				a.ensureConcierge(now)
				return
			}
			if err != nil {
				a.conc.state, a.conc.detail, a.conc.signInAccount = concierge.NoSignIn, err.Error(), acc.ID
				a.conc.signInLookAt = now.Add(conciergeLookEvery)
				return
			}
			fresh := a.conc.signInFresh
			a.conc.signInFresh, a.conc.signedIn, a.conc.state = false, true, ""
			a.startConcierge(now, fresh)
		})
	})
}

func (a *App) lookAgainForConcierge(now time.Time) {
	if a.conc.state == concierge.NoSignIn && a.conc.session == nil {
		a.lookAtConciergeSignIn(now, false)
	}
}

func (a *App) conciergeSignInWake() (time.Time, bool) {
	if a.conc.state != concierge.NoSignIn || a.conc.signInLooking || a.conc.session != nil {
		return time.Time{}, false
	}
	return a.conc.signInLookAt, !a.conc.signInLookAt.IsZero()
}

func (a *App) conciergeNoSignIn(v *concierge.Status) {
	if v.State != concierge.NoSignIn {
		return
	}
	acc, ok := a.State.Account(a.conc.signInAccount)
	if !ok {
		return
	}
	acc = ownSignInNamed(acc)
	v.SignInAccount, v.SignInAccountID = acc.Name, string(acc.ID)
	def, ok := a.State.DefaultAccount(acc.Agent)
	v.NewAgentsToo = ok && def.ID == acc.ID
}

func (a *App) signInCame(now time.Time) {
	a.signInLooks = nil
	a.lookAgainForConcierge(now)
}

func (a *App) conciergeWaitsOn(id core.ID) bool {
	if a.conc.state == concierge.NoSignIn && a.conc.signInAccount == id {
		return true
	}
	acc, err := a.conciergeAccount()
	return err == nil && acc.ID == id && a.ConciergeDir != ""
}

type signInLook struct {
	at      time.Time
	why     string
	unread  bool
	looking bool
}

func (a *App) ReadsSignIns() bool { return a.ClaudeSignIns != nil }

func (a *App) SignInLooked(id core.ID) bool {
	if _, own := core.OwnProviderSignInOf(id); own {
		_, known := a.providerSignedIn()
		return known
	}
	acc, ok := a.State.Account(id)
	if !ok || !acc.BrowserSignIn() {
		return true
	}
	l := a.signInLooks[id]
	return l != nil && !l.at.IsZero()
}

func (a *App) SignInProblem(id core.ID) string {
	if _, own := core.OwnProviderSignInOf(id); own {
		return a.providerSignInProblem(id)
	}
	acc, ok := a.State.Account(id)
	if !ok || !acc.BrowserSignIn() {
		return ""
	}
	if a.signInLooks == nil {
		a.signInLooks = map[core.ID]*signInLook{}
	}
	l := a.signInLooks[id]
	if l == nil {
		l = &signInLook{}
		a.signInLooks[id] = l
	}
	if now := a.clock(); !l.looking && (l.at.IsZero() || now.Sub(l.at) >= conciergeLookEvery) {
		l.looking = true
		a.background(func() {
			err := a.signInWorks(acc)
			a.post(func() {
				l.looking, l.at, l.why, l.unread = false, a.clock(), "", false
				if unread := (signInUnread{}); errors.As(err, &unread) {
					l.why, l.unread = err.Error(), true
				} else if isSignInMissing(err) {
					l.why = err.Error()
				}
				a.signInChanged()
			})
		})
	}
	if l.unread {
		return ""
	}
	return l.why
}

func (a *App) SignInUnread(id core.ID) string {
	if l := a.signInLooks[id]; l != nil && l.unread {
		return l.why
	}
	return ""
}
