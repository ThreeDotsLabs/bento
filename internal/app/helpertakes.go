package app

import (
	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
)

func (a *App) helperTakes(kind string, agentKind core.AgentKind, command string, controlled bool, sb core.Sandbox) bool {
	takes, _ := a.helperTakesWhy(kind, agentKind, command, controlled, sb)
	return takes
}

func (a *App) helperTakesWhy(kind string, agentKind core.AgentKind, command string, controlled bool, sb core.Sandbox) (bool, string) {
	if sb.On() {
		if kind == sandbox.KindAgent && agentKind == core.AgentOpencode && sb.Type == core.SandboxMac && !a.serverInHelper(agentKind, command) {
			return false, "OpenCode in a sandbox runs inside Bento"
		}
		if sb.Type == core.SandboxDocker || sb.Type == core.SandboxVM {
			if _, socket := a.bentoInContainer(sb); socket != "" {
				return false, "its container reaches Bento through Bento's own socket"
			}
			return true, ""
		}
		return true, ""
	}
	if kind == sandbox.KindShell {
		return true, ""
	}
	if controlled && !a.codexInHelper(agentKind, command) && !a.serverInHelper(agentKind, command) {
		return false, agentKind.Display() + " run by Bento's own controller runs inside Bento"
	}
	return true, ""
}

func (a *App) noteInBento(paneID core.ID, why string) {
	a.post(func() { a.apply(a.now(), core.SetPaneInBento{PaneID: paneID, Why: why}) })
}

func (a *App) inBentoWhy(paneID core.ID, takes bool, why string) string {
	switch {
	case !takes:
		return why
	case !a.keepsRunning():
		return "Bento's daemon isn't used in this run"
	case a.helperRun.silent.Load() || a.helperRun.startsInBento(paneID):
		return "Bento's daemon didn't answer when it started"
	}
	return ""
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

func (a *App) noteSandboxInBento(paneID core.ID, kept, takes bool, why string) {
	if kept {
		a.noteInBento(paneID, "")
		return
	}
	a.noteInBento(paneID, a.inBentoWhy(paneID, takes, why))
}
