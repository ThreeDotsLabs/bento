package core

import (
	"slices"
	"strings"
	"time"
)

type ShellRun struct {
	Argv       []string  `json:"argv,omitempty"`
	At         time.Time `json:"at,omitzero"`
	Piped      bool      `json:"piped,omitempty"`
	FullScreen bool      `json:"fullScreen,omitempty"`
}

func (r ShellRun) None() bool { return len(r.Argv) == 0 }

func (r ShellRun) IsZero() bool { return r.None() }

func (r ShellRun) Line() string {
	if titled(r.Argv) {
		return r.Argv[0]
	}
	words := make([]string, len(r.Argv))
	for i, arg := range r.Argv {
		words[i] = shellWord(arg, i == 0)
	}
	return strings.Join(words, " ")
}

func titled(argv []string) bool {
	if len(argv) < 2 || !strings.Contains(argv[0], " ") {
		return false
	}
	for _, arg := range argv[1:] {
		if arg != "" {
			return false
		}
	}
	return true
}

func shellWord(arg string, first bool) string {
	plain := arg != "" && !(first && strings.Contains(arg, "="))
	for _, r := range arg {
		if !plain {
			break
		}
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
		case strings.ContainsRune("_@%+=:,./-", r):
		default:
			plain = false
		}
	}
	if plain {
		return arg
	}
	return "'" + strings.ReplaceAll(arg, "'", `'\''`) + "'"
}

type Rerun struct {
	Line   string    `json:"line,omitempty"`
	At     time.Time `json:"at,omitzero"`
	Before string    `json:"before,omitempty"`
}

func (r Rerun) None() bool { return r.Line == "" }

func (r Rerun) IsZero() bool { return r.None() }

type ShellRunning struct {
	PaneID     ID
	Argv       []string
	Piped      bool
	FullScreen bool
}

type ShellsRestarted struct{}

type DismissRerun struct{ PaneID ID }

type SetShellRerun struct{ Off bool }

func (ShellRunning) isCommand()    {}
func (ShellsRestarted) isCommand() {}
func (DismissRerun) isCommand()    {}
func (SetShellRerun) isCommand()   {}

func (a *applier) applyRerun(cmd Command) error {
	switch c := cmd.(type) {
	case ShellRunning:
		p := a.s.pane(c.PaneID)
		if p == nil || p.Kind != PaneShell {
			return nil
		}
		same := slices.Equal(p.Running.Argv, c.Argv)
		if same && (p.Running.Piped || !c.Piped) && (p.Running.FullScreen || !c.FullScreen) {
			return nil
		}
		run := ShellRun{Argv: slices.Clone(c.Argv), At: a.now, Piped: c.Piped, FullScreen: c.FullScreen}
		if len(c.Argv) == 0 {
			run = ShellRun{}
		} else if same {
			run.At, run.FullScreen = p.Running.At, p.Running.FullScreen || c.FullScreen
		}
		p.Running = run
		a.emit(PaneChanged{c.PaneID})
		return nil
	case ShellsRestarted:
		a.eachShell(func(p *Pane) {
			if p.HelperTerm == "" {
				a.shellIsNew(p)
			}
		})
		return nil
	case DismissRerun:
		p := a.s.pane(c.PaneID)
		if p == nil || p.Rerun.None() {
			return nil
		}
		p.Rerun = Rerun{}
		a.emit(PaneChanged{c.PaneID})
		return nil
	case SetShellRerun:
		if a.s.Settings.NoShellRerun == c.Off {
			return nil
		}
		a.s.Settings.NoShellRerun = c.Off
		a.emit(SettingsChanged{})
		if c.Off {
			a.eachShell(func(p *Pane) {
				if !p.Rerun.None() {
					p.Rerun = Rerun{}
					a.emit(PaneChanged{p.ID})
				}
			})
		}
		return nil
	}
	return ErrUnknownCommand
}

func (a *applier) shellIsNew(p *Pane) bool {
	run := p.Running
	if run.None() {
		return false
	}
	p.Running = ShellRun{}
	if !run.Piped && p.AgentID == "" && !a.s.Settings.NoShellRerun {
		p.Rerun = Rerun{Line: run.Line(), At: run.At}
	}
	return true
}

func (a *applier) eachShell(f func(*Pane)) {
	for i := range a.s.Spaces {
		for j := range a.s.Spaces[i].Worktrees {
			for k := range a.s.Spaces[i].Worktrees[j].Tabs {
				panes := a.s.Spaces[i].Worktrees[j].Tabs[k].Panes
				for n := range panes {
					if panes[n].Kind == PaneShell {
						f(&panes[n])
					}
				}
			}
		}
	}
	a.s.EachTerminalPane(func(_ *Tab, p *Pane) {
		if p.Kind == PaneShell {
			f(p)
		}
	})
}
