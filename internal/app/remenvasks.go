package app

import (
	"context"
	"math/rand/v2"
	"slices"
	"sync"

	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
)

type remEnvOwnAsks struct {
	mu    sync.Mutex
	panes map[core.ID]*paneOwnAsks
}

type paneOwnAsks struct {
	box        *remenv.AskBox
	ids        map[core.AskRef]uint64
	refs       map[uint64]core.AskRef
	opencode   map[uint64]agent.OpencodeAsk
	opencodeOf map[string]uint64
}

func (a *App) ownAsksBox(paneID core.ID) *remenv.AskBox {
	o := &a.remEnvsState().ownAsks
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.panes == nil {
		o.panes = map[core.ID]*paneOwnAsks{}
	}
	p := o.panes[paneID]
	if p == nil {
		p = &paneOwnAsks{box: &remenv.AskBox{}, ids: map[core.AskRef]uint64{}, refs: map[uint64]core.AskRef{}}
		o.panes[paneID] = p
	}
	return p.box
}

func (a *App) remEnvAskHooks(app *remenv.HookApp, paneID core.ID, term string) {
	app.Asks = a.ownAsksBox(paneID)
	app.Later = &remenv.AnswersLater{}
	self := app.Device
	name := func(n string) string { return remenv.MacWords(n, a.RemEnvs.MacName) }
	app.Answered = func(id uint64, by, byName string, allow bool) {
		if by == self {
			return
		}
		a.post(func() { a.remEnvAskAnswered(paneID, id, name(byName), allow) })
	}
	app.Ask = func(ctx context.Context, asker, askerName string, x remenv.OwnAsk) (bool, bool) {
		return a.askFromAnotherMac(ctx, paneID, term, name(askerName), x)
	}
	app.AskSettled = func(asker string, id uint64, byName string, out remenv.AskOutcome) {
		if out == remenv.AskEnded {
			return
		}
		byName = name(byName)
		words := byName + " allowed it"
		if out == remenv.AskDenied {
			words = byName + " denied it"
		}
		a.post(func() { a.setRemEnvAnswered(paneID, words) })
	}
}

type ownAskOpen struct {
	ref core.AskRef
	ask remenv.OwnAsk
}

func (a *App) ownAsksOf(paneID core.ID) []ownAskOpen {
	var out []ownAskOpen
	for _, c := range a.State.Approvals {
		if c.Caller != paneID || !c.MCP || !c.Open() || len(c.Items) != 1 {
			continue
		}
		it := c.Items[0]
		out = append(out, ownAskOpen{ref: core.AskRef{Kind: core.AskHeld, ID: c.ID}, ask: remenv.OwnAsk{Kind: remenv.AskHeld,
			Server: it.Param(core.MCPParamServer), Tool: it.Param(core.MCPParamTool), Args: it.Detail, Why: it.Param(core.MCPParamWhy)}})
	}
	for _, r := range a.State.MCP.GitHubReads {
		if r.Caller != paneID {
			continue
		}
		object := r.Repo
		if r.What != "" {
			object = r.What + " of " + r.Repo
		}
		why := r.Asks
		if r.Leaks() {
			if why != "" {
				why += "; "
			}
			why += "what it reads could reach a public pull request"
		}
		out = append(out, ownAskOpen{ref: core.AskRef{Kind: core.AskRead, ID: r.ID}, ask: remenv.OwnAsk{Kind: remenv.AskRead,
			Server: "github", Tool: cmpOr(r.Tool, "read"), Object: object, Args: r.Args, Why: why}})
	}
	return out
}

