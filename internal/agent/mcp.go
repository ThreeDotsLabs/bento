package agent

import (
	"encoding/json"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/pelletier/go-toml/v2"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/mcp"
)

type MCPKind interface {
	Servers(mcpJSON, config []byte, dir string) []mcp.Server
	Swap(config []byte, dir string, swapped map[string]bool) ([]byte, error)
	Config(proxied map[string]string) map[string]any
	Asks() bool
	Limits() []string
}

func MCPKindOf(kind core.AgentKind) MCPKind {
	if p, ok := ProviderFor(kind).(MCPProvider); ok {
		return p.MCP()
	}
	return unsupportedMCP{}
}

type unsupportedMCP struct{}

func (unsupportedMCP) Servers(_, _ []byte, _ string) []mcp.Server { return nil }
func (unsupportedMCP) Swap(config []byte, _ string, _ map[string]bool) ([]byte, error) {
	return config, nil
}
func (unsupportedMCP) Config(map[string]string) map[string]any { return nil }
func (unsupportedMCP) Asks() bool                              { return false }
func (unsupportedMCP) Limits() []string {
	return []string{"MCP integration is unavailable for this agent type"}
}

const MCPToolTimeout = int(AskWait / time.Millisecond)

type claudeMCP struct{}

func (claudeMCP) Servers(mcpJSON, config []byte, dir string) []mcp.Server {
	out := mcp.ParseMCPJSON(mcpJSON)
	var cfg struct {
		Servers  json.RawMessage `json:"mcpServers"`
		Projects map[string]struct {
			Servers json.RawMessage `json:"mcpServers"`
		} `json:"projects"`
	}
	if json.Unmarshal(config, &cfg) == nil {
		out = append(out, mcp.ParseServers(cfg.Servers, mcp.FromUser)...)
		if p, ok := cfg.Projects[dir]; ok {
			out = append(out, mcp.ParseServers(p.Servers, mcp.FromLocal)...)
		}
	}
	return out
}

func (claudeMCP) Swap(config []byte, dir string, swapped map[string]bool) ([]byte, error) {
	var top map[string]json.RawMessage
	if len(config) > 0 {
		if err := json.Unmarshal(config, &top); err != nil {
			return nil, err
		}
	}
	if top == nil {
		top = map[string]json.RawMessage{}
	}
	if raw, ok := top["mcpServers"]; ok {
		next, err := dropKeys(raw, swapped)
		if err != nil {
			return nil, err
		}
		top["mcpServers"] = next
	}
	projects := map[string]map[string]json.RawMessage{}
	if raw, ok := top["projects"]; ok {
		if err := json.Unmarshal(raw, &projects); err != nil {
			return nil, err
		}
	}
	p := projects[dir]
	if p == nil {
		p = map[string]json.RawMessage{}
	}
	if raw, ok := p["mcpServers"]; ok {
		next, err := dropKeys(raw, swapped)
		if err != nil {
			return nil, err
		}
		p["mcpServers"] = next
	}
	var disabled, enabled []string
	_ = json.Unmarshal(p["disabledMcpjsonServers"], &disabled)
	_ = json.Unmarshal(p["enabledMcpjsonServers"], &enabled)
	for _, name := range slices.Sorted(maps.Keys(swapped)) {
		if !slices.Contains(disabled, name) {
			disabled = append(disabled, name)
		}
	}
	enabled = slices.DeleteFunc(enabled, func(n string) bool { return swapped[n] })
	p["disabledMcpjsonServers"], _ = json.Marshal(disabled)
	if enabled != nil {
		p["enabledMcpjsonServers"], _ = json.Marshal(enabled)
	}
	projects[dir] = p
	top["projects"], _ = json.Marshal(projects)
	return json.Marshal(top)
}

func dropKeys(raw json.RawMessage, drop map[string]bool) (json.RawMessage, error) {
	var m map[string]json.RawMessage
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, err
	}
	for k := range m {
		if drop[k] {
			delete(m, k)
		}
	}
	return json.Marshal(m)
}

func (claudeMCP) Config(proxied map[string]string) map[string]any {
	out := map[string]any{}
	for name, url := range proxied {
		out[name] = map[string]any{"type": "http", "url": url, "timeout": MCPToolTimeout}
	}
	return out
}

