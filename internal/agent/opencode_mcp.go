package agent

import (
	"encoding/json"
	"maps"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/mcp"
)

type opencodeMCP struct{}

func (opencodeProvider) MCP() MCPKind { return opencodeMCP{} }

func (opencodeMCP) Servers(project []mcp.File, config []byte, _ string) []mcp.Server {
	var out []mcp.Server
	seen := map[string]bool{}
	for _, f := range project {
		if f.Unread {
			continue
		}
		for _, s := range mcp.ParseServers(opencodeAsClaude(f.Data), mcp.FromProject) {
			if seen[s.Name] {
				continue
			}
			seen[s.Name] = true
			s.File = f.Path
			out = append(out, s)
		}
	}
	return append(out, mcp.ParseServers(opencodeAsClaude(config), mcp.FromUser)...)
}

func opencodeAsClaude(config []byte) []byte {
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
			entry := map[string]any{"type": "http", "url": s.URL}
			if len(s.Headers) > 0 {
				entry["headers"] = s.Headers
			}
			var app struct {
				ClientID     string `json:"clientId"`
				ClientSecret string `json:"clientSecret"`
			}
			if json.Unmarshal(s.OAuth, &app) == nil && app.ClientID != "" {
				entry["oauth"] = map[string]any{"clientId": app.ClientID, "clientSecret": app.ClientSecret}
			}
			claude[name] = entry
		case len(s.Command) > 0:
			entry := map[string]any{"command": s.Command[0], "args": s.Command[1:]}
			if len(s.Environment) > 0 {
				entry["env"] = s.Environment
			}
			claude[name] = entry
		}
	}
	b, _ := json.Marshal(claude)
	return b
}

func (opencodeMCP) ProjectFiles(fsys files.FS, dir string) []mcp.File {
	if dir == "" {
		return nil
	}
	var out []mcp.File
	inDir := 0
	for d := filepath.Clean(dir); ; d = filepath.Dir(d) {
		for _, name := range opencodeProjectFiles {
			if f, ok := readRepoFile(fsys, d, name); ok {
				out = append(out, f)
			}
		}
		if d == filepath.Clean(dir) {
			inDir = len(out)
		}
		if _, err := fsys.Lstat(filepath.Join(d, ".git")); err == nil {
			return out
		}
		if filepath.Dir(d) == d {
			return out[:inDir]
		}
	}
}

var opencodeProjectFiles = []string{filepath.Join(".opencode", "opencode.jsonc"), filepath.Join(".opencode", "opencode.json"), "opencode.jsonc", "opencode.json"}

type ProjectMCPReader interface {
	ProjectFiles(fsys files.FS, dir string) []mcp.File
}

func OwnProjectMCPFiles(kind core.AgentKind, fsys files.FS, dir string) (project []mcp.File, own bool) {
	r, ok := MCPKindOf(kind).(ProjectMCPReader)
	if !ok {
		return nil, false
	}
	return r.ProjectFiles(fsys, dir), true
}

func opencodeRepoServers(answers mcp.Answers, taken map[string]any) map[string]any {
	out := map[string]any{}
	for _, name := range answers.Disabled {
		if _, ok := taken[name]; ok {
			continue
		}
		if def, ok := answers.Servers[name]; ok {
			if entry := opencodeEntry(def); entry != nil {
				out[name] = entry
				continue
			}
		}
		out[name] = map[string]any{"type": "local", "command": []string{"false"}, "disabled": true}
	}
	return out
}

func opencodeEntry(def json.RawMessage) map[string]any {
	var s struct {
		Type    string            `json:"type"`
		Command string            `json:"command"`
		Args    []string          `json:"args"`
		Env     map[string]string `json:"env"`
		URL     string            `json:"url"`
		Headers map[string]string `json:"headers"`
	}
	if json.Unmarshal(def, &s) != nil {
		return nil
	}
	switch {
	case s.URL != "":
		entry := map[string]any{"type": "remote", "url": s.URL}
		if len(s.Headers) > 0 {
			entry["headers"] = s.Headers
		}
		return entry
	case s.Command != "":
		entry := map[string]any{"type": "local", "command": append([]string{s.Command}, s.Args...)}
		if len(s.Env) > 0 {
			entry["environment"] = s.Env
		}
		return entry
	}
	return nil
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
