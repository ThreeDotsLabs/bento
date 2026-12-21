package agent

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

type opencodeRawEvent struct {
	Type string          `json:"type"`
	Data json.RawMessage `json:"data"`
}

type opencodePermission struct {
	ID        string         `json:"id"`
	SessionID string         `json:"sessionID"`
	Action    string         `json:"action"`
	Resources []string       `json:"resources"`
	Metadata  map[string]any `json:"metadata"`
	Source    *struct {
		Type string `json:"type"`
		ID   string `json:"id"`
	} `json:"source"`
	Message string `json:"message"`
}

type opencodeEvents struct {
	pane    core.ID
	current string
	parents map[string]string
	prompts map[string]string
	told    map[string]bool
	tools   map[string]opencodeCall
	reply   map[string]string
	running map[string]bool
	asked   map[string]bool
	replied []string
	servers []string
	asks    []opencodeAsk
	window  func(model string) int
}

type opencodeAsk struct {
	id, session string
	event       Event
	input       json.RawMessage
}

func (t *opencodeEvents) takeReplied() []string {
	out := t.replied
	t.replied = nil
	return out
}

func (t *opencodeEvents) takeAsks() []opencodeAsk {
	out := t.asks
	t.asks = nil
	return out
}

type opencodeCall struct {
	name  string
	event Event
}

func newOpencodeEvents(pane core.ID) *opencodeEvents {
	return &opencodeEvents{pane: pane, parents: map[string]string{}, prompts: map[string]string{}, told: map[string]bool{},
		tools: map[string]opencodeCall{}, reply: map[string]string{}, running: map[string]bool{}, asked: map[string]bool{},
		servers: []string{opencodeToolServer}}
}

func (t *opencodeEvents) follow(id string) { t.current = id }

func (t *opencodeEvents) setServers(names []string) {
	names = append(slices.Clone(names), opencodeToolServer)
	slices.SortFunc(names, func(a, b string) int { return len(b) - len(a) })
	t.servers = slices.Compact(names)
}

func (t *opencodeEvents) root(id string) (root string, child bool) {
	for i := 0; i < 32; i++ {
		parent, ok := t.parents[id]
		if !ok {
			return id, i > 0
		}
		id = parent
	}
	return id, true
}

