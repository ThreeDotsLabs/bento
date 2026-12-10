package app

import (
	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
)

func (a *App) helperTakes(kind string, agentKind core.AgentKind, command string, controlled bool, sb core.Sandbox) bool {
	if sb.On() {
		if kind == sandbox.KindAgent && agentKind == core.AgentOpencode {
			return false
		}
		if sb.Type == core.SandboxDocker || sb.Type == core.SandboxVM {
			_, socket := a.bentoInContainer(sb)
			return socket == ""
		}
		return true
	}
	if kind == sandbox.KindShell {
		return true
	}
	return !controlled || a.codexInHelper(agentKind, command)
}

func (a *App) paneHelperTakes(paneID core.ID) bool {
	sp, wt, p, ok := a.State.Pane(paneID)
	if !ok || wt.RemEnv != "" || p.RemEnvTerm != "" || p.HelperTerm != "" {
		return false
	}
	sb := a.paneSandbox(sp, p)
	switch p.Kind {
	case core.PaneShell:
		return a.helperTakes(sandbox.KindShell, "", "", false, sb)
	case core.PaneAgent:
		cfg, err := a.paneAgentConfig(sp, p, true)
		if err != nil {
			return false
		}
		command := a.paneProgram(p, cfg.Command)
		kind := a.State.AgentTypeOf(command)
		command = core.OwnTypeCommand(command)
		return a.helperTakes(sandbox.KindAgent, kind, command, a.controlled(kind, command), sb)
	}
	return false
}

func (a *App) paneProgram(p core.Pane, command string) string {
	if p.AgentPick != "" {
		command = p.AgentPick
		if a.PickedProgram != nil {
			command = a.PickedProgram(p.AgentPick)
		}
	}
	if a.AgentProgram != nil {
		command = a.AgentProgram(command)
	}
	return command
}

func (a *App) controlled(kind core.AgentKind, command string) bool {
	return (a.StartController != nil || a.StartCodex != nil) && agent.CanControlSession(agent.Launch{Files: a.Files, AgentKind: kind, Command: command})
}
