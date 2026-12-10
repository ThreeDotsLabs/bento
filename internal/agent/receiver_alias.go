package agent

import (
	"encoding/json"
	"maps"
	"net/http"
	"net/url"
	"path"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

func (r *Receiver) SetMCPConfig(handler func(core.ID, http.ResponseWriter, *http.Request)) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.mcpConfig = handler
}

const MCPSandboxPath = "/mcp-sandbox"

type SandboxServers struct {
	Servers map[string]json.RawMessage `json:"servers"`
}

type SandboxProxied struct {
	Servers map[string]any `json:"servers"`
}

func (r *Receiver) SetMCPSandbox(handler func(core.ID, http.ResponseWriter, *http.Request)) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.mcpSandbox = handler
}

func (r *Receiver) CurrentHook(pane core.ID, hookURL string) bool {
	u, err := url.Parse(hookURL)
	if err != nil {
		return false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	t, ok := r.panes[pane]
	return ok && t.Hook == path.Base(u.Path)
}

func (r *Receiver) ToolsFor(pane core.ID, hookURL string) string {
	u, err := url.Parse(hookURL)
	if err != nil {
		return ""
	}
	r.mu.Lock()
	t, ok := r.panes[pane]
	r.mu.Unlock()
	if !ok || t.Hook != path.Base(u.Path) || t.Tools == "" {
		return ""
	}
	u.Path, u.RawQuery, u.Fragment = "/mcp/"+t.Tools, "", ""
	return u.String()
}

func (r *Receiver) SetMCPAliases(pane core.ID, aliases map[string]string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.aliases == nil {
		r.aliases = map[core.ID]map[string]string{}
	}
	r.aliases[pane] = maps.Clone(aliases)
}

func (r *Receiver) MCPAliasesOf(pane core.ID) map[string]string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return maps.Clone(r.aliases[pane])
}

func (r *Receiver) originalMCPPayload(pane core.ID, payload []byte) []byte {
	var body map[string]json.RawMessage
	if json.Unmarshal(payload, &body) != nil {
		return payload
	}
	var name string
	if json.Unmarshal(body["tool_name"], &name) != nil {
		return payload
	}
	server, tool, ok := SplitMCPTool(name)
	if !ok {
		return payload
	}
	r.mu.Lock()
	original := r.aliases[pane][server]
	r.mu.Unlock()
	if original == "" {
		return payload
	}
	body["tool_name"], _ = json.Marshal("mcp__" + original + "__" + tool)
	out, err := json.Marshal(body)
	if err != nil {
		return payload
	}
	return out
}

func codexPreToolDecision(answer []byte) []byte {
	var response struct {
		Output struct {
			Decision struct {
				Behavior string `json:"behavior"`
				Message  string `json:"message"`
			} `json:"decision"`
		} `json:"hookSpecificOutput"`
	}
	behavior, reason := "deny", "bento could not confirm permission"
	if json.Unmarshal(answer, &response) == nil {
		if response.Output.Decision.Behavior == "allow" {
			behavior = "allow"
			reason = "allowed by bento"
		}
		if response.Output.Decision.Message != "" {
			reason = response.Output.Decision.Message
		}
	}
	out, _ := json.Marshal(map[string]any{"hookSpecificOutput": map[string]any{"hookEventName": HookPreToolUse, "permissionDecision": behavior, "permissionDecisionReason": reason}})
	return out
}
