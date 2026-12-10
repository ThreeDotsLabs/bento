package settingsview

import (
	"fmt"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/settingsback"
	"github.com/ThreeDotsLabs/bento/internal/statusline"
)

func HomeConfigLabels(codex bool) []string {
	if codex {
		return []string{"Nothing", "~/.codex, state shared", "~/.codex, live"}
	}
	return []string{"Nothing", "Copy of ~/.claude", "~/.claude, live"}
}

func HomeConfigWords(h core.HomeMode, worktrees core.WorktreesMode, codex, mac bool, space, spaceID string, cfg sandbox.MacConfig, known bool) string {
	return HomeConfigWordsIn(core.Sandbox{Home: h, Worktrees: worktrees, Skills: core.SkillsRead}, codex, mac, space, spaceID, cfg, known)
}

func HomeConfigWordsIn(sb core.Sandbox, codex, mac bool, space, spaceID string, cfg sandbox.MacConfig, known bool) string {
	h, worktrees := sb.Home, sb.Worktrees
	if codex {
		if h == core.HomeNone {
			return "An empty Codex state of " + space + " alone, kept in " + keptIn(cfg.CodexStates, spaceID) + ". Nothing of ~/.codex on this Mac but its skills, as Skills from your home folder says. What its agents set stays in it."
		}
		state := "Codex's state of " + space + " alone, kept in " + keptIn(cfg.CodexStates, spaceID) + "."
		if h == core.HomeShared {
			state = "Codex's state shared by every space whose Home config shares it, kept in " + keptIn(cfg.CodexStates, "shared") + "."
		}
		return state + " Read-only from ~/.codex on this Mac, as it is now: " + listWords(partsOr(cfg.CodexParts, known, "AGENTS.md", "rules", "prompts", "plugins", "agents"), ", ") + ", and config.toml without the sign-in and model keys. " + offeredWords(true)
	}
	live := "Read-only from ~/.claude on this Mac, as it is now: " + listWords(partsOr(cfg.ClaudeParts, known, claudeParts...), ", ") + ", and settings.json without hooks, permissions, MCP servers or env. " + offeredWords(false) + " "
	if h != core.HomeNone {
		live += statusLineWords(sb, cfg, known)
	}
	switch {
	case h == core.HomeNone && mac:
		return "An empty Claude Code config of " + space + " alone, kept in " + keptIn(cfg.MacSandbox, spaceID+"/claude") + ". Nothing of ~/.claude on this Mac but its skills, as Skills from your home folder says. Conversations stay in it, apart from ~/.claude/projects. What its agents set stays in it."
	case h == core.HomeNone:
		return "An empty Claude Code config in a volume of " + space + ". Nothing of ~/.claude on this Mac but its skills, as Skills from your home folder says. What its agents set stays in it."
	case h == core.HomeShared && mac:
		return "The Mac sandbox makes no copy: its agents get ~/.claude live. " + live + conversationsWords(worktrees, space)
	case h == core.HomeShared:
		where := "Docker's claude_config volume"
		if cfg.SharedFolder != "" {
			where = cfg.SharedFolder
		}
		parts := append(partsOr(cfg.ClaudeParts, known, claudeParts...), "settings.json")
		parts = append(parts, copyScripts(cfg, known)...)
		return "One Claude Code config for the agents of every space on a copy, kept in " + where + ". bento filled it once, at its first start, from ~/.claude: " + andWords(parts) + ". What changes on this Mac later doesn't reach it. " + offeredWords(false) + " " + copyLineWords(cfg, known) + "Conversations aren't in the copy: they stay in ~/.claude/projects on this Mac, where " + whoReads(worktrees, space)
	}
	return live + conversationsWords(worktrees, space)
}

func offeredWords(codex bool) string {
	if codex {
		return fmt.Sprintf("When its agents set the model, reasoning effort, theme or %d more, bento offers it for ~/.codex/config.toml; providers, MCP servers, sandbox and approval policy never.", len(settingsback.CodexKeys)-3)
	}
	return fmt.Sprintf("When its agents set the model, effort, autocompact, theme or %d more, bento offers it for ~/.claude/settings.json; hooks, permissions, env and commands never.", len(settingsback.ClaudeKeys)-5)
}

var claudeParts = []string{"CLAUDE.md", "agents", "commands", "plugins", "output-styles", "keybindings.json", "rules"}

func statusLineWords(sb core.Sandbox, cfg sandbox.MacConfig, known bool) string {
	if !known || cfg.StatusLine.Command == "" {
		return ""
	}
	parts := append([]string(nil), claudeParts...)
	if sb.Skills != core.SkillsOff {
		parts = append(parts, "skills")
	}
	var extra []string
	for _, m := range sb.Mounts {
		extra = append(extra, homeAbs(cfg.Home, m.Source))
	}
	b := statusline.Pick(cfg.StatusLine.Scripts, parts, extra)
	switch {
	case b.Out != nil && b.Out.Never:
		return "Its status line doesn't run in the sandbox: bento never brings its script, " + b.Out.Tilde + ". "
	case b.Out != nil:
		return "Its status line doesn't run in the sandbox: its script, " + b.Out.Tilde + ", isn't in ~/.claude. Move it there, or add " + b.OutDir + " to Extra folders. "
	case len(b.Got) == 1:
		return "Its status line runs in the sandbox, with its script " + b.Got[0].Tilde + ". "
	case len(b.Got) > 1:
		var names []string
		for _, s := range b.Got {
			names = append(names, s.Tilde)
		}
		return "Its status line runs in the sandbox, with its scripts " + andWords(names) + ". "
	}
	return "Its status line runs in the sandbox. "
}

