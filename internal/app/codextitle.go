package app

import (
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/core"
)

func (a *App) tickCodexTitles(now time.Time) {
	for id, s := range a.sessions.each() {
		if !s.exited && s.term != nil {
			a.remEnvCodexUp(now, id, s)
		}
		if s.exited || s.term == nil || s.run != nil {
			continue
		}
		title := s.term.Title()
		if title == s.termTitle {
			continue
		}
		ag, ok := a.State.AgentForPane(id)
		if !ok || core.AgentKindOfName(ag.Name) != core.AgentCodex {
			continue
		}
		s.termTitle = title
		name, up := agent.CodexTitle(title)
		if !s.agent && !(title == "codex" || strings.HasPrefix(title, "codex | ")) {
			continue
		}
		if up && !ag.Ready {
			a.apply(now, core.AgentReady{AgentID: ag.ID})
		}
		if name != "" {
			s.titled = true
			a.apply(now, core.AgentSetTitle{AgentID: ag.ID, Title: name})
		}
	}
}

func (a *App) codexTitled(now time.Time, ev agent.Event) {
	ag, ok := a.State.AgentForPane(ev.PaneID)
	if !ok {
		return
	}
	if ev.Up && !ag.Ready {
		a.apply(now, core.AgentReady{AgentID: ag.ID})
	}
	if ev.SessionName != "" {
		if s := a.sessions.get(ev.PaneID); s != nil {
			s.titled = true
		}
		a.apply(now, core.AgentSetTitle{AgentID: ag.ID, Title: ev.SessionName})
	}
}

func (a *App) remEnvCodexUp(now time.Time, id core.ID, s *session) {
	_, wt, _, ok := a.State.Pane(id)
	if !ok || wt.RemEnv == "" {
		return
	}
	ag, ok := a.State.AgentForPane(id)
	if !ok || ag.Ready || !s.remEnvCodex {
		return
	}
	if _, up := agent.CodexTitle(s.term.Title()); up {
		a.apply(now, core.AgentReady{AgentID: ag.ID})
	}
}