func (t *opencodeEvents) feed(raw opencodeRawEvent, snap *SessionSnapshot) (out []Event, changed bool) {
	var d struct {
		SessionID string         `json:"sessionID"`
		ParentID  string         `json:"parentID"`
		InboxID   string         `json:"inboxID"`
		ID        string         `json:"id"`
		Name      string         `json:"name"`
		Title     string         `json:"title"`
		Text      string         `json:"text"`
		Input     map[string]any `json:"input"`
		Tokens    *struct {
			Input  int `json:"input"`
			Output int `json:"output"`
			Cache  struct {
				Read  int `json:"read"`
				Write int `json:"write"`
			} `json:"cache"`
		} `json:"tokens"`
		Content   json.RawMessage `json:"content"`
		Model     *opencodeModel  `json:"model"`
		Cost      *float64        `json:"cost"`
		Reason    string          `json:"reason"`
		RequestID string          `json:"requestID"`
		Reply     string          `json:"reply"`
		Error     *struct {
			Type    string `json:"type"`
			Message string `json:"message"`
		} `json:"error"`
		Item *struct {
			Type    string `json:"type"`
			Payload struct {
				Text string `json:"text"`
			} `json:"payload"`
		} `json:"item"`
		Form *struct {
			ID        string `json:"id"`
			SessionID string `json:"sessionID"`
			Title     string `json:"title"`
			Fields    []struct {
				Title       string `json:"title"`
				Description string `json:"description"`
			} `json:"fields"`
		} `json:"form"`
	}
	if raw.Type == "permission.asked" {
		var p opencodePermission
		if json.Unmarshal(raw.Data, &p) != nil {
			return nil, false
		}
		return t.permission(p), false
	}
	if json.Unmarshal(raw.Data, &d) != nil {
		return nil, false
	}
	session := d.SessionID
	if raw.Type == "form.created" && d.Form != nil {
		session = d.Form.SessionID
	}
	root, child := t.root(session)
	hook := func(name string) Event {
		ev := Event{Hook: name, SessionID: root}
		if child {
			ev.AgentID = session
		}
		return ev
	}
	switch raw.Type {
	case "session.created":
		if d.ParentID != "" {
			t.parents[session] = d.ParentID
			root, _ := t.root(session)
			return []Event{{Hook: HookSubagentStart, SessionID: root, AgentID: session}}, false
		}
		if d.Title != "" && session == t.current {
			return []Event{{Hook: HookStatusLine, SessionID: session, SessionName: d.Title, ContextUsed: -1}}, false
		}
	case "session.renamed":
		if !child && d.Title != "" && session == t.current {
			return []Event{{Hook: HookStatusLine, SessionID: session, SessionName: d.Title, ContextUsed: -1}}, false
		}
	case "session.model.selected", "session.step.started":
		if !child && d.Model != nil && session == t.current && (d.Model.String() != snap.Model || d.Model.Variant != snap.Effort) {
			if d.Model.String() != snap.Model {
				snap.ContextUsed = -1
			}
			snap.Model, snap.Effort = d.Model.String(), d.Model.Variant
			return nil, true
		}
	case "session.inbox.enqueued":
		if d.Item != nil && d.Item.Type == "user" {
			t.prompts[d.InboxID] = d.Item.Payload.Text
		}
	case "session.inbox.cancelled":
		delete(t.prompts, d.InboxID)
	case "session.inbox.delivered":
		text, ok := t.prompts[d.InboxID]
		if !ok {
			return nil, false
		}
		delete(t.prompts, d.InboxID)
		if child {
			return nil, false
		}
		if session != t.current {
			t.current, snap.ThreadID, snap.TurnID = session, session, ""
			changed = true
		}
		t.told[session] = true
		ev := hook(HookUserPromptSubmit)
		ev.Prompt = text
		return []Event{ev}, changed
	case "session.execution.started":
		t.running[session] = true
		if child {
			return nil, false
		}
		if session == t.current {
			snap.TurnID, changed = "turn:"+session, true
		}
		t.reply[session] = ""
		if t.waitingPrompt(session) {
			return nil, changed
		}
		if session != t.current {
			return nil, changed
		}
		t.told[session] = true
		ev := hook(HookUserPromptSubmit)
		ev.Prompt = taskNoticePrefix
		return []Event{ev}, changed
	case "session.text.ended":
		if strings.TrimSpace(d.Text) != "" {
			t.reply[session] = d.Text
		}
	case "session.step.ended":
		if child || session != t.current || d.Tokens == nil || t.window == nil {
			return nil, false
		}
		window := t.window(snap.Model)
		if window <= 0 {
			return nil, false
		}
		used := d.Tokens.Input + d.Tokens.Cache.Read + d.Tokens.Cache.Write + d.Tokens.Output
		percent := min(100, max(0, used*100/window))
		if percent != snap.ContextUsed {
			snap.ContextUsed = percent
			return nil, true
		}
	case "session.tool.input.started":
		t.tools[d.ID] = opencodeCall{name: d.Name}
	case "session.tool.called":
		call := t.tools[d.ID]
		ev := hook(HookPreToolUse)
		t.describeTool(&ev, call.name, d.Input)
		call.event = ev
		t.tools[d.ID] = call
		return []Event{ev}, false
	case "session.tool.success", "session.tool.failed":
		call, ok := t.tools[d.ID]
		delete(t.tools, d.ID)
		if !ok {
			return nil, false
		}
		ev := call.event
		ev.Hook, ev.Failed = HookPostToolUse, raw.Type == "session.tool.failed"
		ev.ToolOutput = opencodeToolOutput(d.Content)
		if d.Error != nil && ev.ToolOutput == "" {
			ev.ToolOutput = d.Error.Message
		}
		return []Event{ev}, false
	case "permission.replied":
		if !t.asked[d.RequestID] {
			return nil, false
		}
		t.replied = append(t.replied, d.RequestID)
		delete(t.asked, d.RequestID)
		root, child := t.root(d.SessionID)
		ev := Event{Hook: HookPostToolUse, SessionID: root}
		if child {
			ev.AgentID = d.SessionID
		}
		return []Event{ev}, false
	case "form.created":
		if d.Form == nil {
			return nil, false
		}
		ev := hook(HookPreToolUse)
		ev.ToolName = "AskUserQuestion"
		for _, f := range d.Form.Fields {
			q := strings.TrimSpace(f.Description)
			if q == "" {
				q = strings.TrimSpace(f.Title)
			}
			if q == "" {
				q = d.Form.Title
			}
			ev.Questions = append(ev.Questions, q)
		}
		if len(ev.Questions) == 0 && d.Form.Title != "" {
			ev.Questions = []string{d.Form.Title}
		}
		return []Event{ev}, false
	case "form.replied", "form.cancelled":
		ev := hook(HookPostToolUse)
		ev.ToolName, ev.Failed = "AskUserQuestion", raw.Type == "form.cancelled"
		return []Event{ev}, false
	case "session.usage.updated":
		if child || session != t.current || d.Cost == nil {
			return nil, false
		}
		return []Event{{Hook: HookStatusLine, SessionID: session, Model: snap.Model, Effort: snap.Effort, ContextUsed: snap.ContextUsed, Cost: *d.Cost, CostKnown: true}}, false
	case "session.execution.succeeded", "session.execution.failed", "session.execution.interrupted":
		delete(t.running, session)
		delete(t.told, session)
		reply := t.reply[session]
		delete(t.reply, session)
		if child {
			return []Event{{Hook: HookSubagentStop, SessionID: root, AgentID: session}}, false
		}
		if session == t.current && snap.TurnID != "" {
			snap.TurnID, changed = "", true
		}
		if session != t.current {
			return nil, changed
		}
		if raw.Type == "session.execution.interrupted" {
			if d.Reason == "superseded" {
				return nil, changed
			}
			return []Event{hook(HookInterrupt)}, changed
		}
		ev := hook(HookStop)
		ev.Reply = reply
		ev.StopFailed = raw.Type == "session.execution.failed"
		if ev.StopFailed && d.Error != nil {
			ev.Reply = strings.TrimSpace(reply + "\n\n" + opencodeFailure(d.Error.Type, d.Error.Message))
		}
		return []Event{ev}, changed
	}
	return nil, changed
}

