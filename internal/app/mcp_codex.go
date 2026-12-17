package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"path/filepath"
	"slices"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/concierge"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/mcp"
	"github.com/pelletier/go-toml/v2"
)

func (a *App) configureCodexMCP(st mcpStart, toolsURL string) func(context.Context, agent.CodexEffectiveMCP) (agent.CodexMCPSetup, error) {
	return func(ctx context.Context, effective agent.CodexEffectiveMCP) (agent.CodexMCPSetup, error) {
		servers, err := codexEffectiveServers(a.Files, st, effective)
		if err != nil {
			return agent.CodexMCPSetup{}, err
		}
		st.effective = servers
		uses := a.planUses(st)
		out, pane := a.mcpPlanned(st, uses)
		cfg := ""
		if toolsURL != "" {
			cfg = concierge.Config(toolsURL)
		}
		cfg = withServers(cfg, out.servers)
		var stale bool
		if err := a.onLoop(ctx, func() {
			if a.hooks == nil || !a.hooks.CurrentHook(st.pane, st.base) {
				stale = true
				return
			}
			a.registerMCP(st.pane, pane)
			a.hooks.SetMCPAliases(st.pane, agent.CodexMCPAliases(cfg, toolsURL))
			shown := make([]core.MCPServerUse, 0, len(uses))
			for _, use := range uses {
				shown = append(shown, useShown(use))
			}
			if _, _, _, exists := a.State.Pane(st.pane); exists {
				a.apply(a.now(), core.SetPaneMCP{PaneID: st.pane, Uses: shown})
			}
		}); err != nil {
			return agent.CodexMCPSetup{}, err
		}
		if stale {
			return agent.CodexMCPSetup{}, errors.New("the agent restarted while its MCP configuration was read")
		}
		for _, use := range uses {
			if use.Route == mcp.Off && effective.Servers[use.Name]["required"] == true {
				return agent.CodexMCPSetup{}, fmt.Errorf("%s is required by Codex's configuration and needs review in Get Info › MCP", use.Name)
			}
		}
		if a.MCPServers.LearnTools {
			a.learnAskedTools(st, uses)
		}
		return agent.CodexMCPSetup{Config: cfg, Ask: out.ask, Deny: out.deny}, nil
	}
}

const maxProjectConfig = 4 << 20

func codexEffectiveServers(fsys files.FS, st mcpStart, effective agent.CodexEffectiveMCP) ([]mcp.Server, error) {
	known := map[string][]mcp.Server{}
	add := func(data []byte, source mcp.Source) {
		var cfg map[string]any
		if toml.Unmarshal(data, &cfg) != nil {
			return
		}
		var visit func(map[string]any)
		visit = func(table map[string]any) {
			if defs, ok := table["mcp_servers"].(map[string]any); ok {
				b, _ := toml.Marshal(map[string]any{"mcp_servers": defs})
				for _, server := range agent.MCPKindOf(core.AgentCodex).Servers(nil, b, st.dir) {
					server.Source = source
					known[server.Name] = append(known[server.Name], server)
				}
			}
			if profiles, ok := table["profiles"].(map[string]any); ok {
				for _, value := range profiles {
					if profile, ok := value.(map[string]any); ok {
						visit(profile)
					}
				}
			}
		}
		visit(cfg)
	}
	if st.config != "" {
		if data, err := fsys.ReadFile(st.config); err == nil {
			add(data, mcp.FromUser)
		}
		if profiles, err := fsys.Glob(filepath.Join(filepath.Dir(st.config), "*.config.toml")); err == nil {
			for _, profile := range profiles {
				if data, err := fsys.ReadFile(profile); err == nil {
					add(data, mcp.FromUser)
				}
			}
		}
	}
	root := st.rootOn(fsys)
	for d := st.dir; d != "" && d != "/" && d != "."; d = filepath.Dir(d) {
		if rel, err := filepath.Rel(root, d); err == nil && filepath.IsLocal(rel) {
			if data, err := files.ReadUnder(fsys, root, filepath.Join(rel, ".codex", "config.toml"), maxProjectConfig); err == nil {
				add(data, mcp.FromProject)
			}
		}
		if d == root || !strings.HasPrefix(d, root+string(filepath.Separator)) {
			break
		}
	}
	data, err := toml.Marshal(map[string]any{"mcp_servers": effective.Servers})
	if err != nil {
		return nil, err
	}
	out := []mcp.Server{}
	for _, server := range agent.MCPKindOf(core.AgentCodex).Servers(nil, data, st.dir) {
		if effective.Servers[server.Name]["enabled"] == false {
			continue
		}
		matched := false
		for _, candidate := range known[server.Name] {
			if server.Transport == candidate.Transport && server.URL == candidate.URL && server.Command == candidate.Command && slices.Equal(server.Args, candidate.Args) && maps.Equal(server.Headers, candidate.Headers) && maps.Equal(server.Env, candidate.Env) {
				server = candidate
				matched = true
				break
			}
		}
		switch {
		case effective.Project[server.Name]:
			server.Source = mcp.FromProject
			if !matched {
				server.Headers, server.Env = nil, nil
			}
		case !matched:
			server.Source = mcp.FromSandbox
			server.Env = nil
		}
		out = append(out, server)
	}
	return out, nil
}

func (a *App) serveCodexMCPSetup(pane core.ID, w http.ResponseWriter, req *http.Request) {
	a.mcpx.mu.Lock()
	st, armed := a.mcpx.setups[pane]
	delete(a.mcpx.setups, pane)
	a.mcpx.mu.Unlock()
	if !armed || st.kind != core.AgentCodex {
		http.Error(w, "MCP startup is not pending for this agent", http.StatusConflict)
		return
	}
	if st.initialPlanDone != nil {
		select {
		case <-st.initialPlanDone:
		case <-req.Context().Done():
			return
		}
	}
	var effective agent.CodexEffectiveMCP
	data, err := io.ReadAll(io.LimitReader(req.Body, 4<<20))
	if err != nil || json.Unmarshal(data, &effective) != nil {
		http.Error(w, "invalid MCP configuration", http.StatusBadRequest)
		return
	}
	tools := ""
	if a.hooks != nil {
		tools = a.hooks.ToolsFor(pane, st.base)
	}
	setup, err := a.configureCodexMCP(st, tools)(req.Context(), effective)
	if err != nil {
		http.Error(w, err.Error(), http.StatusConflict)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(setup)
}
