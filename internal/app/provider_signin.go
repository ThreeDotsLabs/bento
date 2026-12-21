package app

import (
	"context"
	"log/slog"
	"slices"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/concierge"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/said"
)

const providerReadFor = 30 * time.Second

type providerConns struct {
	list    []core.ProviderConnection
	at      time.Time
	looking bool
	triedAt time.Time
}

func notSignedInHere(kind core.AgentKind) string {
	f, _ := core.FactsOf(kind)
	return f.Display + " isn't signed in on this Mac"
}

func ownSignInNamed(acc core.Account) core.Account {
	if kind, own := core.OwnProviderSignInOf(acc.ID); own {
		acc.Name = core.OwnProviderSignInName(kind)
	}
	return acc
}

func (a *App) bentoProviderAccounts() []core.ProviderConnection {
	var out []core.ProviderConnection
	for _, p := range core.Providers {
		if acc, ok := a.State.DefaultProviderAccount(p); ok {
			out = append(out, core.ProviderConnection{ID: "bento:" + string(acc.ID), Name: acc.Name, How: core.ConnectedThroughBento})
		}
	}
	return out
}

func (a *App) readProviderConns() func(context.Context) ([]core.ProviderConnection, error) {
	read, mac := a.ReadOwnSignIns, a.opencodeMacLaunch()
	return func(ctx context.Context) ([]core.ProviderConnection, error) {
		if read == nil {
			return []core.ProviderConnection{}, nil
		}
		return read(ctx, mac)
	}
}

func (a *App) providerConnsNow() ([]core.ProviderConnection, bool) {
	c := &a.providerConns
	now := a.clock()
	fresh := !c.at.IsZero() && now.Sub(c.at) < opencodeCredsEvery
	if !fresh && !c.looking && (c.triedAt.IsZero() || now.Sub(c.triedAt) >= opencodeCredsEvery) {
		a.lookAtProviderConns()
	}
	return c.list, !c.at.IsZero()
}

func (a *App) lookAtProviderConns(after ...func(list []core.ProviderConnection, err error)) {
	c := &a.providerConns
	c.looking = true
	read := a.readProviderConns()
	a.background(func() {
		ctx, cancel := context.WithTimeout(context.Background(), providerReadFor)
		list, err := read(ctx)
		cancel()
		a.post(func() {
			c.looking, c.triedAt = false, a.clock()
			if err != nil {
				slog.Info("reading the agent's own sign-ins on this Mac", "err", err)
			} else {
				c.list, c.at = list, a.clock()
			}
			for _, f := range after {
				f(list, err)
			}
			a.signInChanged()
			a.lookAgainForConcierge(a.now())
		})
	})
}

func (a *App) providerSignedIn() (signed, known bool) {
	if len(a.bentoProviderAccounts()) > 0 {
		return true, true
	}
	list, known := a.providerConnsNow()
	return len(list) > 0, known
}

func (a *App) providerSignInProblem(id core.ID) string {
	kind, _ := core.OwnProviderSignInOf(id)
	if signed, known := a.providerSignedIn(); known && !signed {
		return notSignedInHere(kind)
	}
	return ""
}

func (a *App) OwnSignIns(id core.ID) []core.ProviderConnection {
	if _, own := core.OwnProviderSignInOf(id); !own {
		return nil
	}
	list, _ := a.providerConnsNow()
	return append(slices.Clone(list), a.bentoProviderAccounts()...)
}

func (a *App) providerSignInStarted(r *sheetRun) {
	gen := r.gen
	c := &a.providerConns
	r.before, r.beforeRead, r.ended = c.list, false, nil
	if !c.at.IsZero() && a.clock().Sub(c.at) < opencodeCredsEvery {
		r.beforeRead = true
		return
	}
	a.lookAtProviderConns(func(list []core.ProviderConnection, err error) {
		if a.signIn != r || r.gen != gen {
			return
		}
		if err == nil {
			r.before = list
		}
		r.beforeRead = true
		if r.ended != nil {
			a.providerSignInEnded(r, *r.ended)
		}
	})
}

func (a *App) providerSignInEnded(r *sheetRun, code int) {
	if !r.beforeRead {
		r.ended = &code
		return
	}
	gen := r.gen
	before := r.before
	kind, _ := core.OwnProviderSignInOf(r.view.Account.ID)
	f, _ := core.FactsOf(kind)
	a.lookAtProviderConns(func(list []core.ProviderConnection, err error) {
		if a.signIn != r || r.gen != gen || r.view.State != core.SignInWaiting {
			return
		}
		now := a.clock()
		changed := len(newConns(before, list)) > 0
		if r.view.SignOut {
			changed = len(newConns(list, before)) > 0
		}
		switch {
		case err != nil:
			a.stopSignIn(now, r, "bento couldn't read "+f.Display+"'s sign-ins: "+said.Of(err))
		case changed && r.view.SignOut:
			a.opencodeCreds.at = time.Time{}
			r.view.Connected = names(list)
			a.signedIn(now, r, "")
		case changed:
			a.opencodeCreds.at = time.Time{}
			r.view.Connected = names(newConns(before, list))
			a.signedIn(now, r, "")
		case code != 0 && code != f.ProviderLoginCancelled:
			a.endSignInRun(r)
			r.view.State, r.view.Ending, r.view.EndedAt = core.SignInStopped, core.EndedError, now
			a.countSignIn(r)
			a.apply(now, core.SignInEnded{AccountID: r.view.Account.ID})
			a.signInChanged()
		case r.view.SignOut:
			a.stopSignIn(now, r, f.Display+" signed nothing out · nothing changed")
		default:
			a.stopSignIn(now, r, f.Display+" ended without a new sign-in · nothing changed")
		}
	})
}

func keptSignIn(conns []core.ProviderConnection) bool {
	return slices.ContainsFunc(conns, func(c core.ProviderConnection) bool { return !c.Env })
}

func newConns(before, after []core.ProviderConnection) []core.ProviderConnection {
	var out []core.ProviderConnection
	for _, c := range after {
		if !slices.ContainsFunc(before, func(b core.ProviderConnection) bool { return b.ID == c.ID }) {
			out = append(out, c)
		}
	}
	return out
}

func names(list []core.ProviderConnection) []string {
	out := make([]string, 0, len(list))
	for _, c := range list {
		if !slices.Contains(out, c.Name) {
			out = append(out, c.Name)
		}
	}
	return out
}

func (a *App) providerSignInConciergeWaits(now time.Time) {
	kind := a.State.ConciergeKind()
	id, _ := core.OwnProviderSignIn(kind)
	a.conc.state, a.conc.detail, a.conc.signInAccount = concierge.NoSignIn, notSignedInHere(kind), id
	a.conc.signInLookAt = now.Add(conciergeLookEvery)
}

func (a *App) lookAtProviderSignInConcierge(now time.Time) {
	list, known := a.providerConnsNow()
	if len(a.bentoProviderAccounts()) > 0 || known && keptSignIn(list) {
		a.conc.state, a.conc.detail = "", ""
		a.startConcierge(now, false)
		return
	}
	a.conc.signInLookAt = now.Add(conciergeLookEvery)
}
