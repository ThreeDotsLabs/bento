package appsettings

import (
	"slices"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/spacesettings"
)

type Direction = spacesettings.Direction

type Type int

const (
	NoType Type = iota
	Switch
	OneOf
	Number
	Text
	File
	Shortcut
)

type Effect int

const (
	NoEffect Effect = iota
	AtOnce
	NewShells
	NewAgents
	NewSpaces
	NextStart
	NewTabs
)

func (e Effect) Line() string {
	switch e {
	case AtOnce:
		return "At once"
	case NewShells:
		return "Shells opened after the change"
	case NewAgents:
		return "New agents get it; running ones keep theirs until a restart"
	case NewSpaces:
		return "New spaces only: a space keeps its own"
	case NextStart:
		return "At bento's next start"
	case NewTabs:
		return "Agents and terminals started after the change get it; running ones keep theirs until a restart"
	}
	return ""
}

type Reach int

const (
	NoReach Reach = iota
	ForYou
	EverySpace
)

var everySpace = []string{
	"review.rules.", "review.signals.", "review.channels",
	"worktrees.fetch_main", "worktrees.merge_prompt", "worktrees.rebase_prompt",
	"sandboxing.",
	"remote_environments.never_send_keys.",
	"code_hosts.kind.",
	"github.viewed_sync",
	"usage.budget", "usage.rules.", "usage.while",
	"analytics.ask_not_to_track",
	"mcp.through", "mcp.keep_with_bento",
}

func reachOf(key string) Reach {
	for _, k := range everySpace {
		if key == k || strings.HasSuffix(k, ".") && strings.HasPrefix(key, k) || strings.HasPrefix(key, k+".") {
			return EverySpace
		}
	}
	return ForYou
}

type Choice struct {
	Value, Label string
}

type Row struct {
	Key        string
	Page       string
	Was        string
	Label      string
	Group      string
	Help       string
	AgentHelp  string
	Type       Type
	Choices    []Choice
	Min, Max   float64
	Effect     Effect
	Reach      Reach
	AlwaysAsks bool
	CardLine   string
	cardLine   func(v string) string
	change     func(r Row, old, new string) Direction
	get        func(s *core.State, key string) string
	set        func(s *core.State, key, v string) (core.Command, error)
	each       func(s *core.State) map[string]string
	words      func(v string) (string, bool)
	choices    func(s *core.State, key string) []Choice
}

func (r Row) HelpForAgent() string {
	switch {
	case r.Help != "" && r.AgentHelp != "":
		return r.Help + " " + r.AgentHelp
	case r.AgentHelp != "":
		return r.AgentHelp
	default:
		return r.Help
	}
}

func (r Row) CardLineOf(v string) string {
	if r.cardLine != nil {
		return r.cardLine(v)
	}
	return r.CardLine
}

func (r Row) ChoicesOn(s *core.State, key string) []Choice {
	if r.choices != nil {
		return r.choices(s, key)
	}
	return r.Choices
}

func (r Row) ValuesOn(s *core.State, key string) []string {
	if r.choices == nil {
		return r.Values()
	}
	var out []string
	for _, c := range r.choices(s, key) {
		out = append(out, c.Value)
	}
	return out
}

func (r Row) Values() []string {
	switch r.Type {
	case Switch:
		return []string{"true", "false"}
	case OneOf:
		out := make([]string, len(r.Choices))
		for i, c := range r.Choices {
			out[i] = c.Value
		}
		return out
	}
	return nil
}

func (r Row) ValueLabel(v string) string {
	for _, c := range r.Choices {
		if c.Value == v {
			return c.Label
		}
	}
	if r.words != nil {
		if w, ok := r.words(v); ok {
			return w
		}
	}
	if r.Type == Switch {
		if b, err := parseBool(v); err == nil {
			if b {
				return "On"
			}
			return "Off"
		}
	}
	return v
}

func (r Row) Direction(old, new string) Direction {
	if strings.TrimSpace(old) == strings.TrimSpace(new) {
		return spacesettings.Neutral
	}
	return r.change(r, strings.TrimSpace(old), strings.TrimSpace(new))
}

func (r Row) Get(s *core.State, key string) string { return r.get(s, key) }

func (r Row) Set(s *core.State, key, v string) (core.Command, error) {
	return r.set(s, key, strings.TrimSpace(v))
}

func Find(key string) (Row, bool) {
	key = strings.TrimSpace(key)
	for _, r := range Rows {
		if r.Key == key {
			return r, true
		}
	}
	for _, r := range Rows {
		if matches(r.Key, key) {
			return r, true
		}
	}
	return Row{}, false
}

func matches(pattern, key string) bool {
	prefix, ok := strings.CutSuffix(pattern, "*")
	if !ok {
		return pattern == key
	}
	return strings.HasPrefix(key, prefix) && len(key) > len(prefix)
}

func name(pattern, key string) string {
	prefix, _ := strings.CutSuffix(pattern, "*")
	return strings.TrimPrefix(key, prefix)
}

type Unreachable struct {
	Key      string
	Page     string
	HandOnly bool
	Why      string
	Read     bool
}

func Refused(key string) (Unreachable, bool) {
	key = strings.TrimSpace(key)
	if _, row := Find(key); row {
		return Unreachable{}, false
	}
	i := slices.IndexFunc(Unreached, func(u Unreachable) bool { return matches(u.Key, key) })
	if i < 0 {
		return Unreachable{}, false
	}
	return Unreached[i], true
}

var Unreached = []Unreachable{
	{Key: "concierge.*", Page: "Concierge", Why: "Settings › Concierge, but for its Suggestions row (concierge.suggestions), sets how the Concierge starts and what it may do, and its rows under " + core.AgentsGroupLabel + " (" + core.AgentTabsCanLabel + ": Nothing, Read or Read and ask; " + core.TerminalsLabel + ") what agents in tabs may do: neither changes its own access, only you do there. Its values are read: get_settings lists them, changeable false.", Read: true},
	{Key: "permissions.everywhere.*", Page: "Permissions", Why: "Settings › Permissions › Every agent in every space is set by you there, but a rule on a server's tools that only read, proposed with propose_permission where everywhere; a space's own permissions are proposed with propose_permission. Its rules are read: get_settings lists them under everywhere_rules, changeable false.", Read: true},
	{Key: "accounts.*", Page: "Accounts", HandOnly: true, Why: "Settings › Accounts holds your sign-ins and keys: you sign an account in, paste, replace or test its key there, and no agent holds a credential. What an account is and where its key comes from (a script, a variable, a file) is a row, mac_account.<name>, and which account new agents start with is default_account.<agent> (get_settings)."},
	{Key: "github.sign_in", Page: "GitHub", HandOnly: true, Why: "Settings › GitHub › Sign In to GitHub… is your own sign-in, made in your browser. Whether bento is signed in is read: get_settings lists it under sign_ins, never as whom.", Read: true},
	{Key: "gitlab.*", Page: "GitLab", HandOnly: true, Why: "Settings › GitLab holds your GitLab sign-ins: you sign in there with a code or a token, which no agent ever sees. Only the sign-ins: what a self-hosted server is (GitLab or not) is a row, code_hosts.kind.<host> (get_settings). Whether bento is signed in to each is read: get_settings lists it under sign_ins.", Read: true},
	{Key: "mcp.*", Page: "MCP Sign-ins", HandOnly: true, Why: "Settings › MCP Sign-ins holds the servers' sign-ins and keys and the commands that get them: you sign in there. Its MCP servers switch is a row, mcp.through, with mcp.keep_with_bento (get_settings)."},
}
