package app

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"sync/atomic"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/core"
)

func typedOpencodeInSandbox(t core.SandboxType) string {
	if t == core.SandboxMac {
		return "typed in a sandbox's shell, opencode runs as typed, without bento's status and tools: ⌘T › Agent with… › OpenCode runs it as bento's agent in this sandbox"
	}
	return "OpenCode doesn't run as bento's agent in " + t.Name() + " yet: this opencode runs as typed, without bento's status and tools"
}

const typedOpencodeGrace = 10 * time.Second

type typedOpencodeRun struct {
	live *atomic.Bool
	at   time.Time
	seen bool
}

func (a *App) typedOpencodeWait() time.Duration {
	if a.TypedOpencodeWait > 0 {
		return a.TypedOpencodeWait
	}
	return agent.TypedOpencodeWait - 5*time.Second
}

func (a *App) typedOpencode(ctx context.Context, pane core.ID, l agent.Launch, oc agent.TypedOpencode, done func(agent.TypedLaunch, error)) {
	if oc.Session != "" {
		l.SessionID, l.Resume = oc.Session, true
	}
	l.ContinueNewest = oc.Continue && oc.Session == ""
	l.DecidePermission = a.hooks.DecidePermission
	if oc.Auto {
		l.DecidePermission = agent.OpencodeAuto(l.DecidePermission)
	}
	l.Instructions = a.hooks.PromptContext(pane)
	l.Key.Env = slices.Clone(l.Key.Env)
	start, hooks, wake := a.StartController, a.hooks, a.OnOutput
	live := new(atomic.Bool)
	wait := a.typedOpencodeWait()
	screen := slices.Clone(oc.Screen)
	if oc.Folder != "" {
		screen = append(screen, l.Dir)
	}
	a.background(func() {
		startCtx, cancel := context.WithTimeout(ctx, wait)
		defer cancel()
		backend, err := start(startCtx, l, func(ev agent.Event) {
			if ev.Hook != agent.HookSessionControl && live.Load() {
				ev.PaneID = pane
				if hooks.Publish(ev) {
					return
				}
			}
			if wake != nil {
				wake()
			}
		})
		if err != nil && ctx.Err() == nil && errors.Is(startCtx.Err(), context.DeadlineExceeded) {
			err = agent.ErrTypedLate
		}
		var t agent.TypedLaunch
		var thread string
		if err == nil {
			thread = backend.Snapshot().ThreadID
			attached := backend.PreparedLaunch()
			attached.RemoteURL, attached.SessionID = backend.Endpoint(), thread
			t = attached.Typed(screen)
		}
		a.post(func() { a.typedOpencodeUp(ctx, pane, backend, live, oc.Prompt, t, thread, err, done) })
	})
}

func (a *App) typedOpencodeUp(ctx context.Context, pane core.ID, backend agent.ControlledSession, live *atomic.Bool, prompt string, t agent.TypedLaunch, thread string, err error, done func(agent.TypedLaunch, error)) {
	if err != nil {
		a.hooks.Grant(pane, false)
		if !errors.Is(err, agent.ErrTypedLate) {
			err = fmt.Errorf("OpenCode's session didn't start: %w", err)
		}
		done(agent.TypedLaunch{}, err)
		return
	}
	s := a.sessions[pane]
	_, busy := a.State.AgentForPane(pane)
	if s == nil || s.exited || busy || ctx.Err() != nil {
		a.background(func() { _ = backend.Close() })
		if !busy {
			a.hooks.Grant(pane, false)
		}
		done(asTyped, nil)
		return
	}
	a.releaseCodex(s)
	s.codex = backend
	s.typedOpencode = &typedOpencodeRun{live: live, at: a.now()}
	s.titled = false
	now := a.now()
	session := ""
	if core.PlainSessionID(thread) {
		session = thread
	}
	a.apply(now, core.AttachAgent{PaneID: pane, Name: core.AgentOpencode.Name(), SessionID: session})
	if ag, ok := a.State.AgentForPane(pane); ok && prompt != "" {
		_ = a.Dispatch(now, core.QueuePrompt{AgentID: ag.ID, Text: prompt, At: now})
	}
	live.Store(true)
	a.hooks.Publish(agent.Event{PaneID: pane, Hook: agent.HookSessionStart, SessionID: thread, Agent: core.AgentOpencode})
	done(t, nil)
}

func (a *App) followTypedOpencode(now time.Time, id core.ID, s *session, argv []string) {
	run := s.typedOpencode
	if run == nil {
		return
	}
	if opencodeInFront(argv) {
		run.seen = true
		return
	}
	if !run.seen && (typedHelperInFront(argv) || now.Sub(run.at) < typedOpencodeGrace) {
		return
	}
	if ag, ok := a.State.AgentForPane(id); ok && ag.Name == core.AgentOpencode.Name() {
		a.apply(now, core.DetachAgent{PaneID: id})
		return
	}
	a.typedEnded(id)
}

func opencodeInFront(argv []string) bool {
	if len(argv) == 0 {
		return false
	}
	isOpencode := func(p string) bool {
		b := filepath.Base(p)
		return b == "opencode" || b == "opencode.cjs"
	}
	if isOpencode(argv[0]) {
		return true
	}
	switch filepath.Base(argv[0]) {
	case "node", "bun":
		return len(argv) > 1 && isOpencode(argv[1])
	}
	return false
}

func typedHelperInFront(argv []string) bool {
	return len(argv) > 2 && argv[1] == "typed-agent"
}
