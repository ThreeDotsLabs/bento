package agent

import (
	"encoding/json"
	"maps"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/mcp"
)

type opencodeMCP struct{}

func (opencodeProvider) MCP() MCPKind { return opencodeMCP{} }

func (opencodeMCP) Servers(_ []mcp.File, config []byte, _ string) []mcp.Server {
	var cfg struct {
		MCP map[string]json.RawMessage `json:"mcp"`
	}
	if json.Unmarshal(StripJSONC(config), &cfg) != nil {
		return nil
	}
	entries := map[string]json.RawMessage{}
	for name, raw := range cfg.MCP {
		switch name {
		case "servers":
			var servers map[string]json.RawMessage
			if json.Unmarshal(raw, &servers) == nil {
				maps.Copy(entries, servers)
			}
		case "timeout":
		default:
			entries[name] = raw
		}
	}
	claude := map[string]any{}
	for _, name := range slices.Sorted(maps.Keys(entries)) {
		var s struct {
			Type        string            `json:"type"`
			Command     []string          `json:"command"`
			Environment map[string]string `json:"environment"`
			URL         string            `json:"url"`
			Headers     map[string]string `json:"headers"`
			Disabled    bool              `json:"disabled"`
			Enabled     *bool             `json:"enabled"`
			OAuth       json.RawMessage   `json:"oauth"`
		}
		if json.Unmarshal(entries[name], &s) != nil || s.Disabled || s.Enabled != nil && !*s.Enabled {
			continue
		}
		switch {
		case s.Type == "remote" || s.URL != "":
			entry := map[string]any{"type": "http", "url": s.URL, "headers": s.Headers}
			var app struct {
				ClientID     string `json:"clientId"`
				ClientSecret string `json:"clientSecret"`
			}
			if json.Unmarshal(s.OAuth, &app) == nil && app.ClientID != "" {
				entry["oauth"] = map[string]any{"clientId": app.ClientID, "clientSecret": app.ClientSecret}
			}
			claude[name] = entry
		case len(s.Command) > 0:
			claude[name] = map[string]any{"command": s.Command[0], "args": s.Command[1:], "env": s.Environment}
		}
	}
	b, _ := json.Marshal(claude)
	return mcp.ParseServers(b, mcp.FromUser)
}

func (opencodeMCP) Swap(config []byte, _ string, _ map[string]bool) ([]byte, error) {
	return config, nil
}

func (opencodeMCP) Config(proxied map[string]string) map[string]any {
	return claudeMCP{}.Config(proxied)
}

func (opencodeMCP) Asks() bool { return true }

func (opencodeMCP) Limits() []string { return nil }

var opencodeUnsafe = regexp.MustCompile(`[^a-zA-Z0-9_-]`)

func opencodeName(s string) string { return opencodeUnsafe.ReplaceAllString(s, "_") }

const opencodeDirectKey = "bentoDirect"

func OpencodeMCPServers(config string) map[string]any {
	var envelope struct {
		Servers map[string]struct {
			URL     string            `json:"url"`
			Headers map[string]string `json:"headers"`
			Direct  bool              `json:"bentoDirect"`
		} `json:"mcpServers"`
	}
	if json.Unmarshal([]byte(config), &envelope) != nil {
		return nil
	}
	out := map[string]any{}
	for name, s := range envelope.Servers {
		if s.URL == "" {
			continue
		}
		entry := map[string]any{"type": "remote", "url": s.URL, "oauth": false, "codemode": false, "timeout": map[string]any{"execution": MCPToolTimeout}}
		if s.Direct {
			entry = map[string]any{"type": "remote", "url": s.URL, "codemode": false}
		}
		if len(s.Headers) > 0 {
			entry["headers"] = s.Headers
		}
		out[name] = entry
	}
	return out
}

func OpencodeMCPRules(rules []string, effect string) []map[string]any {
	var out []map[string]any
	for _, rule := range rules {
		rest, ok := strings.CutPrefix(rule, "mcp__")
		if !ok || rest == "" {
			continue
		}
		server, tool, _ := strings.Cut(rest, "__")
		action := opencodeName(server) + "_*"
		if tool != "" && tool != "*" {
			action = opencodeName(server) + "_" + opencodeName(tool)
		}
		out = append(out, map[string]any{"action": action, "resource": "*", "effect": effect})
	}
	return out
}

func StripJSONC(b []byte) []byte {
	out := make([]byte, 0, len(b))
	inString, escaped := false, false
	for i := 0; i < len(b); i++ {
		c := b[i]
		if inString {
			out = append(out, c)
			switch {
			case escaped:
				escaped = false
			case c == '\\':
				escaped = true
			case c == '"':
				inString = false
			}
			continue
		}
		switch {
		case c == '"':
			inString = true
			out = append(out, c)
		case c == '/' && i+1 < len(b) && b[i+1] == '/':
			for i < len(b) && b[i] != '\n' {
				i++
			}
			if i < len(b) {
				out = append(out, '\n')
			}
		case c == '/' && i+1 < len(b) && b[i+1] == '*':
			i += 2
			for i+1 < len(b) && !(b[i] == '*' && b[i+1] == '/') {
				i++
			}
			i++
		case c == ']' || c == '}':
			j := len(out) - 1
			for j >= 0 && (out[j] == ' ' || out[j] == '\t' || out[j] == '\n' || out[j] == '\r') {
				j--
			}
			if j >= 0 && out[j] == ',' {
				out = append(out[:j], out[j+1:]...)
			}
			out = append(out, c)
		default:
			out = append(out, c)
		}
	}
	return out
}

func OpencodeConfigFile(fsys files.FS) string {
	dir := fsys.Getenv("OPENCODE_CONFIG_DIR")
	if dir == "" {
		if xdg := fsys.Getenv("XDG_CONFIG_HOME"); xdg != "" {
			dir = filepath.Join(xdg, "opencode")
		} else if home, err := fsys.UserHomeDir(); err == nil {
			dir = filepath.Join(home, ".config", "opencode")
		}
	}
	if dir == "" {
		return ""
	}
	return filepath.Join(dir, "opencode.json")
}

func ReadOpencodeConfig(fsys files.FS, path string) ([]byte, string, error) {
	b, err := fsys.ReadFile(path)
	if err != nil && strings.HasSuffix(path, ".json") {
		b, err = fsys.ReadFile(path + "c")
		return b, path + "c", err
	}
	return b, path, err
}
