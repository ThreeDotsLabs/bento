package app

import (
	"errors"
	"io/fs"
	"path/filepath"
	"slices"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/agents"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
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
		text, above := t.ReadText()
		screen, _, _ := splitScreen(text, above, 0)
		if what := agent.StartQuestion(screen); what != ag.StartAsks {
			if !s.startAskedMCP && agent.StartQuestionOfMCP(what) {
				s.startAskedMCP = true
				a.noteMCPBefore(id)
			}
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

type mcpAnswersFile struct {
	data []byte
	ok   bool
}

const maxSettingsLocal = 1 << 20

func mcpAnswersOf(fsys files.FS, dir string) mcpAnswersFile {
	r, err := files.OpenFenced(fsys, filepath.Join(dir, ".claude"))
	if errors.Is(err, fs.ErrNotExist) {
		return mcpAnswersFile{ok: true}
	}
	if err != nil {
		return mcpAnswersFile{}
	}
	defer r.Close()
	b, err := files.ReadIn(r, "settings.local.json", maxSettingsLocal)
	if errors.Is(err, fs.ErrNotExist) {
		return mcpAnswersFile{ok: true}
	}
	if err != nil {
		return mcpAnswersFile{}
	}
	return mcpAnswersFile{data: b, ok: true}
}

func mcpAnswerDirs(sp core.Space, wt core.Worktree) []string {
	return []string{wt.Path, sp.Path}
}

func (a *App) noteMCPBefore(pane core.ID) {
	sp, wt, _, ok := a.State.Pane(pane)
	if !ok {
		return
	}
	a.background(func() {
		before := map[string]mcpAnswersFile{}
		for _, dir := range mcpAnswerDirs(sp, wt) {
			before[dir] = mcpAnswersOf(a.Files, dir)
		}
		a.post(func() {
			if s := a.sessions.get(pane); s != nil {
				s.mcpBefore = before
			}
		})
	})
}

func (a *App) keepMCPAnswer(pane core.ID) {
	sp, wt, _, ok := a.State.Pane(pane)
	if !ok {
		return
	}
	var before map[string]mcpAnswersFile
	if s := a.sessions.get(pane); s != nil {
		before, s.mcpBefore = s.mcpBefore, nil
	}
	if before == nil {
		return
	}
	consents := slices.Clone(a.State.MCP.Consents)
	a.background(func() {
		servers := mcp.ParseMCPJSONFiles(readMCPJSON(a.Files, wt.Path, "", "").mcp)
		var use, never []mcp.Server
		for _, dir := range mcpAnswerDirs(sp, wt) {
			was, now := before[dir], mcpAnswersOf(a.Files, dir)
			if !was.ok || !now.ok || now.data == nil {
				continue
			}
			u, n := mcp.ClaudeAnswered(now.data, servers)
			wu, wn := mcp.ClaudeAnswered(was.data, servers)
			use = append(use, newServers(u, wu)...)
			never = append(never, newServers(n, wn)...)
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

func newServers(now, was []mcp.Server) []mcp.Server {
	var out []mcp.Server
	for _, s := range now {
		if !slices.ContainsFunc(was, func(w mcp.Server) bool { return w.Name == s.Name }) {
			out = append(out, s)
		}
	}
	return out
}
