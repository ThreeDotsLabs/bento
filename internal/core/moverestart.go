package core

import (
	"path"
	"slices"
	"strings"
)

type MoveRestart struct {
	Pane ID     `json:"pane"`
	Line string `json:"line"`
}

const (
	MoveShellPipedWhy  = "it ran in a pipe: bento doesn't know how it was started"
	MoveShellNoLineWhy = "bento doesn't know the line it was started with"
)

func MoveShellLine(p Pane) (line, why string) {
	switch {
	case p.Running.None():
		return "", ""
	case p.Running.Piped:
		return "", MoveShellPipedWhy
	case titled(p.Running.Argv):
		if p.Cmd != nil && strings.TrimSpace(p.Cmd.Line) != "" {
			return strings.TrimSpace(p.Cmd.Line), ""
		}
		return "", MoveShellNoLineWhy
	}
	return p.Running.Line(), ""
}

func MoveRestartOf(p Pane, picked []MoveRestart, before string) (start string, offer Rerun) {
	ticked := func(line string) bool {
		return slices.ContainsFunc(picked, func(r MoveRestart) bool { return r.Pane == p.ID && r.Line == line })
	}
	if p.Running.None() {
		if ticked(p.Rerun.Line) && !p.Rerun.None() {
			return p.Rerun.Line, Rerun{}
		}
		return "", p.Rerun
	}
	line, _ := MoveShellLine(p)
	switch {
	case line == "":
		return "", Rerun{}
	case ticked(line):
		return line, Rerun{}
	}
	return "", Rerun{Line: line, At: p.Running.At, Before: before}
}

func MoveRestartWords(line, from string) string {
	return "bento types " + line + " in its new tab · without what was set by hand on " + from + ": variables, secrets"
}

func MovedBefore(worktree, to string) string {
	return worktree + " moved to " + to
}

func MovedShellDir(from, to Worktree, cwd string) string {
	if cwd == "" {
		return ""
	}
	root, dir := path.Clean(PlacePath(from.Path)), path.Clean(PlacePath(cwd))
	rel, ok := strings.CutPrefix(dir, root+"/")
	if !ok || rel == "" {
		return ""
	}
	return path.Join(to.Path, rel)
}

func (s *State) moveRestarts(wt Worktree, asked []MoveRestart) ([]MoveRestart, string) {
	var out []MoveRestart
	for _, r := range asked {
		_, own, p, ok := s.Pane(r.Pane)
		if !ok {
			continue
		}
		if own.ID != wt.ID || p.Kind != PaneShell {
			return nil, "tab " + string(r.Pane) + " is no shell tab of " + wt.DisplayName()
		}
		if _, typed := s.AgentForPane(p.ID); typed {
			return nil, "tab " + string(r.Pane) + " runs an agent typed there: it moves as an agent, not as a program"
		}
		if strings.TrimSpace(r.Line) == "" {
			return nil, "tab " + string(r.Pane) + " has no line to type there"
		}
		if !slices.ContainsFunc(out, func(x MoveRestart) bool { return x.Pane == r.Pane }) {
			out = append(out, MoveRestart{Pane: r.Pane, Line: strings.TrimSpace(r.Line)})
		}
	}
	return out, ""
}

type SetPaneStartLine struct {
	PaneID ID
	Line   string
}

type OfferMovedRerun struct {
	PaneID ID
	Rerun  Rerun
}

func (SetPaneStartLine) isCommand() {}
func (OfferMovedRerun) isCommand()  {}

func (s *State) PaneStartLines() map[ID]string {
	var out map[ID]string
	for i := range s.Spaces {
		sp := &s.Spaces[i]
		for i := range sp.Worktrees {
			wt := &sp.Worktrees[i]
			for i := range wt.Tabs {
				t := &wt.Tabs[i]
				for i := range t.Panes {
					p := &t.Panes[i]
					if p.StartLine != "" {
						if out == nil {
							out = map[ID]string{}
						}
						out[p.ID] = p.StartLine
					}
				}
			}
		}
	}
	return out
}

func (a *applier) applyMoveRestart(cmd Command) error {
	switch c := cmd.(type) {
	case SetPaneStartLine:
		p := a.s.pane(c.PaneID)
		if p == nil {
			return nil
		}
		if p.Kind != PaneShell {
			return ValidationError{"a program is started again in a shell tab"}
		}
		if p.StartLine != c.Line {
			p.StartLine = c.Line
			a.emit(PaneChanged{p.ID})
		}
		return nil
	case OfferMovedRerun:
		p := a.s.pane(c.PaneID)
		if p == nil || p.Kind != PaneShell || c.Rerun.None() {
			return nil
		}
		p.Rerun = c.Rerun
		a.emit(PaneChanged{p.ID})
		return nil
	}
	return ErrUnknownCommand
}
