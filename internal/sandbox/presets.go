package sandbox

import (
	"encoding/json"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/oswords"
)

const (
	PresetBalanced = "balanced"
	PresetCustom   = "custom"
)

func Balanced(t core.SandboxType) core.Sandbox {
	return core.Sandbox{Type: t, Preset: PresetBalanced}
}

type Loosening struct {
	Line       string
	Short      string
	Opt        Option
	Grant      core.GrantKind
	Value      string
	NotAllowed error
}

func Loosenings(sb core.Sandbox, image string) []Loosening {
	if !sb.On() {
		return nil
	}
	var out []Loosening
	if EditsAllowed(sb) {
		out = append(out, Loosening{Line: "Edits and commands: agents don't ask before them in this sandbox", Short: "Edits and commands without asking", Opt: OptEdits})
	}
	switch {
	case sb.Docker == core.DockerSocket && sb.Type == core.SandboxVM:
		out = append(out, Loosening{Line: "VM's Docker: sees everything in the VM, bypassing git and .bento rules", Short: "VM's Docker", Opt: OptDocker, Grant: core.GrantSocket, Value: "vm"})
	case sb.Docker == core.DockerSocket:
		out = append(out, Loosening{Line: "Docker socket: any folder on your Mac", Short: "Docker socket", Opt: OptDocker, Grant: core.GrantSocket, Value: "socket"})
	}
	if sb.Type == core.SandboxDocker && sb.AllowSudo {
		out = append(out, Loosening{Line: "Sudo: root inside the container, never your Mac or other containers", Short: "Sudo", Opt: OptSudo})
	}
	if sb.Network == core.NetHost && sb.Type == core.SandboxVM {
		out = append(out, Loosening{Line: "Host network: the VM's own network, its ports on your Mac's localhost", Short: "Host network", Opt: OptNetwork, Grant: core.GrantHostNetwork, Value: "host"})
	} else if sb.Network == core.NetHost && sb.Type == core.SandboxDocker {
		out = append(out, Loosening{Line: "Host network: your Mac's localhost and your network", Short: "Host network", Opt: OptNetwork, Grant: core.GrantHostNetwork, Value: "host"})
	}
	if sb.Git == core.GitCommit {
		out = append(out, Loosening{Line: "Git: can commit", Short: "Git can commit", Opt: OptGit})
	}
	switch sb.Worktrees {
	case core.WorktreesRead:
		out = append(out, Loosening{Line: "Other worktrees: readable", Short: "Other worktrees readable", Opt: OptWorktrees, Grant: core.GrantWorktrees, Value: string(core.WorktreesRead)})
	case core.WorktreesWrite:
		out = append(out, Loosening{Line: "Other worktrees: readable and writable", Short: "Other worktrees writable", Opt: OptWorktrees, Grant: core.GrantWorktrees, Value: string(core.WorktreesWrite)})
	}
	if sb.Skills == core.SkillsWrite {
		out = append(out, Loosening{Line: "Skills from your home folder: readable and writable", Short: "Home skills writable", Opt: OptSkills, Grant: core.GrantSkills, Value: string(core.SkillsWrite)})
	}
	if sb.Tools == core.ToolsAll {
		out = append(out, Loosening{Line: "Your other spaces: agents can list other spaces and see what is in progress there (no code)", Short: "Every other space known and seen", Opt: OptTools, Grant: core.GrantToolsAll, Value: "all"})
	}
	for _, m := range sb.Mounts {
		mode := "writable"
		if m.ReadOnly {
			mode = "read-only"
		}
		out = append(out, Loosening{Line: fmt.Sprintf("Folder: %s, %s", m.Source, mode), Short: "Folder " + path.Base(m.Source), Opt: OptSetup, Grant: core.GrantMount, Value: MountValue(m)})
	}
	for _, c := range sb.Caches {
		if c.Strategy == core.CacheMac && !c.Off {
			out = append(out, Loosening{Line: "Cache: your Mac's own " + c.Name + " cache, writable", Short: "Mac's " + c.Name + " cache", Opt: OptCaches, Grant: core.GrantCacheMac, Value: c.Name})
		}
	}
	if sb.Type == core.SandboxMac {
		for _, x := range sb.Extras {
			opt := OptExtras
			if x == core.ExtraGPU {
				opt = OptGPU
			}
			out = append(out, Loosening{Line: extraLine(x), Short: shortOf(extraLine(x)), Opt: opt, Grant: core.GrantExtra, Value: x})
		}
	}
	if sb.Type.Containers() && sb.GPU() {
		out = append(out, Loosening{Line: "GPU: the engine host's GPU devices", Short: "GPU", Opt: OptGPU})
	}
	if sb.Image.Dockerfile != "" && sb.Type.Containers() {
		out = append(out, Loosening{Line: "Image: built from " + sb.Image.Dockerfile, Short: "Own image", Opt: OptImage, Grant: core.GrantImage, Value: image})
	}
	for _, cmd := range Commands(sb) {
		out = append(out, Loosening{Line: "Runs on your Mac: " + firstLine(cmd), Short: "Commands on your Mac", Opt: commandOpt(sb, cmd), Grant: core.GrantCommand, Value: cmd})
	}
	for i := range out {
		out[i].Line, out[i].Short = oswords.Say(out[i].Line), oswords.Say(out[i].Short)
	}
	return out
}

