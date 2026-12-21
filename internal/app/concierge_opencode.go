package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/adapters/httpsroute"
	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/concierge"
	"github.com/ThreeDotsLabs/bento/internal/core"
)

const opencodeConciergeNoAccount = "OpenCode isn't signed in on this Mac and bento has no API key or gateway for it: sign in with opencode auth login, or add an Anthropic or OpenAI key in Settings › Accounts"

var errOpencodeConciergeNoAccount = errors.New(opencodeConciergeNoAccount)

const opencodeCredsReadFor = 30 * time.Second

func (a *App) bindOpencodeConcierge() (agent.AccountKey, bool) {
	k, first := a.bindOpencode(core.CallerConcierge, core.Space{}, "")
	a.setTunnelRule(core.CallerConcierge, httpsroute.Anywhere)
	if len(k.Opencode) == 0 {
		return k, false
	}
	a.apply(a.clock(), core.SetConciergeAccount{AccountID: first.ID})
	return k, true
}

func (a *App) startOpencodeConcierge(now time.Time, restricted agent.ConciergeLaunch, instructions string) {
	if len(a.State.Settings.Concierge.Tools) > 0 && !a.State.Settings.Concierge.ConciergeFollows() {
		a.conc.state, a.conc.detail = concierge.Failed, "OpenCode's Concierge takes no extra native tools; clear Other tools in Settings › Concierge"
		return
	}
	model, err := opencodeConciergeArguments(restricted.ExtraArgs)
	if err != nil {
		a.conc.state, a.conc.detail = concierge.Failed, err.Error()
		return
	}
	fromArgs := model != ""
	l := restricted.SessionLaunch()
	l.Model = model
	l.Instructions = instructions
	if a.hooks != nil {
		l.DecidePermission = a.hooks.DecidePermission
	}
	ctx, cancel := context.WithCancel(context.Background())
	run := &codexStart{cancel: cancel, done: make(chan struct{})}
	if a.codexStarts == nil {
		a.codexStarts = map[core.ID]*codexStart{}
	}
	a.codexStarts[core.CallerConcierge] = run
	a.conc.checking, a.conc.state = true, concierge.Checking
	start := a.StartController
	hooks := a.hooks
	wake := a.OnOutput
	home := filepath.Join(a.ConciergeDir, "opencode")
	l.Key.Env = append([]string(nil), l.Key.Env...)
	conns, fresh := a.providerConns.list, !a.providerConns.at.IsZero() && now.Sub(a.providerConns.at) < opencodeCredsEvery
	read := a.readProviderConns()
	a.background(func() {
		if !run.begin() {
			return
		}
		defer close(run.done)
		defer cancel()
		h, err := agent.PrepareOpencodeRestrictedHome(a.Files, home)
		if err != nil {
			a.post(func() { a.opencodeConciergeFailed(run, err) })
			return
		}
		l.OpencodeHome = h
		var unread error
		if !fresh {
			rctx, rcancel := context.WithTimeout(ctx, opencodeCredsReadFor)
			got, err := read(rctx)
			rcancel()
			if err == nil {
				conns = got
				a.post(func() { a.providerConns.list, a.providerConns.at = got, a.now() })
			} else {
				unread = err
				slog.Warn("reading OpenCode's sign-ins on this Mac for the Concierge", "err", err)
			}
		}
		if l.Model == "" {
			l.Model, _ = agent.DefaultModel(a.Files, core.AgentOpencode)
		}
		if len(l.Key.Opencode) == 0 && unread == nil && !keptSignIn(conns) {
			a.post(func() { a.opencodeConciergeFailed(run, errOpencodeConciergeNoAccount) })
			return
		}
		sctx, scancel := context.WithTimeout(ctx, 30*time.Second)
		defer scancel()
		backend, err := start(sctx, l, func(ev agent.Event) {
			if hooks != nil && ev.Hook != agent.HookSessionControl && run.live() {
				ev.PaneID = core.CallerConcierge
				if hooks.Publish(ev) {
					return
				}
			}
			if wake != nil {
				wake()
			}
		})
		if err != nil {
			if backend != nil {
				_ = backend.Close()
			}
			a.post(func() { a.opencodeConciergeFailed(run, err) })
			return
		}
		if !run.attach(backend, nil) {
			return
		}
		a.post(func() {
			if a.codexStarts[core.CallerConcierge] != run {
				a.background(run.close)
				return
			}
			delete(a.codexStarts, core.CallerConcierge)
			a.conc.checking = false
			snapshot := backend.Snapshot()
			l = backend.PreparedLaunch()
			l.SessionID, l.RemoteURL, l.Resume = snapshot.ThreadID, backend.Endpoint(), true
			opts := l.Resolve(agent.Provenance{}).Options()
			opts.Cols, opts.Rows, opts.OnOutput = 80, 24, a.OnOutput
			opts.Env = append(opts.Env, a.ExtraEnv...)
			terminal, err := a.StartTerminal(opts)
			if err != nil {
				a.background(run.close)
				a.conc.state, a.conc.detail = concierge.Failed, conciergeStartWords(core.AgentOpencode, err)
				return
			}
			a.apply(a.now(), core.SetConciergeSession{SessionID: snapshot.ThreadID})
			if f, ok := backend.(agent.ModelFallbacker); ok {
				if fb, ok := f.ModelFallback(); ok {
					a.apply(a.now(), core.AddNotice{Notice: opencodeModelFallbackNotice(fb, fromArgs)})
				}
			}
			a.conc.session, a.conc.kind = &session{term: terminal, agent: true, resume: restricted.Resume, started: a.now(), codex: backend, codexRun: run}, l.Kind()
			a.attachRun(a.conc.session, core.CallerConcierge, core.AgentOpencode)
			a.conc.state, a.conc.detail, a.conc.ready = concierge.Running, "", false
			if hooks != nil {
				hooks.Publish(agent.Event{PaneID: core.CallerConcierge, Hook: agent.HookSessionStart, SessionID: snapshot.ThreadID, Agent: core.AgentOpencode})
			}
		})
	})
}

