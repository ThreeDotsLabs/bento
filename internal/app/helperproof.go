package app

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/helper"
	"github.com/ThreeDotsLabs/bento/internal/mcp"
)

const proofWait = 5 * time.Second

type keptProof struct {
	pane                   core.ID
	kind                   core.AgentKind
	tok                    string
	bound, proxied, github bool
}

func (a *App) proofsOf() []keptProof {
	if a.hooks == nil {
		return nil
	}
	var out []keptProof
	for _, p := range a.State.KeptPanes() {
		if _, ok := a.State.AgentForPane(p.ID); !ok {
			continue
		}
		tok, _ := a.hooks.TokensOf(p.ID)
		pr := keptProof{pane: p.ID, kind: a.keptKind(p.ID), tok: tok.Hook}
		a.keys.mu.Lock()
		b, bound := a.keys.panes[p.ID]
		a.keys.mu.Unlock()
		pr.bound, pr.proxied = bound, bound && b.proxy
		if m, ok := a.mcpx.pane(p.ID); ok {
			_, pr.github = m.targets[mcp.GitHubName]
		}
		out = append(out, pr)
	}
	return out
}

func (a *App) proveKept(relay string, pane core.ID) {
	if relay == "" {
		return
	}
	got := make(chan []keptProof, 1)
	a.post(func() {
		var mine []keptProof
		for _, p := range a.proofsOf() {
			if p.pane == pane {
				mine = append(mine, p)
			}
		}
		got <- mine
	})
	var proofs []keptProof
	select {
	case proofs = <-got:
	case <-a.closing.Done():
		return
	}
	for _, pr := range proofs {
		why, made := a.prove(relay, pr)
		if made && why == "" {
			a.logHelper(helperEvent{Event: helperProven, Pane: pr.pane})
		}
		if !made || why == "" {
			continue
		}
		a.logHelper(helperEvent{Event: helperProofFailed, Pane: pr.pane, Why: why})
		pane := pr.pane
		again := make(chan keptProof, 1)
		a.post(func() {
			if st, ok := a.restoreKeptAgent(pane); ok {
				a.background(func() { a.planMCP(st) })
			}
			for _, p := range a.proofsOf() {
				if p.pane == pane {
					again <- p
					return
				}
			}
			close(again)
		})
		var next keptProof
		var ok bool
		select {
		case next, ok = <-again:
		case <-a.closing.Done():
			return
		}
		if !ok {
			continue
		}
		why, made = a.prove(relay, next)
		if !made || why == "" {
			continue
		}
		a.logHelper(helperEvent{Event: helperProofFailed, Pane: pane, Why: why + " (registered again)"})
		a.post(func() { a.resumeInsideBento(a.now(), pane, why) })
	}
}

const (
	proofNoTokens   = "bento couldn't answer it"
	proofUnknownTab = "its requests didn't get through"
	proofNoSignIn   = "its sign-in wasn't answered"
	proofNoTools    = "its tools didn't answer"
)

func (a *App) prove(relay string, pr keptProof) (why string, made bool) {
	if pr.tok == "" {
		return proofNoTokens, true
	}
	hook := "/hook/" + pr.tok
	ans, ok := a.proofAsk(relay, pr.pane, helper.RelayAsk{Method: "GET", Path: hook + "/key"})
	if !ok {
		return "", false
	}
	switch {
	case ans.Refused == agent.RefusedUnknownTab:
		return proofUnknownTab, true
	case ans.Refused == agent.RefusedNotRegistered && pr.bound:
		return proofNoSignIn, true
	}
	if pr.proxied && pr.kind.Name() != core.AgentOpencode.Name() {
		route := hook + agent.AnthropicPath + "/bento-proof"
		if pr.kind.Name() == core.AgentCodex.Name() {
			route = hook + agent.ResponsesPath + "/bento-proof"
		}
		ans, ok := a.proofAsk(relay, pr.pane, helper.RelayAsk{Method: "GET", Path: route})
		if !ok {
			return "", false
		}
		if ans.Refused == agent.RefusedNotRegistered {
			return proofNoSignIn, true
		}
	}
	if pr.github {
		call := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"bento-proof","version":"1"}}}`
		ans, ok := a.proofAsk(relay, pr.pane, helper.RelayAsk{Method: "POST", Path: hook + agent.MCPProxyPath + mcp.GitHubName, Body: call})
		if !ok {
			return "", false
		}
		if ans.Refused == agent.RefusedNotRegistered {
			return proofNoTools, true
		}
	}
	return "", true
}

func (a *App) proofAsk(relay string, pane core.ID, r helper.RelayAsk) (helper.RelayAnswer, bool) {
	ctx, cancel := context.WithTimeout(context.Background(), proofWait)
	defer cancel()
	ans, err := a.Helper.AskRelay(ctx, relay, r)
	if err != nil {
		a.logHelper(helperEvent{Event: helperProofNothing, Pane: pane, Why: r.Method + " " + proofPath(r.Path) + ": " + err.Error()})
		return ans, false
	}
	if ans.Refused != "" || ans.Status >= 500 {
		a.logHelper(helperEvent{Event: helperProofAnswer, Pane: pane, Why: fmt.Sprintf("%s %s: %d %s %s", r.Method, proofPath(r.Path), ans.Status, ans.Refused, ans.Line)})
	}
	if ans.Refused == "" && ans.Status >= 500 {
		return ans, false
	}
	return ans, true
}

func proofPath(p string) string {
	rest, ok := strings.CutPrefix(p, "/hook/")
	if !ok {
		return p
	}
	if _, after, ok := strings.Cut(rest, "/"); ok {
		return "/hook/…/" + after
	}
	return "/hook/…"
}

func (a *App) resumeInsideBento(now time.Time, pane core.ID, why string) {
	_, _, p, ok := a.State.Pane(pane)
	if !ok || p.HelperTerm == "" {
		return
	}
	if a.State.MoveStopRefuses(pane) != "" || p.ContinueNext != nil && p.ContinueNext.Moves && p.ContinueNext.Starting {
		return
	}
	a.logHelper(helperEvent{Event: helperResumedInBento, Pane: pane, Term: p.HelperTerm, Why: why})
	a.helperRun.startInBento(pane)
	gone := func() {}
	if _, ok := a.sessions.lookup(pane); ok {
		_, gone = a.closeSession(pane)
	}
	ended := a.endHelperAgent(pane)
	a.apply(now, core.AgentResumedInBento{PaneID: pane, Why: why})
	a.background(func() {
		gone()
		ended()
		a.post(func() {
			if _, _, _, ok := a.State.Pane(pane); !ok {
				return
			}
			if _, ok := a.sessions.lookup(pane); ok {
				return
			}
			a.startAgent(a.now(), pane, true)
		})
	})
}

func (h *helperRun) startInBento(pane core.ID) {
	h.inBentoMu.Lock()
	defer h.inBentoMu.Unlock()
	if h.inBento == nil {
		h.inBento = map[core.ID]bool{}
	}
	h.inBento[pane] = true
}

func (h *helperRun) startsInBento(pane core.ID) bool {
	h.inBentoMu.Lock()
	defer h.inBentoMu.Unlock()
	return h.inBento[pane]
}
