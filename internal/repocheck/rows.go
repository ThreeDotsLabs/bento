package repocheck

import (
	"path"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

func (f Files) For(kind core.AgentKind) Files {
	f.agent, f.agentTold = kind, true
	return f
}

var agentPrograms = map[core.AgentKind][]string{
	core.AgentClaude:   {"claude", "claude-code", "npm:@anthropic-ai/claude-code"},
	core.AgentCodex:    {"codex", "npm:@openai/codex"},
	core.AgentOpencode: {"opencode", "opencode-ai", "npm:opencode-ai"},
}

func (c *checker) brought(command, tool string) bool {
	kinds := core.BuiltInAgents
	if c.f.agentTold {
		kinds = nil
		if k := c.f.agent; k == "" || k.BuiltIn() {
			kinds = []core.AgentKind{core.AgentKind(k.Name())}
		}
	}
	for _, k := range kinds {
		if slices.Contains(agentPrograms[k], command) || slices.Contains(agentPrograms[k], tool) {
			return true
		}
	}
	return false
}

func toolLabel(command, tool string) string {
	if tool == "" || tool == command || strings.Contains(tool, strings.ReplaceAll(command, " ", "-")) {
		return command
	}
	return tool + " (" + command + ")"
}

func skillFile(p string) bool {
	return strings.HasPrefix(p, ".claude/skills/") || strings.Contains(p, "/.claude/skills/")
}

func shortFile(p string) string {
	if skillFile(p) {
		return "a skill's " + path.Base(p)
	}
	return p
}

const maxLine = 120

func runsWords(u Uses) (says, full string) {
	n := len(u.Files)
	named, base := n, false
	if n > 3 {
		named = 2
	}
	for {
		var names []string
		for _, x := range u.Files[:named] {
			name := shortFile(x.File)
			if base && name == x.File {
				name = "…/" + path.Base(x.File)
			}
			if !slices.Contains(names, name) {
				names = append(names, name)
			}
		}
		if more := n - len(names); more > 0 {
			names = append(names, plural(more, "more file", "more files"))
		}
		verb := " run it"
		if n == 1 {
			verb = " runs it"
		}
		says = joinAnd(names) + verb
		if strings.HasPrefix(says, "a skill's") {
			says = "A" + says[1:]
		}
		if u.Count > 1 {
			says += " · " + thousands(u.Count) + " times"
		}
		if utf8.RuneCountInString(says) <= maxLine || named == 1 && base {
			break
		}
		if named > 1 {
			named--
		} else {
			base = true
		}
	}
	cut := named < n || base || slices.ContainsFunc(u.Files[:named], func(x FileUses) bool { return skillFile(x.File) })
	if cut {
		var all []string
		for _, x := range u.Files {
			all = append(all, x.File+" ("+strconv.Itoa(x.Count)+")")
		}
		full = strings.Join(all, ", ")
	}
	return says, full
}

func joinAnd(xs []string) string {
	if len(xs) < 2 {
		return strings.Join(xs, "")
	}
	return strings.Join(xs[:len(xs)-1], ", ") + " and " + xs[len(xs)-1]
}

func thousands(n int) string {
	s := strconv.Itoa(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

func whyNotWords(k Known) string {
	if k.NoProof {
		return "Its author publishes no checksum, so Bento can't add it for you."
	}
	return "Bento can't check its download, so it can't add it for you."
}

var dockerNames = []string{"docker", "docker compose", "docker-cli", "docker-compose", "docker-ce-cli", "docker.io"}

func (c *checker) dockerWords(command, tool string) string {
	if c.sb.Docker == core.DockerSocket || !slices.Contains(dockerNames, command) && !slices.Contains(dockerNames, tool) {
		return ""
	}
	choice := "Your Docker's socket"
	if c.sb.Type == core.SandboxVM {
		choice = "The VM's own Docker"
	}
	return "Agents also need Docker access: Sandbox › Docker inside, " + choice + "."
}

func notesOnly(u Uses) bool {
	if len(u.Files) == 0 {
		return false
	}
	for _, x := range u.Files {
		if kindOf(x.File) != markdown {
			return false
		}
	}
	return true
}
