package app

import (
	"fmt"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/adapters/httpsroute"
	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/concierge"
	"github.com/ThreeDotsLabs/bento/internal/core"
)

func (a *App) conciergeAccount() (core.Account, error) {
	st, _ := a.State.ConciergeRuns()
	if st.Account != "" {
		if acc, ok := a.State.Account(st.Account); ok && acc.Agent.Name() == st.AgentKind().Name() {
			return acc, nil
		}
		return core.Account{}, fmt.Errorf("the Concierge's selected account is unavailable; Settings › Concierge › Account")
	}
	if id := a.State.Concierge.AccountRan; id != "" {
		if acc, ok := a.State.Account(id); ok && acc.Agent.Name() == st.AgentKind().Name() {
			return acc, nil
		}
		return core.Account{}, fmt.Errorf("this conversation's account is unavailable; choose its account in Settings › Concierge")
	}
	acc, ok := a.State.DefaultAccount(st.AgentKind())
	if !ok {
		return core.Account{}, fmt.Errorf("choose an account for %s in Settings › Accounts", st.AgentKind().Display())
	}
	return acc, nil
}

func (a *App) bindConciergeAccount(acc core.Account) agent.AccountKey {
	var key agent.AccountKey
	if acc.Agent == core.AgentCodex {
		key = a.codexKey(core.CallerConcierge, acc, core.Space{})
	} else {
		var bind, proxied bool
		thisMac := a.State.PlaceIn("")
		key, bind, proxied = a.claudeKeyFor(acc, core.AgentClaude, true, thisMac)
		if bind || proxied {
			a.bindKey(core.CallerConcierge, keyBinding{account: acc, allowed: true, proxy: proxied,
				passive: proxied && bindsPassively(acc, core.AgentClaude, thisMac)})
		} else {
			a.unbindKey(core.CallerConcierge)
		}
	}
	a.setTunnelRule(core.CallerConcierge, httpsroute.Anywhere)
	a.apply(a.clock(), core.SetConciergeAccount{AccountID: acc.ID})
	return key
}

func (a *App) moveConciergeAccount(now time.Time) {
	st, _ := a.State.ConciergeRuns()
	if st.AgentKind() == core.AgentOpencode {
		a.bindOpencodeConcierge()
		return
	}
	var acc core.Account
	var ok bool
	if st.Account != "" {
		acc, ok = a.State.Account(st.Account)
	} else {
		acc, ok = a.State.DefaultAccount(st.AgentKind())
	}
	if !ok {
		a.conc.detail = "the selected account is unavailable"
		return
	}
	a.keys.mu.Lock()
	b, bound := a.keys.panes[core.CallerConcierge]
	swaps := bound && b.proxy && !b.passive && !bindsPassively(acc, core.AgentClaude, a.State.PlaceIn(""))
	if swaps {
		b.account = acc
		a.keys.panes[core.CallerConcierge] = b
	}
	a.keys.mu.Unlock()
	if swaps {
		a.apply(now, core.SetConciergeAccount{AccountID: acc.ID})
		return
	}
	if a.conc.session != nil {
		a.conc.state, a.conc.detail = concierge.Failed, "this session uses its own sign-in; restart the Concierge to use the selected account through bento"
		return
	}
	a.apply(now, core.SetConciergeAccount{AccountID: acc.ID})
}
