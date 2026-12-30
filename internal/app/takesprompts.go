package app

import "github.com/ThreeDotsLabs/bento/internal/core"

func (a *App) TakesPrompts(pane core.ID) bool {
	_, _, p, ok := a.State.Pane(pane)
	if !ok || p.Kind != core.PaneShell {
		return true
	}
	s := a.sessions.get(pane)
	return s == nil || s.run != nil || s.codex != nil || s.typedOpencode != nil
}
