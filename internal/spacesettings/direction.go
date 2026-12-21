package spacesettings

import (
	"cmp"
	"path/filepath"
	"reflect"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/spacefile"
)

func decode(text string) any {
	v, _ := spacefile.ValueOf(text)
	return v
}

func readable(text string) bool {
	_, ok := spacefile.ValueOf(text)
	return ok
}

func word(r Row, text string) string {
	if strings.TrimSpace(text) == "" {
		text = r.Default
	}
	if s, ok := decode(text).(string); ok {
		return s
	}
	if decode(text) == nil {
		return ""
	}
	return strings.TrimSpace(text)
}

func ranked(words ...string) func(Row, string, string) Direction {
	return func(r Row, old, new string) Direction {
		a, b := slices.Index(words, word(r, old)), slices.Index(words, word(r, new))
		switch {
		case a < 0 || b < 0 || b > a:
			return Looser
		case b < a:
			return Tighter
		}
		return Neutral
	}
}

func reachOf(text string) core.Reach {
	if strings.TrimSpace(text) == "" {
		return core.Reach{}
	}
	var words []string
	switch v := decode(text).(type) {
	case []any:
		for _, x := range v {
			s, _ := x.(string)
			words = append(words, s)
		}
	case string:
		words = []string{v}
	}
	r, ok := core.ReachOf(words)
	if !ok {
		return core.Reach{Know: true, See: true, Read: true}
	}
	return r
}

func reachChange(_ Row, old, new string) Direction {
	a, b := reachOf(old), reachOf(new)
	switch {
	case b.Looser(a):
		return Looser
	case a.Looser(b):
		return Tighter
	}
	return Neutral
}

func onLooser(r Row, old, new string) Direction {
	on := func(t string) bool {
		on, ok := spacefile.BoolWord(word(r, t))
		return on || !ok
	}
	switch a, b := on(old), on(new); {
	case b && !a:
		return Looser
	case a && !b:
		return Tighter
	}
	return Neutral
}

func rule(r Row, old, new string) Direction {
	word := func(t string) string {
		if strings.TrimSpace(t) == "" {
			return ""
		}
		s, _ := decode(t).(string)
		if rl, ok := core.ParseMCPRule(s); ok {
			return string(rl)
		}
		return string(core.MCPRuleAsks)
	}
	a, b := word(old), word(new)
	if strings.HasPrefix(r.Key, "mcp.servers.") {
		switch {
		case a == b:
			return Neutral
		case a == "" && b == string(core.MCPRuleOff), b == "" && a == string(core.MCPRuleRuns):
			return Tighter
		case a == "" || b == "":
			return Looser
		}
	} else {
		def := string(core.MCPRuleAsks)
		if r.Key == "mcp."+string(core.GroupReadOnly) {
			def = string(core.MCPRuleRuns)
		}
		a, b = cmp.Or(a, def), cmp.Or(b, def)
	}
	return ranked("off", "asks", "runs")(r, a, b)
}

func neutral(Row, string, string) Direction { return Neutral }

func script(r Row, old, new string) Direction { return valued(r, old, new) }

func valued(_ Row, _, new string) Direction {
	if strings.TrimSpace(new) == "" {
		return Tighter
	}
	return Looser
}

var plainAgents = []string{"claude", "codex", "opencode"}

func plainAgent(text string) bool {
	s := text
	if v, ok := decode(text).(string); ok {
		s = v
	}
	s = strings.TrimSpace(s)
	return s == "" || slices.Contains(plainAgents, s)
}

func agentCommand(_ Row, old, new string) Direction {
	switch {
	case !plainAgent(new):
		return Looser
	case !plainAgent(old):
		return Tighter
	}
	return Neutral
}

func mountOf(text string) (at string, readOnly bool) {
	switch v := decode(text).(type) {
	case string:
		at = v
	case map[string]any:
		at, _ = v["at"].(string)
		switch ro := v["read-only"].(type) {
		case bool:
			readOnly = ro
		case string:
			readOnly = slices.Contains([]string{"true", "yes", "on"}, strings.ToLower(ro))
		}
	}
	return at, readOnly
}

