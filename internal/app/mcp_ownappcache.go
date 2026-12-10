package app

import (
	"encoding/json"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/mcp"
)

const ownAppFresh = 10 * time.Second

type ownAppCache struct {
	mu    sync.Mutex
	reads map[string]*ownAppRead
}

type ownAppRead struct {
	at      time.Time
	reading bool
	top     []mcp.Server
	dirs    map[string][]mcp.Server
}

func (a *App) ownAppServers(kind core.AgentKind, config, dir string) []mcp.Server {
	if config == "" {
		return nil
	}
	c := &a.ownApps
	c.mu.Lock()
	r := c.reads[config]
	if r == nil {
		r = &ownAppRead{}
		if c.reads == nil {
			c.reads = map[string]*ownAppRead{}
		}
		c.reads[config] = r
	}
	read := !r.reading && (r.at.IsZero() || a.now().Sub(r.at) > ownAppFresh)
	if read {
		r.reading = true
	}
	c.mu.Unlock()
	if read {
		a.background(func() { a.readOwnApps(kind, config) })
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if s, ok := r.dirs[dir]; ok {
		return slices.Clone(s)
	}
	return slices.Clone(r.top)
}

func (a *App) readOwnApps(kind core.AgentKind, config string) {
	b := a.startConfig(mcpStart{kind: kind, config: config})
	m := agent.MCPKindOf(kind)
	top := ownAppOnly(m.Servers(nil, b, ""))
	dirs := map[string][]mcp.Server{}
	if kind == core.AgentClaude {
		for _, dir := range claudeProjectsWithServers(b) {
			if s := ownAppOnly(m.Servers(nil, b, dir)); len(s) > 0 {
				dirs[dir] = s
			}
		}
	}
	c := &a.ownApps
	c.mu.Lock()
	defer c.mu.Unlock()
	if r := c.reads[config]; r != nil {
		r.top, r.dirs, r.at, r.reading = top, dirs, a.now(), false
	}
}

func ownAppOnly(servers []mcp.Server) []mcp.Server {
	return slices.DeleteFunc(servers, func(s mcp.Server) bool { return !s.SignsInWithOwnApp() })
}

func claudeProjectsWithServers(b []byte) []string {
	var cfg struct {
		Projects map[string]struct {
			Servers map[string]json.RawMessage `json:"mcpServers"`
		} `json:"projects"`
	}
	if json.Unmarshal(b, &cfg) != nil {
		return nil
	}
	var out []string
	for dir, p := range cfg.Projects {
		if len(p.Servers) > 0 {
			out = append(out, dir)
		}
	}
	return out
}

func (a *App) warmOwnApps() {
	a.ownAppServers(core.AgentClaude, a.ClaudeConfig, "")
	if a.Accounts.CodexHome != "" {
		a.ownAppServers(core.AgentCodex, filepath.Join(a.Accounts.CodexHome, "config.toml"), "")
	}
	a.ownAppServers(core.AgentOpencode, agent.OpencodeConfigFile(a.Files), "")
}
