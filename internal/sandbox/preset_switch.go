package sandbox

import (
	"fmt"
	"math"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

type Preset struct {
	Type    core.SandboxType
	What    string
	Blocks  []string
	Sandbox core.Sandbox
}

var Presets = []Preset{
	{Type: core.SandboxNone, What: "Agents run directly on your system and can access everything.",
		Sandbox: core.Sandbox{}},
	{Type: core.SandboxMac, What: "Built into macOS. Writes only in the worktree.",
		Blocks:  []string{"Docker inside", "sudo", "your keys"},
		Sandbox: core.Sandbox{Type: core.SandboxMac, Preset: PresetBalanced, Network: core.NetOpen}},
	{Type: core.SandboxDocker, What: "A Linux container. Agents can access only what bento mounts there.",
		Blocks:  []string{"your Mac's ports", "Docker inside", "sudo", "your keys", "macOS builds", "8 GB"},
		Sandbox: core.Sandbox{Type: core.SandboxDocker, Preset: PresetBalanced, Network: core.NetNoLocal}},
	{Type: core.SandboxVM, What: "A Linux VM per space, with its own Docker.",
		Blocks:  []string{"your Mac's ports", "your keys", "macOS builds"},
		Sandbox: core.Sandbox{Type: core.SandboxVM, Preset: PresetBalanced, Network: core.NetNoLocal}},
}

func (p Preset) Name() string { return p.Type.Name() }

func PresetOf(t core.SandboxType) Preset {
	for _, p := range Presets {
		if p.Type == t {
			return p
		}
	}
	return Presets[0]
}

func NetworkModeOffered(t core.SandboxType, m core.NetworkMode) bool { return canDo(t, m) }

type Change struct {
	Opt           Option
	Label         string
	Keys          []string
	Before, After string
	Why           string
	Items         []ChangeItem
}

type presetPart struct {
	opt     Option
	label   string
	keys    []string
	words   func(sb core.Sandbox) string
	equal   func(a, b core.Sandbox) bool
	copy    func(to *core.Sandbox, from core.Sandbox)
	means   func(t core.SandboxType, sb core.Sandbox) bool
	atStart func(a, b core.Sandbox) bool
}

func field[T any](get func(*core.Sandbox) *T) (func(a, b core.Sandbox) bool, func(to *core.Sandbox, from core.Sandbox)) {
	equal := func(a, b core.Sandbox) bool { return reflect.DeepEqual(*get(&a), *get(&b)) }
	cp := func(to *core.Sandbox, from core.Sandbox) { *get(to) = *get(&from) }
	return equal, cp
}

var presetParts = func() []presetPart {
	var out []presetPart
	add := func(p presetPart) { out = append(out, p) }
	{
		eq, cp := field(func(s *core.Sandbox) *core.NetworkMode { return &s.Network })
		add(presetPart{opt: OptNetwork, label: "Network", keys: []string{"sandbox.network"}, equal: eq, copy: cp,
			words: func(sb core.Sandbox) string { return NetworkShort(sb.Network) },
			means: func(t core.SandboxType, sb core.Sandbox) bool { return canDo(t, sb.Network) }})
	}
	{
		eq, cp := field(func(s *core.Sandbox) *[]core.NetException { return &s.Except })
		add(presetPart{opt: OptNetwork, label: "Addresses let through", keys: []string{"sandbox.except"}, equal: eq, copy: cp,
			words: func(sb core.Sandbox) string {
				var a []string
				for _, e := range sb.Except {
					a = append(a, e.Address)
				}
				return listWords(a)
			},
			means: func(t core.SandboxType, _ core.Sandbox) bool { return t.Containers() }})
	}
	{
		eq, cp := field(func(s *core.Sandbox) *[]core.SandboxPort { return &s.Ports })
		add(presetPart{opt: OptPorts, label: "Ports", keys: []string{"sandbox.ports"}, equal: eq, copy: cp,
			words: func(sb core.Sandbox) string {
				var a []string
				for _, p := range sb.Ports {
					a = append(a, strconv.Itoa(p.Port))
				}
				return listWords(a)
			},
			means: func(t core.SandboxType, _ core.Sandbox) bool { return t != core.SandboxNone }})
	}
	{
		eq, cp := field(func(s *core.Sandbox) *core.GitLevel { return &s.Git })
		add(presetPart{opt: OptGit, label: "Git", keys: []string{"sandbox.git"}, equal: eq, copy: cp,
			words: func(sb core.Sandbox) string { return GitName(sb.Git) }})
	}
	{
		eq, cp := field(func(s *core.Sandbox) *core.MainCheckoutMode { return &s.MainCheckout })
		add(presetPart{opt: OptGit, label: "Main checkout", keys: []string{"sandbox.main-checkout"}, equal: eq, copy: cp,
			words: func(sb core.Sandbox) string {
				if sb.MainCheckout == core.MainCheckoutAllowed {
					return "Allowed"
				}
				return "Asks"
			},
			means: func(t core.SandboxType, sb core.Sandbox) bool { return t.Containers() && sb.Git == core.GitCommit }})
	}
	{
		eq, cp := field(func(s *core.Sandbox) *core.WorktreesMode { return &s.Worktrees })
		add(presetPart{opt: OptWorktrees, label: "Other worktrees", keys: []string{"sandbox.worktrees"}, equal: eq, copy: cp,
			words: func(sb core.Sandbox) string {
				switch sb.Worktrees {
				case core.WorktreesRead:
					return "Readable"
				case core.WorktreesWrite:
					return "Readable and writable"
				}
				return "Hidden"
			}})
	}
	{
		eq, cp := field(func(s *core.Sandbox) *core.DockerAccess { return &s.Docker })
		add(presetPart{opt: OptDocker, label: "Docker inside", keys: []string{"sandbox.docker"}, equal: eq, copy: cp,
			words: func(sb core.Sandbox) string {
				if sb.Docker == core.DockerSocket {
					return "Your Docker's socket"
				}
				return "None"
			}})
	}
	{
		eq, cp := field(func(s *core.Sandbox) *bool { return &s.AllowSudo })
		add(presetPart{opt: OptSudo, label: "Root (sudo)", keys: []string{"sandbox.allow-sudo"}, equal: eq, copy: cp,
			words: func(sb core.Sandbox) string { return onOff(sb.AllowSudo) }})
	}
	{
		eq, cp := field(func(s *core.Sandbox) *core.HomeMode { return &s.Home })
		add(presetPart{opt: OptHome, label: "Home config", keys: []string{"sandbox.home"}, equal: eq, copy: cp,
			words: func(sb core.Sandbox) string {
				switch sb.Home {
				case core.HomeShared:
					return "Copy of ~/.claude"
				case core.HomeNone:
					return "Nothing of ~/.claude"
				}
				return "~/.claude, live and read-only"
			}})
	}
	{
		eq, cp := field(func(s *core.Sandbox) *core.SkillsMode { return &s.Skills })
		add(presetPart{opt: OptSkills, label: "Skills from your home folder", keys: []string{"sandbox.skills"}, equal: eq, copy: cp,
			words: func(sb core.Sandbox) string {
				switch sb.Skills {
				case core.SkillsOff:
					return "Off"
				case core.SkillsWrite:
					return "Readable and writable"
				}
				return "Read-only"
			}})
	}
	{
		eq, cp := field(func(s *core.Sandbox) *core.ToolsScope { return &s.Tools })
		add(presetPart{opt: OptTools, label: "Agents use bento's MCP", keys: []string{"sandbox.tools"}, equal: eq, copy: cp,
			words: func(sb core.Sandbox) string {
				switch sb.Tools {
				case core.ToolsAll:
					return "On, and every other space known and seen"
				case core.ToolsOff:
					return "Off"
				}
				return "On"
			}})
	}
	add(presetPart{opt: OptLimits, label: "Memory", keys: []string{"sandbox.limits.memory-mb", "sandbox.limits.memory-percent"},
		equal: func(a, b core.Sandbox) bool {
			return a.Limits.MemoryMB == b.Limits.MemoryMB && a.Limits.MemoryPct == b.Limits.MemoryPct
		},
		copy: func(to *core.Sandbox, from core.Sandbox) {
			to.Limits.MemoryMB, to.Limits.MemoryPct = from.Limits.MemoryMB, from.Limits.MemoryPct
		},
		words: func(sb core.Sandbox) string { return MemoryWords(sb.Limits) }})
	add(presetPart{opt: OptLimits, label: "CPUs", keys: []string{"sandbox.limits.cpus", "sandbox.limits.cpus-percent"},
		equal: func(a, b core.Sandbox) bool {
			return a.Limits.CPUs == b.Limits.CPUs && a.Limits.CPUsPct == b.Limits.CPUsPct
		},
		copy: func(to *core.Sandbox, from core.Sandbox) {
			to.Limits.CPUs, to.Limits.CPUsPct = from.Limits.CPUs, from.Limits.CPUsPct
		},
		words: func(sb core.Sandbox) string { return CPUsWords(sb.Limits) }})
	{
		eq, cp := field(func(s *core.Sandbox) *core.SandboxVMSettings { return &s.VM })
		add(presetPart{opt: OptLimits, label: "The Private VM's size", keys: []string{"sandbox.vm.cpus", "sandbox.vm.memory-gb", "sandbox.vm.disk-gb", "sandbox.vm.stop-after-min"}, equal: eq, copy: cp,
			words: func(sb core.Sandbox) string { return vmWords(sb.VM) },
			atStart: func(a, b core.Sandbox) bool {
				x, y := a.VM, b.VM
				x.StopAfterMin, y.StopAfterMin = 0, 0
				return x == y
			},
			means: func(t core.SandboxType, _ core.Sandbox) bool { return t == core.SandboxVM }})
	}
	{
		eq, cp := field(func(s *core.Sandbox) *[]string { return &s.Extras })
		add(presetPart{opt: OptGPU, label: "GPU and extras", keys: []string{"sandbox.extras"}, equal: eq, copy: cp,
			words: func(sb core.Sandbox) string { return listWords(sb.Extras) },
			means: func(t core.SandboxType, sb core.Sandbox) bool {
				if t == core.SandboxNone {
					return false
				}
				return t == core.SandboxMac || !slices.ContainsFunc(sb.Extras, func(x string) bool { return x != core.ExtraGPU })
			}})
	}
	{
		eq, cp := field(func(s *core.Sandbox) *[]core.Secret { return &s.Secrets })
		add(presetPart{opt: OptSecrets, label: "Secrets", keys: []string{"sandbox.secrets.*"}, equal: eq, copy: cp,
			words: func(sb core.Sandbox) string {
				var a []string
				for _, s := range sb.Secrets {
					a = append(a, s.Name)
				}
				return listWords(a)
			},
			means: func(t core.SandboxType, _ core.Sandbox) bool { return t != core.SandboxNone }})
	}
	{
		eq, cp := field(func(s *core.Sandbox) *[]core.SandboxMount { return &s.Mounts })
		add(presetPart{opt: OptSetup, label: "Extra folders", keys: []string{"sandbox.folders.*"}, equal: eq, copy: cp,
			words: func(sb core.Sandbox) string {
				var a []string
				for _, m := range sb.Mounts {
					a = append(a, m.Source)
				}
				return listWords(a)
			}})
	}
	{
		eq, cp := field(func(s *core.Sandbox) *[]core.CacheChoice { return &s.Caches })
		add(presetPart{opt: OptCaches, label: "Caches", keys: []string{"sandbox.caches.*"}, equal: eq, copy: cp,
			words: func(sb core.Sandbox) string {
				if len(sb.Caches) == 0 {
					return "Per space"
				}
				var a []string
				for _, c := range sb.Caches {
					a = append(a, c.Name)
				}
				return "Set for " + strings.Join(a, ", ")
			}})
	}
	return out
}()

func (p presetPart) meansIn(t core.SandboxType, sb core.Sandbox) bool {
	if t == core.SandboxNone {
		return false
	}
	if p.means != nil {
		return p.means(t, sb)
	}
	return Availability(t, p.opt).Avail == Works
}

func PresetChanges(sb core.Sandbox) []Change {
	if !sb.On() {
		return nil
	}
	preset := PresetOf(sb.Type).Sandbox
	var out []Change
	for _, p := range presetParts {
		if p.equal(sb, preset) || !p.meansIn(sb.Type, sb) {
			continue
		}
		out = append(out, Change{Opt: p.opt, Label: p.label, Keys: p.keys, Before: p.words(preset), After: p.words(sb)})
	}
	return out
}

type Switch struct {
	From, To         core.SandboxType
	Carried, Dropped []Change
}

func SwitchPreset(sb core.Sandbox, to core.SandboxType) (core.Sandbox, Switch) {
	sw := Switch{From: sb.Type, To: to}
	if sb.Type == to {
		return sb, sw
	}
	next := PresetOf(to).Sandbox
	if to == core.SandboxNone {
		sw.Dropped = PresetChanges(sb)
		for i := range sw.Dropped {
			sw.Dropped[i].Why = "no sandbox holds it"
		}
		next.OtherSpaces = sb.OtherSpaces
		return next, sw
	}
	keepOwn(&next, sb)
	if !sb.On() {
		return next, sw
	}
	from := PresetOf(sb.Type).Sandbox
	for _, p := range presetParts {
		if p.equal(sb, from) || !p.meansIn(sb.Type, sb) {
			continue
		}
		c := Change{Opt: p.opt, Label: p.label, Keys: p.keys, Before: p.words(from), After: p.words(sb)}
		if !p.meansIn(to, sb) {
			c.Why = dropWhy(p, to)
			sw.Dropped = append(sw.Dropped, c)
			continue
		}
		p.copy(&next, sb)
		sw.Carried = append(sw.Carried, c)
	}
	return next, sw
}

func keepOwn(to *core.Sandbox, from core.Sandbox) {
	to.Image, to.Agent, to.Env = from.Image, from.Agent, from.Env
	to.Setup, to.Services, to.Folders = from.Setup, from.Services, from.Folders
	to.Toolchains, to.Packages = from.Toolchains, from.Packages
	to.OtherSpaces = from.OtherSpaces
}

func dropWhy(p presetPart, to core.SandboxType) string {
	if p.opt == OptNetwork && p.label == "Network" {
		return PresetOf(to).Name() + " doesn't offer it"
	}
	if p.label == "The Private VM's size" {
		return "only the Private VM has one"
	}
	if c := Availability(to, p.opt); c.Avail != Works {
		return c.Text
	}
	return PresetOf(to).Name() + " has no use for it"
}

func NetworkShort(m core.NetworkMode) string {
	switch m {
	case core.NetListed:
		return "HTTPS and listed ports"
	case core.NetNoLocal:
		return "Internet"
	case core.NetOpen:
		return "Internet and your Mac's ports"
	case core.NetHost:
		return "Host"
	case core.NetUnset:
		return "Not chosen"
	}
	return string(m)
}

func GitName(g core.GitLevel) string {
	switch g {
	case core.GitHidden:
		return "Hidden"
	case core.GitCommit:
		return "Commit"
	}
	return "Read-only"
}

func MemoryWords(l core.SandboxLimits) string {
	switch {
	case l.MemoryPct > 0:
		return fmt.Sprintf("%d%% of the engine's", l.MemoryPct)
	case l.MemoryMB > 0:
		return GBWords(l.MemoryMB)
	}
	return "8 GB"
}

func CPUsWords(l core.SandboxLimits) string {
	switch {
	case l.CPUsPct > 0:
		return fmt.Sprintf("%d%% of the engine's", l.CPUsPct)
	case l.CPUs > 0:
		n := strconv.FormatFloat(l.CPUs, 'f', -1, 64)
		if l.CPUs == 1 {
			return "1 CPU"
		}
		return n + " CPUs"
	}
	return "Every CPU"
}

func GBWords(mb int) string {
	gb := float64(mb) / 1024
	if gb == math.Trunc(gb) {
		return fmt.Sprintf("%d GB", int(gb))
	}
	return fmt.Sprintf("%.1f GB", gb)
}

func vmWords(v core.SandboxVMSettings) string {
	var a []string
	if v.MemoryGB > 0 {
		a = append(a, fmt.Sprintf("%d GB", v.MemoryGB))
	}
	switch {
	case v.CPUs == core.VMCPUsMax:
		a = append(a, "every CPU")
	case v.CPUs > 0:
		a = append(a, fmt.Sprintf("%d CPUs", v.CPUs))
	}
	if v.DiskGB > 0 {
		a = append(a, fmt.Sprintf("%d GB of disk", v.DiskGB))
	}
	if v.StopAfterMin > 0 {
		a = append(a, fmt.Sprintf("stops after %d min", v.StopAfterMin))
	}
	if len(a) == 0 {
		return "bento's"
	}
	return strings.Join(a, ", ")
}

func listWords(a []string) string {
	if len(a) == 0 {
		return "None"
	}
	return strings.Join(a, ", ")
}

func onOff(b bool) string {
	if b {
		return "On"
	}
	return "Off"
}
