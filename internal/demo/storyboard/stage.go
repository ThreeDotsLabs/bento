package storyboard

import (
	"fmt"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/concierge"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/forge"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
)

type Stage struct {
	State     *core.State
	Now       time.Time
	PRs       []forge.PR
	Details   map[int]forge.Detail
	Changes   map[string][]gitdiff.File
	Diffs     map[string]gitdiff.FileDiff
	Concierge concierge.Status
	err       error
}

func newStage(now time.Time) *Stage {
	state := core.NewState()
	state.UseSuggestions(core.SuggestionTable{})
	return &Stage{State: state, Now: now, Details: map[int]forge.Detail{}, Changes: map[string][]gitdiff.File{}, Diffs: map[string]gitdiff.FileDiff{}}
}

func (s *Stage) Do(cmds ...core.Command) {
	s.DoAt(s.Now, cmds...)
}

func (s *Stage) DoAt(t time.Time, cmds ...core.Command) {
	for _, c := range cmds {
		if _, err := core.ApplyAt(s.State, c, t); err != nil && s.err == nil {
			s.err = fmt.Errorf("%T: %w", c, err)
		}
	}
}

func (s *Stage) Worktree(branch string) (core.Worktree, bool) {
	for _, sp := range s.State.Spaces {
		for _, wt := range sp.Worktrees {
			if wt.Branch == branch {
				return wt, true
			}
		}
	}
	return core.Worktree{}, false
}

func (s *Stage) AgentIn(branch string) (core.Agent, bool) {
	wt, ok := s.Worktree(branch)
	if !ok {
		return core.Agent{}, false
	}
	for _, t := range wt.Tabs {
		for _, p := range t.Panes {
			if ag, ok := s.State.AgentForPane(p.ID); ok {
				return ag, true
			}
		}
	}
	return core.Agent{}, false
}

func (s *Stage) paneOf(of string) (core.ID, bool) {
	if of == "concierge" {
		return core.CallerConcierge, true
	}
	ag, ok := s.AgentIn(of)
	return ag.PaneID, ok
}
