package app

import (
	"cmp"
	"slices"
	"strings"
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
	k, first := a.bindOpencode(paneID, sp, "")
	if first.ID != "" {
		a.apply(a.clock(), core.SetPaneAccountRan{PaneID: paneID, ID: first.ID})
	}
	return k, first
}

func (a *App) bindOpencode(paneID core.ID, sp core.Space, ran core.ID) (agent.AccountKey, core.Account) {
	a.unbindKey(paneID)
	var k agent.AccountKey
	var first core.Account
	kept, keptOK := a.State.Account(ran)
	bs := map[core.Provider]keyBinding{}
	for _, p := range core.Providers {
		acc, _, ok := a.State.ProviderAccountFor(paneID, p)
		if keptOK && kept.Provider() == p {
			acc, ok = kept, true
		}
		if !ok {
			continue
		}
		bs[p] = keyBinding{account: acc, dir: expandPath(a.Files, sp.Path), agents: spaceAgents(sp), allowed: a.keyScriptAllowed(paneID, sp, acc), refused: a.accountRefused(acc), proxy: true}
		k.Opencode = append(k.Opencode, string(p))
		if names := opencodeGatewayNames(acc); len(names) > 0 {
			if k.OpencodeModels == nil {
				k.OpencodeModels = map[string][]string{}
			}
			k.OpencodeModels[string(p)] = names
		}
		if first.ID == "" {
			first = acc
		}
	}
	a.bindProviders(paneID, bs)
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
		if _, running := a.sessions.lookup(paneID); running && a.State.MoveRefusesRestart(paneID, now) == "" {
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

func opencodeGatewayNames(acc core.Account) []string {
	if acc.Kind != core.AccountGateway {
		return nil
	}
	g := acc.Gateway
	var names []string
	add := func(n string) {
		if n != "" && !slices.Contains(names, n) {
			names = append(names, n)
		}
	}
	add(g.Model)
	for _, s := range g.ClaudeSlots() {
		add(s.Model)
	}
	for _, m := range g.Models {
		add(m.ID)
	}
	return names
}

func (a *App) opencodeFallbackModels(paneID core.ID) []string {
	var out []string
	for _, p := range core.Providers {
		if acc, _, ok := a.State.ProviderAccountFor(paneID, p); ok {
			out = append(out, opencodeGatewayNames(acc)...)
		}
	}
	return out
}

func (a *App) sayModelFallback(now time.Time, paneID core.ID, s *session, ag core.Agent) {
	if s.modelFallbackSaid {
		return
	}
	f, ok := s.codex.(agent.ModelFallbacker)
	if !ok {
		return
	}
	fb, ok := f.ModelFallback()
	if !ok {
		return
	}
	s.modelFallbackSaid = true
	a.apply(now, core.AddNotice{Notice: tabModelFallbackNotice(fb, agentName(ag), placeName(a.State, paneID))})
}

func tabModelFallbackNotice(fb agent.ModelFallback, name, place string) core.Notice {
	short := func(m string) string {
		if _, id, ok := strings.Cut(m, "/"); ok {
			return id
		}
		return m
	}
	runs := cmp.Or(short(fb.RunsOn), "the model OpenCode picks")
	return core.Notice{Title: name + " goes on with " + runs,
		Body: "Its conversation was on " + short(fb.Asked) + ", which doesn't run on " + place + ". To pick another, switch the model in OpenCode's screen (ctrl+p)."}
}

func placeName(s *core.State, paneID core.ID) string {
	pl, _ := s.PlaceOfPane(paneID)
	return pl.Name
}
