package app

import (
	"path/filepath"
	"slices"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/agents"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/mcp"
)

const startAskEvery = time.Second

const startAskFor = 30 * time.Minute

type printed interface {
	Cost() (emulation time.Duration, output uint64)
}

func (a *App) tickStartQuestions(now time.Time) {
	for id, s := range a.sessions.each() {
		if s.startAskedMCP {
			if ag, ok := a.State.AgentForPane(id); !ok || ag.Ready {
				s.startAskedMCP = false
				a.keepMCPAnswer(id)
			}
		}
		if now.Before(s.startAskNext) {
			continue
		}
		t, ag, ok := a.startAskTerminal(id, s, now)
		if !ok {
			continue
		}
		out, counted := printedSoFar(t)
		if counted && s.startAskRead && out == s.startAskOut {
			continue
		}
		s.startAskNext, s.startAskOut, s.startAskRead = now.Add(startAskEvery), out, true
		if what := agent.StartQuestion(t.Text(false)); what != ag.StartAsks {
			s.startAskedMCP = s.startAskedMCP || agent.StartQuestionOfMCP(what)
			a.apply(now, core.AgentStartAsks{AgentID: ag.ID, What: what})
		}
	}
}

func (a *App) startAskWake() (time.Time, bool) {
	var at time.Time
	ok := false
	now := a.now()
	for id, s := range a.sessions.each() {
		t, ag, eligible := a.startAskTerminal(id, s, now)
		if !eligible {
			continue
		}
		if out, counted := printedSoFar(t); counted && s.startAskRead && out == s.startAskOut {
			continue
		}
		next := s.startAskNext
		if next.IsZero() {
			next = ag.StartedAt
		}
		if !ok || next.Before(at) {
			at, ok = next, true
		}
	}
	return at, ok
}

func (a *App) startAskTerminal(id core.ID, s *session, now time.Time) (agents.Terminal, core.Agent, bool) {
	if s.exited {
		return nil, core.Agent{}, false
	}
	ag, ok := a.State.AgentForPane(id)
	kind := core.AgentKindOfName(ag.Name)
	if !ok || ag.Ready || (kind != core.AgentClaude && kind != core.AgentCodex) || ag.StartedAt.IsZero() || now.Sub(ag.StartedAt) > startAskFor {
		return nil, core.Agent{}, false
	}
	t := s.terminal()
	return t, ag, t != nil
}

func printedSoFar(t agents.Terminal) (uint64, bool) {
	c, ok := t.(printed)
	if !ok {
		return 0, false
	}
	_, out := c.Cost()
	return out, true
}

func (a *App) keepMCPAnswer(pane core.ID) {
	sp, wt, _, ok := a.State.Pane(pane)
	if !ok {
		return
	}
	consents := slices.Clone(a.State.MCP.Consents)
	a.background(func() {
		servers := mcp.ParseMCPJSON(readMCPJSON(a.Files, wt.Path, wt.Path))
		var use, never []mcp.Server
		for _, dir := range []string{wt.Path, sp.Path} {
			local, err := a.Files.ReadFile(filepath.Join(dir, ".claude", "settings.local.json"))
			if err != nil {
				continue
			}
			u, n := mcp.ClaudeAnswered(local, servers)
			use, never = append(use, u...), append(never, n...)
		}
		if len(use)+len(never) == 0 {
			return
		}
		var cmds []core.Command
		seen := map[string]bool{}
		decide := func(servers []mcp.Server, scope core.MCPScope) {
			for _, s := range servers {
				if seen[s.Name] {
					continue
				}
				seen[s.Name] = true
				if decided, _ := core.ConsentOf(consents, sp.ID, wt.ID, s.Name, s.Hash()); !decided {
					cmds = append(cmds, core.DecideMCPServer{SpaceID: sp.ID, Name: s.Name, Hash: s.Hash(), Scope: scope, At: a.now()})
				}
			}
		}
		decide(use, core.MCPForSpace)
		decide(never, core.MCPNever)
		if len(cmds) == 0 {
			return
		}
		a.post(func() {
			for _, c := range cmds {
				_ = a.Dispatch(a.now(), c)
			}
		})
	})
}
