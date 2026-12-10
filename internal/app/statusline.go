package app

import (
	"path/filepath"
	"slices"

	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/inspect"
	"github.com/ThreeDotsLabs/bento/internal/statusline"
)

func (a *App) sandboxStatusLine(space string, sb core.Sandbox, macHome, claudeHome string) statusline.Line {
	l := statusline.Line{Space: space}
	switch sb.Home {
	case core.HomeLive:
		if b, err := a.Files.ReadFile(filepath.Join(claudeHome, "settings.json")); err == nil {
			l.Command = statusline.Command(b)
			l.Need = statusline.Needs(inspect.StatusMac(a.Files, macHome, claudeHome).Read(l.Command), "")
		}
	case core.HomeShared:
		if c, ok := a.sharedStatusLine(); ok {
			l.Command = statusline.Rewrite(c.Command, macHome, claudeHome, sandbox.ClaudeConfigIn("$HOME"))
			l.Need = c.Need
		}
	}
	return l
}

func (a *App) statusLineMounts(sb core.Sandbox, macHome, claudeHome string) []sandbox.HomeEntry {
	if sb.Home != core.HomeLive {
		return nil
	}
	got := a.statusLineBrought(sb, macHome, claudeHome)
	var out []sandbox.HomeEntry
	for _, s := range got.Mount {
		out = append(out, sandbox.HomeEntry{Name: s.Rel, Source: s.Source})
	}
	return out
}

func (a *App) statusLineBrought(sb core.Sandbox, macHome, claudeHome string) statusline.Brought {
	b, err := a.Files.ReadFile(filepath.Join(claudeHome, "settings.json"))
	if err != nil {
		return statusline.Brought{}
	}
	cmd := statusline.Both(statusline.Command(b), statusline.FileSuggestionCommand(b))
	return inspect.StatusMac(a.Files, macHome, claudeHome).Bring(cmd, statusParts(sb), extraFolders(a, sb))
}

func statusParts(sb core.Sandbox) []string {
	parts := slices.Clone(inspect.HomeNames)
	if sb.Skills != core.SkillsOff {
		parts = append(parts, "skills")
	}
	return parts
}

func extraFolders(a *App, sb core.Sandbox) []string {
	var out []string
	for _, m := range sb.Mounts {
		out = append(out, expandPath(a.Files, m.Source))
	}
	return out
}

func (a *App) remEnvStatusLine(space *core.Space, on string) statusline.Line {
	l := statusline.Line{On: on}
	if space == nil {
		return l
	}
	l.Space = space.Name
	if !claudeSyncFor(space.Sandbox).home {
		return l
	}
	macHome, _ := a.Files.UserHomeDir()
	claudeHome, err := a.macClaudeHome()
	if err != nil {
		return l
	}
	if b, err := a.Files.ReadFile(filepath.Join(claudeHome, "settings.json")); err == nil {
		cmd := statusline.Command(b)
		l.Command = statusline.Rewrite(cmd, macHome, claudeHome, remenv.AgentClaudeDir)
		l.Need = statusline.Needs(inspect.StatusMac(a.Files, macHome, claudeHome).Read(cmd), remenv.AgentClaudeDir)
	}
	return l
}

func (a *App) macSandboxLine(space string, sb core.Sandbox, macHome, claudeHome string) (agent.MacSandboxLine, []string) {
	line := agent.MacSandboxLine{Off: sb.Home == core.HomeNone, Space: space}
	if line.Off {
		return line, nil
	}
	b, err := a.Files.ReadFile(filepath.Join(claudeHome, "settings.json"))
	if err != nil {
		return line, nil
	}
	mac := inspect.StatusMac(a.Files, macHome, claudeHome)
	line.Scripts = statusline.Had(mac.Read(statusline.Command(b)))
	var reads []string
	for _, s := range a.statusLineBrought(sb, macHome, claudeHome).Mount {
		reads = append(reads, s.Path)
		if s.Source != s.Path {
			reads = append(reads, s.Source)
		}
	}
	return line, reads
}