const taskNoticePrefix = "<task-notification>"

func (t *opencodeEvents) waitingPrompt(session string) bool {
	return len(t.prompts) > 0 && !t.told[session]
}

func (t *opencodeEvents) permission(p opencodePermission) []Event {
	if p.ID == "" || t.asked[p.ID] {
		return nil
	}
	t.asked[p.ID] = true
	root, child := t.root(p.SessionID)
	ev := Event{Hook: HookPermissionRequest, SessionID: root}
	if child {
		ev.AgentID = p.SessionID
	}
	input := map[string]any{}
	maps := []map[string]any{p.Metadata}
	var raw json.RawMessage
	if in, ok := p.Metadata["input"]; ok {
		raw, _ = json.Marshal(in)
	}
	if p.Source != nil {
		if call, ok := t.tools[p.Source.ID]; ok {
			ev = call.event
			ev.Hook = HookPermissionRequest
			t.asks = append(t.asks, opencodeAsk{id: p.ID, session: p.SessionID, event: ev, input: raw})
			return []Event{ev}
		}
	}
	for _, m := range maps {
		for k, v := range m {
			input[k] = v
		}
	}
	action := p.Action
	if len(p.Resources) > 0 {
		switch strings.ToLower(action) {
		case "bash", "shell":
			if _, ok := input["command"]; !ok {
				input["command"] = strings.Join(p.Resources, " && ")
			}
		case "webfetch":
			input["url"] = p.Resources[0]
		case "external_directory":
			action, input["path"] = "read", p.Resources[0]
		default:
			if _, ok := input["path"]; !ok {
				input["path"] = p.Resources[0]
			}
		}
	}
	t.describeTool(&ev, action, input)
	if ev.ToolDescription == "" && p.Message != "" {
		ev.ToolDescription = p.Message
	}
	t.asks = append(t.asks, opencodeAsk{id: p.ID, session: p.SessionID, event: ev, input: raw})
	return []Event{ev}
}

