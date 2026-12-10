package core

import (
	"regexp"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/remenv"
)

type OpenRemEnvAgent struct {
	RemEnvID    ID
	SpaceID     ID
	TerminalID  string
	WorktreeDir string
	Branch      string
	From        string
	Agent       string
}

func (OpenRemEnvAgent) isCommand() {}

var joinTermRe = regexp.MustCompile(`^t[0-9a-f]{1,64}$`)

func (a *applier) openRemEnvAgent(c OpenRemEnvAgent) error {
	h := a.s.remEnv(c.RemEnvID)
	if h == nil {
		return NotFoundError{"remote environment", c.RemEnvID}
	}
	sp := a.s.space(c.SpaceID)
	if sp == nil {
		return NotFoundError{"space", c.SpaceID}
	}
	if !joinTermRe.MatchString(c.TerminalID) {
		return ValidationError{"no agent's terminal there"}
	}
	from := strings.TrimSpace(c.From)
	if from == "" {
		return ValidationError{"which Mac started it isn't known"}
	}
	path := remenv.RemEnvPath(string(h.ID), c.WorktreeDir)
	for si := range a.s.Spaces {
		for wi := range a.s.Spaces[si].Worktrees {
			wt := &a.s.Spaces[si].Worktrees[wi]
			if wt.RemEnv != h.ID {
				continue
			}
			for i := range wt.Tabs {
				t := &wt.Tabs[i]
				for i := range t.Panes {
					p := &t.Panes[i]
					if p.RemEnvTerm == c.TerminalID {
						a.setSelection(a.s.Spaces[si].ID, wt.ID, t.ID)
						return nil
					}
				}
			}
		}
	}
	find := func() *Worktree {
		sp := a.s.space(c.SpaceID)
		for i := range sp.Worktrees {
			if sp.Worktrees[i].RemEnv == h.ID && sp.Worktrees[i].Path == path {
				return &sp.Worktrees[i]
			}
		}
		return nil
	}
	wt := find()
	if wt == nil {
		var found []WorktreeInfo
		for i := range sp.Worktrees {
			w := &sp.Worktrees[i]
			if w.RemEnv == h.ID {
				found = append(found, WorktreeInfo{Branch: w.Branch, Path: w.Path, RemEnv: w.RemEnv})
			}
		}
		found = append(found, WorktreeInfo{Branch: c.Branch, Path: path, RemEnv: h.ID})
		if err := a.importWorktrees(ImportWorktrees{SpaceID: sp.ID, Found: found}); err != nil {
			return err
		}
		if wt = find(); wt == nil {
			return NotFoundError{"worktree", ID(path)}
		}
	}
	ran, command := AgentClaude, ""
	if c.Agent == string(AgentCodex) || c.Agent == string(AgentOpencode) {
		ran, command = AgentKind(c.Agent), c.Agent
	}
	a.openTab(a.s.homeOf(wt), "", PaneAgent, command, false)
	p := wt.Tabs[len(wt.Tabs)-1].only()
	p.RemEnvTerm, p.JoinedFrom, p.AgentRan = c.TerminalID, from, ran
	return nil
}

type SetPaneRemEnvAnswered struct {
	PaneID ID
	Words  string
}

func (SetPaneRemEnvAnswered) isCommand() {}
