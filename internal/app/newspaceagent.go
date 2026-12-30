package app

import (
	"slices"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/spaceconfig"
)

func (a *App) newSpaceCommand(cfg spaceconfig.Config) string {
	return a.newSpaceCommandOf(a.State.NewSpaceAgentNow(), cfg)
}

func (a *App) newSpaceCommandOf(pick core.AgentPick, cfg spaceconfig.Config) string {
	if !pick.Known() {
		return ""
	}
	if cfg.CommandFrom != spaceconfig.LayerDefault {
		team := strings.TrimSpace(cfg.Agent.Command)
		f, known := a.State.FoundAgentOf(a.agentWordOf(team))
		if !known || f.Installed() {
			return ""
		}
		if mine, _ := a.State.FoundAgentOf(pick.Word); !mine.Installed() {
			return ""
		}
		return pick.Word
	}
	if pick.Word == spaceconfig.DefaultCommand {
		return ""
	}
	return pick.Word
}

func (a *App) newSpaceAgentCommand() string {
	if c := a.newSpaceCommand(spaceconfig.Config{}); c != "" {
		return c
	}
	return spaceconfig.DefaultCommand
}

func (a *App) agentWordOf(command string) string {
	for _, c := range a.State.AgentCandidates() {
		if c.Word == strings.TrimSpace(command) {
			return c.Word
		}
	}
	return a.State.AgentTypeOf(command).Name()
}

func (a *App) learnAgent(now time.Time, cmd core.Command) {
	if a.State.Settings.NewSpaceAgent != "" {
		return
	}
	var space, word string
	switch c := cmd.(type) {
	case core.NewWorktree:
		if c.NoTab || c.Tab != "" && c.Tab != core.PaneAgent || c.Agent == "" && c.Prompt == "" {
			return
		}
		word = c.Agent
		if sp, ok := a.State.Space(c.SpaceID); ok {
			space = sp.Path
		}
	case core.NewTab:
		if c.Kind != core.PaneAgent || c.Agent == "" && c.Prompt == "" {
			return
		}
		word = c.Agent
		if sp, ok := a.State.SpaceOfWorktree(c.WorktreeID); ok {
			space = sp.Path
		}
	default:
		return
	}
	if word != "" {
		a.apply(now, core.UsedAgent{Word: word})
		return
	}
	a.background(func() {
		cfg, err := a.SpaceConfig(space)
		if err != nil {
			return
		}
		a.post(func() { a.apply(a.now(), core.UsedAgent{Word: a.agentWordOf(cfg.Agent.Command)}) })
	})
}

func (a *App) agentLearned(word string) {
	for i := range a.State.Spaces {
		sp := &a.State.Spaces[i]
		if !sp.Starters || slices.ContainsFunc(a.State.Agents, func(ag core.Agent) bool { return ag.SpaceID == sp.ID }) {
			continue
		}
		a.writeProjectAgent(sp.Path, core.AgentPick{Word: word, Why: core.AgentPickChosen}, func() {})
	}
}
