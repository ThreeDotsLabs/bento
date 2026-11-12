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
	}
	return ""
}

type Choice struct {
	Value, Label string
}

type Row struct {
	Key      string
	Page     string
	Label    string
	Group    string
	Help     string
	Type     Type
	Choices  []Choice
	Min, Max float64
	Effect   Effect
	change   func(r Row, old, new string) Direction
	get      func(s *core.State, key string) string
	set      func(s *core.State, key, v string) (core.Command, error)
	each     func(s *core.State) map[string]string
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
}

func Refused(key string) (Unreachable, bool) {
	key = strings.TrimSpace(key)
	i := slices.IndexFunc(Unreached, func(u Unreachable) bool { return matches(u.Key, key) })
	if i < 0 {
		return Unreachable{}, false
	}
	return Unreached[i], true
}

var Unreached = []Unreachable{
	{Key: "concierge.*", Page: "Concierge", Why: "Settings › Concierge sets how the Concierge starts and what it may do: it never changes its own access, only you do there."},
	{Key: "beta.*", Page: "Beta", Why: "Settings › Beta turns features on and off: only you switch them there."},
	{Key: "permissions.everywhere.*", Page: "Permissions", Why: "Settings › Permissions › Every agent in every space is set by you there; a space's own permissions are proposed with propose_permission."},
	{Key: "accounts.*", Page: "Accounts", HandOnly: true, Why: "Settings › Accounts holds your sign-ins and keys: you add, test and pick them there, and their secrets never reach an agent."},
	{Key: "github.sign_in", Page: "GitHub", HandOnly: true, Why: "Settings › GitHub › Sign In to GitHub… is your own sign-in, made in your browser."},
	{Key: "mcp.*", Page: "MCP Sign-ins", HandOnly: true, Why: "Settings › MCP Sign-ins holds the servers' sign-ins and keys and the commands that get them: you sign in there."},
}