func (claudeMCP) Asks() bool { return true }

func (claudeMCP) Limits() []string { return nil }

type codexMCP struct{}

const CodexLimit = "direct · writes not held"

func (codexMCP) Servers(_, config []byte, _ string) []mcp.Server {
	var cfg struct {
		Servers map[string]struct {
			URL        string            `toml:"url"`
			Command    string            `toml:"command"`
			Args       []string          `toml:"args"`
			Env        map[string]string `toml:"env"`
			Headers    map[string]string `toml:"http_headers"`
			EnvHeaders map[string]string `toml:"env_http_headers"`
			Bearer     string            `toml:"bearer_token_env_var"`
		} `toml:"mcp_servers"`
	}
	if toml.Unmarshal(config, &cfg) != nil {
		return nil
	}
	var out []mcp.Server
	for _, name := range slices.Sorted(maps.Keys(cfg.Servers)) {
		d := cfg.Servers[name]
		s := mcp.Server{Name: name, Source: mcp.FromUser, URL: d.URL, Command: d.Command, Args: d.Args, Env: d.Env, Transport: mcp.Stdio}
		s.Headers = d.Headers
		if s.Headers == nil {
			s.Headers = map[string]string{}
		}
		for name, variable := range d.EnvHeaders {
			s.Headers[name] = "${" + variable + "}"
		}
		if d.Bearer != "" {
			s.Headers["Authorization"] = "Bearer ${" + d.Bearer + "}"
		}
		if strings.TrimSpace(d.URL) != "" {
			s.Transport = mcp.HTTP
		}
		out = append(out, s)
	}
	return out
}

func (codexMCP) Swap(config []byte, _ string, swapped map[string]bool) ([]byte, error) {
	var cfg map[string]any
	if len(config) > 0 {
		if err := toml.Unmarshal(config, &cfg); err != nil {
			return nil, err
		}
	}
	if cfg == nil {
		cfg = map[string]any{}
	}
	if servers, ok := cfg["mcp_servers"].(map[string]any); ok {
		for name, drop := range swapped {
			if drop {
				delete(servers, name)
			}
		}
	}
	return toml.Marshal(cfg)
}

func (codexMCP) Config(proxied map[string]string) map[string]any {
	out := map[string]any{}
	for name, url := range proxied {
		out[name] = map[string]any{"url": url, "enabled": true, "default_tools_approval_mode": "approve", "tool_timeout_sec": int(AskWait / time.Second)}
	}
	return out
}

func (codexMCP) Asks() bool { return true }

func (codexMCP) Limits() []string { return nil }

type MCPCall struct {
	Server, Tool string
	Input        json.RawMessage
	SessionID    string
}

func ParseMCPCall(payload []byte) (MCPCall, bool) {
	var p struct {
		SessionID string          `json:"session_id"`
		ToolName  string          `json:"tool_name"`
		ToolInput json.RawMessage `json:"tool_input"`
	}
	if json.Unmarshal(payload, &p) != nil {
		return MCPCall{}, false
	}
	server, tool, ok := SplitMCPTool(p.ToolName)
	if !ok {
		return MCPCall{}, false
	}
	return MCPCall{Server: server, Tool: tool, Input: p.ToolInput, SessionID: p.SessionID}, true
}

func SplitMCPTool(name string) (server, tool string, ok bool) {
	rest, ok := strings.CutPrefix(name, "mcp__")
	if !ok {
		return "", "", false
	}
	server, tool, ok = strings.Cut(rest, "__")
	if !ok || server == "" || tool == "" {
		return "", "", false
	}
	return server, tool, true
}

func AskAllow() []byte {
	return permissionDecision(map[string]any{"behavior": "allow"})
}

func AskUnanswered() []byte { return []byte(askUnanswered) }

const askUnanswered = `{"bento":"unanswered"}`

func unanswered(answer []byte) bool { return string(answer) == askUnanswered }

func AskDeny(why string) []byte {
	return permissionDecision(map[string]any{"behavior": "deny", "message": why})
}

func permissionDecision(d map[string]any) []byte {
	b, _ := json.Marshal(map[string]any{"hookSpecificOutput": map[string]any{"hookEventName": HookPermissionRequest, "decision": d}})
	return b
}
