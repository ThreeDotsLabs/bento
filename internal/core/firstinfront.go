package core

import (
	"slices"
	"strings"
)

func (s *State) OpensInFront(space ID, word string) bool {
	sp := s.space(space)
	if sp == nil {
		return false
	}
	kind := s.startKind(sp, word)
	if slices.Contains(sp.Ran, kind) {
		return false
	}
	for i := range s.Agents {
		ag := &s.Agents[i]
		if ag.SpaceID != space || AgentKindOfName(ag.Name) != kind {
			continue
		}
		if p := s.pane(ag.PaneID); ag.Ready || p != nil && p.Saved {
			return false
		}
		if _, gone := s.AgentGone(ag); !gone {
			return false
		}
	}
	for _, first := range s.FirstTabs {
		if first.SpaceID == space && first.Tab != PaneShell && !first.NoTab && s.startKind(sp, first.Agent) == kind {
			return false
		}
	}
	return true
}

func (s *State) startKind(sp *Space, word string) AgentKind {
	if word = strings.TrimSpace(word); word != "" {
		return s.AgentWordKind(word)
	}
	return AgentKindOfName(s.newAgentName(sp, ""))
}

func (s *State) FirstInFront(cmd Command) Command {
	switch c := cmd.(type) {
	case NewWorktree:
		if c.Background && !c.NoTab && !c.Moves && c.Tab != PaneShell && s.OpensInFront(c.SpaceID, c.Agent) {
			c.Background = false
			return c
		}
	case NewTab:
		if sp, _ := s.worktree(c.WorktreeID); c.Background && c.Kind == PaneAgent && c.Command == "" && sp != nil && s.OpensInFront(sp.ID, c.Agent) {
			c.Background = false
			return c
		}
	}
	return cmd
}

func (a *applier) ranIn(ag *Agent) {
	kind := AgentKindOfName(ag.Name)
	if sp := a.s.space(ag.SpaceID); sp != nil && !slices.Contains(sp.Ran, kind) {
		sp.Ran = append(slices.Clone(sp.Ran), kind)
	}
}