func (t *opencodeEvents) resynced(id string, running bool, pending []opencodePermission, snap *SessionSnapshot) []Event {
	var out []Event
	if t.running[id] && !running {
		out, _ = t.feed(opencodeRawEvent{Type: "session.execution.succeeded", Data: mustJSON(map[string]string{"sessionID": id})}, snap)
	}
	for _, p := range pending {
		out = append(out, t.permission(p)...)
	}
	return out
}

func mustJSON(v any) json.RawMessage {
	b, _ := json.Marshal(v)
	return b
}

func (t *opencodeEvents) describeTool(ev *Event, name string, input map[string]any) {
	str := func(keys ...string) string {
		for _, k := range keys {
			if v, ok := input[k].(string); ok && v != "" {
				return v
			}
		}
		return ""
	}
	ev.ToolName = OpencodeToolName(name, t.servers)
	ev.ToolPath = str("path", "filePath", "file_path")
	ev.ToolCommand = str("command", "cmd")
	ev.ToolDescription = str("description")
	switch ev.ToolName {
	case "apply_patch":
		if files := PatchFiles(str("patchText", "patch", "input")); len(files) > 0 {
			ev.ToolPath = files[0]
		}
	case "Grep", "Glob":
		if ev.ToolPath == "" {
			ev.ToolPath = str("pattern")
		}
	case "WebFetch":
		ev.ToolDescription = cmpOrString(ev.ToolDescription, str("url"))
	case "WebSearch":
		ev.ToolDescription = cmpOrString(ev.ToolDescription, str("query"))
	case "AskUserQuestion":
		if qs, ok := input["questions"].([]any); ok {
			for _, q := range qs {
				if m, ok := q.(map[string]any); ok {
					if text, ok := m["question"].(string); ok && text != "" {
						ev.Questions = append(ev.Questions, text)
					}
				}
			}
		}
	}
	if ev.ToolPath != "" && !filepath.IsAbs(ev.ToolPath) {
		ev.Cwd = ""
	}
}

func cmpOrString(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

const opencodeToolServer = "bento"

func OpencodeToolName(name string, servers []string) string {
	switch strings.ToLower(name) {
	case "bash", "shell":
		return "Bash"
	case "read":
		return "Read"
	case "write":
		return "Write"
	case "edit", "multiedit":
		return "Edit"
	case "patch", "apply_patch":
		return "apply_patch"
	case "glob", "list", "ls":
		return "Glob"
	case "grep", "search", "codesearch":
		return "Grep"
	case "webfetch":
		return "WebFetch"
	case "websearch":
		return "WebSearch"
	case "task", "subagent":
		return "Agent"
	case "todowrite":
		return "update_plan"
	case "question":
		return "AskUserQuestion"
	}
	for _, server := range servers {
		if tool, ok := strings.CutPrefix(name, server+"_"); ok && tool != "" {
			return "mcp__" + server + "__" + tool
		}
	}
	return name
}

func opencodeToolOutput(content json.RawMessage) string {
	var parts []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	if json.Unmarshal(content, &parts) != nil {
		return ""
	}
	var b strings.Builder
	for _, p := range parts {
		if p.Type == "text" && p.Text != "" {
			if b.Len() > 0 {
				b.WriteString("\n")
			}
			b.WriteString(p.Text)
		}
	}
	out := b.String()
	if len(out) > ToolOutputMax {
		out = out[len(out)-ToolOutputMax:]
	}
	return out
}

func opencodeFailure(kind, message string) string {
	message = strings.TrimSpace(message)
	if message == "" {
		message = kind
	}
	return fmt.Sprintf("OpenCode stopped: %s", message)
}
