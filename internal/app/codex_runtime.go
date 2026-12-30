package app

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/said"
	"github.com/ThreeDotsLabs/bento/internal/term"
)

type codexStart struct {
	mu        sync.Mutex
	cancel    context.CancelFunc
	backend   agent.ControlledSession
	cleanup   func()
	cancelled bool
	active    bool
	done      chan struct{}
}

func (s *codexStart) attach(b agent.ControlledSession, cleanup func()) bool {
	s.mu.Lock()
	if s.cancelled {
		s.mu.Unlock()
		if b != nil {
			_ = b.Close()
		}
		if cleanup != nil {
			cleanup()
		}
		return false
	}
	s.backend, s.cleanup = b, cleanup
	s.mu.Unlock()
	return true
}

func (s *codexStart) stop() func() {
	s.mu.Lock()
	s.cancelled = true
	b, cleanup := s.backend, s.cleanup
	s.backend, s.cleanup = nil, nil
	s.mu.Unlock()
	if s.cancel != nil {
		s.cancel()
	}
	return func() {
		if b != nil {
			_ = b.Close()
		}
		if cleanup != nil {
			cleanup()
		}
	}
}

func (s *codexStart) close() { s.stop()() }

func (s *codexStart) live() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return !s.cancelled
}

func (s *codexStart) begin() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cancelled {
		return false
	}
	s.active = true
	return true
}
func (s *codexStart) wait() {
	s.mu.Lock()
	active, done := s.active, s.done
	s.mu.Unlock()
	if active && done != nil {
		<-done
	}
}

func (a *App) closeCodexStarts() {
	for id, run := range a.codexStarts {
		delete(a.codexStarts, id)
		run.close()
		run.wait()
	}
}

func (a *App) cancelCodexStart(id core.ID) (gone func()) {
	if run := a.codexStarts[id]; run != nil {
		delete(a.codexStarts, id)
		return a.backgroundDone(run.stop())
	}
	return func() {}
}

func (a *App) releaseCodex(s *session) (gone func()) {
	s.stops.Store(nil)
	if s.codexRun != nil {
		run := s.codexRun
		s.codexRun, s.codex = nil, nil
		return a.backgroundDone(run.stop())
	} else if s.codex != nil {
		c := s.codex
		s.codex = nil
		return a.backgroundDone(func() { _ = c.Close() })
	}
	return func() {}
}

func (a *App) backgroundDone(f func()) (wait func()) {
	done := make(chan struct{})
	a.background(func() {
		defer close(done)
		f()
	})
	return func() { <-done }
}

func (a *App) releaseCodexNow(s *session) {
	s.stops.Store(nil)
	if s.codexRun != nil {
		run := s.codexRun
		s.codexRun, s.codex = nil, nil
		run.close()
	} else if s.codex != nil {
		c := s.codex
		s.codex = nil
		_ = c.Close()
	}
}

