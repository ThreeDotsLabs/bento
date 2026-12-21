package app

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/agents"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/crash"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/term"
)

func (a *App) agentRunner() agents.Runner { return a.Agents }

func (a *App) attachRun(s *session, pane core.ID, kind core.AgentKind) {
	if at, ok := a.Agents.(agents.Attacher); ok && s.term != nil {
		s.run = at.Attach(pane, kind, s.term)
		interruptThroughController(s)
	}
}

func interruptThroughController(s *session) {
	stop, ok := s.codex.(agent.TurnInterrupter)
	switch {
	case !ok:
	case s.run == nil && s.term != nil:
		s.stops.Store(&interruptingTerminal{Terminal: s.term, stop: stop})
	case s.run != nil:
		if _, done := s.run.(interruptsThrough); !done {
			s.run = interruptsThrough{Session: s.run, term: &interruptingTerminal{Terminal: s.run.Terminal(), stop: stop}}
		}
	}
}

type interruptsThrough struct {
	agents.Session
	term *interruptingTerminal
}

func (s interruptsThrough) Interrupt() (bool, error) { return s.term.InterruptTurn() }

func (s interruptsThrough) Terminal() agents.Terminal { return s.term }

type interruptingTerminal struct {
	agents.Terminal
	stop agent.TurnInterrupter
}

func (t *interruptingTerminal) InterruptTurn() (bool, error) {
	t.InterruptTurnThen(nil)
	return true, nil
}

func (t *interruptingTerminal) InterruptTurnThen(failed func(error)) {
	crash.Go("interrupting an agent's turn", func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := t.stop.InterruptTurn(ctx); err != nil {
			slog.Warn("interrupting an agent's turn through its server", "err", err)
			if failed != nil {
				failed(err)
			}
		}
	})
}

func (s *session) live() bool { return s.run != nil || s.term != nil }

func (s *session) exitCode() (int, bool) {
	if s.run != nil {
		return s.run.Exited()
	}
	return s.term.ExitCode()
}

func (s *session) close() error {
	if s.control != nil {
		_ = s.control.Close()
	}
	if s.run != nil {
		return s.run.Close()
	}
	return s.term.Close()
}

func (s *session) detach() error {
	if d, ok := s.control.(interface{ Detach() error }); ok {
		_ = d.Detach()
	} else if s.control != nil {
		_ = s.control.Close()
	}
	if d, ok := s.codex.(interface{ Detach() error }); ok {
		_ = d.Detach()
	}
	if s.run != nil {
		return s.run.Close()
	}
	return s.term.Close()
}

func (a *App) closeSession(pane core.ID) (s *session, gone func()) {
	s, ok := a.sessions.lookup(pane)
	if !ok {
		return nil, func() {}
	}
	a.sessions.take(pane)
	return s, a.closeBehind(s)
}

func (a *App) parkSession(pane core.ID) {
	if s, ok := a.sessions.lookup(pane); ok {
		a.sessions.take(pane)
		a.parked[pane] = s
	}
}

func (a *App) closeBehind(s *session) (gone func()) {
	done := make(chan struct{})
	a.ending = slices.DeleteFunc(a.ending, isClosed)
	a.ending = append(a.ending, done)
	a.background(func() {
		defer close(done)
		_ = s.close()
	})
	return func() { <-done }
}

const EndingWait = 2 * time.Second

func (a *App) waitEnding(d time.Duration) {
	timeout := time.NewTimer(d)
	defer timeout.Stop()
	for _, done := range a.ending {
		select {
		case <-done:
		case <-timeout.C:
			return
		}
	}
	a.ending = nil
}

func isClosed(c chan struct{}) bool {
	select {
	case <-c:
		return true
	default:
		return false
	}
}

func (s *session) terminal() agents.Terminal {
	if s.run != nil {
		return s.run.Terminal()
	}
	if s.term == nil {
		return nil
	}
	if t := s.stops.Load(); t != nil {
		return t
	}
	return s.term
}

func (s *session) programDone() <-chan struct{} {
	t := agents.Terminal(nil)
	switch {
	case s.term != nil:
		return s.term.Done()
	case s.run != nil:
		t = s.run.Terminal()
	}
	if d, ok := t.(interface{ Done() <-chan struct{} }); ok {
		return d.Done()
	}
	return nil
}

func (s *session) screen() string {
	var text string
	switch {
	case s.run != nil:
		if t := s.run.Terminal(); t != nil {
			text = t.Text(false)
		}
	case s.term != nil:
		text = s.term.Text(false)
	}
	return screenOutput(text)
}

func screenOutput(text string) string {
	text = strings.TrimRight(text, " \n")
	if over := len(text) - remenv.MaxOutput; over > 0 {
		text = text[over:]
	}
	return tokenPattern.ReplaceAllString(text, "••••")
}

func (s *session) shown() bool {
	if s.run != nil {
		return s.run.Shown()
	}
	return s.term.Drew()
}

func (s *session) still() bool {
	if s.run != nil {
		return s.run.Still()
	}
	return s.term.Placeholder()
}

func (a *App) startSandboxedTerminal(s *sandboxStart, opts term.Options) (*term.Session, agents.Session, error) {
	if s.kind != sandbox.KindAgent {
		if a.StartTerminal == nil {
			return nil, nil, errors.New("no terminals in this world")
		}
		size := s.termSize()
		opts.Cols, opts.Rows, opts.OnOutput = size.Cols, size.Rows, a.OnOutput
		a.fromStill(s.paneID, &opts)
		t, err := a.StartTerminal(opts)
		return t, nil, err
	}
	size := s.termSize()
	st := agents.Start{Pane: s.paneID, Kind: s.provider, Launch: agent.Launch{Files: a.Files, AgentKind: s.provider, SessionID: s.sessionID, Resume: s.resume, Dir: s.worktree}, Attach: &opts, Cols: size.Cols, Rows: size.Rows}
	a.stillInto(s.paneID, &st)
	run, err := a.agentRunner().Start(context.Background(), st)
	if err != nil {
		return nil, nil, err
	}
	return nil, run, nil
}

func (a *App) sandboxedAgent(sess *session, s *sandboxStart) {
	if !sess.agent || sess.run != nil {
		return
	}
	a.attachRun(sess, s.paneID, s.provider)
}
