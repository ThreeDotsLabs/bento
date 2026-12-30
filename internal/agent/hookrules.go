package agent

import (
	"context"
	"encoding/json"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

type ClosedWay int

const (
	Unplaced ClosedWay = iota
	Refused
	Held
)

type Kept struct {
	Pane       core.ID           `json:"pane"`
	Hook       string            `json:"hook"`
	Tools      string            `json:"tools,omitempty"`
	MCPAliases map[string]string `json:"mcpAliases,omitempty"`
	Server     string            `json:"server,omitempty"`
	StartedIn  *core.StartedIn   `json:"startedIn,omitempty"`
}

type HookSample struct {
	Event string
	Body  string
	Kept  Kept
}

type HookRule struct {
	Name        string
	Queued      bool
	Decides     func(ev Event, k Kept) bool
	open        func(r *Receiver, ctx context.Context, ev Event, body []byte) []byte
	WhileClosed ClosedWay
	Closed      func(ev Event) []byte
	Samples     []HookSample
}

const (
	PushWhileClosed = "bento: don't push with git here. bento is closed now: once it is open, stage the push with bento's push tool and call request_approval; it goes on your card unless the space allows pushes."
)

var HookRules = []HookRule{
	{
		Name: "a git push goes to the push step",
		Decides: func(ev Event, k Kept) bool {
			return isPushHook(ev) && k.Tools != ""
		},
		open: func(r *Receiver, _ context.Context, ev Event, _ []byte) []byte {
			return r.pushDenial(ev)
		},
		WhileClosed: Refused,
		Closed:      func(ev Event) []byte { return denial(ev.Hook, PushWhileClosed) },
		Samples: []HookSample{
			{Event: HookPreToolUse, Body: `{"hook_event_name":"PreToolUse","tool_name":"Bash","tool_input":{"command":"git push origin HEAD"}}`, Kept: Kept{Tools: "t"}},
			{Event: HookPermissionRequest, Body: `{"hook_event_name":"PermissionRequest","tool_name":"Bash","tool_input":{"command":"git push"}}`, Kept: Kept{Tools: "t"}},
		},
	},
	{
		Name:   "an MCP call bento stands in front of waits for the user",
		Queued: true,
		Decides: func(ev Event, _ Kept) bool {
			_, _, mcpTool := SplitMCPTool(ev.ToolName)
			return mcpTool && (ev.Hook == HookPermissionRequest || ev.Agent == core.AgentCodex && ev.Hook == HookPreToolUse)
		},
		open: func(r *Receiver, ctx context.Context, ev Event, body []byte) []byte {
			preToolDecision := ev.Agent == core.AgentCodex && ev.Hook == HookPreToolUse
			if _, _, mcpTool := SplitMCPTool(ev.ToolName); !mcpTool || ev.Hook != HookPermissionRequest && !preToolDecision {
				return nil
			}
			r.mu.Lock()
			ask := r.ask
			r.mu.Unlock()
			if ask == nil {
				return nil
			}
			answer := ask(ctx, ev.PaneID, body)
			if unanswered(answer) {
				if preToolDecision {
					return []byte(codexUnconfirmed)
				}
				return nil
			}
			if answer != nil && preToolDecision {
				answer = codexPreToolDecision(answer)
			}
			return answer
		},
		WhileClosed: Held,
		Samples: []HookSample{
			{Event: HookPermissionRequest, Body: `{"hook_event_name":"PermissionRequest","tool_name":"mcp__github__create_issue","tool_input":{}}`},
			{Event: HookPreToolUse, Body: `{"hook_event_name":"PreToolUse","model":"gpt-5","turn_id":"t1","tool_name":"mcp__github__create_issue","tool_input":{}}`},
		},
	},
}

func (r *Receiver) decide(ctx context.Context, ev Event, body []byte, queued bool) []byte {
	for _, rule := range HookRules {
		if rule.Queued != queued {
			continue
		}
		if answer := rule.open(r, ctx, ev, body); answer != nil {
			return answer
		}
	}
	return nil
}

func ClosedAnswer(event string, body []byte, k Kept) (answer []byte, hold, told bool) {
	if event == HookRewake {
		return nil, false, false
	}
	ev, err := parse(event, body)
	if err != nil {
		return nil, false, true
	}
	ev.PaneID = k.Pane
	for _, rule := range HookRules {
		if !rule.Decides(ev, k) {
			continue
		}
		if rule.WhileClosed != Refused {
			return nil, true, false
		}
		return rule.Closed(ev), false, rule.Queued
	}
	return nil, false, true
}

func IsRefusal(answer []byte) bool {
	var a struct {
		Decision string `json:"decision"`
		Out      struct {
			PermissionDecision string `json:"permissionDecision"`
			Decision           struct {
				Behavior string `json:"behavior"`
			} `json:"decision"`
		} `json:"hookSpecificOutput"`
	}
	if json.Unmarshal(answer, &a) != nil {
		return false
	}
	return a.Decision == "block" || a.Out.PermissionDecision == "deny" || a.Out.Decision.Behavior == "deny"
}

func isPushHook(ev Event) bool {
	return (ev.Hook == HookPreToolUse || ev.Hook == HookPermissionRequest) && ev.ToolName == "Bash" && IsGitPush(ev.ToolCommand)
}

func denial(hook, reason string) []byte {
	out := map[string]any{"hookEventName": HookPermissionRequest, "decision": map[string]any{"behavior": "deny", "message": reason}}
	if hook == HookPreToolUse {
		out = map[string]any{"hookEventName": HookPreToolUse, "permissionDecision": "deny", "permissionDecisionReason": reason}
	}
	b, _ := json.Marshal(map[string]any{"hookSpecificOutput": out})
	return b
}

func ParseHook(event string, body []byte) (Event, error) { return parse(event, body) }
