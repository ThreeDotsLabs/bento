package app

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/adapters/agentinit"
	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
)

const typedOpencodeGrace = 10 * time.Second

type typedOpencodeRun struct {
	live *atomic.Bool
	at   time.Time
	seen bool
	kept bool
}

func (a *App) typedOpencodeWait() time.Duration {
	if a.TypedOpencodeWait > 0 {
		return a.TypedOpencodeWait
	}
	return agent.TypedOpencodeWait - 5*time.Second
}

func (a *App) typedOpencode(ctx context.Context, pane core.ID, l agent.Launch, oc agent.TypedOpencode, done func(agent.TypedLaunch, error)) {
	l, screen := a.typedOpencodeLaunch(pane, l, oc)
	if _, _, p, ok := a.State.Pane(pane); ok && p.HelperTerm != "" && a.serverInHelper(l.Kind(), l.Command) {
		a.typedOpencodeKept(ctx, pane, l, oc.Prompt, screen, done)
		return
	}
	start, hooks, wake := a.StartController, a.hooks, a.OnOutput
	live := new(atomic.Bool)
	wait := a.typedOpencodeWait()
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

func (a *App) typedOpencodeLaunch(pane core.ID, l agent.Launch, oc agent.TypedOpencode) (agent.Launch, []string) {
	if oc.Session != "" {
		l.SessionID, l.Resume = oc.Session, true
	}
	l.ContinueNewest = oc.Continue && oc.Session == ""
	l.DecidePermission = a.hooks.DecidePermission
	if oc.Auto {
		l.DecidePermission = agent.OpencodeAuto(l.DecidePermission)
	}
	l.Instructions = a.opencodeInstructions(pane)
	l.Key.Env = slices.Clone(l.Key.Env)
	screen := slices.Clone(oc.Screen)
	if oc.Folder != "" {
		screen = append(screen, l.Dir)
	}
	return l, screen
}

func (a *App) typedOpencodeUp(ctx context.Context, pane core.ID, backend agent.ControlledSession, live *atomic.Bool, prompt string, t agent.TypedLaunch, thread string, err error, done func(agent.TypedLaunch, error)) {
	if err != nil {
		a.hooks.Grant(pane, false)
		if !errors.Is(err, agent.ErrTypedLate) {
			err = controlledStartWords("OpenCode", err)
		}
		done(agent.TypedLaunch{}, err)
		return
	}
	s := a.sessions.get(pane)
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
	interruptThroughController(s)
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

func (a *App) typedOpencodeKept(ctx context.Context, pane core.ID, l agent.Launch, prompt string, screen []string, done func(agent.TypedLaunch, error)) {
	self, dir, fsys := a.SelfBinary, a.keptServerDir(pane), a.Files
	a.background(func() {
		launch, password, err := agent.KeptServerLaunch(l, self, dir, screen...)
		if err == nil {
			err = writeKeptPassword(fsys, dir, password)
		}
		a.post(func() {
			a.typedOpencodeHeld(ctx, pane, l, prompt, typedHeld{launch: launch, password: password, self: self, kept: true}, err, done)
		})
	})
}

func (a *App) typedOpencodeHeld(ctx context.Context, pane core.ID, l agent.Launch, prompt string, h typedHeld, err error, done func(agent.TypedLaunch, error)) {
	if err != nil {
		a.hooks.Grant(pane, false)
		done(agent.TypedLaunch{}, controlledStartWords("OpenCode", err))
		return
	}
	s := a.sessions.get(pane)
	_, busy := a.State.AgentForPane(pane)
	if s == nil || s.exited || busy || ctx.Err() != nil {
		dir, fsys := a.keptServerDir(pane), a.Files
		a.background(func() { _ = fsys.RemoveAll(dir) })
		if !busy {
			a.hooks.Grant(pane, false)
		}
		done(asTyped, nil)
		return
	}
	live := new(atomic.Bool)
	live.Store(true)
	s.typedOpencode = &typedOpencodeRun{live: live, at: a.now(), kept: true}
	s.titled = false
	now := a.now()
	a.apply(now, core.AttachAgent{PaneID: pane, Name: l.Kind().Name()})
	if ag, ok := a.State.AgentForPane(pane); ok && prompt != "" {
		_ = a.Dispatch(now, core.QueuePrompt{AgentID: ag.ID, Text: prompt, At: now})
	}
	if h.kept {
		a.helperRun.setServer(pane, h.password)
	}
	var t agent.TypedLaunch
	if h.answer != nil {
		t = *h.answer
	} else {
		t = h.launch.Typed(nil)
		t.Argv = []string{h.self, "opencode-controlled"}
	}
	done(t, nil)
	a.attachKeptServer(pane, l, h.password, true)
}

func writeKeptPassword(fsys files.FS, dir, password string) error {
	if err := fsys.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	return fsys.WriteFile(filepath.Join(dir, agent.KeptPasswordFile), []byte(password), 0o600)
}

func readKeptPassword(fsys files.FS, dir string) string {
	b, err := fsys.ReadFile(filepath.Join(dir, agent.KeptPasswordFile))
	if err != nil || len(b) > 256 {
		return ""
	}
	return strings.TrimSpace(string(b))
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
	if len(argv) > 1 && (argv[1] == "opencode-controlled" || argv[1] == agentinit.TypedCommand) {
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