func extraLine(x string) string {
	switch x {
	case core.ExtraGPU:
		return "GPU: the Mac's GPU (Metal)"
	case core.ExtraWebKit:
		return "WebKit: its pages load outside the network setting"
	case core.ExtraTerminals:
		return "New terminals: your other terminals"
	}
	return "Extra: " + x
}

func shortOf(line string) string {
	short, _, _ := strings.Cut(line, ":")
	return short
}

func commandOpt(sb core.Sandbox, cmd string) Option {
	for _, s := range sb.Secrets {
		for _, src := range s.Sources {
			if src.Kind == core.SourceCommand && strings.TrimSpace(src.Value) == cmd {
				return OptSecrets
			}
		}
	}
	for _, f := range sb.Image.Fresh {
		if strings.TrimSpace(f.Run) == cmd {
			return OptImage
		}
	}
	return OptSetup
}

func Commands(sb core.Sandbox) []string {
	var out []string
	seen := map[string]bool{}
	add := func(c string) {
		c = strings.TrimSpace(c)
		if c != "" && !seen[c] {
			seen[c] = true
			out = append(out, c)
		}
	}
	for _, s := range sb.Secrets {
		for _, src := range s.Sources {
			if src.Kind == core.SourceCommand {
				add(src.Value)
			}
		}
	}
	for _, svc := range sb.Services {
		add(svc.Command)
	}
	for _, f := range sb.Image.Fresh {
		add(f.Run)
	}
	return out
}

func MountValue(m core.SandboxMount) string {
	target := m.Target
	if target == "" {
		target = m.Source
	}
	return fmt.Sprintf("%s → %s ro=%t", m.Source, target, m.ReadOnly)
}

func Ungranted(sb core.Sandbox, sp core.Space, image string, st core.SandboxSettings, allowed func(core.Sandbox) error) []Loosening {
	var out []Loosening
	if allowed != nil {
		if err := allowed(sb); err != nil {
			out = append(out, Loosening{Line: err.Error(), Short: "Not allowed", NotAllowed: err})
		}
	}
	for _, l := range Loosenings(sb, image) {
		if l.Grant != core.GrantCommand || st.Granted(l.Grant, sp.ID, sp.Repo(), l.Value) {
			continue
		}
		if st.Refusal(sp.Repo(), core.ScriptSandbox, l.Value).Never || slices.Contains(st.Skip, strings.TrimSpace(l.Value)) {
			continue
		}
		out = append(out, l)
	}
	return out
}

func NotAllowedIn(pending []Loosening) error {
	for _, l := range pending {
		if l.NotAllowed != nil {
			return l.NotAllowed
		}
	}
	return nil
}

func Modified(sb core.Sandbox) bool {
	if sb.Preset != PresetBalanced {
		return false
	}
	a, b := sb, Balanced(sb.Type)
	a.Type, b.Type = "", ""
	a.Network, b.Network = "", ""
	a.Preset, b.Preset = "", ""
	return !equalSandbox(a, b)
}

func firstLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i] + " …"
	}
	return s
}

func Key(sb core.Sandbox) string {
	b, _ := json.Marshal(sb)
	return string(b)
}

func FromKey(key string) (core.Sandbox, bool) {
	var sb core.Sandbox
	if key == "" || json.Unmarshal([]byte(key), &sb) != nil {
		return core.Sandbox{}, false
	}
	return sb, true
}
