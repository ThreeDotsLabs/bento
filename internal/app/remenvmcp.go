package app

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"path"
	"slices"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
)

func (a *App) remEnvMCPStart(pane core.ID, sp core.Space, wt core.Worktree, port uint32, users bool, kind core.AgentKind) mcpStart {
	at := wt
	at.Path = ""
	st := a.mcpStartFor(pane, sp, at, kind, wt.Path, true, false, codexRouteOf(kind, codexWhere{remote: true}))
	if !users {
		st.config = ""
	}
	st.dir, st.root = wt.Path, wt.Path
	st.base = remEnvToolsBase(port)
	return st
}

func (a *App) RemEnvMCPServers() []string {
	st := a.remEnvsState()
	st.statesMu.Lock()
	defer st.statesMu.Unlock()
	if !st.mcpReading && a.ClaudeConfig != "" && time.Since(st.mcpNamesAt) > remEnvMCPNamesFresh {
		st.mcpReading = true
		a.background(func() {
			names := a.readUserMCPNames()
			st.statesMu.Lock()
			st.mcpNames, st.mcpNamesAt, st.mcpReading = names, time.Now(), false
			st.statesMu.Unlock()
			if a.OnOutput != nil {
				a.OnOutput()
			}
		})
	}
	return slices.Clone(st.mcpNames)
}

const remEnvMCPNamesFresh = 10 * time.Second

func (a *App) readUserMCPNames() []string {
	var names []string
	add := func(kind core.AgentKind, b []byte) {
		for _, s := range agent.MCPKindOf(kind).Servers(nil, b, "") {
			if s.URL != "" && !slices.Contains(names, s.Name) {
				names = append(names, s.Name)
			}
		}
	}
	if b, err := a.Files.ReadFile(a.ClaudeConfig); err == nil {
		add(core.AgentClaude, b)
	}
	if b, _, err := agent.ReadOpencodeConfig(a.Files, agent.OpencodeConfigFile(a.Files)); err == nil && len(b) > 0 {
		add(core.AgentOpencode, b)
	}
	slices.Sort(names)
	return names
}

func (a *App) swapRemEnvConfig(ctx context.Context, api remenv.API, cfg, remote string, swapped map[string]bool, claudeJSON *string) error {
	p := path.Join(cfg, ".claude.json")
	b, err := api.ReadFile(ctx, p)
	if errors.Is(err, fs.ErrNotExist) {
		*claudeJSON = swappedKeys(remEnvSwapBase(*claudeJSON, remote), remote, swapped)
		return nil
	}
	if err != nil {
		return err
	}
	next := swappedKeys(remEnvSwapBase(string(b), remote), remote, swapped)
	if next == string(b) {
		return nil
	}
	return api.WriteFile(ctx, p, []byte(next), 0o600)
}

func remEnvSwapBase(config, dir string) string {
	var top map[string]json.RawMessage
	if json.Unmarshal([]byte(config), &top) != nil || top == nil {
		return config
	}
	var projects map[string]map[string]json.RawMessage
	if json.Unmarshal(top["projects"], &projects) != nil || projects[dir] == nil {
		return config
	}
	delete(projects[dir], "disabledMcpjsonServers")
	top["projects"], _ = json.Marshal(projects)
	b, err := json.Marshal(top)
	if err != nil {
		return config
	}
	return string(b)
}

func remEnvArgFiles(ctx context.Context, api remenv.API, cfg, own string, args []string) ([]string, error) {
	names := map[string]string{"--settings": "bento-settings-" + own + ".json", "--mcp-config": "bento-mcp-" + own + ".json"}
	out := slices.Clone(args)
	for i := 0; i+1 < len(out); i++ {
		name, ok := names[out[i]]
		if !ok || !jsonWord(out[i+1]) {
			continue
		}
		delete(names, out[i])
		if err := api.WriteFile(ctx, path.Join(cfg, name), []byte(out[i+1]), 0o600); err != nil {
			return nil, err
		}
		out[i+1] = path.Join(remenv.AgentClaudeDir, name)
		i++
	}
	return out, nil
}

func remEnvArgOwn(h core.RemEnv, paneID core.ID) string {
	return h.Device + "-" + string(paneID)
}

func remEnvOwnFiles(start *remenv.AgentSpec) {
	start.Args = slices.Clone(start.Args)
	for i := 0; i+1 < len(start.Args); i++ {
		v := start.Args[i+1]
		if !jsonWord(v) {
			continue
		}
		switch {
		case start.Args[i] == "--settings" && start.SettingsJSON == "":
			start.SettingsJSON, start.Args[i+1] = v, remenv.AgentStartSettings
			i++
		case start.Args[i] == "--mcp-config" && start.MCPConfigJSON == "":
			start.MCPConfigJSON, start.Args[i+1] = v, remenv.AgentStartMCP
			i++
		}
	}
}
