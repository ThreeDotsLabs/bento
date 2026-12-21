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
			return "Empty Codex state for " + space + " alone, stored in " + keptIn(cfg.CodexStates, spaceID) + ". Nothing from ~/.codex on this Mac except its skills (configured under Skills from your home folder). Changes its agents make stay in this space."
		}
		state := "Codex state for " + space + " alone, stored in " + keptIn(cfg.CodexStates, spaceID) + "."
		if h == core.HomeShared {
			state = "Codex state shared across spaces that use this option, stored in " + keptIn(cfg.CodexStates, "shared") + "."
		}
		return state + " Read-only from ~/.codex on this Mac: " + listWords(partsOr(cfg.CodexParts, known, "AGENTS.md", "rules", "prompts", "plugins", "agents"), ", ") + ", and config.toml without sign-in or model keys. " + offeredWords(true)
	}
	live := "Read-only from ~/.claude on this Mac: " + listWords(partsOr(cfg.ClaudeParts, known, claudeParts...), ", ") + ", and settings.json without hooks, permissions, MCP servers, or env. " + offeredWords(false) + " "
	if h != core.HomeNone {
		live += statusLineWords(sb, cfg, known)
	}
	switch {
	case h == core.HomeNone && mac:
		return "Empty Claude Code config for " + space + " alone, stored in " + keptIn(cfg.MacSandbox, spaceID+"/claude") + ". Nothing from ~/.claude on this Mac except its skills (configured under Skills from your home folder). Conversations stay here, separate from ~/.claude/projects. Changes its agents make stay in this space."
	case h == core.HomeNone:
		return "Empty Claude Code config in a volume for " + space + ". Nothing from ~/.claude on this Mac except its skills (configured under Skills from your home folder). Changes its agents make stay in this space."
	case h == core.HomeShared && mac:
		return "The Mac sandbox doesn't make a copy; its agents use ~/.claude live. " + live + conversationsWords(worktrees, space)
	case h == core.HomeShared:
		where := "Docker's claude_config volume"
		if cfg.SharedFolder != "" {
			where = cfg.SharedFolder
		}
		parts := append(partsOr(cfg.ClaudeParts, known, claudeParts...), "settings.json")
		parts = append(parts, copyScripts(cfg, known)...)
		return "Shared Claude Code config copied once at first start from ~/.claude to " + where + ": " + andWords(parts) + ". Later changes on this Mac don't reach it. " + offeredWords(false) + " " + copyLineWords(cfg, known) + "Conversations aren't copied: they stay in ~/.claude/projects on this Mac, where " + whoReads(worktrees, space)
	}
	return live + conversationsWords(worktrees, space)
}

func offeredWords(codex bool) string {
	if codex {
		return fmt.Sprintf("When its agents set the model, reasoning effort, theme, or %d more, bento offers it for ~/.codex/config.toml; providers, MCP servers, sandbox, and approval policy are never offered.", len(settingsback.CodexKeys)-3)
	}
	return fmt.Sprintf("When its agents set the model, effort, autocompact, theme, or %d more, bento offers it for ~/.claude/settings.json; hooks, permissions, env, and commands are never offered.", len(settingsback.ClaudeKeys)-5)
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
		return "Status line disabled in the sandbox: bento doesn't mount its script, " + b.Out.Tilde + ". "
	case b.Out != nil:
		return "Status line disabled in the sandbox: " + b.Out.Tilde + " isn't in ~/.claude. Move it there or add " + b.OutDir + " to Extra folders. "
	case len(b.Got) == 1:
		return "Status line runs in the sandbox using " + b.Got[0].Tilde + ". "
	case len(b.Got) > 1:
		var names []string
		for _, s := range b.Got {
			names = append(names, s.Tilde)
		}
		return "Status line runs in the sandbox using " + andWords(names) + ". "
	}
	return "Status line runs in the sandbox. "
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
		return "This copy was created before bento supported status lines, so the status line doesn't run here. "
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
		return "each agent reads and writes only its own worktree's conversations, because Other worktrees is Hidden."
	}
	return "agents in " + space + " read and write conversations from all its worktrees, including removed ones."
}

func SkillsWords(m core.SkillsMode, codex bool, space string, cfg sandbox.MacConfig, known bool) string {
	own, agent, rest := ".claude/skills", "Claude Code", "~/.claude"
	if codex {
		own, agent, rest = ".agents/skills", "Codex", "~/.codex"
	}
	if m == core.SkillsOff {
		return "No skills from this Mac. The project's own " + own + " in the worktree is always available."
	}
	what := claudeSkills(cfg.ClaudeSkills, known)
	where := "in ~/.claude/skills and, through its links, in ~/.agents/skills"
	if codex {
		what = codexSkills(cfg.AgentsSkills, cfg.CodexSkills, known)
		where = "in ~/.agents/skills and ~/.codex/skills"
	}
	if m == core.SkillsWrite {
		return "Read and write: " + what + " Agents in " + space + " can add, edit, and delete skills " + where + " on this Mac; Claude Code and Codex on this Mac use those changes. The rest of " + rest + " follows Home config."
	}
	return "Read-only from this Mac: " + what + " " + agent + " on this Mac sees the same skills."
}

func claudeSkills(s sandbox.SkillNames, known bool) string {
	if !known {
		return "~/.claude/skills and linked targets."
	}
	out := folderSkills(kitOr(s.Folder, "~/.claude/skills"), s.Names) + "."
	switch {
	case s.Linked > 0 && s.LinkedInto != "":
		out += fmt.Sprintf(" %d of them %s links into %s (targets included).", s.Linked, isAre(s.Linked), s.LinkedInto)
	case s.Linked > 0:
		out += fmt.Sprintf(" %d of them %s links (targets included).", s.Linked, isAre(s.Linked))
	}
	return out
}

func codexSkills(agents, own sandbox.SkillNames, known bool) string {
	if !known {
		return "~/.agents/skills and ~/.codex/skills."
	}
	out := folderSkills(kitOr(agents.Folder, "~/.agents/skills"), agents.Names) + "; "
	if len(own.Names) == 0 {
		return out + kitOr(own.Folder, "~/.codex/skills") + " has no skills."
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

func (u *SettingsView) homeLabels(f *SandboxForm) []string {
	if setup := u.spaceSetup(f); setup != nil {
		return setup.HomeLabels
	}
	return HomeConfigLabels(u.spaceRunsCodex(f))
}
