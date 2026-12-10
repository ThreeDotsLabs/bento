package spacesettings

import (
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

func decode(text string) any {
	var v any
	if yaml.Unmarshal([]byte(text), &v) != nil {
		return nil
	}
	return v
}

func word(r Row, text string) string {
	if strings.TrimSpace(text) == "" {
		text = r.Default
	}
	if s, ok := decode(text).(string); ok {
		return s
	}
	switch v := decode(text).(type) {
	case bool:
		return strconv.FormatBool(v)
	case nil:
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
		w := word(r, t)
		return w == "true" || w == "yes" || w == "on"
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
	asks := func(t string) string {
		if strings.TrimSpace(t) == "" {
			return "asks"
		}
		return t
	}
	return ranked("off", "asks", "runs")(r, asks(old), asks(new))
}

func neutral(Row, string, string) Direction { return Neutral }

func script(_ Row, old, new string) Direction {
	if strings.TrimSpace(new) == "" {
		return Tighter
	}
	return Looser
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
			if off, _ := v["off"].(bool); off {
				return "off"
			}
			if s, ok := v["start"].(string); ok {
				return s
			}
			if v["path"] != nil || v["volume"] != nil {
				return "own"
			}
		}
		return "fresh"
	}
	a, b := strategy(old), strategy(new)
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
