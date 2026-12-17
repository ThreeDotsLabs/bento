package spacesettings

import (
	"maps"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/spacefile"
)

func Allowed(sp core.Space, st core.SandboxSettings, key, value string) error {
	_, err := AllowedHow(sp, st, key, value)
	return err
}

type AllowedBy string

const (
	AllowedByClass  AllowedBy = "class"
	AllowedByOwn    AllowedBy = "own"
	AllowedByRecord AllowedBy = "record"
	AllowedByTrust  AllowedBy = "trusted"
	AllowedInUse    AllowedBy = "in-use"
	AllowedByBento  AllowedBy = "bento"
)

func AllowedHow(sp core.Space, st core.SandboxSettings, key, value string) (AllowedBy, error) {
	if ClassOf(key) == NeverAsks || sp.Path == "" {
		return AllowedByClass, nil
	}
	if own, ok := sp.Own[key]; ok && matches(key, value, own) {
		return AllowedByOwn, nil
	}
	applied, inUse := sp.Team.Applied[key]
	if inUse && matches(key, value, applied) {
		j := judgeOf(sp, st)
		if j.Trusted {
			return AllowedByTrust, nil
		}
		if j.InUse(key, applied) {
			return AllowedByRecord, nil
		}
		if j.KeepsInUse && slices.ContainsFunc(sp.Team.Asking(), func(c core.TeamChange) bool { return c.Key == key && same(c.InUse, applied) }) {
			return AllowedInUse, nil
		}
	}
	if bentosNetwork(sp, st, key, value) {
		return AllowedByBento, nil
	}
	waits := slices.ContainsFunc(sp.Team.Waiting, func(c core.TeamChange) bool { return c.Key == key })
	return "", &core.NotAllowedError{Space: sp.Name, Key: key, Label: label(key), Value: value, Waits: waits}
}

func bentosNetwork(sp core.Space, st core.SandboxSettings, key, value string) bool {
	if key != "sandbox.network" {
		return false
	}
	_, team := sp.Team.Applied[key]
	_, own := sp.Own[key]
	fb := SandboxValues(sandbox.WithNetwork(core.Sandbox{Type: sp.Sandbox.Type}, st.UsualNetwork))[key]
	return !team && !own && fb != "" && spacefile.SameValue(value, fb)
}

func Check(sp core.Space, st core.SandboxSettings) core.ValueCheck {
	return func(key, value string) error { return Allowed(sp, st, key, value) }
}

func AllowedSandbox(sp core.Space, st core.SandboxSettings, sb core.Sandbox) error {
	vals := SandboxValues(sb)
	for _, k := range orderKeys(slices.Collect(maps.Keys(vals))) {
		if err := Allowed(sp, st, k, vals[k]); err != nil {
			return err
		}
	}
	return nil
}

func AllowedSecret(sp core.Space, st core.SandboxSettings, sec core.Secret) error {
	key := spacefile.JoinPath("sandbox", "secrets", sec.Name)
	return Allowed(sp, st, key, SandboxValues(core.Sandbox{Secrets: []core.Secret{sec}})[key])
}

func SandboxValues(sb core.Sandbox) map[string]string {
	return OwnValues(spacefile.SandboxText(sb))
}

func OwnValues(mine []byte) map[string]string {
	if mine == nil {
		return nil
	}
	out := fileValues(mine, InFiles)
	doc := spacefile.ParseDoc(mine)
	for _, k := range RowlessKeys {
		for key, at := range doc.Lookup(k.Key) {
			out[key] = valueText(at.Text)
		}
	}
	return out
}

func judgeOf(sp core.Space, st core.SandboxSettings) Judge {
	repo := sp.Repo()
	rec := st.Record(repo)
	return Judge{Record: rec, Trusted: st.RepoTrusted(repo), KeepsInUse: KeepsInUse(rec), Script: func(kind core.ScriptKind, text string) bool {
		_, ok := st.Allows(repo, kind, text)
		return ok
	}}
}

func label(key string) string {
	if n := Name(key); n != key {
		return n
	}
	return ""
}

func matches(key, used, allowed string) bool {
	if strings.TrimSpace(used) == "" || allowed == "" {
		return false
	}
	if spacefile.SameValue(used, allowed) {
		return true
	}
	if whole(key) {
		c := canon(key, allowed)
		return c != "" && (spacefile.SameValue(used, c) || canon(key, used) == c)
	}
	if key == "review.patterns" {
		cmds := patternCommands(allowed)
		return slices.Contains(cmds, strings.TrimSpace(used)) || slices.Contains(cmds, strings.TrimSpace(plain(used)))
	}
	return hasString(allowed, used) || hasString(allowed, plain(used))
}

func patternCommands(text string) []string {
	var out []string
	list, _ := decode(text).([]any)
	for _, p := range list {
		if m, ok := p.(map[string]any); ok {
			if c, ok := m["command"].(string); ok && strings.TrimSpace(c) != "" {
				out = append(out, strings.TrimSpace(c))
			}
		}
	}
	return out
}

func whole(key string) bool {
	return strings.HasPrefix(key, "accounts.") || SandboxKey(key)
}

func SandboxKey(key string) bool {
	for _, p := range []string{"sandbox.", "tools.", "tool-updates.", "frozen."} {
		if strings.HasPrefix(key, p) {
			return true
		}
	}
	return key == "packages" || key == "frozen-packages"
}

func canon(key, text string) string {
	if name, ok := strings.CutPrefix(key, "accounts."); ok {
		a, err := spacefile.ParseAccount(name, text)
		if err != nil {
			return ""
		}
		return spacefile.FlowText(spacefile.AccountNode(a))
	}
	b, err := spacefile.TextOf(map[string]string{key: text})
	if err != nil {
		return ""
	}
	c, err := spacefile.Parse(spacefile.Project.Rel(), b)
	if err != nil {
		return ""
	}
	return SandboxValues(c.Sandbox)[key]
}

func plain(text string) string {
	var n yaml.Node
	if yaml.Unmarshal([]byte(text), &n) == nil && len(n.Content) == 1 && n.Content[0].Kind == yaml.ScalarNode {
		return n.Content[0].Value
	}
	return text
}

func hasString(text, s string) bool {
	s = strings.TrimSpace(s)
	if s == "" {
		return false
	}
	var n yaml.Node
	if yaml.Unmarshal([]byte(text), &n) != nil {
		return strings.TrimSpace(text) == s
	}
	var walk func(n *yaml.Node) bool
	walk = func(n *yaml.Node) bool {
		switch n.Kind {
		case yaml.ScalarNode:
			return strings.TrimSpace(n.Value) == s
		case yaml.MappingNode:
			for i := 1; i < len(n.Content); i += 2 {
				if walk(n.Content[i]) {
					return true
				}
			}
		default:
			for _, c := range n.Content {
				if walk(c) {
					return true
				}
			}
		}
		return false
	}
	return walk(&n)
}
