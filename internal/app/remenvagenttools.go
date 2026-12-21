package app

import (
	"context"
	"encoding/json"
	"math/rand/v2"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/concierge"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/crash"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
	"github.com/ThreeDotsLabs/bento/internal/remenvapi"
)

const (
	remEnvToolsRetry     = 3 * time.Second
	remEnvToolsRetryMost = time.Minute
	remEnvToolsLived     = time.Minute
)

type remEnvAgentTools struct {
	mu     sync.Mutex
	stop   map[string]context.CancelFunc
	hostOf map[string]core.ID
	gone   map[core.ID]bool
}

func (a *App) remEnvToolsOn(sp core.Space) bool {
	return a.agentsGetTools(sp.Sandbox)
}

func (a *App) agentsGetTools(sb core.Sandbox) bool {
	return a.State.Settings.Concierge.Agents != core.AgentsNone && a.ConciergeDir != "" && sb.Tools != core.ToolsOff
}

func (a *App) remEnvToolScope(sp core.Space) toolScope {
	return a.scopeFor(sp, core.Sandbox{Type: core.SandboxDocker, Worktrees: core.WorktreesHidden})
}

func remEnvToolsPort() uint32 { return uint32(20000 + rand.IntN(40000)) }

func remEnvToolsBase(port uint32) string {
	return "http://127.0.0.1:" + strconv.FormatUint(uint64(port), 10)
}

func remEnvToolArgs(port uint32, tools bool, servers map[string]any, repo map[string]json.RawMessage) []string {
	cfg := ""
	if tools {
		cfg = concierge.Config(remEnvToolsBase(port) + agent.RemEnvToolsPath)
	}
	cfg = agent.WithRepoServers(withServers(cfg, servers), repo)
	if cfg == "" {
		return nil
	}
	args := []string{"--mcp-config", cfg}
	if tools {
		args = append(args, "--allowedTools", "mcp__bento__*")
	}
	return args
}

func remEnvServesTools(caps []string) bool { return slices.Contains(caps, remenvapi.StreamTools) }

func (a *App) attachRemEnvTools(h core.RemEnv, paneID core.ID, id string, receiver *agent.Receiver, tokens agent.Tokens) {
	link := a.RemEnvs.Link
	if link == nil || receiver == nil {
		return
	}
	serve := receiver.RemEnvTools(tokens)
	a.keepRemEnvAttached(h.ID, paneID, "tools", func(ctx context.Context) error {
		return link.AttachTools(ctx, h.Name, h.Target, h.Revision, id, serve)
	})
}

func (a *App) attachRemEnvHooks(h core.RemEnv, paneID core.ID, id string, receiver *agent.Receiver, tokens agent.Tokens) {
	link := a.RemEnvs.Link
	if link == nil || receiver == nil {
		return
	}
	app := remenv.HookApp{Device: h.Device, Name: a.RemEnvs.MacName,
		Answer: func(ctx context.Context, event string, body []byte) []byte {
			if event == agent.HookStop || event == agent.HookStopFailure || event == agent.HookUserPromptSubmit {
				a.post(func() { a.setRemEnvAnswered(paneID, "") })
			}
			return deliverRemEnvHookCtx(ctx, receiver, tokens, event, body)
		},
		Settled: func(by string, body []byte) {
			words := remEnvAnsweredWords(remenv.MacWords(by, a.RemEnvs.MacName), body)
			a.post(func() { a.setRemEnvAnswered(paneID, words) })
		},
		Unsent: func(event string) {
			if event == agent.HookPermissionRequest {
				a.post(func() { a.setRemEnvAnswered(paneID, remEnvUnsentWords(h.Name)) })
			}
		}}
	a.remEnvAskHooks(&app, paneID, id)
	if h.Revision >= remenvapi.StateSince {
		app.State = a.remEnvStateBox(paneID)
	}
	hooks := a.hooks
	app.StateBy = func(state, byName string) {
		by := remenv.MacWords(byName, a.RemEnvs.MacName)
		a.post(func() {
			if _, _, p, ok := a.State.Pane(paneID); !ok || p.JoinedFrom == "" || p.JoinedFrom != by || hooks == nil {
				return
			}
			hooks.Publish(agent.Event{PaneID: paneID, Hook: stateHook(state)})
		})
	}
	a.keepRemEnvAttached(h.ID, paneID, "hooks", func(ctx context.Context) error {
		return link.AttachHooks(ctx, h.Name, h.Target, h.Revision, id, app)
	})
}

