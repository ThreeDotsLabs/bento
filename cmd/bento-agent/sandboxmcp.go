package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
)

const sandboxMovedKey = "bentoProxiedMcpServers"

const sandboxAsk = 10 * time.Second

func proxySandboxServers(path, dir, hookURL string, boot sandbox.BootAgent, bootKeys string) string {
	if hookURL == "" {
		return ""
	}
	cur, err := readJSONObject(path)
	if err != nil {
		return ""
	}
	if putBackMoved(cur) {
		if b, err := json.MarshalIndent(cur, "", "  "); err == nil {
			_ = writeFile(sandbox.BootFile{Path: path, Mode: 0o600, Content: string(b)})
		}
	}
	own := sandboxOwnServers(cur, dir, bento(boot.MCPConfig, bootKeys, dir))
	if len(own) == 0 {
		return ""
	}
	body, _ := json.Marshal(agent.SandboxServers{Servers: own})
	client := &http.Client{Timeout: sandboxAsk}
	resp, err := client.Post(strings.TrimSuffix(hookURL, "/")+agent.MCPSandboxPath, "application/json", bytes.NewReader(body))
	if err != nil {
		return ""
	}
	defer resp.Body.Close()
	var got agent.SandboxProxied
	if resp.StatusCode != http.StatusOK || json.NewDecoder(resp.Body).Decode(&got) != nil {
		return ""
	}
	if len(got.Servers) == 0 {
		return ""
	}
	b, _ := json.Marshal(map[string]any{"mcpServers": got.Servers})
	return string(b)
}

func bento(mcpConfig, bootKeys, dir string) map[string]bool {
	out := map[string]bool{}
	var cfg struct {
		Servers map[string]json.RawMessage `json:"mcpServers"`
	}
	if json.Unmarshal([]byte(mcpConfig), &cfg) == nil {
		for name := range cfg.Servers {
			out[name] = true
		}
	}
	var keys struct {
		Servers  map[string]json.RawMessage `json:"mcpServers"`
		Projects map[string]struct {
			Servers map[string]json.RawMessage `json:"mcpServers"`
		} `json:"projects"`
	}
	if json.Unmarshal([]byte(bootKeys), &keys) == nil {
		for name := range keys.Servers {
			out[name] = true
		}
		for name := range keys.Projects[dir].Servers {
			out[name] = true
		}
	}
	return out
}

func sandboxOwnServers(cur map[string]json.RawMessage, dir string, given map[string]bool) map[string]json.RawMessage {
	out := map[string]json.RawMessage{}
	add := func(raw json.RawMessage) {
		var defs map[string]json.RawMessage
		_ = json.Unmarshal(raw, &defs)
		for name, def := range defs {
			if _, seen := out[name]; seen || given[name] || !remoteDef(def) {
				continue
			}
			out[name] = def
		}
	}
	add(projectServers(cur, dir))
	add(cur["mcpServers"])
	return out
}

func remoteDef(def json.RawMessage) bool {
	var d struct {
		Type string `json:"type"`
		URL  string `json:"url"`
	}
	if json.Unmarshal(def, &d) != nil {
		return false
	}
	switch strings.ToLower(d.Type) {
	case "http", "sse", "streamable-http", "streamable_http":
		return d.URL != ""
	case "":
		return d.URL != ""
	}
	return false
}

func projectServers(cur map[string]json.RawMessage, dir string) json.RawMessage {
	var projects map[string]map[string]json.RawMessage
	_ = json.Unmarshal(cur["projects"], &projects)
	return projects[dir]["mcpServers"]
}

func putBackMoved(cur map[string]json.RawMessage) bool {
	moved, ok := cur[sandboxMovedKey]
	if !ok {
		return false
	}
	top := object(cur["mcpServers"])
	for name, def := range object(moved) {
		if _, taken := top[name]; !taken {
			top[name] = def
		}
	}
	delete(cur, sandboxMovedKey)
	if len(top) > 0 {
		cur["mcpServers"], _ = json.Marshal(top)
	}
	return true
}

func object(raw json.RawMessage) map[string]json.RawMessage {
	m := map[string]json.RawMessage{}
	_ = json.Unmarshal(raw, &m)
	return m
}

func readJSONObject(path string) (map[string]json.RawMessage, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	cur := map[string]json.RawMessage{}
	if err := json.Unmarshal(b, &cur); err != nil {
		return nil, err
	}
	return cur, nil
}

func withMCPConfig(argv []string, extra string) []string {
	var add struct {
		Servers map[string]json.RawMessage `json:"mcpServers"`
	}
	if json.Unmarshal([]byte(extra), &add) != nil || len(add.Servers) == 0 {
		return argv
	}
	for i := 0; i+1 < len(argv); i++ {
		if argv[i] != "--mcp-config" || !strings.HasPrefix(strings.TrimSpace(argv[i+1]), "{") {
			continue
		}
		var cfg map[string]json.RawMessage
		if json.Unmarshal([]byte(argv[i+1]), &cfg) != nil {
			continue
		}
		servers := object(cfg["mcpServers"])
		for name, def := range add.Servers {
			if _, taken := servers[name]; !taken {
				servers[name] = def
			}
		}
		cfg["mcpServers"], _ = json.Marshal(servers)
		b, _ := json.Marshal(cfg)
		out := append([]string(nil), argv...)
		out[i+1] = string(b)
		return out
	}
	return append(argv, "--mcp-config", extra)
}
