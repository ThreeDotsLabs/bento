package app

import (
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
)

func (a *App) mustResume(paneID core.ID, goesOn bool) bool {
	return goesOn && a.State.ConversationSaved(paneID)
}

func (a *App) startHolds(now time.Time, sp core.Space, p core.Pane, resume, contained bool) bool {
	a.unqueue(p.ID)
	delete(a.carrying, p.ID)
	return a.holdsCommand(now, sp, p, resume, contained)
}

func (a *App) nameAgent(now time.Time, p core.Pane, kind core.AgentKind) {
	if ag, ok := a.State.AgentForPane(p.ID); ok {
		a.apply(now, core.SetAgentName{AgentID: ag.ID, Name: kind.Name(), SpaceRuns: p.AgentPick == ""})
	}
}

func (a *App) paneStartError(paneID core.ID) string {
	if _, _, p, ok := a.State.Pane(paneID); ok && p.StartError != "" {
		return p.StartError
	}
	return "the start stopped before it ran"
}

func commandSandboxOf(p core.Pane, sb core.Sandbox) core.Sandbox {
	if p.AgentPick != "" {
		sb.Agent = ""
	}
	return sb
}

func agentArgv(command string, kind core.AgentKind, model string) ([]string, error) {
	argv, err := sandboxArgv(command)
	if err != nil {
		return nil, err
	}
	if model != "" {
		argv = append(argv[:1:1], agent.WithoutOwnModel(kind, argv[1:])...)
	}
	return argv, nil
}

func (a *App) containedAgent(sb core.Sandbox, command string) (words, from string, kind core.AgentKind) {
	words, from = core.SandboxAgentCommand(sb, command)
	kind = a.State.AgentTypeOf(command)
	own := command
	if strings.TrimSpace(sb.Agent) != "" {
		kind, own = a.State.AgentTypeOf(sb.Agent), sb.Agent
	}
	switch {
	case kind == core.AgentCodex && core.AgentKindOf(words) != core.AgentCodex:
		words = "codex"
	case kind == core.AgentOpencode:
		words, _ = agent.BoxCommand(kind, words)
	case !kind.BuiltIn():
		words = ownSandboxCommand(own)
	}
	return words, from, kind
}

func agentWords(space core.Sandbox, at sandbox.Place, kind core.AgentKind, command, mode string) (words string, noAsking bool) {
	if !sandbox.WithoutAsking(space, at) {
		return command, false
	}
	return agent.WithoutAsking(kind, command, mode == planMode)
}

func agentArgs(space core.Sandbox, at sandbox.Place, kind core.AgentKind, args []string, mode string) (words []string, noAsking bool) {
	if !sandbox.WithoutAsking(space, at) {
		return args, false
	}
	return agent.WithoutAskingArgs(kind, args, mode == planMode)
}

func startedWords(p core.Pane, kind core.AgentKind, command string) (words string, noAsking bool) {
	in := p.StartedIn
	if in == nil || !in.NoAsking || !in.RemEnv && in.Type == core.SandboxNone {
		return command, false
	}
	return agent.WithoutAsking(kind, command, false)
}

func (a *App) asksByNow(paneID core.ID, at sandbox.Place, noAsking bool) bool {
	if !noAsking {
		return false
	}
	sp, _, _, ok := a.State.Pane(paneID)
	return !ok || !sandbox.WithoutAsking(sp.Sandbox, at)
}

func (a *App) recordStart(paneID core.ID, at sandbox.Place, noAsking bool) {
	a.apply(a.now(), core.SetPaneStartedIn{PaneID: paneID, In: &core.StartedIn{StartPlace: at, NoAsking: noAsking}})
}

const planMode = "plan"
