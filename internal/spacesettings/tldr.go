package spacesettings

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/tools"
)

type TldrItem struct {
	Text string
	Why  string
	Key  string
}

type Tldr struct {
	Can, Asks, Cant []TldrItem
}

type TldrServer struct {
	Name                    string
	OnMac                   bool
	Reads, Changes, Deletes core.MCPRule
}

type TldrIn struct {
	Space              string
	Agent              string
	Sandbox            core.Sandbox
	NoGit              bool
	Values             *Space
	Servers            []TldrServer
	GitHubRepo         string
	OnCreate, OnRemove string
	Allowed            func(key string) bool
	Others             []TldrOther
	Home               string
	RemEnvs            []string
}

type TldrOther struct{ Name, Path string }

func ReadTldr(in TldrIn) Tldr {
	var t Tldr
	sb := in.Sandbox
	can := func(text, why, key string) { t.Can = append(t.Can, TldrItem{text, in.who(key, why), key}) }
	asks := func(text, why, key string) { t.Asks = append(t.Asks, TldrItem{text, in.who(key, why), key}) }
	cant := func(text, why, key string) { t.Cant = append(t.Cant, TldrItem{text, in.who(key, why), key}) }

	if !sb.On() {
		can("Do anything you can on this Mac", "no sandbox: agents run as you, with your files and keys", "sandbox.runs-in")
		can("Reach the internet and your Mac's ports", "nothing filters the network", "sandbox.runs-in")
		agent := in.Agent
		if agent == "" {
			agent = string(core.AgentClaude)
		}
		asks("Run commands "+agent+" asks about", agent+"'s own permission prompts", "agent.command")
	} else {
		can("Edit files in its worktree", "", "")
		if sandbox.EditsAllowed(sb) {
			where := "in this sandbox only"
			if len(in.RemEnvs) > 0 {
				where = "in this sandbox and in Docker on " + core.AndList(in.RemEnvs)
			}
			can("Edit files and run commands without asking you", "Claude Code, Codex and OpenCode, "+where, EditsKey)
		}
		in.git(can, asks, cant)
		in.network(can, cant)
		cant("See outside its worktree", "your home folder, ~/.ssh, Keychain", "sandbox.folders.*")
		if sb.Type.Containers() {
			cant("Change its own settings", ".bento is read-only", "")
		}
		switch {
		case sb.Type == core.SandboxVM:
			can("Run as root inside the VM", "the VM is the sandbox; never root on your Mac", "")
		case sb.Type == core.SandboxDocker && sb.AllowSudo:
			can("Run as root inside its container", "changes made with sudo stay inside the container", "sandbox.allow-sudo")
		default:
			cant("Run as root", "sudo is off", "sandbox.allow-sudo")
		}
		switch {
		case sb.Docker == core.DockerSocket && sb.Type == core.SandboxVM:
			can("Run Docker", "the VM's own engine", "sandbox.docker")
		case sb.Docker == core.DockerSocket:
			can("Run Docker", "your engine's socket: what it starts runs outside this sandbox", "sandbox.docker")
		default:
			cant("Run Docker inside", "compose stays on your Mac", "sandbox.docker")
		}
		switch {
		case sb.Worktrees == core.WorktreesRead:
			can("Read the space's other worktrees", "uncommitted work included", "sandbox.worktrees")
		case sb.Worktrees == core.WorktreesWrite && sb.Git == core.GitCommit && sb.Type.Containers():
			can("Change files in the space's other worktrees", "commits in its own, and in the main checkout", "sandbox.worktrees")
		case sb.Worktrees == core.WorktreesWrite:
			can("Change files in the space's other worktrees", "commits only in its own", "sandbox.worktrees")
		}
		for _, s := range sb.Secrets {
			can("Read "+s.Name, "a secret bento gets on your Mac", "sandbox.secrets.*")
		}
		if sb.Home == core.HomeNone {
			cant("Use ~/.claude on your Mac", "it starts with an empty config", "sandbox.home")
		}
		switch sb.Skills {
		case core.SkillsWrite:
			can("Change the skills in your home folder", "~/.claude/skills (following symlinks); Codex: ~/.agents/skills, ~/.codex/skills", "sandbox.skills")
		case core.SkillsOff:
			cant("Use the skills in your home folder", "project skills still load", "sandbox.skills")
		}
		if t := toolsWords(sb.Toolchains); t != "" {
			where := "on Linux"
			if sb.Type == core.SandboxMac {
				where = "in the Mac sandbox"
			}
			can("Build and test "+where+" · "+t, "from bento's tools", "tools.*")
		}
		if sb.Type.Containers() {
			cant("Build macOS apps", "Linux only", "sandbox.runs-in")
		}
		if sb.Type == core.SandboxDocker {
			mem := "8 GB, or half the engine's"
			if sb.Limits.MemoryMB > 0 {
				mem = gbText(sb.Limits.MemoryMB)
			}
			if sb.Limits.MemoryPct > 0 {
				mem = fmt.Sprintf("%d%% of the engine's", sb.Limits.MemoryPct)
			}
			cant("Use more memory than "+mem, "the container is stopped past it", "sandbox.limits.memory-mb")
		}
	}

	switch {
	case sb.Tools == core.ToolsOff:
		cant("Use bento's MCP", "no action cards; files and terminal only", "sandbox.tools")
	case !sb.Contains():
		can("Know and see all your other spaces", "without a sandbox, bento can't hide them", "sandbox.other-spaces.*")
	default:
		every := sb.EveryOther()
		switch {
		case every.Read:
			can("Read the files of your other spaces", "never change them", "sandbox.other-spaces.*")
		case every.See:
			can("See what is in progress in your other spaces", "no code", "sandbox.other-spaces.*")
		case every.Know:
			can("Know your other spaces exist", "name, folder and repository", "sandbox.other-spaces.*")
		default:
			cant("Know your other spaces", "only if you mention one", "sandbox.other-spaces.*")
		}
		for _, o := range in.Others {
			r := sb.ReachIn(o.Path, in.Home)
			if !sb.OtherSpaces.OwnIn(o.Path, in.Home) || r == every {
				continue
			}
			switch {
			case r.Read:
				can("Read the files of "+o.Name, "never change them", "sandbox.other-spaces.*")
			case r.See:
				can("See what is in progress in "+o.Name, "no code", "sandbox.other-spaces.*")
			case r.Know:
				can("Know "+o.Name+" exists", "name, folder and repository", "sandbox.other-spaces.*")
			default:
				cant("Know "+o.Name, "only if you mention it", "sandbox.other-spaces.*")
			}
		}
	}
	if !in.NoGit {
		asks("Push, open pull requests", "on a card for you", "")
		if in.GitHubRepo != "" {
			asks("Read other repositories on GitHub", "reads in "+in.GitHubRepo+" don't ask", "mac.github-reads")
		}
	}
	in.servers(can, asks, cant)
	for _, sc := range []struct{ text, key string }{{in.OnCreate, "worktree.on-create"}, {in.OnRemove, "worktree.on-remove"}} {
		if sc.text == "" {
			continue
		}
		when := "when a worktree is made"
		if sc.key == "worktree.on-remove" {
			when = "before a worktree is removed"
		}
		if in.Allowed != nil && in.Allowed(sc.key) {
			can("Run "+sc.text+" on your Mac", when+": you allowed it, for this text", sc.key)
		} else {
			asks("Run "+sc.text+" on your Mac", when+": it asks the first time, with its text", sc.key)
		}
	}
	return t
}