func (a *App) startControlledPane(now time.Time, id core.ID, l agent.Launch, rel string, resume bool, after func()) bool {
	start := a.StartController
	if start == nil && a.StartCodex != nil {
		legacy := a.StartCodex
		start = func(ctx context.Context, l agent.Launch, onEvent func(agent.Event)) (agent.ControlledSession, error) {
			backend, err := legacy(ctx, l, onEvent)
			if err != nil {
				return nil, err
			}
			return backend, nil
		}
	}
	if start == nil || !agent.CanControlSession(l) {
		return false
	}
	a.cancelCodexStart(id)
	l.CarryIn = a.carriedFor(id, l.ForkFrom)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	run := &codexStart{cancel: cancel, done: make(chan struct{})}
	if a.codexStarts == nil {
		a.codexStarts = map[core.ID]*codexStart{}
	}
	a.codexStarts[id] = run
	l.Key.Env = append([]string(nil), l.Key.Env...)
	wake := a.OnOutput
	hooks := a.hooks
	publish := hooks != nil && agent.ControllerPublishesHooks(l.Kind())
	a.background(func() {
		defer close(run.done)
		if !run.begin() {
			return
		}
		defer cancel()
		if ctx.Err() != nil {
			return
		}
		backend, err := start(ctx, l, func(ev agent.Event) {
			if publish && ev.Hook != agent.HookSessionControl && run.live() {
				ev.PaneID = id
				if hooks.Publish(ev) {
					return
				}
			}
			if wake != nil {
				wake()
			}
		})
		if !run.attach(backend, nil) {
			return
		}
		if err != nil {
			run.close()
			kind := l.Kind()
			a.post(func() { a.controlledStartFailed(id, run, kind, err) })
			return
		}
		a.post(func() {
			if a.codexStarts[id] != run {
				a.background(run.close)
				return
			}
			delete(a.codexStarts, id)
			if _, _, _, exists := a.State.Pane(id); !exists {
				a.background(run.close)
				return
			}
			snapshot := backend.Snapshot()
			l = backend.PreparedLaunch()
			l.RemoteURL, l.SessionID = backend.Endpoint(), snapshot.ThreadID
			if core.PlainSessionID(snapshot.ThreadID) {
				a.apply(a.now(), core.SetPaneSession{PaneID: id, SessionID: snapshot.ThreadID})
			} else {
				slog.Warn("codex's thread id is no plain id: ignored", "pane", id, "id", firstRunes(snapshot.ThreadID, 80))
			}
			resolved := l.Resolve(agent.Provenance{Command: core.CommandFromAgents})
			if traced, ok := backend.(agent.SessionLaunchExplainer); ok {
				a.setPaneCommand(id, agent.ExplainControlled(l, traced.LaunchTrace(), resolved.Invocation), resolved.Invocation.Wrapped)
			} else {
				a.setPaneCommand(id, agent.Explain(resolved.Invocation), resolved.Invocation.Wrapped)
			}
			opts := resolved.Options()
			opts.OnOutput = a.OnOutput
			opts.Cols, opts.Rows = a.startSize(id)
			opts.Env = append(opts.Env, a.ExtraEnv...)
			if l.TerminalWrap != nil {
				cols, rows, out := opts.Cols, opts.Rows, opts.OnOutput
				opts = l.TerminalWrap(opts)
				opts.Cols, opts.Rows, opts.OnOutput = cols, rows, out
			}
			a.fromStill(id, &opts)
			opts.Agent = true
			terminal, err := a.StartTerminal(opts)
			if err != nil {
				a.background(run.close)
				a.apply(a.now(), startFailed(id, err))
				if term.IsMissingProgram(err) {
					err = notInstalled(err)
				}
				a.agentStartFailed(id, err)
				return
			}
			at := a.now()
			a.sessions.put(id, &session{term: terminal, agent: true, resume: resume, started: at, codex: backend, codexRun: run})
			a.attachRun(a.sessions.get(id), id, l.Kind())
			a.apply(at, core.SetPaneStart{PaneID: id, Dir: rel, At: at})
			a.noteStarted(at, id)
			a.claudeStarting(at, id, resume, snapshot.ThreadID)
			if publish {
				hooks.Publish(agent.Event{PaneID: id, Hook: agent.HookSessionStart, SessionID: snapshot.ThreadID, Agent: l.Kind()})
			}
			if after != nil {
				after()
			}
		})
	})
	return true
}

func (a *App) startCodexPane(now time.Time, id core.ID, l agent.Launch, rel string, resume bool, after func()) bool {
	return a.startControlledPane(now, id, l, rel, resume, after)
}

func (a *App) controlledStartFailed(id core.ID, run *codexStart, kind core.AgentKind, err error) {
	if a.codexStarts[id] != run {
		return
	}
	delete(a.codexStarts, id)
	if errors.Is(err, agent.ErrConversationGone) {
		gone := conversationGone(id, kind, "isn't where "+kind.Display()+" keeps it any more, so it can't be resumed")
		a.apply(a.now(), gone)
		a.agentStartFailed(id, errors.New(gone.Error))
		return
	}
	if errors.Is(err, agent.ErrNotInstalled) || term.IsMissingProgram(err) {
		why := a.notInstalledWords(id, kind)
		a.apply(a.now(), core.SetPaneStart{PaneID: id, Error: why})
		a.agentStartFailed(id, notInstalled(errors.New(why)))
		return
	}
	err = controlledStartWords(kind.Display(), err)
	cmd := startFailed(id, err)
	var f *agent.StartFailed
	if errors.As(err, &f) {
		cmd.Output = f.Output
	}
	a.apply(a.now(), cmd)
	a.agentStartFailed(id, err)
}

func controlledStartWords(name string, err error) error {
	var f *agent.StartFailed
	var u *agent.UnsupportedCodexCapability
	if errors.As(err, &f) || errors.As(err, &u) {
		return err
	}
	return outputErr{text: name + " didn't start: " + strings.TrimSuffix(said.Of(err), ".") + ".", err: err}
}

