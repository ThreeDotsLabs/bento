package app

import (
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
	if err != nil || !acc.BrowserSignIn() {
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
	acc, err := a.conciergeAccount()
	if err != nil {
		return
	}
	a.conc.signInLooking = true
	if a.conc.state != concierge.NoSignIn {
		a.conc.state, a.conc.detail = concierge.Checking, ""
	}
	a.background(func() {
		_, _, err := a.signInWorksFor(acc)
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
			if err != nil && !isSignInMissing(err) {
				a.conc.state, a.conc.detail = concierge.Failed, firstLine(err.Error())
				return
			}
			if err != nil {
				a.conc.state, a.conc.detail, a.conc.signInAccount = concierge.NoSignIn, firstLine(err.Error()), acc.ID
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
	v.SignInAccount, v.SignInAccountID = acc.Name, string(acc.ID)
	def, ok := a.State.DefaultAccount(acc.Agent)
	v.NewAgentsToo = ok && def.ID == acc.ID
}

func (a *App) signInCame(now time.Time) {
	a.signInLooks = nil
	a.lookAgainForConcierge(now)
}

func (a *App) conciergeWaitsOn(id core.ID) bool {
	acc, err := a.conciergeAccount()
	return err == nil && acc.ID == id && a.ConciergeDir != ""
}

type signInLook struct {
	at      time.Time
	why     string
	looking bool
}

func (a *App) SignInProblem(id core.ID) string {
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
			_, _, err := a.signInWorksFor(acc)
			a.post(func() {
				l.looking, l.at, l.why = false, a.clock(), ""
				if isSignInMissing(err) {
					l.why = firstLine(err.Error())
				}
				a.signInChanged()
			})
		})
	}
	return l.why
}