func folder(_ Row, old, new string) Direction {
	if strings.TrimSpace(new) == "" {
		return Tighter
	}
	if strings.TrimSpace(old) == "" {
		return Looser
	}
	a, aro := mountOf(old)
	b, bro := mountOf(new)
	switch {
	case a == b && aro == bro:
		return Neutral
	case a == b && bro:
		return Tighter
	}
	return Looser
}

func patterns(_ Row, old, new string) Direction {
	was := patternCommands(old)
	for _, c := range patternCommands(new) {
		if !slices.Contains(was, c) {
			return Looser
		}
	}
	return Neutral
}

func grows(_ Row, old, new string) Direction {
	a, b := entries(decode(old)), entries(decode(new))
	for k, v := range b {
		if w, ok := a[k]; !ok || !reflect.DeepEqual(v, w) {
			return Looser
		}
	}
	if len(a) > len(b) {
		return Tighter
	}
	return Neutral
}

func entries(v any) map[string]any {
	out := map[string]any{}
	switch v := v.(type) {
	case nil:
	case map[string]any:
		for k, x := range v {
			out[k] = x
		}
	case []any:
		for _, x := range v {
			b, _ := yaml.Marshal(x)
			out[string(b)] = x
		}
	default:
		b, _ := yaml.Marshal(v)
		out[string(b)] = v
	}
	return out
}

var cacheWords = []string{"off", "fresh", "gomac", "copy", "shared", "mac"}

func cache(r Row, old, new string) Direction {
	strategy := func(t string) string {
		switch v := decode(t).(type) {
		case string:
			return v
		case map[string]any:
			if _, ok := v["path"]; ok {
				return "own"
			}
			if _, ok := v["volume"]; ok {
				return "own"
			}
			if _, ok := v["env"]; ok {
				return "own"
			}
			if off, ok := spacefile.BoolOf(v["off"]); off || !ok {
				if !ok {
					return "own"
				}
				return "off"
			}
			if s, ok := v["start"].(string); ok {
				return s
			}
		}
		return "fresh"
	}
	a, b := strategy(old), strategy(new)
	if strings.TrimSpace(old) == "" && b != "off" {
		return Looser
	}
	for _, s := range []*string{&a, &b} {
		if *s == "mac-read" {
			*s = "gomac"
		}
	}
	if a == "own" || b == "own" {
		return grows(r, old, new)
	}
	return ranked(cacheWords...)(r, a, b)
}

func agentKind(command string) string {
	if v, ok := decode(command).(string); ok {
		command = v
	}
	if strings.TrimSpace(command) == "" {
		command = "claude"
	}
	kind := ""
	for _, f := range strings.Fields(command) {
		switch filepath.Base(f) {
		case "claude", "codex":
			kind = filepath.Base(f)
		}
	}
	if kind == "" {
		return filepath.Base(strings.Fields(command)[0])
	}
	return kind
}

func toolUpdatesChange(r Row, old, new string) Direction {
	rank := func(t string) int {
		switch word(r, t) {
		case core.ToolUpdatesAfterWait:
			return 1
		case core.ToolUpdatesAtOnce:
			return 2
		}
		return 0
	}
	switch a, b := rank(old), rank(new); {
	case b > a:
		return Looser
	case b < a:
		return Tighter
	}
	return Neutral
}

func networkChange(r Row, old, new string) Direction {
	parts := func(text string) (core.NetParts, bool) {
		if strings.TrimSpace(text) == "" {
			text = r.Default
		}
		m, ok := spacefile.NetworkOf(text)
		if !ok {
			return core.NetParts{}, false
		}
		return m.Parts()
	}
	a, okA := parts(old)
	b, okB := parts(new)
	switch {
	case !okA || !okB:
		return Looser
	case b.Looser(a):
		return Looser
	case a.Looser(b):
		return Tighter
	}
	return Neutral
}
