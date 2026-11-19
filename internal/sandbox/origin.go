package sandbox

import (
	"fmt"
	"reflect"
	"slices"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

type RepoFile struct {
	Found, Shared, Local bool
	HasSandbox           bool
	Path                 string
	Sandbox, Project     core.Sandbox
	Hash                 string
	By, When             string
}

const OptType Option = "type"

const OptVM Option = "vm"

var Parts = []Option{OptType, OptVM, OptGit, OptWorktrees, OptHome, OptSkills, OptCaches, OptNetwork, OptSecrets, OptDocker, OptSudo, OptTools, OptImage, OptAgent, OptSetup, OptLimits, OptGPU, OptExtras}

var partFields = map[Option][]string{
	OptType:      {"Type"},
	OptVM:        {"VM"},
	OptGit:       {"Git", "MainCheckout"},
	OptWorktrees: {"Worktrees"},
	OptHome:      {"Home"},
	OptSkills:    {"Skills"},
	OptCaches:    {"Caches", "Folders"},
	OptNetwork:   {"Network", "Except", "Ports"},
	OptSecrets:   {"Secrets"},
	OptDocker:    {"Docker"},
	OptSudo:      {"AllowSudo"},
	OptTools:     {"Tools"},
	OptImage:     {"Image", "Toolchains", "Packages"},
	OptAgent:     {"Agent"},
	OptSetup:     {"Env", "Setup", "Services", "Mounts"},
	OptLimits:    {"Limits"},
	OptExtras:    {"Extras"},
}

func samePart(a, b core.Sandbox, o Option) bool {
	switch o {
	case OptGPU:
		return a.GPU() == b.GPU()
	case OptExtras:
		return slices.Equal(otherExtras(a.Extras), otherExtras(b.Extras))
	}
	va, vb := reflect.ValueOf(a), reflect.ValueOf(b)
	for _, f := range partFields[o] {
		x, y := va.FieldByName(f), vb.FieldByName(f)
		if x.Kind() == reflect.Slice && x.Len() == 0 && y.Len() == 0 {
			continue
		}
		if !reflect.DeepEqual(x.Interface(), y.Interface()) {
			return false
		}
	}
	return true
}

func ChangedParts(repo, mine core.Sandbox) []Option {
	var out []Option
	for _, o := range Parts {
		if !samePart(repo, mine, o) {
			out = append(out, o)
		}
	}
	return out
}

func Merge(repo, mine core.Sandbox, parts []Option) core.Sandbox {
	out := reflect.ValueOf(&repo).Elem()
	from := reflect.ValueOf(mine)
	for _, o := range parts {
		switch o {
		case OptGPU:
			repo.Extras = withGPU(otherExtras(repo.Extras), mine.GPU())
			continue
		case OptExtras:
			repo.Extras = withGPU(otherExtras(mine.Extras), repo.GPU())
			continue
		}
		for _, f := range partFields[o] {
			out.FieldByName(f).Set(from.FieldByName(f))
		}
	}
	return repo
}

func otherExtras(x []string) []string {
	return slices.DeleteFunc(slices.Clone(x), func(e string) bool { return e == core.ExtraGPU })
}

func withGPU(x []string, gpu bool) []string {
	if !gpu {
		return x
	}
	return append([]string{core.ExtraGPU}, x...)
}

func Looser(old, next core.Sandbox) bool {
	had := map[string]bool{}
	for _, l := range Loosenings(old, "") {
		had[l.Line] = true
	}
	for _, l := range Loosenings(next, "") {
		if !had[l.Line] {
			return true
		}
	}
	return false
}

func Changes(old, next core.Sandbox) []string {
	var out []string
	for _, o := range ChangedParts(old, next) {
		name := o.Name()
		switch o {
		case OptType:
			name = "Runs in"
		case OptVM:
			name = "The VM"
		}
		out = append(out, fmt.Sprintf("%s: %s → %s", name, PartValue(old, o), PartValue(next, o)))
	}
	return out
}

func PartValue(sb core.Sandbox, o Option) string {
	count := func(n int, one, many string) string {
		if n == 1 {
			return "1 " + one
		}
		return fmt.Sprintf("%d %s", n, many)
	}
	var parts []string
	switch o {
	case OptType:
		return sb.Type.Name()
	case OptVM:
		v := sb.VM.WithDefaults()
		return fmt.Sprintf("%d CPUs · %d GB · disk %d GB · stops after %d min", v.CPUs, v.MemoryGB, v.DiskGB, v.StopAfterMin)
	case OptGit:
		switch {
		case sb.Git == core.GitHidden:
			return "hidden"
		case sb.Git == core.GitCommit && sb.Type.Containers() && sb.MainCheckout == core.MainCheckoutAllowed:
			return "can commit, in the main checkout without asking"
		case sb.Git == core.GitCommit && sb.Type.Containers():
			return "can commit; in the main checkout it asks first"
		case sb.Git == core.GitCommit:
			return "can commit"
		}
		return "read-only"
	case OptWorktrees:
		switch sb.Worktrees {
		case core.WorktreesRead:
			return "read-only"
		case core.WorktreesWrite:
			return "read and write"
		}
		return "hidden"
	case OptHome:
		switch sb.Home {
		case core.HomeShared:
			return "copy of ~/.claude"
		case core.HomeNone:
			return "nothing of ~/.claude"
		}
		return "~/.claude, live"
	case OptSkills:
		switch sb.Skills {
		case core.SkillsOff:
			return "off"
		case core.SkillsWrite:
			return "read and write"
		}
		return "read-only"
	case OptCaches:
		for _, c := range sb.Caches {
			if !c.Off {
				parts = append(parts, c.Name)
			}
		}
	case OptNetwork:
		parts = append(parts, NetworkName(sb.Network))
		if len(sb.Except) > 0 {
			parts = append(parts, count(len(sb.Except), "exception", "exceptions"))
		}
		if len(sb.Ports) > 0 {
			parts = append(parts, count(len(sb.Ports), "port", "ports"))
		}
	case OptSecrets:
		for _, s := range sb.Secrets {
			parts = append(parts, s.Name)
		}
	case OptDocker:
		if sb.Docker == core.DockerSocket {
			return "your Docker's socket"
		}
		return "none"
	case OptSudo:
		if sb.AllowSudo {
			return "allowed"
		}
		return "not allowed"
	case OptTools:
		switch sb.Tools {
		case core.ToolsAll:
			return "on, and every other space known and seen"
		case core.ToolsOff:
			return "off"
		}
		return "on"
	case OptImage:
		switch {
		case sb.Image.Dockerfile != "":
			parts = append(parts, "built from "+sb.Image.Dockerfile)
		case sb.Image.Tag != "":
			parts = append(parts, sb.Image.Tag)
		default:
			parts = append(parts, "bento's image")
		}
		if sb.Image.OwnClaude {
			parts = append(parts, "its own claude")
		}
		if n := len(sb.Image.Args); n > 0 {
			parts = append(parts, count(n, "argument", "arguments"))
		}
		if names := FreshArgs(sb.Image.Fresh); names != "" {
			parts = append(parts, "rebuilt when "+names+" changes")
		}
		if len(sb.Packages) > 0 {
			parts = append(parts, "packages "+strings.Join(sb.Packages, ", "))
		}
		if len(sb.Toolchains) > 0 {
			parts = append(parts, "tools "+ToolchainWords(sb.Toolchains))
		}
	case OptAgent:
		return orNone(sb.Agent, "claude")
	case OptSetup:
		if len(sb.Env) > 0 {
			parts = append(parts, count(len(sb.Env), "variable", "variables"))
		}
		if len(sb.Setup) > 0 {
			parts = append(parts, count(len(sb.Setup), "command", "commands"))
		}
		if len(sb.Services) > 0 {
			parts = append(parts, count(len(sb.Services), "service", "services"))
		}
		if len(sb.Mounts) > 0 {
			parts = append(parts, count(len(sb.Mounts), "folder", "folders"))
		}
	case OptLimits:
		switch {
		case sb.Limits.MemoryPct > 0:
			parts = append(parts, fmt.Sprintf("memory %d%% of the engine's", sb.Limits.MemoryPct))
		case sb.Limits.MemoryMB > 0:
			parts = append(parts, fmt.Sprintf("memory %d MB", sb.Limits.MemoryMB))
		}
		switch {
		case sb.Limits.CPUsPct > 0:
			parts = append(parts, fmt.Sprintf("%d%% of the engine's CPUs", sb.Limits.CPUsPct))
		case sb.Limits.CPUs > 0:
			parts = append(parts, fmt.Sprintf("%g CPUs", sb.Limits.CPUs))
		}
		if len(parts) == 0 {
			return "bento's defaults"
		}
	case OptGPU:
		if sb.GPU() {
			return "on"
		}
		return "off"
	case OptExtras:
		parts = otherExtras(sb.Extras)
	}
	if len(parts) == 0 {
		return "nothing"
	}
	return strings.Join(parts, ", ")
}

func orNone(s, none string) string {
	if s == "" {
		return none
	}
	return s
}
