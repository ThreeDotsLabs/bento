package mcp

import (
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

type Route string

const (
	ThroughBento    Route = "bento"
	AsTheAgentHasIt Route = "agent"
	Beside          Route = "beside"
	Off             Route = "off"
	NotHere         Route = "not-here"
	TurnedOff       Route = "turned-off"
)

type HoldBy string

const (
	HeldByNone  HoldBy = ""
	HeldByProxy HoldBy = "proxy"
	HeldByAsk   HoldBy = "ask"
)

type Use struct {
	Server
	Route Route
	Hold  HoldBy
	Why   string
}

type SpacePlan struct {
	Uses                      []Use
	Codex, Managed, Sandboxed bool
	Read                      time.Time
}

type Facts struct {
	Sandboxed bool
	OwnConfig bool
	Managed   bool
	Settings  core.MCPSettings
	Consented func(Server) bool
	Holds     func(Server) bool
	Off       func(Server) bool
	Secret    func(name string) bool
}

func (f Facts) namesSecret(s Server) bool {
	if f.Secret == nil || !s.Remote() || s.Source != FromProject {
		return false
	}
	texts := []string{s.URL}
	for _, v := range s.Headers {
		texts = append(texts, v)
	}
	for _, t := range texts {
		for _, m := range variable.FindAllStringSubmatch(t, -1) {
			if f.Secret(m[1]) {
				return true
			}
		}
	}
	return false
}

func (s Server) Yours() bool {
	return s.Source == FromUser || s.Source == FromLocal || s.Source == FromSandbox
}

func (f Facts) holds(s Server) bool {
	if f.Holds != nil {
		return f.Holds(s)
	}
	return f.Settings.HoldsWrites(s.Name, s.Yours())
}

const (
	WhyNoSandbox    = "no sandbox: MCP goes direct, not held"
	WhySecret       = "no sandbox: through bento, which holds the space's secret it sends"
	WhyOwnApp       = "no sandbox: through bento, which signs in with your own app and renews it"
	WhyManaged      = "your organisation manages MCP on this Mac"
	WhyWaiting      = "new in .mcp.json: waiting for you"
	WhyAgentsChoice = "mcp: says the agent logs in itself"
	WhyNotHere      = "not in this sandbox: its config leaves your own servers out"
	WhyTurnedOff    = "off in this space: the user turned every tool of it off"
	WhyReplaced     = "bento's own github takes its name in bento's agents: the same GitHub, read-only, its writes on cards"
)

func Plan(servers []Server, f Facts) []Use {
	var out []Use
	ours := map[string]bool{}
	for _, s := range servers {
		if s.Source == FromBento {
			ours[s.Name] = true
		}
	}
	seen := map[string]bool{}
	for _, src := range []Source{FromLocal, FromProject, FromUser, FromSandbox, FromBento} {
		for _, s := range servers {
			if s.Source != src || seen[s.Name] {
				continue
			}
			if ours[s.Name] && src != FromBento {
				out = append(out, Use{Server: s, Route: NotHere, Why: WhyReplaced})
				continue
			}
			seen[s.Name] = true
			out = append(out, plan(s, f))
		}
	}
	return out
}

func plan(s Server, f Facts) Use {
	u := Use{Server: s, Route: AsTheAgentHasIt}
	mine := s.Yours()
	holds := f.holds(s)
	if f.Off != nil && f.Off(s) && f.Sandboxed && !f.Managed {
		u.Route, u.Why = TurnedOff, WhyTurnedOff
		return u
	}
	ask := func() {
		if holds {
			u.Hold = HeldByAsk
		}
	}
	switch {
	case s.Source == FromBento && f.Managed:
		u.Route, u.Why = NotHere, WhyManaged
		return u
	case s.Source == FromBento:
		u.Route, u.Hold = ThroughBento, HeldByProxy
		return u
	case !f.Sandboxed && !f.Managed && f.namesSecret(s):
		if f.Consented == nil || !f.Consented(s) {
			u.Route, u.Why = Off, WhyWaiting
			return u
		}
		u.Route, u.Why = ThroughBento, WhySecret
		return u
	case !f.Sandboxed && !f.Managed && s.SignsInWithOwnApp() && f.Settings.ThroughFor(s.Name) != core.ThroughAgent:
		u.Route, u.Why = ThroughBento, WhyOwnApp
		return u
	case !f.Sandboxed:
		if !s.Remote() {
			u.Route = Beside
		}
		u.Why = WhyNoSandbox
		return u
	case f.Managed:
		u.Why = WhyManaged
		ask()
		return u
	case mine && !f.OwnConfig && (!s.Remote() || f.Settings.ThroughFor(s.Name) == core.ThroughAgent):
		u.Route, u.Why = NotHere, WhyNotHere
		return u
	case !s.Remote():
		u.Route = Beside
		ask()
		return u
	case f.Settings.ThroughFor(s.Name) == core.ThroughAgent:
		u.Why = WhyAgentsChoice
		ask()
		return u
	case s.Source == FromProject && (f.Consented == nil || !f.Consented(s)):
		u.Route, u.Why = Off, WhyWaiting
		return u
	}
	u.Route = ThroughBento
	if holds {
		u.Hold = HeldByProxy
	}
	return u
}

func Swapped(uses []Use) map[string]bool {
	out := map[string]bool{}
	for _, u := range uses {
		if (u.Route == ThroughBento || u.Route == Off || u.Route == TurnedOff || u.Why == WhyReplaced) && u.Source != FromBento {
			out[u.Name] = true
		}
	}
	return out
}

func AskRules(uses []Use, connectors []string, holds func(name string) bool) []string {
	var out []string
	add := func(name string) {
		rule := "mcp__" + ClaudeName(name)
		if !slices.Contains(out, rule) {
			out = append(out, rule)
		}
	}
	for _, u := range uses {
		if u.Hold == HeldByAsk {
			add(u.Name)
		}
	}
	for _, c := range connectors {
		if holds == nil || holds(c) {
			add(c)
		}
	}
	return out
}

func DenyRules(uses []Use, connectors []string, off func(name string) bool, offTools func(name string) []string) []string {
	var out []string
	add := func(name string) {
		if off != nil && off(name) {
			if rule := "mcp__" + ClaudeName(name); !slices.Contains(out, rule) {
				out = append(out, rule)
			}
			return
		}
		if offTools == nil {
			return
		}
		for _, t := range offTools(name) {
			if rule := "mcp__" + ClaudeName(name) + "__" + t; !slices.Contains(out, rule) {
				out = append(out, rule)
			}
		}
	}
	for _, u := range uses {
		switch u.Route {
		case ThroughBento, NotHere, Off, TurnedOff:
			continue
		}
		add(u.Name)
	}
	for _, c := range connectors {
		add(c)
	}
	return out
}

func ClaudeName(name string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '_', r == '-':
			return r
		}
		return '_'
	}, name)
}

