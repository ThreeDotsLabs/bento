package app

import (
	"slices"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

const pipeWindow = 2 * time.Second

func (a *App) followShellRun(now time.Time, id core.ID, s *session, argv []string) {
	if len(argv) == 0 {
		if s.running {
			ran, since := s.runArgv, s.runSince
			s.running, s.runArgv = false, nil
			a.apply(now, core.ShellRunning{PaneID: id})
			a.shellRunEnded(now, id, s, ran, since)
			return
		}
		if p, ok := a.anyPane(id); ok && !p.Running.None() && a.frontSaid(id, s) {
			a.apply(now, core.ShellRunning{PaneID: id})
		}
		return
	}
	switch {
	case s.runArmed:
		s.runArmed, s.running = false, true
		if !slices.Equal(s.runArgv, argv) {
			s.runArgv, s.runSince, s.runPiped = argv, now, false
		}
	case s.running && !slices.Equal(s.runArgv, argv):
		s.runArgv, s.runSince, s.runPiped = argv, now, false
	case !s.running:
		p, ok := a.anyPane(id)
		if !ok || p.Running.None() {
			return
		}
		s.running, s.runArgv, s.runSince, s.runPiped = true, argv, now, false
		if slices.Equal(p.Running.Argv, argv) {
			s.runSince, s.runPiped = p.Running.At, p.Running.Piped
		}
	}
	if !s.runPiped && now.Sub(s.runSince) < pipeWindow {
		s.runPiped = s.term.ForegroundPiped()
	}
	a.apply(now, core.ShellRunning{PaneID: id, Argv: argv, Piped: s.runPiped, FullScreen: s.term.Modes().AltScreen})
}
