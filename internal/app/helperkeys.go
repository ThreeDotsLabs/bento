package app

import (
	"maps"
	"slices"

	"context"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/mcp"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/helper"
)

func (a *App) tickHelperKeys() {
	h := &a.helperRun
	h.relayMu.Lock()
	send := h.keys
	h.relayMu.Unlock()
	if send == nil {
		return
	}
	wants := a.helperKeyWants()
	a.readCarriedForHelper(wants)
	_, carriedGen := a.keys.carriedSignIns.Tokens()
	var b strings.Builder
	b.WriteString(strconv.Itoa(h.keysGen))
	b.WriteString("|")
	b.WriteString(strconv.Itoa(a.renewedGen()))
	b.WriteString("|")
	b.WriteString(strconv.Itoa(a.terminalSignInGen()))
	b.WriteString("|")
	b.WriteString(strconv.Itoa(carriedGen))
	for _, w := range wants {
		b.WriteString(w.sig)
	}
	sig := b.String()
	h.relayMu.Lock()
	same := sig == h.keysSig
	h.keysSig = sig
	h.relayMu.Unlock()
	if same {
		return
	}
	a.background(func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		gen := a.renewedGen()
		kk := a.keptKeys(ctx, wants)
		h.sendMu.Lock()
		defer h.sendMu.Unlock()
		h.relayMu.Lock()
		latest := h.keysSig == sig
		h.relayMu.Unlock()
		if !latest {
			return
		}
		a.helperTakesRenewal(kk.SignIns)
		if a.renewedGen() != gen {
			kk = a.keptKeys(ctx, wants)
		}
		if send(kk) == nil {
			renews := map[core.ID]bool{}
			for _, si := range kk.SignIns {
				renews[core.ID(si.Account)] = true
			}
			h.relayMu.Lock()
			h.renews = renews
			h.relayMu.Unlock()
		}
	})
}

func (a *App) helperRenews(id core.ID) bool {
	h := &a.helperRun
	h.relayMu.Lock()
	defer h.relayMu.Unlock()
	return h.renewsAlways && h.renews[id]
}

func (a *App) helperTakesRenewal(signIns []helper.SignIn) {
	h := &a.helperRun
	h.relayMu.Lock()
	if !h.renewsAlways {
		h.relayMu.Unlock()
		return
	}
	if h.renews == nil {
		h.renews = map[core.ID]bool{}
	}
	for _, si := range signIns {
		h.renews[core.ID(si.Account)] = true
	}
	h.relayMu.Unlock()
	h.renewal.running.Lock()
	h.renewal.running.Unlock()
}

type keyWant struct {
	term, kind, sig string
	b               keyBinding
	budgeted        bool
	mcp             *mcpWant
	carries         []string
}

type mcpWant struct {
	t     mcp.Target
	tools []helper.KeptTool
}

func (a *App) helperKeyWants() []keyWant {
	var wants []keyWant
	if !a.keepsRunning() {
		return nil
	}
	for _, p := range a.State.KeptPanes() {
		from := len(wants)
		budgeted := a.budgetHolds(p.ID)
		if budgeted && !a.helperCounts() {
			wants = append(wants, keyWant{sig: "|held:" + p.HelperTerm})
			continue
		}
		for _, prov := range []core.Provider{core.ProviderAnthropic, core.ProviderOpenAI} {
			b, ok := a.bindingFor(p.ID, prov)
			if !ok || !b.proxy || !b.given.Empty() {
				continue
			}
			kind := helperKeyKind(prov, b.account)
			if b.passive && prov == core.ProviderAnthropic {
				kind = helper.KeyPassive
			}
			if kind == "" {
				continue
			}
			g := b.account.Gateway
			wants = append(wants, keyWant{term: p.HelperTerm, kind: kind, b: b, budgeted: budgeted,
				sig: "|" + p.HelperTerm + "|" + string(b.account.ID) + "|" + kind + "|" + b.account.Name + "|" + g.URL + "|" + g.Opus + "|" + g.Sonnet + "|" + g.Haiku + "|" + g.Model + "|" + fmt.Sprint(b.net, budgeted)})
		}
		wants = append(wants, a.helperMCPWants(p.ID, p.HelperTerm)...)
		a.keys.mu.Lock()
		r, shell := a.keys.tunnels[p.ID]
		a.keys.mu.Unlock()
		if shell {
			wants = append(wants, keyWant{term: p.HelperTerm, kind: helper.KeyTunnel, b: keyBinding{net: r},
				sig: "|tunnel|" + p.HelperTerm + "|" + fmt.Sprint(r)})
		}
		a.keys.mu.Lock()
		carries := a.keys.carried[p.ID]
		a.keys.mu.Unlock()
		for i := from; i < len(wants) && len(carries) > 0; i++ {
			wants[i].carries = carries
			wants[i].sig += "|carries:" + strings.Join(carries, ",")
		}
	}
	return wants
}