func (a *App) keepRemEnvAttached(remEnv, paneID core.ID, kind string, attach func(context.Context) error) {
	ctx, cancel := context.WithCancel(context.Background())
	t := &a.remEnvsState().agentTools
	key := string(paneID) + "\x00" + kind
	t.mu.Lock()
	if t.gone[remEnv] {
		t.mu.Unlock()
		cancel()
		return
	}
	if stop := t.stop[key]; stop != nil {
		stop()
	}
	if t.stop == nil {
		t.stop, t.hostOf = map[string]context.CancelFunc{}, map[string]core.ID{}
	}
	t.stop[key], t.hostOf[key] = cancel, remEnv
	t.mu.Unlock()
	crash.Go("hostagenttools", func() {
		wait := remEnvToolsRetry
		for {
			if over := a.reachOver(remEnv); over != nil {
				select {
				case <-ctx.Done():
					return
				case <-over:
				}
				wait = remEnvToolsRetry
			}
			began := a.now()
			err := attach(remenv.Quietly(ctx))
			if err == nil || ctx.Err() != nil {
				return
			}
			if a.now().Sub(began) >= remEnvToolsLived {
				wait = remEnvToolsRetry
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(wait):
			}
			wait = min(wait*2, remEnvToolsRetryMost)
		}
	})
}

func (a *App) stopRemEnvStreams(remEnv core.ID) {
	t := &a.remEnvsState().agentTools
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.gone == nil {
		t.gone = map[core.ID]bool{}
	}
	t.gone[remEnv] = true
	for key, h := range t.hostOf {
		if h == remEnv {
			t.stop[key]()
			delete(t.stop, key)
			delete(t.hostOf, key)
		}
	}
}

func (a *App) stopRemEnvTools(paneID core.ID) {
	t := &a.remEnvsState().agentTools
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, kind := range []string{"hooks", "tools", "control"} {
		key := string(paneID) + "\x00" + kind
		if stop := t.stop[key]; stop != nil {
			stop()
			delete(t.stop, key)
			delete(t.hostOf, key)
		}
	}
}

func remEnvAnsweredWords(by string, body []byte) string {
	var out struct {
		Hook struct {
			Decision struct {
				Behavior string `json:"behavior"`
			} `json:"decision"`
		} `json:"hookSpecificOutput"`
	}
	_ = json.Unmarshal(body, &out)
	switch out.Hook.Decision.Behavior {
	case "allow":
		return by + " allowed it"
	case "deny":
		return by + " denied it"
	}
	return by + " answered it"
}

func remEnvUnsentWords(host string) string {
	return "your answer didn't reach " + host + "; answer again when it asks"
}

func (a *App) setRemEnvAnswered(paneID core.ID, words string) {
	if _, _, p, ok := a.State.Pane(paneID); !ok || p.RemEnvAnswered == words {
		return
	}
	a.apply(a.now(), core.SetPaneRemEnvAnswered{PaneID: paneID, Words: words})
}

func (a *App) ownSignInWords(caller concierge.Caller) (string, bool) {
	if !caller.Agent() {
		return "", false
	}
	own, ok := a.State.OwnSignIn(caller.ID)
	if !ok {
		return "", false
	}
	return "You run on " + own + ", none of this Mac's accounts: their usage is this Mac's, and bento doesn't count yours.", true
}

func (a *App) holdRemEnvStream(remEnv, paneID core.ID, kind string, cancel context.CancelFunc) bool {
	t := &a.remEnvsState().agentTools
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.gone[remEnv] {
		return false
	}
	key := string(paneID) + "\x00" + kind
	if stop := t.stop[key]; stop != nil {
		stop()
	}
	if t.stop == nil {
		t.stop, t.hostOf = map[string]context.CancelFunc{}, map[string]core.ID{}
	}
	t.stop[key], t.hostOf[key] = cancel, remEnv
	return true
}
