package app

import (
	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/core"
)

func (a *App) keepsCodex(kind core.AgentKind, command string) bool {
	return a.keepsRunning() && a.codexInHelper(kind, command)
}

func (a *App) codexInHelper(kind core.AgentKind, command string) bool {
	return kind == core.AgentCodex && agent.IsBareCodex(command) && a.SelfBinary != ""
}

func (a *App) keptCodexLaunch(l agent.Launch) agent.Launch {
	l.Command = shellQuoteApp(a.SelfBinary) + " codex-controlled"
	l.KeepControl = true
	return l
}
