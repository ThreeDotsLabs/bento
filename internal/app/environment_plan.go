package app

import (
	"path"
	"runtime"
	"slices"
	"sort"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
)

type envStart struct {
	sb       core.Sandbox
	git      sandbox.GitFacts
	worktree string
	macHome  string
	gpu      bool
	missing  []string
}

func containerEnv(s envStart, plan sandbox.Plan, arch string) core.AgentEnv {
	env := core.AgentEnv{OS: "linux", Arch: arch, HostOS: runtime.GOOS, HostArch: runtime.GOARCH}
	access := func(p string) core.EnvAccess { return mountAccess(plan.Mounts, p) }
	env.Places = append(env.Places, core.EnvPlace{Name: "this worktree", Path: s.worktree, Access: access(s.worktree)})
	env.Places = append(env.Places, gitPlaces(s, access)...)
	said := map[string]bool{}
	for _, m := range plan.Mounts {
		switch {
		case m.Why == "an extra folder you allowed":
			a := core.EnvRead
			if !m.ReadOnly {
				a = core.EnvWrite
			}
			env.Places = append(env.Places, core.EnvPlace{Name: "an extra folder of the Mac", Path: m.Target, Access: a, Row: "sandbox.folders." + tilde(m.Source, s.macHome)})
		case strings.HasSuffix(m.Why, "(Your other spaces)"):
			name := strings.TrimSuffix(m.Why, "'s files, read-only (Your other spaces)")
			if said[name] {
				continue
			}
			said[name] = true
			env.Places = append(env.Places, core.EnvPlace{Name: name + "'s files, another space", Path: m.Target, Access: core.EnvRead,
				Note: "an agent of that space changes them: create_worktrees with that space"})
		case m.Why == "bento's settings for this space, read-only" && strings.HasPrefix(m.Target, s.worktree+"/"):
			env.Places = append(env.Places, core.EnvPlace{Name: "bento's settings, .bento/", Path: m.Target, Access: core.EnvRead,
				Note: "the user's: propose a change with propose_settings, never edit it"})
		case m.ReadOnly && m.Kind != sandbox.Volume && strings.HasPrefix(m.Target, plan.Home+"/"):
			env.Pins = append(env.Pins, core.EnvPlace{Name: m.Why, Path: m.Target, Access: core.EnvRead, Row: homeRow(m.Target, plan.Home)})
		}
	}
	env.Network = s.sb.Network
	for _, e := range s.sb.Except {
		env.Except = append(env.Except, e.Address)
	}
	env.Tools, env.Packages, env.Secrets = envTools(s.sb), slices.Clone(s.sb.Packages), envSecrets(s.sb, s.missing)
	env.Sudo, env.DockerSocket, env.GPU = sandbox.RootAllowed(s.sb), s.sb.Docker == core.DockerSocket, s.gpu
	return env
}

func gitPlaces(s envStart, access func(string) core.EnvAccess) []core.EnvPlace {
	g := s.git
	if g.None() {
		return []core.EnvPlace{{Name: "git", Access: core.EnvHidden, Note: "this folder has none"}}
	}
	if s.sb.Git == core.GitHidden {
		return []core.EnvPlace{{Name: "git", Access: core.EnvHidden, Row: "sandbox.git"}}
	}
	var out []core.EnvPlace
	if g.Linked {
		out = append(out, core.EnvPlace{Name: "this worktree's git (commits)", Path: g.Admin, Access: access(g.Admin + "/HEAD"), Row: "sandbox.git"})
		row := "sandbox.git"
		if s.sb.Git == core.GitCommit {
			row = "sandbox.worktrees"
		}
		out = append(out, core.EnvPlace{Name: "the main checkout's git (its HEAD and index: moving main there)", Path: g.Common, Access: access(g.Common + "/HEAD"), Row: row})
	} else {
		out = append(out, core.EnvPlace{Name: "this checkout's git (commits)", Path: g.Common, Access: access(g.Common + "/HEAD"), Row: "sandbox.git"})
	}
	if len(g.Others) > 0 {
		out = append(out, core.EnvPlace{Name: "the space's other worktrees", Access: access(g.Others[0].Path), Row: "sandbox.worktrees"})
	}
	return out
}