func (in TldrIn) git(can, asks, cant func(text, why, key string)) {
	if in.NoGit {
		cant("Use git", in.Space+" isn't a git repository", "")
		return
	}
	sb := in.Sandbox
	switch {
	case sb.Git == core.GitHidden:
		cant("Use git", "git is hidden; agents see files only", "sandbox.git")
		asks("Commit", "each commit waits on a card for you", "sandbox.git")
	case sb.AgentsWriteGitConfig() && sb.Worktrees == core.WorktreesWrite:
		can("Commit with git, in the main checkout and in worktrees", "in the main checkout from every worktree too; pushing still goes through bento", "sandbox.git")
		can("Change the repository's git config", "where a push goes, which hooks run when you use git there; the hooks folder and info stay read-only", "sandbox.git")
	case sb.AgentsWriteGitConfig():
		can("Commit with git, in the main checkout and in worktrees", "pushing still goes through bento", "sandbox.git")
		can("Change the repository's git config", "where a push goes, which hooks run when you use git there; the hooks folder and info stay read-only", "sandbox.git")
	case sb.Git == core.GitCommit:
		can("Commit with git, in the main checkout and in worktrees", "config and hooks stay read-only; pushing still goes through bento", "sandbox.git")
	default:
		can("Read history and diffs", "git is read-only", "sandbox.git")
		asks("Commit", "each commit waits on a card for you", "sandbox.git")
	}
}

