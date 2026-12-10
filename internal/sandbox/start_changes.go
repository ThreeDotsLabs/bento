package sandbox

import (
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

var NotStartInputs = map[string]string{
	"Preset":      "a name for the values, not a value: the values are compared",
	"Services":    "a service that answers is kept by a start: restarting an agent doesn't restart it",
	"ToolUpdates": "how a tool takes newer releases, not which version a start gives: the lock says that",
}

var startParts = func() []presetPart {
	var out []presetPart
	add := func(p presetPart) { out = append(out, p) }
	{
		eq, cp := field(func(s *core.Sandbox) *[]string { return &s.Folders })
		add(presetPart{opt: OptCaches, label: "Folders built inside", keys: []string{"sandbox.built-inside"}, equal: eq, copy: cp,
			words: func(sb core.Sandbox) string { return listWords(sb.Folders) },
			means: func(t core.SandboxType, _ core.Sandbox) bool { return t.Containers() }})
	}
	{
		eq, cp := field(func(s *core.Sandbox) *core.SandboxImage { return &s.Image })
		add(presetPart{opt: OptImage, label: "Image", keys: []string{"sandbox.image.dockerfile", "sandbox.image.context", "sandbox.image.tag", "sandbox.image.user", "sandbox.image.own-claude", "sandbox.image.args.*"}, equal: eq, copy: cp,
			words: func(sb core.Sandbox) string { return PartValue(sb, OptImage) },
			means: func(t core.SandboxType, _ core.Sandbox) bool { return t.Containers() }})
	}
	{
		eq, cp := field(func(s *core.Sandbox) *string { return &s.Agent })
		add(presetPart{opt: OptAgent, label: "Command inside", keys: []string{"sandbox.agent"}, equal: eq, copy: cp,
			words: func(sb core.Sandbox) string {
				if sb.Agent == "" {
					return "The Command"
				}
				return sb.Agent
			},
			means: func(t core.SandboxType, _ core.Sandbox) bool { return t != core.SandboxNone }})
	}
	{
		eq, cp := field(func(s *core.Sandbox) *[]core.EnvVar { return &s.Env })
		add(presetPart{opt: OptSetup, label: "Variables", keys: []string{"sandbox.env.*"}, equal: eq, copy: cp,
			words: func(sb core.Sandbox) string {
				var a []string
				for _, e := range sb.Env {
					a = append(a, e.Name)
				}
				return listWords(a)
			},
			means: func(t core.SandboxType, _ core.Sandbox) bool { return t != core.SandboxNone }})
	}
	{
		eq, cp := field(func(s *core.Sandbox) *[]string { return &s.Setup })
		add(presetPart{opt: OptSetup, label: "Setup", keys: []string{"sandbox.setup"}, equal: eq, copy: cp,
			words: func(sb core.Sandbox) string {
				switch n := len(sb.Setup); n {
				case 0:
					return "None"
				case 1:
					return "1 command"
				default:
					return strconv.Itoa(n) + " commands"
				}
			},
			means: func(t core.SandboxType, _ core.Sandbox) bool { return t != core.SandboxNone }})
	}
	{
		eq, cp := field(func(s *core.Sandbox) *map[string]string { return &s.Toolchains })
		add(presetPart{opt: OptImage, label: "Tools", keys: []string{"tools.*"}, equal: eq, copy: cp,
			words:   func(sb core.Sandbox) string { return ToolchainWords(sb.Toolchains) },
			means:   func(t core.SandboxType, _ core.Sandbox) bool { return t != core.SandboxNone },
			atStart: func(a, b core.Sandbox) bool { return maps.Equal(a.Toolchains, b.Toolchains) }})
	}
	{
		eq, cp := field(func(s *core.Sandbox) *map[string]core.FrozenTool { return &s.Frozen })
		add(presetPart{opt: OptImage, label: "Tools' files", keys: []string{"frozen.*"}, equal: eq, copy: cp,
			words: func(sb core.Sandbox) string {
				switch n := len(sb.Frozen); n {
				case 0:
					return "none frozen"
				case 1:
					return "1 tool frozen"
				default:
					return strconv.Itoa(n) + " tools frozen"
				}
			},
			means:   func(t core.SandboxType, _ core.Sandbox) bool { return t != core.SandboxNone },
			atStart: eq})
	}
	{
		eq, cp := field(func(s *core.Sandbox) **core.FrozenPackages { return &s.FrozenPackages })
		add(presetPart{opt: OptImage, label: "Packages' files", keys: []string{"frozen-packages"}, equal: eq, copy: cp,
			words: func(sb core.Sandbox) string {
				if sb.FrozenPackages == nil {
					return "none frozen"
				}
				return "frozen at " + sb.FrozenPackages.Snapshot
			},
			means:   func(t core.SandboxType, _ core.Sandbox) bool { return t.Containers() },
			atStart: eq})
	}
	{
		eq, cp := field(func(s *core.Sandbox) *[]string { return &s.Packages })
		add(presetPart{opt: OptImage, label: "Packages", keys: []string{"packages"}, equal: eq, copy: cp,
			words:   func(sb core.Sandbox) string { return listWords(sb.Packages) },
			means:   func(t core.SandboxType, _ core.Sandbox) bool { return t.Containers() },
			atStart: func(a, b core.Sandbox) bool { return slices.Equal(a.Packages, b.Packages) }})
	}
	{
		eq, cp := field(func(s *core.Sandbox) **core.FrozenPackages { return &s.FrozenPackages })
		add(presetPart{opt: OptImage, label: "Packages' files", keys: []string{"frozen-packages"}, equal: eq, copy: cp,
			words: func(sb core.Sandbox) string {
				if sb.FrozenPackages == nil {
					return "from today's archive"
				}
				return "frozen at " + sb.FrozenPackages.Snapshot
			},
			means:   func(t core.SandboxType, _ core.Sandbox) bool { return t.Containers() },
			atStart: eq})
	}
	{
		eq, cp := field(func(s *core.Sandbox) *core.OtherSpaces { return &s.OtherSpaces })
		add(presetPart{opt: OptTools, label: "Your other spaces' files", keys: []string{"sandbox.other-spaces.*"}, equal: eq, copy: cp,
			words:   OtherFilesWords,
			means:   func(t core.SandboxType, _ core.Sandbox) bool { return t.Containers() },
			atStart: func(a, b core.Sandbox) bool { return OtherFilesWords(a) == OtherFilesWords(b) }})
	}
	return out
}()

func OtherFilesWords(sb core.Sandbox) string {
	o := sb.OtherSpaces
	var read, not []string
	for _, f := range o.Folders() {
		if o.Spaces[f].Read {
			read = append(read, f)
		} else {
			not = append(not, f)
		}
	}
	if o.Every.Read {
		if len(not) == 0 {
			return "Every other space's"
		}
		return "Every other space's but " + strings.Join(not, ", ")
	}
	if len(read) == 0 {
		return "None"
	}
	return strings.Join(read, ", ")
}

func ToolchainWords(m map[string]string) string {
	if len(m) == 0 {
		return "None"
	}
	names := slices.Sorted(maps.Keys(m))
	parts := make([]string, len(names))
	for i, n := range names {
		parts[i] = n + " " + m[n]
	}
	return strings.Join(parts, ", ")
}

func StartChanges(had, now core.Sandbox) []Change {
	if had.Type != now.Type {
		return []Change{{Opt: OptType, Label: "Runs in", Keys: []string{"sandbox.runs-in"}, Before: had.Type.Name(), After: now.Type.Name()}}
	}
	if !now.On() {
		return nil
	}
	var out []Change
	for _, parts := range [][]presetPart{presetParts, startParts} {
		for _, p := range parts {
			equal := p.equal
			if p.atStart != nil {
				equal = p.atStart
			}
			if equal(had, now) || !p.meansIn(now.Type, now) {
				continue
			}
			c := Change{Opt: p.opt, Label: p.label, Keys: p.keys, Before: p.words(had), After: p.words(now)}
			if items, ok := startItems[p.label]; ok {
				c.Items = items(had, now)
			}
			out = append(out, c)
		}
	}
	return out
}