func opencodeModelFallbackNotice(fb agent.ModelFallback, fromArgs bool) core.Notice {
	provider, _, _ := strings.Cut(fb.Asked, "/")
	why := "the Concierge has no sign-in for " + provider
	switch {
	case fb.Zen:
		why = "free models would send the conversation to opencode.ai"
	case fb.ProviderListed:
		why = provider + " doesn't offer that model to the Concierge"
	}
	runs := "the model OpenCode picks"
	if fb.RunsOn != "" {
		runs = fb.RunsOn
	}
	body := "Your OpenCode uses " + fb.Asked + ", which the Concierge can't use: " + why + ". It runs on " + runs + " instead. To pick another, add --model in Settings › Concierge."
	if fromArgs {
		body = "--model in Settings › Concierge names " + fb.Asked + ", which the Concierge can't use: " + why + ". It runs on " + runs + " instead."
	}
	return core.Notice{Title: "The Concierge runs on another model", Body: body}
}

func (a *App) opencodeConciergeFailed(run *codexStart, err error) {
	if a.codexStarts[core.CallerConcierge] != run {
		return
	}
	delete(a.codexStarts, core.CallerConcierge)
	a.conc.checking = false
	if errors.Is(err, agent.ErrConversationGone) {
		a.startConcierge(a.now(), true)
		return
	}
	if err == errOpencodeConciergeNoAccount {
		a.providerSignInConciergeWaits(a.now())
		return
	}
	a.conc.state, a.conc.detail = concierge.Failed, controlledStartWords("OpenCode", err).Error()
}

func opencodeConciergeArguments(raw string) (model string, err error) {
	args, err := splitArgs(raw)
	if err != nil {
		return "", err
	}
	for i := 0; i < len(args); i++ {
		name, value, attached := strings.Cut(args[i], "=")
		if name != "--model" && name != "-m" {
			return "", fmt.Errorf("%s is unavailable in OpenCode's restricted Concierge; the extra argument it takes is --model provider/model", name)
		}
		if !attached {
			if i+1 >= len(args) {
				return "", errors.New(name + " needs a value")
			}
			i++
			value = args[i]
		}
		model = value
	}
	return model, nil
}
