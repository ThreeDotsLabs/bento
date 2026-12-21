package core

import (
	"cmp"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

type MoveShellProgram struct {
	Pane    ID
	Program string
	Agent   bool
	InTurn  bool
	Carried bool
	Session string
	Flags   []string
	Why     string
	Line    string
	NoLine  string
}

type MoveEndsTyped struct{ Panes []ID }

func (MoveEndsTyped) isEvent() {}

func (s *State) typedAgent(ag Agent) bool {
	_, _, p, ok := s.Pane(ag.PaneID)
	return ok && p.Kind == PaneShell
}

func (s *State) movingAgent(ag Agent, wtID ID) bool {
	return ag.WorktreeID == wtID && !s.typedAgent(ag)
}

func (s *State) MovingAgents(wtID ID) []Agent {
	var out []Agent
	for _, ag := range s.Agents {
		if s.movingAgent(ag, wtID) {
			out = append(out, ag)
		}
	}
	return out
}

func (s *State) MoveShellPrograms(wtID, to ID) []MoveShellProgram {
	sp, wt := s.worktree(wtID)
	if wt == nil {
		return nil
	}
	var out []MoveShellProgram
	for i := range wt.Tabs {
		t := &wt.Tabs[i]
		for i := range t.Panes {
			p := &t.Panes[i]
			if p.Kind != PaneShell {
				continue
			}
			if ag, ok := s.AgentForPane(p.ID); ok {
				prog := MoveShellProgram{Pane: p.ID, Program: cmpOr(ag.Name, string(AgentClaude)), Agent: true, InTurn: ag.InTurn()}
				prog.Why = s.typedCarryWhy(*sp, *wt, *p, ag, to)
				if prog.Why == "" {
					prog.Carried, prog.Session, prog.Flags = true, p.SessionID, TypedOwnFlags(p.Running.Argv)
				}
				out = append(out, prog)
				continue
			}
			if !p.Running.None() {
				prog := MoveShellProgram{Pane: p.ID, Program: filepath.Base(p.Running.Argv[0])}
				prog.Line, prog.NoLine = MoveShellLine(*p)
				out = append(out, prog)
			}
		}
	}
	return out
}

func (s *State) typedCarryWhy(sp Space, wt Worktree, p Pane, ag Agent, to ID) string {
	who := cmpOr(ag.Name, string(AgentClaude))
	kind := cmp.Or(p.AgentRan, AgentKindOfName(ag.Name))
	if f, _ := FactsOf(kind); !f.TypedMovesAlong {
		return "bento starts a typed " + kind.Name() + " as its agent only on " + ThisMac + ", so it can't start it again on " + s.placeName(to)
	}
	if !PlainSessionID(p.SessionID) {
		return "bento doesn't know " + who + "'s conversation, so it can't start it again with it"
	}
	if !s.WorktreePlace(wt).CopiesConversationsToThisMac() && p.InSandbox && sp.Sandbox.On() && sp.Sandbox.Conversations(kind) == ConversationsApart {
		return who + " runs in " + sp.Sandbox.Type.Name() + " without a saved home, so the conversation can't come along"
	}
	if to == "" && sp.Sandbox.On() && sp.Sandbox.Conversations(kind) == ConversationsApart {
		return "this space's " + sp.Sandbox.Type.Name() + " agents start without a saved home, so the conversation can't come along"
	}
	return ""
}

func TypedOwnFlags(argv []string) []string {
	if len(argv) < 2 {
		return nil
	}
	var out []string
	for i := 1; i < len(argv); i++ {
		name, _, eq := strings.Cut(argv[i], "=")
		switch name {
		case "-r", "--resume", "--session-id":
			if !eq && i+1 < len(argv) && !strings.HasPrefix(argv[i+1], "-") {
				i++
			}
			continue
		case "-c", "--continue", "--fork-session":
			continue
		}
		out = append(out, argv[i])
	}
	return out
}

func TypedCarryLine(program, session string, resume bool) string {
	if resume && PlainSessionID(session) {
		return program + " --resume " + session
	}
	return program
}

func MoveShellsWords(progs []MoveShellProgram, from string) string {
	progs = slices.DeleteFunc(slices.Clone(progs), func(p MoveShellProgram) bool { return p.Carried })
	if len(progs) == 0 {
		return ""
	}
	var names, agents []string
	for _, p := range progs {
		if !slices.Contains(names, p.Program) {
			names = append(names, p.Program)
		}
		if p.Agent && !slices.Contains(agents, p.Program) {
			agents = append(agents, p.Program)
		}
	}
	words := "1 shell tab runs " + strings.Join(names, ", ") + ": it ends with the move"
	if len(progs) > 1 {
		words = strconv.Itoa(len(progs)) + " shell tabs run " + strings.Join(names, ", ") + ": they end with the move"
	}
	switch {
	case len(agents) == 0:
	case len(progs) == 1:
		words += "; its conversation stays on " + from
	case len(agents) == 1:
		words += "; " + agents[0] + "'s conversation stays on " + from
	default:
		words += "; " + strings.Join(agents, " and ") + "'s conversations stay on " + from
	}
	return words
}

func MoveTypedRow(progs []MoveShellProgram, to string) (name, what string) {
	var names []string
	var own []string
	for _, p := range progs {
		if !p.Carried {
			continue
		}
		names = append(names, p.Program)
		if len(p.Flags) > 0 {
			own = append(own, p.Program)
		}
	}
	switch len(names) {
	case 0:
		return "", ""
	case 1:
		name, what = names[0]+" in a shell tab", "moves too, with its conversation: bento starts it again on "+to
	default:
		name, what = strings.Join(names, " and ")+" in shell tabs", "move too, with their conversations: bento starts them again on "+to
	}
	for _, prog := range own {
		whose := "its"
		if len(names) > 1 {
			whose = prog + "'s"
		}
		what += "; " + whose + " own flags aren't carried: it starts as bento starts a typed " + prog
	}
	return name, what
}

func (s *State) MoveTypedInTurn(wtID, to ID) string {
	for _, p := range s.MoveShellPrograms(wtID, to) {
		if p.Agent && p.InTurn && !p.Carried {
			return p.Program + " in a shell tab is in a turn"
		}
	}
	return ""
}

func (s *State) MoveCarriedInTurn(wtID, to ID) string {
	for _, p := range s.MoveShellPrograms(wtID, to) {
		if p.Carried && p.InTurn {
			return p.Program + " in a shell tab is in a turn"
		}
	}
	return ""
}

func (s *State) MoveTypedRefused(wtID, to ID, end bool) string {
	if why := s.MoveTypedInTurn(wtID, to); why != "" && !end {
		return why + ": move it once its turn ends, or end it with the move"
	}
	return ""
}

func (s *State) MoveCarriedRefused(wtID, to ID, now bool) string {
	if why := s.MoveCarriedInTurn(wtID, to); why != "" && !now {
		return why + ": move it once its turn ends, or stop it and move"
	}
	return ""
}

func (s *State) carriedPanes(wtID, to ID, inTurn bool) []ID {
	var out []ID
	for _, p := range s.MoveShellPrograms(wtID, to) {
		if p.Carried && (p.InTurn || !inTurn) {
			out = append(out, p.Pane)
		}
	}
	return out
}

func (s *State) carriedHolds(next *PendingContinue) bool {
	if next == nil || !next.Moves || next.Along != "" || !next.Shells && !next.OwnBranch {
		return false
	}
	return len(s.carriedPanes(next.From, s.moveTo(next), true)) > 0
}

func (s *State) moveTo(next *PendingContinue) ID {
	if _, wt := s.worktree(next.WorktreeID); wt != nil {
		return wt.RemEnv
	}
	return next.To
}

func (a *applier) carriedTurnEnded(wtID ID) {
	_, wt := a.s.worktree(wtID)
	if wt == nil {
		return
	}
	for i := range a.s.Spaces {
		sp := &a.s.Spaces[i]
		for i := range sp.Worktrees {
			w := &sp.Worktrees[i]
			for i := range w.Tabs {
				t := &w.Tabs[i]
				for i := range t.Panes {
					p := &t.Panes[i]
					if pc := p.ContinueNext; pc != nil && pc.Moves && pc.From == wtID && !pc.Starting && pc.Along == "" {
						a.continueMayGo(a.s.pane(p.ID))
					}
				}
			}
		}
	}
}

func (a *applier) endTyped(wtID, to ID) {
	var panes []ID
	for _, p := range a.s.MoveShellPrograms(wtID, to) {
		if p.Agent && p.InTurn && !p.Carried {
			panes = append(panes, p.Pane)
		}
	}
	if len(panes) > 0 {
		a.emit(MoveEndsTyped{Panes: panes})
	}
}

type TypedCarry struct {
	Program     string `json:"program"`
	Session     string `json:"session"`
	Saved       bool   `json:"saved,omitempty"`
	FromRemEnv  ID     `json:"fromRemEnv,omitempty"`
	FromPath    string `json:"fromPath"`
	FromCfg     string `json:"fromCfg,omitempty"`
	FromProject string `json:"fromProject,omitempty"`
	FromMac     string `json:"fromMac,omitempty"`
	Line        string `json:"line,omitempty"`
}

type SetPaneCarry struct {
	PaneID ID
	Carry  *TypedCarry
}

func (SetPaneCarry) isCommand() {}

func (s *State) PaneCarries() map[ID]TypedCarry {
	var out map[ID]TypedCarry
	for i := range s.Spaces {
		sp := &s.Spaces[i]
		for i := range sp.Worktrees {
			wt := &sp.Worktrees[i]
			for i := range wt.Tabs {
				t := &wt.Tabs[i]
				for i := range t.Panes {
					p := &t.Panes[i]
					if p.Carry != nil {
						if out == nil {
							out = map[ID]TypedCarry{}
						}
						out[p.ID] = *p.Carry
					}
				}
			}
		}
	}
	return out
}

func (a *applier) setPaneCarry(c SetPaneCarry) error {
	p := a.s.pane(c.PaneID)
	if p == nil {
		return NotFoundError{"pane", c.PaneID}
	}
	if p.Kind != PaneShell {
		return ValidationError{"a typed agent is carried into a shell tab"}
	}
	if c.Carry != nil {
		carry := *c.Carry
		p.Carry = &carry
	} else {
		p.Carry = nil
	}
	a.emit(PaneChanged{p.ID})
	return nil
}

func (s *State) TypedMovesWith(pane ID) (lead, wt ID, typed bool) {
	ag, ok := s.AgentForPane(pane)
	if !ok || !s.typedAgent(ag) {
		return "", "", false
	}
	if f, _ := FactsOf(s.paneKind(pane)); !f.TypedMovesAlong {
		return "", "", false
	}
	if agents := s.MovingAgents(ag.WorktreeID); len(agents) > 0 {
		return agents[0].ID, ag.WorktreeID, true
	}
	return "", ag.WorktreeID, true
}
