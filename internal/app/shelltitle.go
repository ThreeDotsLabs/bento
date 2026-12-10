package app

import (
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
)

const ShellTitleMax = 20

func (a *App) tickShellTitles(now time.Time) {
	fixed := a.State.Settings.FixedShellTitles
	for id, s := range a.sessions.each() {
		if s.agent {
			continue
		}
		if s.exited {
			s.frontAgent = ""
			a.followShellRun(now, id, s, nil)
			continue
		}
		if !fixed {
			s.fixedTitle = false
		} else if !s.fixedTitle {
			s.fixedTitle = true
			a.apply(now, core.ShellSetTitle{PaneID: id, Title: shellName(a.Files)})
		}
		if s.term.TakeEntered() {
			s.armed, s.runArmed = true, true
		}
		argv, pid, ok := a.foregroundOf(id, s)
		if !ok {
			argv = nil
		}
		a.watchForeground(now, id, s, argv, pid)
		a.followShellCodex(now, id, s, argv)
		a.followTypedOpencode(now, id, s, argv)
		a.tickShellPushes(now, id, s, argv)
		a.followShellRun(now, id, s, argv)
		a.tellShellFront(now, id, s, argv)
		s.frontAgent = typedAgentOf(argv)
		if ag, attached := a.State.AgentForPane(id); attached && (ag.Name == core.AgentCodex.Name() || ag.Name == core.AgentOpencode.Name()) {
			continue
		}
		if !ok {
			s.foreground = ""
			continue
		}
		s.foreground = shellTitle(argv)
		if !s.armed {
			continue
		}
		s.armed = false
		if !fixed {
			a.apply(now, core.ShellSetTitle{PaneID: id, Title: s.foreground})
		}
	}
}

func (a *App) followShellCodex(now time.Time, id core.ID, s *session, argv []string) {
	if _, _, p, ok := a.State.Pane(id); !ok || p.Kind != core.PaneShell {
		return
	}
	codex := len(argv) > 0 && filepath.Base(argv[0]) == "codex"
	if codex == s.shellCodex {
		return
	}
	s.shellCodex = codex
	if codex {
		if _, attached := a.State.AgentForPane(id); !attached {
			s.titled = false
		}
		s.termTitle = ""
		a.apply(now, core.AttachAgent{PaneID: id, Name: core.AgentCodex.Name()})
	} else if ag, ok := a.State.AgentForPane(id); ok && ag.Name == core.AgentCodex.Name() {
		a.apply(now, core.DetachAgent{PaneID: id})
	}
}

func shellTitle(argv []string) string {
	if typedHelperInFront(argv) {
		argv = argv[2:]
	}
	if len(argv) == 0 {
		return ""
	}
	parts := append([]string{filepath.Base(argv[0])}, argv[1:]...)
	title := []rune(strings.Join(parts, " "))
	if len(title) <= ShellTitleMax {
		return string(title)
	}
	return strings.TrimRight(string(title[:ShellTitleMax-1]), " ") + "…"
}

func typedAgentOf(argv []string) core.AgentKind {
	if typedHelperInFront(argv) {
		argv = argv[2:]
	}
	if len(argv) == 0 || !slices.Contains(agent.TypedAgents, filepath.Base(argv[0])) {
		return ""
	}
	return core.AgentKindOfName(filepath.Base(argv[0]))
}

func shellName(fsys files.FS) string {
	shell := fsys.Getenv("SHELL")
	if shell == "" {
		shell = "/bin/sh"
	}
	return strings.TrimPrefix(filepath.Base(shell), "-")
}