func Connectors(claudeJSON []byte) []string {
	var cfg struct {
		Connected []string `json:"claudeAiMcpEverConnected"`
	}
	if json.Unmarshal(claudeJSON, &cfg) != nil {
		return nil
	}
	var out []string
	for _, c := range cfg.Connected {
		if strings.HasPrefix(c, "claude.ai ") {
			out = append(out, ClaudeName(c))
		}
	}
	return out
}

func Summary(uses []Use) string {
	count := map[Route]int{}
	for _, u := range uses {
		count[u.Route]++
	}
	var parts []string
	for _, r := range []struct {
		route Route
		words string
	}{{ThroughBento, "through bento"}, {AsTheAgentHasIt, "direct"}, {Beside, "beside the agent"}, {NotHere, "not in this sandbox"}, {Off, "waiting for you"}, {TurnedOff, "turned off"}} {
		if n := count[r.route]; n > 0 {
			parts = append(parts, strconv.Itoa(n)+" "+r.words)
		}
	}
	if len(parts) == 0 {
		return "none"
	}
	return strings.Join(parts, " · ")
}

type ServerFacts struct {
	Committed bool
	Commit    string
	Author    string
	At        time.Time
	Allowed   bool
	Tools     []Tool
	ToolsErr  string
	Listed    bool
	Read      time.Time
}

func PlainClaudeAllowed(claudeJSON []byte, dirs []string, name string) bool {
	var cfg struct {
		Projects map[string]struct {
			Enabled  []string `json:"enabledMcpjsonServers"`
			Disabled []string `json:"disabledMcpjsonServers"`
			All      bool     `json:"enableAllProjectMcpServers"`
		} `json:"projects"`
	}
	if json.Unmarshal(claudeJSON, &cfg) != nil {
		return false
	}
	for _, d := range dirs {
		p, ok := cfg.Projects[d]
		if !ok || slices.Contains(p.Disabled, name) {
			continue
		}
		if p.All || slices.Contains(p.Enabled, name) {
			return true
		}
	}
	return false
}

type Answers struct {
	Enabled, Disabled []string
}

func RepoAnswers(uses []Use, decided func(Server) (decided, use bool)) Answers {
	var out Answers
	swapped := Swapped(uses)
	for _, u := range uses {
		if u.Source != FromProject {
			continue
		}
		if swapped[u.Name] {
			out.Disabled = append(out.Disabled, u.Name)
			continue
		}
		ok, use := decided(u.Server)
		switch {
		case ok && use:
			out.Enabled = append(out.Enabled, u.Name)
		case ok:
			out.Disabled = append(out.Disabled, u.Name)
		}
	}
	slices.Sort(out.Enabled)
	slices.Sort(out.Disabled)
	return out
}

func ClaudeAnswered(settingsLocal []byte, servers []Server) (use, never []Server) {
	var local struct {
		Enabled  []string `json:"enabledMcpjsonServers"`
		Disabled []string `json:"disabledMcpjsonServers"`
		All      bool     `json:"enableAllProjectMcpServers"`
	}
	if json.Unmarshal(settingsLocal, &local) != nil {
		return nil, nil
	}
	for _, s := range servers {
		switch {
		case s.Source != FromProject:
		case slices.Contains(local.Disabled, s.Name):
			never = append(never, s)
		case local.All || slices.Contains(local.Enabled, s.Name):
			use = append(use, s)
		}
	}
	return use, never
}
