package app

import "github.com/ThreeDotsLabs/bento/internal/agent"

type managedMCP struct {
	known, on bool
}

func (a *App) lookManagedMCP() {
	path := a.ManagedMCPPath
	if path == "" {
		return
	}
	a.background(func() {
		on := agent.ManagedMCPAt(a.Files, path)
		a.post(func() { a.mcp = managedMCP{known: true, on: on} })
	})
}

func (a *App) managedMCPPending() bool {
	return a.ManagedMCPPath != "" && !a.mcp.known
}

func (a *App) managedMCPOn() bool {
	if a.ManagedMCPPath == "" {
		return false
	}
	if !a.mcp.known {
		a.mcp = managedMCP{known: true, on: agent.ManagedMCPAt(a.Files, a.ManagedMCPPath)}
	}
	return a.mcp.on
}
