package agent

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
)

func CodexMCPOverrides(config string) []string {
	var envelope struct {
		Servers map[string]map[string]any `json:"mcpServers"`
	}
	if json.Unmarshal([]byte(config), &envelope) != nil {
		return nil
	}
	var out []string
	for _, name := range slices.Sorted(maps.Keys(envelope.Servers)) {
		s := maps.Clone(envelope.Servers[name])
		delete(s, "type")
		delete(s, "timeout")
		if _, ok := s["url"]; ok {
			s["default_tools_approval_mode"] = "approve"
			s["tool_timeout_sec"] = int(AskWait.Seconds())
			s["enabled"] = true
		}
		url, _ := s["url"].(string)
		out = append(out, "mcp_servers."+tomlKey(CodexMCPAlias(name, url))+"="+tomlValue(s))
	}
	return out
}

func CodexMCPAlias(name, url string) string {
	sum := sha256.Sum256([]byte(name + "\x00" + url))
	return "bento_proxy_" + hex.EncodeToString(sum[:12])
}

func CodexMCPAliases(config, toolsURL string) map[string]string {
	out := map[string]string{}
	var envelope struct {
		Servers map[string]struct {
			URL string `json:"url"`
		} `json:"mcpServers"`
	}
	_ = json.Unmarshal([]byte(config), &envelope)
	for name, server := range envelope.Servers {
		out[CodexMCPAlias(name, server.URL)] = name
	}
	if toolsURL != "" {
		out[CodexMCPAlias("bento", toolsURL)] = "bento"
	}
	return out
}

func CodexMCPPermissions(ask, deny []string) []string {
	var out []string
	for _, rule := range ask {
		rest, ok := strings.CutPrefix(rule, "mcp__")
		if !ok || rest == "" {
			continue
		}
		server, tool, hasTool := strings.Cut(rest, "__")
		key := "mcp_servers." + tomlKey(server)
		if hasTool {
			out = append(out, key+".tools."+tomlKey(tool)+`.approval_mode="prompt"`)
		} else {
			out = append(out, key+`.default_tools_approval_mode="prompt"`)
		}
	}
	tools := map[string][]string{}
	for _, rule := range deny {
		rest, ok := strings.CutPrefix(rule, "mcp__")
		if !ok || rest == "" {
			continue
		}
		server, tool, hasTool := strings.Cut(rest, "__")
		if hasTool {
			tools[server] = append(tools[server], tool)
		} else {
			out = append(out, "mcp_servers."+tomlKey(server)+".enabled=false")
		}
	}
	for _, server := range slices.Sorted(maps.Keys(tools)) {
		out = append(out, "mcp_servers."+tomlKey(server)+".disabled_tools="+tomlValue(tools[server]))
	}
	return out
}

func tomlValue(v any) string {
	switch v := v.(type) {
	case string:
		return tomlString(v)
	case map[string]any:
		var fields []string
		for _, k := range slices.Sorted(maps.Keys(v)) {
			fields = append(fields, tomlKey(k)+"="+tomlValue(v[k]))
		}
		return "{" + strings.Join(fields, ",") + "}"
	case []string:
		var items []string
		for _, s := range v {
			items = append(items, tomlString(s))
		}
		return "[" + strings.Join(items, ",") + "]"
	case []any:
		var items []string
		for _, s := range v {
			items = append(items, tomlValue(s))
		}
		return "[" + strings.Join(items, ",") + "]"
	default:
		return fmt.Sprint(v)
	}
}

func SandboxCodexFlags(key AccountKey, hookURL, toolsURL string, servers map[string]any, effort, model string, noTrack bool) []string {
	post := func(event string) string { return sandbox.Helper + " hook " + event }
	overrides := CodexOverrides(toolsURL, post)
	overrides = append(overrides, core.CodexNoTrack(noTrack)...)
	envelope, _ := json.Marshal(map[string]any{"mcpServers": servers})
	overrides = append(overrides, CodexMCPOverrides(string(envelope))...)
	if model != "" {
		overrides = append(overrides, CodexModelOverride(model))
	}
	if key.Codex != nil {
		p := *key.Codex
		p.Helper = sandbox.Helper + " key"
		if p.Proxy {
			p.BaseURL = hookURL + ResponsesPath + "/v1"
		}
		overrides = append(overrides, p.Overrides()...)
	}
	if effort != "" {
		overrides = append(overrides, CodexEffortOverride(effort))
	}
	overrides = append(overrides, `sandbox_mode="danger-full-access"`)
	var args []string
	for _, o := range overrides {
		args = append(args, "-c", o)
	}
	return append(args, "--no-daemon")
}
