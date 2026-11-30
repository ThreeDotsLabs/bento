package app

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/agents"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/crash"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/term"
)

func (a *App) agentRunner() agents.Runner { return a.Agents }

func (a *App) attachRun(s *session, pane core.ID, kind core.AgentKind) {
	if at, ok := a.Agents.(agents.Attacher); ok && s.term != nil {
		s.run = at.Attach(pane, kind, s.term)
		if stop, ok := s.codex.(agent.TurnInterrupter); ok && s.run != nil {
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
	crash.Go("interrupting an agent's turn", func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := t.stop.InterruptTurn(ctx); err != nil {
			slog.Warn("interrupting an agent's turn through its server", "err", err)
		}
	})
	return true, nil
}

func (s *session) live() bool { return s.run != nil || s.term != nil }

func (s *session) exitCode() (int, bool) {
	if s.run != nil {
		return s.run.Exited()
	}
	return s.term.ExitCode()
}

func (s *session) close() error {
	if s.run != nil {
		return s.run.Close()
	}
	return s.term.Close()
}

func (s *session) terminal() agents.Terminal {
	if s.run != nil {
		return s.run.Terminal()
	}
	if s.term == nil {
		return nil
	}
	return s.term
}

func (s *session) lastLine() string {
	if s.run != nil {
		return lastScreenLine(s.run.LastLine())
	}
	return lastScreenLine(s.term.Text(false))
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
		opts.Cols, opts.Rows, opts.OnOutput = 80, 24, a.OnOutput
		a.fromStill(s.paneID, &opts)
		t, err := a.StartTerminal(opts)
		return t, nil, err
	}
	st := agents.Start{Pane: s.paneID, Kind: s.provider, Launch: agent.Launch{Files: a.Files, AgentKind: s.provider, SessionID: s.sessionID, Resume: s.resume, Dir: s.worktree}, Attach: &opts, Cols: 80, Rows: 24}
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