const helperCarriedEvery = 10 * time.Minute

func (a *App) readCarriedForHelper(wants []keyWant) {
	h := &a.helperRun
	if h.carriedReading || !slices.ContainsFunc(wants, func(w keyWant) bool { return len(w.carries) > 0 }) {
		return
	}
	now := a.clock()
	if !a.keys.carriedSignIns.Due(now, helperCarriedEvery) {
		return
	}
	h.carriedReading = true
	read, l := a.ExportOpencodeCredentials, a.opencodeMacLaunch()
	a.background(func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		if err := a.keys.carriedSignIns.Read(ctx, now, now.Add(opencodeTokensFor), read, l); err != nil {
			slog.Info("reading this Mac's sign-ins for bento's daemon", "err", err)
		}
		a.post(func() { h.carriedReading = false })
	})
}

func (a *App) helperMCPWants(pane core.ID, term string) []keyWant {
	pm, ok := a.mcpRT().pane(pane)
	if !ok {
		return nil
	}
	names := slices.Sorted(maps.Keys(pm.targets))
	var wants []keyWant
	for _, name := range names {
		t := pm.targets[name]
		if t.GitHub || t.Server.Source == mcp.FromSandbox {
			continue
		}
		w := &mcpWant{t: t}
		var sig strings.Builder
		sig.WriteString("|mcp|" + term + "|" + name + "|" + t.Server.URL)
		for _, tool := range a.mcpRT().tools.All(t.Server.URL) {
			d := a.mcpDecide(t, tool)
			w.tools = append(w.tools, helper.KeptTool{Name: tool.Name, Off: d.Off, Refusal: d.Refusal, Runs: d.Runs, Why: d.Why, Tier: int(tool.Tier)})
			fmt.Fprint(&sig, "|", tool.Name, d.Off, d.Runs, tool.Tier, d.Why, d.Refusal)
		}
		wants = append(wants, keyWant{term: term, sig: sig.String(), mcp: w})
	}
	return wants
}

func (a *App) keptKeys(ctx context.Context, wants []keyWant) helper.KeptKeys {
	var kk helper.KeptKeys
	signIns := map[core.ID]bool{}
	for _, w := range wants {
		if w.mcp != nil {
			creds := a.mcpRT().creds
			url, err := creds.URL(ctx, w.mcp.t)
			if err != nil {
				continue
			}
			h, err := creds.Headers(ctx, w.mcp.t)
			if err != nil {
				continue
			}
			headers := map[string]string{}
			for k := range h {
				headers[k] = h.Get(k)
			}
			kk.MCP = append(kk.MCP, helper.KeptMCP{Term: w.term, Name: w.mcp.t.Server.Name, URL: url, Headers: headers, Tools: w.mcp.tools})
			continue
		}
		if w.kind == "" || w.b.refused != nil {
			continue
		}
		if len(w.carries) > 0 && kk.Carried == nil {
			for _, t := range a.carriedTokens() {
				kk.Carried = append(kk.Carried, helper.CarriedSignIn{ID: t.ID, Access: t.Access, ExpiresAt: t.Ends})
			}
		}
		if w.kind == helper.KeyTunnel {
			kk.Keys = append(kk.Keys, helper.KeptKey{Term: w.term, Kind: w.kind, Net: w.b.net, Carries: w.carries})
			continue
		}
		acc, g := w.b.account, w.b.account.Gateway
		k := helper.KeptKey{Term: w.term, Kind: w.kind, Base: a.proxyBase(acc),
			Opus: g.Opus, Sonnet: g.Sonnet, Haiku: g.Haiku, Name: acc.Name, Net: w.b.net,
			Budgeted: w.budgeted, UsageAccount: string(acc.ID), Carries: w.carries}
		if w.kind == helper.KeyPassive {
		} else if acc.Way == core.WayTerminal {
			si, err := a.terminalSignInOf(ctx, acc)
			if err != nil || si.AccessToken.Empty() || si.APIKey {
				continue
			}
			k.Key, k.ExpiresAt, k.AccountID = si.AccessToken.Reveal(), si.ExpiresAt, si.AccountID
			k.Source = keySourceOf(w.b)
		} else if si, ok := a.keptSignIn(acc); ok {
			k.Account = string(acc.ID)
			if !signIns[acc.ID] {
				signIns[acc.ID] = true
				kk.SignIns = append(kk.SignIns, si)
			}
		} else if acc.Kind == core.AccountPlan && acc.Way == core.WayBrowser {
			continue
		} else {
			key, err := a.accountKey(ctx, w.b, false)
			if err != nil || key.Empty() {
				continue
			}
			k.Key = key.Reveal()
			k.Source = keySourceOf(w.b)
		}
		if w.kind == helper.KeyResponses {
			k.Base, k.Model, k.Service = a.responsesBase(acc), g.Model, "OpenAI"
			if acc.Kind == core.AccountGateway && g.URL != "" {
				k.Service = proxyHost(g.URL)
			}
			if acc.Kind == core.AccountPlan && k.AccountID == "" {
				k.AccountID = a.codexAccountID(acc)
			}
		}
		kk.Keys = append(kk.Keys, k)
		if w.kind != helper.KeyGateway && w.kind != helper.KeyResponses && kk.CACert == nil {
			if ca := a.agentCA(); ca != nil && ca.load() == nil {
				kk.CACert, kk.CAKey = ca.certPEM, ca.keyPEM
			}
		}
	}
	return kk
}