func (in TldrIn) network(can, cant func(text, why, key string)) {
	sb := in.Sandbox
	var through []string
	if sb.Type == core.SandboxMac {
		for _, p := range sb.Ports {
			through = append(through, fmt.Sprintf("port %d", p.Port))
		}
	} else {
		for _, e := range sb.Except {
			through = append(through, e.Address)
		}
	}
	run := sandbox.NetworkRun(sb.Type, sb.Net())
	runs := run.Runs
	if run.LocalFixed != "" {
		runs = run.Asked.Mode()
	}
	mac := sb.Type == core.SandboxMac
	switch {
	case !isPreset(runs):
		partsTLDR(run, can, cant)
	case runs == core.NetHost:
		can("Reach everything your Mac's network reaches", "host network: your Mac's ports included", "sandbox.network")
	case runs == core.NetOpen:
		can("Reach the internet and your Mac's ports", "localhost:5432 and the like", "sandbox.network")
	case runs == core.NetListed && mac:
		can("Reach HTTPS anywhere and bento", "Claude's API, packages, GitHub; your local network's too", "sandbox.network")
		cant("Reach other ports", "ssh, plain HTTP, databases, your Mac's own", "sandbox.network")
	case runs == core.NetListed:
		can("Reach HTTPS on the internet and bento", "Claude's API, packages, GitHub", "sandbox.network")
		cant("Reach other ports, your Mac or the local network", "ssh, plain HTTP, databases, localhost:5432", "sandbox.network")
	case runs == core.NetNoLocal && mac:
		can("Reach the internet and your local network", "macOS can't block the local network", "sandbox.network")
		cant("Reach your Mac's ports", "localhost:5432 and the like", "sandbox.network")
	case runs == core.NetNoLocal:
		can("Reach the internet", "not your Mac or local network", "sandbox.network")
		cant("Reach your Mac and local network", "localhost:5432, LAN and VPN hosts", "sandbox.network")
	}
	if len(through) > 0 && sandbox.KeepsOut(sb) {
		key := "sandbox.except"
		if mac {
			key = "sandbox.ports"
		}
		can("Reach "+strings.Join(through, ", "), "let through anyway", key)
	}
}

func (in TldrIn) servers(can, asks, cant func(text, why, key string)) {
	type line struct {
		col   int
		verbs string
		onMac bool
		names []string
		keys  []string
	}
	var lines []*line
	for _, s := range in.Servers {
		var verbs [3][]string
		var keys [3]string
		for _, g := range []struct {
			verb string
			rule core.MCPRule
			key  string
		}{{"read", s.Reads, ".read-only"}, {"change", s.Changes, ".not-marked"}, {"delete", s.Deletes, ".destructive"}} {
			col := 1
			switch g.rule {
			case core.MCPRuleRuns:
				col = 0
			case core.MCPRuleOff:
				col = 2
			}
			verbs[col] = append(verbs[col], g.verb)
			if keys[col] == "" {
				keys[col] = "mcp.servers." + s.Name + g.key
			}
		}
		for col, vs := range verbs {
			if len(vs) == 0 {
				continue
			}
			v := andList(vs)
			var l *line
			for _, x := range lines {
				if x.col == col && x.verbs == v && x.onMac == s.OnMac {
					l = x
				}
			}
			if l == nil {
				l = &line{col: col, verbs: v, onMac: s.OnMac}
				lines = append(lines, l)
			}
			l.names = append(l.names, s.Name)
			l.keys = append(l.keys, keys[col])
		}
	}
	for _, l := range lines {
		where := "inside bento"
		if l.onMac {
			where = "runs on your Mac"
		}
		text := strings.ToUpper(l.verbs[:1]) + l.verbs[1:] + " through " + foldNames(l.names)
		key := l.keys[0]
		if len(l.keys) > 1 {
			key = ""
		}
		switch {
		case l.col == 0:
			can(text, where, key)
		case l.col == 1:
			asks(text, where, key)
		case len(l.names) == 1:
			cant(text, "its tools are off", key)
		default:
			cant(text, "their tools are off", key)
		}
	}
}