func (a *App) syncOwnAsks(events []core.Event) {
	if a.RemEnvs.run == nil {
		return
	}
	o := &a.RemEnvs.run.ownAsks
	o.mu.Lock()
	defer o.mu.Unlock()
	if len(o.panes) == 0 {
		return
	}
	allowed := map[core.AskRef]remenv.AskOutcome{}
	for _, ev := range events {
		switch ev := ev.(type) {
		case core.CardApproved:
			allowed[core.AskRef{Kind: core.AskHeld, ID: ev.CardID}] = remenv.AskAllowed
		case core.GitHubReadAnswered:
			out := remenv.AskDenied
			if ev.Allowed {
				out = remenv.AskAllowed
			}
			allowed[core.AskRef{Kind: core.AskRead, ID: ev.ID}] = out
		}
	}
	for paneID, p := range o.panes {
		_, _, pane, ok := a.State.Pane(paneID)
		if !ok {
			delete(o.panes, paneID)
			continue
		}
		if pane.JoinedFrom != "" {
			continue
		}
		open := a.ownAsksOf(paneID)
		for _, x := range open {
			if _, posted := p.ids[x.ref]; posted {
				continue
			}
			id := rand.Uint64() | 1
			p.ids[x.ref], p.refs[id] = id, x.ref
			x.ask.ID = id
			p.box.Post(x.ask)
		}
		for ref, id := range p.ids {
			if slices.ContainsFunc(open, func(x ownAskOpen) bool { return x.ref == ref }) {
				continue
			}
			out, ok := allowed[ref]
			if !ok && ref.Kind == core.AskHeld {
				if c, found := a.State.Card(ref.ID); found && c.State == core.CardRejected {
					out, ok = remenv.AskDenied, true
				}
			}
			if !ok {
				out = remenv.AskEnded
			}
			delete(p.ids, ref)
			delete(p.refs, id)
			p.box.End(id, out)
		}
	}
}

func (a *App) remEnvAskAnswered(paneID core.ID, id uint64, byName string, allow bool) {
	if a.opencodeAskAnswered(paneID, id, byName, allow) {
		return
	}
	o := &a.remEnvsState().ownAsks
	o.mu.Lock()
	p := o.panes[paneID]
	var ref core.AskRef
	ok := false
	if p != nil {
		ref, ok = p.refs[id]
	}
	o.mu.Unlock()
	if !ok || !slices.ContainsFunc(a.ownAsksOf(paneID), func(x ownAskOpen) bool { return x.ref == ref }) {
		return
	}
	if !remenv.MayAnswer(askKindOf[ref.Kind]) {
		return
	}
	if err := a.applyOne(a.now(), core.AnswerAsk{Ask: ref, Allow: allow, Scope: core.ScopeOnce, Home: "bar on " + byName, At: a.now()}); err != nil {
		return
	}
	words := byName + " denied it"
	if allow {
		words = byName + " allowed it"
	}
	a.setRemEnvAnswered(paneID, words)
}

var askKindOf = map[core.AskKind]string{core.AskHeld: remenv.AskHeld, core.AskRead: remenv.AskRead}

func (a *App) askFromAnotherMac(ctx context.Context, paneID core.ID, term, askerName string, x remenv.OwnAsk) (bool, bool) {
	var ask core.MCPAsk
	if err := a.onLoop(ctx, func() {
		sp, _, p, ok := a.State.Pane(paneID)
		if !ok || p.JoinedFrom == "" || p.RemEnvTerm != term {
			return
		}
		why := remenv.MacOwn(askerName, "rules") + " hold it"
		switch x.Kind {
		case remenv.AskRead:
			why = remenv.MacOwn(askerName, "grants") + " don't cover it"
		case remenv.AskOpencode:
			why = "OpenCode asks, in its tab on " + askerName
		}
		if x.Why != "" {
			why += ": " + x.Why
		}
		ask = core.MCPAsk{Caller: paneID, SpaceID: sp.ID, Server: x.Server, Tool: x.Tool, Object: x.Object, Args: x.Args,
			Asks: why, Mark: core.MarkUnknown, AgentsOwn: remenv.MayAnswer(x.Kind)}
	}); err != nil || ask.Caller == "" {
		return false, false
	}
	return a.askOnJoinedBar(ctx, paneID, ask)
}
