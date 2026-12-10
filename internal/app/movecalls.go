package app

import (
	"slices"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/core"
)

func (a *App) followCalls(ev agent.Event, ag core.Agent) []core.Command {
	s := a.sessions.get(ev.PaneID)
	if s == nil || ev.AgentID != "" {
		return nil
	}
	key := ev.ToolUseID
	if key == "" {
		key = ev.ToolName
	}
	switch ev.Hook {
	case agent.HookPreToolUse:
		if key == "" {
			return nil
		}
		if s.calls == nil {
			s.calls = map[string]agentCall{}
		}
		s.calls[key] = agentCall{tool: ev.ToolName, at: ev.At}
	case agent.HookPostToolUse:
		delete(s.calls, key)
	case agent.HookUserPromptSubmit, agent.HookStop, agent.HookSessionStart, agent.HookSessionEnd, agent.HookInterrupt:
		s.calls = nil
	default:
		return nil
	}
	calls := callsInFlight(s.calls)
	if slices.Equal(calls, ag.Calls) {
		return nil
	}
	return []core.Command{core.AgentSetCalls{AgentID: ag.ID, Calls: calls}}
}

func callsInFlight(calls map[string]agentCall) []string {
	if len(calls) == 0 {
		return nil
	}
	list := make([]agentCall, 0, len(calls))
	for _, c := range calls {
		list = append(list, c)
	}
	slices.SortStableFunc(list, func(x, y agentCall) int { return x.at.Compare(y.at) })
	out := make([]string, len(list))
	for i, c := range list {
		out[i] = c.tool
	}
	return out
}

type agentCall struct {
	tool string
	at   time.Time
}