const foldNamesAfter = 3

func foldNames(names []string) string {
	if len(names) <= foldNamesAfter+1 {
		return andList(names)
	}
	return strings.Join(names[:foldNamesAfter], ", ") + fmt.Sprintf(" and %d more", len(names)-foldNamesAfter)
}

func andList(words []string) string {
	switch len(words) {
	case 0:
		return ""
	case 1:
		return words[0]
	}
	return strings.Join(words[:len(words)-1], ", ") + " and " + words[len(words)-1]
}

func (in TldrIn) who(key, why string) string {
	if in.Values == nil || key == "" {
		return why
	}
	for _, v := range in.Values.Values {
		if v.Key != key && !(strings.Contains(key, "*") && v.Row.Key == key) {
			continue
		}
		w := ""
		switch v.Source {
		case Team:
			w = "set by the team"
		case You:
			w = "you set it"
		}
		if w == "" {
			continue
		}
		if why == "" {
			return w
		}
		return w + " · " + why
	}
	return why
}

func toolsWords(tc map[string]string) string {
	var out []string
	for _, t := range tools.Catalogue {
		if spec, ok := tc[t.Name]; ok {
			out = append(out, t.Title+" "+spec)
		}
	}
	for _, name := range slices.Sorted(maps.Keys(tc)) {
		if _, ok := tools.Find(name); !ok {
			out = append(out, name+" "+tc[name])
		}
	}
	return strings.Join(out, ", ")
}

func gbText(mb int) string {
	if mb%1024 == 0 {
		return fmt.Sprintf("%d GB", mb/1024)
	}
	return fmt.Sprintf("%d MB", mb)
}

func cmpOr(s, or string) string {
	if s == "" {
		return or
	}
	return s
}

func partsTLDR(run sandbox.NetRun, can, cant func(what, eg, key string)) {
	p := run.Parts
	switch p.Internet {
	case core.InternetListed:
		can("Reach the addresses listed, the agent's model and bento", "nothing else on the internet; no name server", "sandbox.network")
	case core.InternetHTTPS:
		can("Reach HTTPS on the internet and bento", "Claude's API, packages, GitHub", "sandbox.network")
		cant("Reach other ports on the internet", "ssh, plain HTTP, databases", "sandbox.network")
	default:
		can("Reach the internet", "every port", "sandbox.network")
	}
	switch {
	case p.MacPorts && p.Local:
		can("Reach your Mac's ports and the local network", "localhost:5432, LAN and VPN hosts", "sandbox.network")
	case p.MacPorts:
		can("Reach your Mac's ports", "localhost:5432 and the like", "sandbox.network")
		cant("Reach the local network", "LAN and VPN hosts", "sandbox.network")
	case p.Local:
		can("Reach the local network", "LAN and VPN hosts", "sandbox.network")
		cant("Reach your Mac's ports", "localhost:5432 and the like", "sandbox.network")
	default:
		cant("Reach your Mac and local network", "localhost:5432, LAN and VPN hosts", "sandbox.network")
	}
}

func isPreset(m core.NetworkMode) bool {
	p, ok := m.Parts()
	return ok && p.Preset()
}