func (a *App) tickCodexBackends(now time.Time) {
	for id, s := range a.sessions.each() {
		if s.exited {
			continue
		}
		if a.hooks != nil && (s.codex == nil || !s.codex.Snapshot().Connected) {
			if controller, ok := a.hooks.CodexController(id); ok {
				s.codex = controller
			}
		}
		if s.codex == nil {
			continue
		}
		state := s.codex.Snapshot()
		ag, ok := a.State.AgentForPane(id)
		if !ok {
			continue
		}
		if !state.Connected {
			if !s.codexProblem {
				s.codexProblem = true
				a.apply(now, core.AddNotice{Notice: core.Notice{Title: agentName(ag) + " lost its session connection", Body: "Restart this agent to reconnect. Messages that were not confirmed remain in the outbox; check the conversation before sending them again."}})
			}
			continue
		}
		s.codexProblem = false
		a.sayModelFallback(now, id, s, ag)
		if state.ThreadID != "" {
			if _, _, pane, exists := a.State.Pane(id); exists && pane.SessionID != state.ThreadID {
				s.titled = false
				if core.PlainSessionID(state.ThreadID) {
					a.apply(now, core.SetPaneSession{PaneID: id, SessionID: state.ThreadID})
				} else if s.badThread != state.ThreadID {
					s.badThread = state.ThreadID
					slog.Warn("codex's thread id is no plain id: ignored", "pane", id, "id", firstRunes(state.ThreadID, 80))
				}
			}
		}
		if len(ag.Outbox) > 0 && !s.codexSending {
			a.deliverOutbox(now, ag.ID)
		}
		if state.Model == "" {
			continue
		}
		model, used := ag.Model, state.ContextUsed
		if model == "" {
			model = state.Model
		}
		if model != state.Model {
			used = -1
		}
		if ag.Model != model || ag.Effort != state.Effort || ag.ContextUsed != used {
			a.apply(now, core.AgentSetInfo{AgentID: ag.ID, Model: model, Effort: state.Effort, ContextUsed: used, Cost: ag.Cost, CostKnown: ag.CostKnown, APIDuration: ag.APIDuration})
		}
	}
}

func (a *App) deliverCodexOutbox(s *session, ag core.Agent, item core.OutboxItem, text string) bool {
	if s.codex == nil {
		return false
	}
	if s.codexSending {
		return true
	}
	if s.codexFailed == item.ID {
		return true
	}
	if !item.Now && !item.Forced && s.codex.Snapshot().TurnID != "" {
		return true
	}
	s.codexSending = true
	a.apply(a.now(), core.OutboxDelivering{AgentID: ag.ID, ItemID: item.ID})
	a.apply(a.now(), core.OutboxWriting{AgentID: ag.ID, ItemID: item.ID})
	controller := s.codex
	a.background(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		text, ordered := core.NumberedInOrder(text, item.Images)
		inside := a.imagesInside(s, ordered)
		images := make([]string, len(ordered))
		for i, im := range ordered {
			images[i] = inside(im)
		}
		err := controller.Deliver(ctx, text, images...)
		a.post(func() {
			if a.sessions.get(ag.PaneID) != s {
				return
			}
			s.codexSending = false
			if err != nil {
				s.codexFailed = item.ID
				a.apply(a.now(), core.OutboxNotSent{AgentID: ag.ID})
				a.apply(a.now(), core.AddNotice{Notice: sendFailedNotice("Could not confirm delivery to "+agentName(ag), ag, err, "The message remains in the outbox; check the conversation before sending it again.")})
				return
			}
			a.Notify.Hurry(a.now(), ag.ID)
			a.noteCodexSent(ag.PaneID, text, ordered)
			a.apply(a.now(), core.OutboxDelivered{AgentID: ag.ID, ItemIDs: []core.ID{item.ID}})
		})
	})
	return true
}

func (a *App) deliverNotes(s *session, ag core.Agent) bool {
	taker, ok := s.codex.(agent.NoteTaker)
	if !ok || !ag.Ready || a.now().Before(s.noteAfter) {
		return false
	}
	i := slices.IndexFunc(ag.Outbox, func(it core.OutboxItem) bool { return it.Note })
	if i < 0 {
		return false
	}
	item := ag.Outbox[i]
	text := a.State.RenderOutboxItem(item)
	if text == "" {
		a.apply(a.now(), core.OutboxDelivered{AgentID: ag.ID, ItemIDs: []core.ID{item.ID}})
		return false
	}
	s.codexSending = true
	a.apply(a.now(), core.OutboxDelivering{AgentID: ag.ID, ItemID: item.ID})
	a.background(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		err := taker.Note(ctx, text)
		a.post(func() {
			if a.sessions.get(ag.PaneID) != s {
				return
			}
			s.codexSending = false
			if err != nil {
				s.noteAfter = a.now().Add(5 * time.Second)
				slog.Warn("a note didn't reach the agent's conversation: sent again in 5 s", "pane", ag.PaneID, "err", err)
				return
			}
			a.apply(a.now(), core.OutboxDelivered{AgentID: ag.ID, ItemIDs: []core.ID{item.ID}})
		})
	})
	return true
}

func (a *App) notInstalledWords(id core.ID, kind core.AgentKind) string {
	if sp, _, p, ok := a.State.Pane(id); ok && a.paneSandbox(sp, p).Type.Containers() {
		return kind.Display() + " isn't installed in this space's sandbox: add it to its image in Space Settings, then Try Again."
	}
	return macNotInstalledWords(kind)
}

func macNotInstalledWords(kind core.AgentKind) string {
	why := kind.Display() + " isn't installed on this Mac."
	if line := core.AgentInstallLine(kind.Name()); line != "" {
		return why + " Install it with " + line + ", then Try Again."
	}
	return why + " Install it, then Try Again."
}
