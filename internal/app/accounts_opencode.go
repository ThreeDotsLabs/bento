package app

import (
	"slices"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/core"
)

func (a *App) bindingFor(paneID core.ID, p core.Provider) (keyBinding, bool) {
	a.keys.mu.Lock()
	defer a.keys.mu.Unlock()
	if bs, ok := a.keys.providers[paneID]; ok {
		b, ok := bs[p]
		return b, ok
	}
	b, ok := a.keys.panes[paneID]
	return b, ok
}

func (a *App) bindProviders(paneID core.ID, bs map[core.Provider]keyBinding) {
	a.keys.mu.Lock()
	defer a.keys.mu.Unlock()
	if a.keys.providers == nil {
		a.keys.providers = map[core.ID]map[core.Provider]keyBinding{}
	}
	a.keys.providers[paneID] = bs
}

func (a *App) unbindProviders(paneID core.ID) {
	a.keys.mu.Lock()
	defer a.keys.mu.Unlock()
	delete(a.keys.providers, paneID)
}

func (a *App) opencodeKeys(paneID core.ID, sp core.Space) (agent.AccountKey, core.Account) {
	a.unbindKey(paneID)
	var k agent.AccountKey
	var first core.Account
	bs := map[core.Provider]keyBinding{}
	for _, p := range core.Providers {
		acc, _, ok := a.State.ProviderAccountFor(paneID, p)
		if !ok {
			continue
		}
		bs[p] = keyBinding{account: acc, dir: expandPath(a.Files, sp.Path), allowed: a.keyScriptAllowed(paneID, sp, acc), proxy: true}
		k.Opencode = append(k.Opencode, string(p))
		if first.ID == "" {
			first = acc
		}
	}
	a.bindProviders(paneID, bs)
	if first.ID != "" {
		a.apply(a.clock(), core.SetPaneAccountRan{PaneID: paneID, ID: first.ID})
	}
	return k, first
}

func (a *App) moveProviderKeys(now time.Time, paneID core.ID) {
	sp, _, _, ok := a.State.Pane(paneID)
	if !ok {
		return
	}
	a.keys.mu.Lock()
	bs := a.keys.providers[paneID]
	a.keys.mu.Unlock()
	var was, want []string
	for _, p := range core.Providers {
		if _, ok := bs[p]; ok {
			was = append(was, string(p))
		}
		if _, _, ok := a.State.ProviderAccountFor(paneID, p); ok {
			want = append(want, string(p))
		}
	}
	if !slices.Equal(was, want) {
		if _, running := a.sessions[paneID]; running {
			a.startAgent(now, paneID, true)
		}
		return
	}
	next := map[core.Provider]keyBinding{}
	for p, b := range bs {
		if acc, _, ok := a.State.ProviderAccountFor(paneID, p); ok && acc.ID != b.account.ID {
			b.account = acc
			b.allowed = a.keyScriptAllowed(paneID, sp, acc)
		}
		next[p] = b
	}
	a.bindProviders(paneID, next)
}
