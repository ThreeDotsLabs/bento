package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/pelletier/go-toml/v2"
)

type codexPolicies struct {
	Approval json.RawMessage `json:"approvalPolicy"`
	Sandbox  json.RawMessage `json:"sandbox"`
	Profile  json.RawMessage `json:"activePermissionProfile"`
}

const (
	codexNeverAsks  = "never"
	codexFullAccess = "danger-full-access"
)

var codexSandboxTypes = map[string]string{
	"read-only":       "readOnly",
	"workspace-write": "workspaceWrite",
	codexFullAccess:   "dangerFullAccess",
}

func (p codexPolicies) said() bool {
	there := func(b json.RawMessage) bool { return len(b) > 0 && string(b) != "null" }
	return there(p.Approval) && there(p.Sandbox)
}

func (p codexPolicies) approval() string {
	var s string
	_ = json.Unmarshal(p.Approval, &s)
	return s
}

func (p codexPolicies) sandboxType() string {
	var s struct {
		Type string `json:"type"`
	}
	_ = json.Unmarshal(p.Sandbox, &s)
	return s.Type
}

func codexStartPolicies(overrides []string) (approval, sandbox string) {
	for _, o := range overrides {
		var c struct {
			Approval any    `toml:"approval_policy"`
			Sandbox  string `toml:"sandbox_mode"`
		}
		if toml.Unmarshal([]byte(o), &c) != nil {
			continue
		}
		if s, ok := c.Approval.(string); ok {
			approval = s
		}
		if c.Sandbox != "" {
			sandbox = c.Sandbox
		}
	}
	return approval, sandbox
}

func (p codexPolicies) differsFrom(overrides []string) bool {
	approval, sandbox := codexStartPolicies(overrides)
	if approval == "" && p.approval() == codexNeverAsks || approval != "" && p.approval() != approval {
		return true
	}
	if sandbox == "" {
		return p.sandboxType() == codexSandboxTypes[codexFullAccess]
	}
	return p.sandboxType() != codexSandboxTypes[sandbox]
}

func (b *CodexBackend) asStarted(ctx context.Context, params map[string]any, overrides []string, result json.RawMessage) (json.RawMessage, error) {
	var came struct {
		codexPolicies
		Thread struct {
			ID string `json:"id"`
		} `json:"thread"`
	}
	if err := json.Unmarshal(result, &came); err != nil {
		return nil, err
	}
	if came.said() && !came.differsFrom(overrides) {
		return result, nil
	}
	want, err := b.newThreadPolicies(ctx, params)
	if err != nil {
		return nil, fmt.Errorf("bento couldn't read when Codex asks before a command here: %w", err)
	}
	update := map[string]any{"threadId": came.Thread.ID, "approvalPolicy": want.Approval, "sandboxPolicy": want.Sandbox}
	if err := b.Call(ctx, "thread/settings/update", update, nil); err != nil {
		return nil, fmt.Errorf("bento couldn't set when this Codex conversation asks before a command: %w", err)
	}
	return withCodexPolicies(result, want)
}

func (b *CodexBackend) newThreadPolicies(ctx context.Context, params map[string]any) (codexPolicies, error) {
	var effective codexConfigRead
	if err := b.Call(ctx, "config/read", map[string]any{"includeLayers": true, "cwd": params["cwd"]}, &effective); err != nil {
		return codexPolicies{}, err
	}
	off := map[string]any{}
	for name := range effective.Config.Servers {
		off["mcp_servers."+tomlKey(name)+".enabled"] = false
	}
	probe := map[string]any{"cwd": params["cwd"], "ephemeral": true, "config": off}
	if provider, ok := params["modelProvider"]; ok {
		probe["modelProvider"] = provider
	}
	var made struct {
		codexPolicies
		Thread struct {
			ID string `json:"id"`
		} `json:"thread"`
	}
	if err := b.Call(ctx, "thread/start", probe, &made); err != nil {
		return codexPolicies{}, err
	}
	_ = b.Call(ctx, "thread/unsubscribe", map[string]any{"threadId": made.Thread.ID}, nil)
	if !made.said() {
		return codexPolicies{}, errors.New("Codex didn't say")
	}
	return made.codexPolicies, nil
}

func withCodexPolicies(result json.RawMessage, p codexPolicies) (json.RawMessage, error) {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(result, &fields); err != nil {
		return nil, err
	}
	fields["approvalPolicy"], fields["sandbox"] = p.Approval, p.Sandbox
	delete(fields, "activePermissionProfile")
	if len(p.Profile) > 0 {
		fields["activePermissionProfile"] = p.Profile
	}
	return json.Marshal(fields)
}
