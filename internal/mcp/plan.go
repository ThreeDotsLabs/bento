package mcp

import (
	"encoding/json"
	"net"
	"net/url"
	"path"
	"path/filepath"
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
	Route   Route
	Hold    HoldBy
	Why     string
	Carried bool
}

type SpacePlan struct {
	Uses                      []Use
	Codex, Managed, Sandboxed bool
	Read                      time.Time
}

type Facts struct {
	Sandboxed    bool
	OwnConfig    bool
	Managed      bool
	MacLocalhost bool
	Settings     core.MCPSettings
	Consented    func(Server) bool
	Holds        func(Server) bool
	Off          func(Server) bool
	Secret       func(name string) bool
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
	WhyNoSandbox         = "no sandbox: MCP goes direct, not held"
	WhySecret            = "no sandbox: through bento, which holds the space's secret it sends"
	WhyOwnApp            = "no sandbox: through bento, which signs in with your own app and renews it"
	WhyManaged           = "your organisation manages MCP on this Mac"
	WhyWaiting           = "new in .mcp.json: waiting for you"
	WhyAgentsChoice      = "mcp: says the agent logs in itself"
	WhyOnItsOwn          = "each agent on its own: This Mac's MCP servers switch"
	WhyMacLocalhost      = "on this Mac's localhost, which a container reaches only through bento"
	WhyNotHere           = "not in this sandbox: its config leaves your own servers out"
	WhyTurnedOff         = "off in this space: the user turned every tool of it off"
	WhyReplaced          = "bento's own github takes its name in bento's agents: the same GitHub, read-only, its writes on cards"
	WhyBadKey            = "a name in its definition has a control character: bento never uses it"
	WhyTwoHeaders        = "two of its headers have one name in different letter case: bento never uses it"
	WhyBadHeader         = "a header's name or value can't be sent as written: bento never uses it"
	WhyKeyTwoWays        = "a key in its definition is written twice or in another letter case: bento never uses it"
	WhyUnknownField      = "it has a field bento can't show: bento never uses it"
	WhyAddressAndCommand = "it names both an address and a command: bento never uses it"
	WhyUnread            = "bento can't read its definition as Claude Code does: bento never uses it"
	WhyWebSocket         = "it talks over a WebSocket, which bento can't stand in front of: bento never uses it"
	WhyFileUnread        = "bento can't read .mcp.json as Claude Code does: this start has bento's servers only"
	WhyStrict            = "left out of this start: the repository's .mcp.json can't be read as Claude Code reads it, so the start has bento's servers only"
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
	if slices.ContainsFunc(servers, func(s Server) bool { return s.Source == FromProject && s.Malformed() == WhyFileUnread }) {
		for i, u := range out {
			if u.Yours() && !u.Carried && (u.Route == AsTheAgentHasIt || u.Route == Beside) {
				out[i].Route, out[i].Why, out[i].Hold = NotHere, WhyStrict, HeldByNone
			}
		}
	}
	return out
}

func Refused(why string) bool {
	switch why {
	case WhyBadKey, WhyTwoHeaders, WhyBadHeader, WhyKeyTwoWays, WhyUnknownField, WhyAddressAndCommand, WhyUnread, WhyWebSocket, WhyFileUnread:
		return true
	}
	return strings.HasPrefix(why, "it has a field bento can't show (") && strings.HasSuffix(why, "): bento never uses it")
}

func plan(s Server, f Facts) Use {
	u := Use{Server: s, Route: AsTheAgentHasIt}
	if why := s.Malformed(); why != "" && (s.Source == FromProject || s.Source == FromSandbox) {
		u.Route, u.Why = Off, why
		if f := s.MalformedField(); why == WhyUnknownField && headerName(f) && len(f) <= 40 {
			u.Why = strings.Replace(why, "can't show", "can't show ("+f+")", 1)
		}
		return u
	}
	if s.Source == FromProject && (f.Consented == nil || !f.Consented(s)) {
		u.Route, u.Why = Off, waitingWhy(s)
		return u
	}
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
			u.Route, u.Why = Off, waitingWhy(s)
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
	case s.Remote() && f.Settings.ThroughFor(s.Name) == core.ThroughAgent && f.Settings.MacSays(s.Name) && f.namesSecret(s):
		if f.Consented == nil || !f.Consented(s) {
			u.Route, u.Why = Off, waitingWhy(s)
			return u
		}
	case s.Remote() && f.Settings.ThroughFor(s.Name) == core.ThroughAgent && f.Settings.MacSays(s.Name) && !f.MacLocalhost && onMacLocalhost(s.URL):
		if s.Source == FromProject && (f.Consented == nil || !f.Consented(s)) {
			u.Route, u.Why = Off, waitingWhy(s)
			return u
		}
		u.Route, u.Why = ThroughBento, WhyMacLocalhost
		if holds {
			u.Hold = HeldByProxy
		}
		return u
	case mine && !f.OwnConfig && s.Remote() && f.Settings.ThroughFor(s.Name) == core.ThroughAgent:
		u.Why, u.Carried = whyAgent(f.Settings, s.Name), true
		ask()
		return u
	case mine && !f.OwnConfig && !s.Remote():
		u.Route, u.Why = NotHere, WhyNotHere
		return u
	case !s.Remote():
		u.Route = Beside
		ask()
		return u
	case f.Settings.ThroughFor(s.Name) == core.ThroughAgent:
		u.Why = whyAgent(f.Settings, s.Name)
		ask()
		return u
	case s.Source == FromProject && (f.Consented == nil || !f.Consented(s)):
		u.Route, u.Why = Off, waitingWhy(s)
		return u
	}
	u.Route = ThroughBento
	if holds {
		u.Hold = HeldByProxy
	}
	return u
}

func OnLocalhost(raw string) bool { return onMacLocalhost(raw) }

func onMacLocalhost(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	h := u.Hostname()
	if h == "localhost" {
		return true
	}
	ip := net.ParseIP(h)
	return ip != nil && ip.IsLoopback()
}

func whyAgent(m core.MCPSettings, server string) string {
	if m.MacSays(server) {
		return WhyOnItsOwn
	}
	return WhyAgentsChoice
}

func Direct(uses []Use) []Server {
	var out []Server
	for _, u := range uses {
		if u.Carried && u.Route == AsTheAgentHasIt {
			out = append(out, u.Server)
		}
	}
	return out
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
	Disabled       []string
	Servers        map[string]json.RawMessage
	Plugins        []string
	NoRepoSettings bool
	Strict         bool
}

func RepoAnswers(uses []Use, decided func(Server) (decided, use bool)) Answers {
	var out Answers
	swapped := Swapped(uses)
	for _, u := range uses {
		if u.Source != FromProject {
			continue
		}
		if u.Malformed() == WhyFileUnread {
			out.Strict = true
		}
		if u.Name == FileRow && u.Malformed() == WhyFileUnread {
			continue
		}
		out.Disabled = append(out.Disabled, u.Name)
		ok, use := decided(u.Server)
		if ok && use && !swapped[u.Name] && u.Malformed() == "" && (u.Route == AsTheAgentHasIt || u.Route == Beside) && len(u.Definition()) > 0 {
			if out.Servers == nil {
				out.Servers = map[string]json.RawMessage{}
			}
			out.Servers[u.Name] = u.Definition()
		}
	}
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

func waitingWhy(s Server) string {
	if base := path.Base(filepath.ToSlash(s.File)); s.File != "" && base != FileRow {
		return "new in " + base + ": waiting for you"
	}
	return WhyWaiting
}