func (a *App) helperCounts() bool {
	h := &a.helperRun
	h.relayMu.Lock()
	defer h.relayMu.Unlock()
	return h.counts
}

func (a *App) budgetHolds(pane core.ID) bool {
	if _, held := a.State.HoldsRequests(pane); held {
		return true
	}
	ag, ok := a.State.AgentForPane(pane)
	if !ok {
		return false
	}
	b, _, ok := a.State.BudgetOf(ag.ID)
	if !ok || b.Unlimited {
		return false
	}
	can, _ := a.State.CanBudget(ag.ID)
	return can
}

func helperKeyKind(prov core.Provider, acc core.Account) string {
	switch {
	case prov == core.ProviderOpenAI && acc.Agent == core.AgentCodex:
		if acc.Kind == core.AccountGateway && acc.Gateway.URL != "" || acc.Kind == core.AccountAPIKey {
			return helper.KeyResponses
		}
		if acc.Kind == core.AccountPlan && acc.Way == core.WayBrowser {
			return helper.KeyResponses
		}
		if acc.Kind == core.AccountPlan && acc.Way == core.WayTerminal {
			return helper.KeyResponses
		}
		return ""
	case prov != core.ProviderAnthropic || acc.Agent != core.AgentClaude:
		return ""
	case acc.Kind == core.AccountGateway && acc.Gateway.URL != "":
		return helper.KeyGateway
	case acc.Kind == core.AccountAPIKey:
		return helper.KeyAPI
	}
	return ""
}

func (a *App) handleHelperKeys(e core.Event) {
	if _, ok := e.(core.AccountsChanged); ok {
		a.helperRun.keysGen++
	}
}

func (a *App) hearRefusedKeys(rel helper.Relay) {
	for {
		select {
		case <-rel.Gone:
			return
		case <-a.closing.Done():
			return
		case kr := <-rel.Refused:
			a.readRefusedKey(kr)
		}
	}
}

func (a *App) readRefusedKey(kr helper.KeyRefused) {
	type found struct {
		pane core.ID
		b    keyBinding
		ok   bool
	}
	got := make(chan found, 1)
	a.post(func() {
		pane := a.helperPaneOfTerm(kr.Term)
		prov := core.ProviderAnthropic
		if kr.Kind == helper.KeyResponses {
			prov = core.ProviderOpenAI
		}
		b, ok := a.bindingFor(pane, prov)
		got <- found{pane: pane, b: b, ok: ok && pane != ""}
	})
	var f found
	select {
	case f = <-got:
	case <-a.closing.Done():
		return
	}
	if !f.ok {
		return
	}
	ctx, cancel := context.WithTimeout(a.closing, time.Minute)
	defer cancel()
	if _, _, err := a.proxyKey(ctx, f.b, true); err != nil {
		a.keyFailed(f.b.account, f.pane, err)
	} else {
		a.keyCame(f.b.account)
	}
	a.post(func() {
		a.helperRun.keysGen++
		a.tickHelperKeys()
	})
}

func (a *App) terminalSignInOf(ctx context.Context, acc core.Account) (TerminalSignIn, error) {
	if acc.Agent == core.AgentCodex {
		return a.codexProxySignIn(ctx, acc, false)
	}
	return a.sharedSignIn(ctx, acc.Agent, false)
}