func copyScripts(cfg sandbox.MacConfig, known bool) []string {
	if !known || cfg.SharedFolder == "" {
		return nil
	}
	if cfg.Copy.Filled {
		return cfg.Copy.Scripts
	}
	var out []string
	for _, s := range statusline.Pick(cfg.StatusLine.Scripts, claudeParts, nil).Mount {
		out = append(out, s.Rel)
	}
	return out
}

func copyLineWords(cfg sandbox.MacConfig, known bool) string {
	if !known || cfg.StatusLine.Command == "" {
		return ""
	}
	if cfg.SharedFolder == "" || cfg.Copy.Filled && !cfg.Copy.Recorded {
		return "The copy was filled before bento brought the status line: it doesn't run here. "
	}
	return ""
}

func homeAbs(home, p string) string {
	switch {
	case home == "":
		return p
	case p == "~":
		return home
	case strings.HasPrefix(p, "~/"):
		return home + p[1:]
	}
	return p
}

func keptIn(dir, below string) string {
	if dir == "" {
		return "bento's cache"
	}
	return dir + "/" + below
}

func conversationsWords(worktrees core.WorktreesMode, space string) string {
	return "Conversations stay in ~/.claude/projects on this Mac: " + whoReads(worktrees, space)
}

func whoReads(worktrees core.WorktreesMode, space string) string {
	if worktrees == core.WorktreesHidden {
		return "each agent reads and writes only its own worktree's, as Other worktrees is Hidden."
	}
	return "agents in " + space + " read and write those of all its worktrees, removed ones too."
}

func SkillsWords(m core.SkillsMode, codex bool, space string, cfg sandbox.MacConfig, known bool) string {
	own, agent, rest := ".claude/skills", "Claude Code", "~/.claude"
	if codex {
		own, agent, rest = ".agents/skills", "Codex", "~/.codex"
	}
	if m == core.SkillsOff {
		return "No skills from this Mac. The project's own, " + own + " in the worktree, are always there."
	}
	what := claudeSkills(cfg.ClaudeSkills, known)
	where := "in ~/.claude/skills and, through its links, in ~/.agents/skills"
	if codex {
		what = codexSkills(cfg.AgentsSkills, cfg.CodexSkills, known)
		where = "in ~/.agents/skills and ~/.codex/skills"
	}
	if m == core.SkillsWrite {
		return "Read and write: " + what + " Agents in " + space + " can change, add and delete skills " + where + " on this Mac; Claude Code and Codex on this Mac use what they change. The rest of " + rest + " stays as Home config says."
	}
	return "Read-only, as they are now on this Mac: " + what + " " + agent + " on this Mac sees the same."
}

func claudeSkills(s sandbox.SkillNames, known bool) string {
	if !known {
		return "~/.claude/skills and where its links lead."
	}
	out := folderSkills(kitOr(s.Folder, "~/.claude/skills"), s.Names) + "."
	switch {
	case s.Linked > 0 && s.LinkedInto != "":
		out += fmt.Sprintf(" %d of them %s links into %s: where they lead comes too.", s.Linked, isAre(s.Linked), s.LinkedInto)
	case s.Linked > 0:
		out += fmt.Sprintf(" %d of them %s links: where they lead comes too.", s.Linked, isAre(s.Linked))
	}
	return out
}

func codexSkills(agents, own sandbox.SkillNames, known bool) string {
	if !known {
		return "~/.agents/skills and ~/.codex/skills."
	}
	out := folderSkills(kitOr(agents.Folder, "~/.agents/skills"), agents.Names) + "; "
	if len(own.Names) == 0 {
		return out + kitOr(own.Folder, "~/.codex/skills") + " has none of yours."
	}
	return out + folderSkills(kitOr(own.Folder, "~/.codex/skills"), own.Names) + "."
}

func folderSkills(folder string, names []string) string {
	switch n := len(names); {
	case n == 0:
		return folder + ", empty now"
	case n == 1:
		return folder + ", 1 skill: " + names[0]
	case n > 8:
		return fmt.Sprintf("%s, %d skills: %s and %d more", folder, n, strings.Join(names[:6], ", "), n-6)
	default:
		return fmt.Sprintf("%s, %d skills: %s", folder, n, strings.Join(names, ", "))
	}
}

func partsOr(parts []string, known bool, all ...string) []string {
	if !known {
		return all
	}
	return append([]string(nil), parts...)
}

func listWords(parts []string, sep string) string { return strings.Join(parts, sep) }

func andWords(parts []string) string {
	if len(parts) < 2 {
		return strings.Join(parts, "")
	}
	return strings.Join(parts[:len(parts)-1], ", ") + " and " + parts[len(parts)-1]
}

func isAre(n int) string {
	if n == 1 {
		return "is"
	}
	return "are"
}