func mountAccess(mounts []sandbox.Mount, p string) core.EnvAccess {
	p = path.Clean(p)
	var best *sandbox.Mount
	for i := range mounts {
		m := &mounts[i]
		t := path.Clean(m.Target)
		if p != t && !strings.HasPrefix(p, t+"/") {
			continue
		}
		if best == nil || len(t) >= len(path.Clean(best.Target)) {
			best = m
		}
	}
	switch {
	case best == nil:
		return core.EnvHidden
	case best.Kind == sandbox.Tmpfs && best.ReadOnly, strings.Contains(best.Why, "hidden"):
		return core.EnvHidden
	case best.ReadOnly:
		return core.EnvRead
	}
	return core.EnvWrite
}

func homeRow(target, home string) string {
	if strings.HasPrefix(target, home+"/.claude/skills") || strings.HasPrefix(target, home+"/.agents/skills") || strings.HasPrefix(target, home+"/.codex/skills") {
		return "sandbox.skills"
	}
	return "sandbox.folders.<path>"
}

func tilde(p, home string) string {
	if home != "" && (p == home || strings.HasPrefix(p, home+"/")) {
		return "~" + strings.TrimPrefix(p, home)
	}
	return p
}

func envTools(sb core.Sandbox) []string {
	var out []string
	for name, v := range sb.Toolchains {
		out = append(out, strings.TrimSpace(name+" "+v))
	}
	sort.Strings(out)
	return out
}

func envSecrets(sb core.Sandbox, missing []string) []string {
	var out []string
	for _, sec := range sb.Secrets {
		if sec.InSandbox() && !sec.LeftOut() && !slices.Contains(missing, sec.Name) {
			out = append(out, sec.Name)
		}
	}
	return out
}

func macEnv(s envStart, settingsDir string) core.AgentEnv {
	env := core.AgentEnv{OS: runtime.GOOS, Arch: runtime.GOARCH, HostOS: runtime.GOOS, HostArch: runtime.GOARCH}
	env.Places = append(env.Places, core.EnvPlace{Name: "this worktree", Path: s.worktree, Access: core.EnvWrite})
	g := s.git
	switch {
	case g.None():
		env.Places = append(env.Places, core.EnvPlace{Name: "git", Access: core.EnvHidden, Note: "this folder has none"})
	case s.sb.Git == core.GitHidden:
		env.Places = append(env.Places, core.EnvPlace{Name: "git", Access: core.EnvHidden, Row: "sandbox.git"})
	case s.sb.Git == core.GitCommit && g.Linked:
		env.Places = append(env.Places,
			core.EnvPlace{Name: "this worktree's git (commits)", Path: g.Admin, Access: core.EnvWrite, Row: "sandbox.git"},
			core.EnvPlace{Name: "the main checkout's git (its HEAD and index: moving main there)", Path: g.Common, Access: core.EnvRead, Note: "land on main with update_worktree's merge_into_base"})
	case s.sb.Git == core.GitCommit:
		env.Places = append(env.Places, core.EnvPlace{Name: "this checkout's git (commits)", Path: g.Common, Access: core.EnvWrite, Row: "sandbox.git"})
	default:
		env.Places = append(env.Places, core.EnvPlace{Name: "git", Path: g.Common, Access: core.EnvRead, Row: "sandbox.git"})
	}
	if len(g.Others) > 0 {
		a := core.EnvHidden
		switch s.sb.Worktrees {
		case core.WorktreesRead:
			a = core.EnvRead
		case core.WorktreesWrite:
			a = core.EnvWrite
		}
		env.Places = append(env.Places, core.EnvPlace{Name: "the space's other worktrees", Access: a, Row: "sandbox.worktrees"})
	}
	for _, mt := range s.sb.Mounts {
		source, _ := mt.Paths(s.macHome, s.macHome)
		a := core.EnvWrite
		if mt.ReadOnly {
			a = core.EnvRead
		}
		env.Places = append(env.Places, core.EnvPlace{Name: "an extra folder of the Mac", Path: source, Access: a, Row: "sandbox.folders." + tilde(source, s.macHome)})
	}
	if settingsDir != "" {
		env.Places = append(env.Places, core.EnvPlace{Name: "bento's settings, .bento/", Path: settingsDir, Access: core.EnvRead,
			Note: "the user's: propose a change with propose_settings, never edit it"})
	}
	env.Network = s.sb.Network
	for _, e := range s.sb.Except {
		env.Except = append(env.Except, e.Address)
	}
	env.Tools, env.Secrets = envTools(s.sb), envSecrets(s.sb, s.missing)
	env.GPU = slices.Contains(s.sb.Extras, core.ExtraGPU)
	return env
}
