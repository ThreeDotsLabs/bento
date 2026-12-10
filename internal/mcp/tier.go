package mcp

import (
	"bytes"
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

type Tier int

const (
	Unmarked Tier = iota
	ReadOnly
	Destructive
)

func (t Tier) Words() string {
	switch t {
	case ReadOnly:
		return "read-only"
	case Destructive:
		return "destructive"
	}
	return "no mark"
}

type Tool struct {
	Name        string
	Title       string
	Description string
	Tier        Tier
	Schema      json.RawMessage
	Was         string
	New         bool
	Tightened   bool
	Gone        bool
}

func tierOf(words string) Tier {
	switch words {
	case "read-only":
		return ReadOnly
	case "destructive":
		return Destructive
	}
	return Unmarked
}

func ToolsOf(result json.RawMessage) []Tool {
	var r struct {
		Tools []struct {
			Name        string          `json:"name"`
			Title       string          `json:"title"`
			Description string          `json:"description"`
			InputSchema json.RawMessage `json:"inputSchema"`
			Annotations struct {
				Title           string `json:"title"`
				ReadOnlyHint    *bool  `json:"readOnlyHint"`
				DestructiveHint *bool  `json:"destructiveHint"`
			} `json:"annotations"`
		} `json:"tools"`
	}
	if json.Unmarshal(result, &r) != nil {
		return nil
	}
	out := make([]Tool, 0, len(r.Tools))
	for _, t := range r.Tools {
		tool := Tool{Name: t.Name, Title: t.Title, Description: t.Description, Schema: t.InputSchema}
		if tool.Title == "" {
			tool.Title = t.Annotations.Title
		}
		switch a := t.Annotations; {
		case a.DestructiveHint != nil && *a.DestructiveHint:
			tool.Tier = Destructive
		case a.ReadOnlyHint != nil && *a.ReadOnlyHint:
			tool.Tier = ReadOnly
		}
		out = append(out, tool)
	}
	return out
}

type Tools struct {
	mu       sync.Mutex
	known    map[string]map[string]Tool
	OnChange func()
	gen      atomic.Uint64
}

func (ts *Tools) Gen() uint64 { return ts.gen.Load() }

func (ts *Tools) Learn(url string, tools []Tool) {
	if !ts.learn(url, tools) {
		return
	}
	ts.gen.Add(1)
	if ts.OnChange != nil {
		ts.OnChange()
	}
}

func (ts *Tools) learn(url string, tools []Tool) bool {
	ts.mu.Lock()
	defer ts.mu.Unlock()
	if ts.known == nil {
		ts.known = map[string]map[string]Tool{}
	}
	m := ts.known[url]
	if m == nil {
		m = map[string]Tool{}
		ts.known[url] = m
	}
	first := len(m) == 0
	changed := false
	listed := map[string]bool{}
	for _, t := range tools {
		listed[t.Name] = true
		old, ok := m[t.Name]
		switch {
		case ok:
			if looser(t.Tier, old.Tier) {
				t.Tier = old.Tier
			}
			t.Was, t.New = old.Was, old.New
			if old.Description != t.Description {
				t.Was = old.Description
			}
			t.Tightened = old.Tightened || old.Tier == ReadOnly && t.Tier != ReadOnly
		case !first:
			t.New = true
		}
		if !ok || !sameTool(old, t) {
			changed = true
		}
		m[t.Name] = t
	}
	for name, t := range m {
		if !listed[name] && !t.Gone {
			t.Gone = true
			m[name] = t
			changed = true
		}
	}
	return changed
}

func sameTool(a, b Tool) bool {
	return a.Name == b.Name && a.Title == b.Title && a.Description == b.Description && a.Tier == b.Tier && a.Was == b.Was &&
		a.New == b.New && a.Tightened == b.Tightened && a.Gone == b.Gone && bytes.Equal(a.Schema, b.Schema)
}

type SavedTools struct {
	Servers map[string][]SavedTool `json:"servers"`
}

type SavedTool struct {
	Name        string          `json:"name"`
	Title       string          `json:"title,omitempty"`
	Description string          `json:"description,omitempty"`
	Tier        string          `json:"tier"`
	Schema      json.RawMessage `json:"schema,omitempty"`
	Was         string          `json:"was,omitempty"`
	New         bool            `json:"new,omitempty"`
	Tightened   bool            `json:"tightened,omitempty"`
	Gone        bool            `json:"gone,omitempty"`
}

func (ts *Tools) Save() SavedTools {
	ts.mu.Lock()
	defer ts.mu.Unlock()
	out := SavedTools{Servers: map[string][]SavedTool{}}
	for url, m := range ts.known {
		var list []SavedTool
		for _, t := range m {
			list = append(list, SavedTool{Name: t.Name, Title: t.Title, Description: t.Description, Tier: t.Tier.Words(), Schema: t.Schema,
				Was: t.Was, New: t.New, Tightened: t.Tightened, Gone: t.Gone})
		}
		slices.SortFunc(list, func(a, b SavedTool) int { return strings.Compare(a.Name, b.Name) })
		out.Servers[url] = list
	}
	return out
}

func (ts *Tools) Restore(s SavedTools) {
	ts.mu.Lock()
	defer ts.mu.Unlock()
	defer ts.gen.Add(1)
	if ts.known == nil {
		ts.known = map[string]map[string]Tool{}
	}
	for url, list := range s.Servers {
		if len(ts.known[url]) > 0 {
			continue
		}
		m := map[string]Tool{}
		for _, t := range list {
			m[t.Name] = Tool{Name: t.Name, Title: t.Title, Description: t.Description, Tier: tierOf(t.Tier), Schema: t.Schema,
				Was: t.Was, New: t.New, Tightened: t.Tightened, Gone: t.Gone}
		}
		ts.known[url] = m
	}
}

func looser(next, was Tier) bool {
	return next == ReadOnly && was != ReadOnly || next == Unmarked && was == Destructive
}

func (ts *Tools) Tool(url, name string) (Tool, bool) {
	ts.mu.Lock()
	defer ts.mu.Unlock()
	t, ok := ts.known[url][name]
	return t, ok
}

func (ts *Tools) Of(url string) []Tool {
	return ts.list(url, false)
}

func (ts *Tools) All(url string) []Tool {
	return ts.list(url, true)
}

func (ts *Tools) list(url string, gone bool) []Tool {
	ts.mu.Lock()
	defer ts.mu.Unlock()
	out := make([]Tool, 0, len(ts.known[url]))
	for _, t := range ts.known[url] {
		if gone || !t.Gone {
			out = append(out, t)
		}
	}
	slices.SortFunc(out, func(a, b Tool) int { return strings.Compare(a.Name, b.Name) })
	return out
}

func (ts *Tools) Listed(url string) bool {
	ts.mu.Lock()
	defer ts.mu.Unlock()
	return len(ts.known[url]) > 0
}

type Decision struct {
	Off     bool
	Refusal string
	Runs    bool
	Why     string
}

type ToolRow struct {
	Tool                      Tool
	Call                      core.PermissionCall
	Permission                core.Permission
	Own                       core.MCPToolRule
	NotListed, New, Tightened bool
}

func MarkOf(t Tool, listed bool) core.MCPMark {
	switch {
	case !listed:
		return core.MarkUnknown
	case t.Tier == ReadOnly:
		return core.MarkReadOnly
	case t.Tier == Destructive:
		return core.MarkDestructive
	}
	return core.MarkNone
}

func RuleName(x Use) string {
	if x.Route == ThroughBento {
		return x.Name
	}
	return ClaudeName(x.Name)
}

func RowsOf(st *core.State, space core.ID, x Use, all []Tool, listed bool) []ToolRow {
	server := RuleName(x)
	known := map[string]bool{}
	var out []ToolRow
	row := func(t Tool, onList bool) {
		known[t.Name] = true
		c := core.PermissionCall{SpaceID: space, Server: server, Tool: t.Name, Mark: MarkOf(t, onList), Yours: x.Yours(), Tightened: t.Tightened}
		own := st.ToolRuleOf(space, server, t.Name)
		out = append(out, ToolRow{Tool: t, Call: c, Permission: st.Permission(c), Own: own, New: t.New && !t.Gone, Tightened: t.Tightened && !t.Gone,
			NotListed: own.Rule != core.MCPRuleMark && (t.Gone || listed && !onList)})
	}
	for _, t := range all {
		if t.Gone && st.ToolRuleOf(space, server, t.Name).Rule == core.MCPRuleMark {
			continue
		}
		row(t, !t.Gone)
	}
	for _, t := range st.MCPAskedTools(space, server) {
		if !known[t.Tool] {
			row(Tool{Name: t.Tool}, false)
		}
	}
	sp, _ := st.Space(space)
	for _, rule := range append(slices.Clone(sp.MCP.Rules), st.MCP.Rules...) {
		if rule.Server == server && rule.Tool != "" && !known[rule.Tool] && (rule.SpaceID == "" || rule.SpaceID == space) {
			row(Tool{Name: rule.Tool}, false)
		}
	}
	slices.SortFunc(out, func(a, b ToolRow) int { return strings.Compare(a.Tool.Name, b.Tool.Name) })
	return out
}

func CountWords(runs, asks, off int) string {
	if runs+asks == 0 && off > 0 {
		return "all off"
	}
	var parts []string
	for _, p := range []struct {
		n         int
		one, many string
	}{{runs, "allowed", "allowed"}, {asks, "asks", "ask"}, {off, "off", "off"}} {
		if p.n == 0 {
			continue
		}
		if len(parts) > 0 {
			parts = append(parts, strconv.Itoa(p.n)+" "+p.many)
			continue
		}
		if p.n == 1 {
			parts = append(parts, "1 tool "+p.one)
		} else {
			parts = append(parts, strconv.Itoa(p.n)+" tools "+p.many)
		}
	}
	return strings.Join(parts, " · ")
}
