package app

import (
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/spaceconfig"
)

func (a *App) newSpaceCommand(cfg spaceconfig.Config) string {
	pick := a.State.NewSpaceAgentNow()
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
