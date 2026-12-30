package core

import (
	"slices"
	"strings"
)

type CommandLine struct {
	Text        string
	Why         string
	Setting     string
	Depth       int
	Env         bool
	Ephemeral   bool
	CompareText string
}

func CommandLineKey(l CommandLine) string {
	if l.CompareText != "" {
		return l.CompareText
	}
	return l.Text
}

const (
	CommandFromAgents     = "agents"
	CommandFromSandboxing = "sandboxing"
	CommandFromMCP        = "mcp"
	CommandFromAccounts   = "accounts"
	CommandFromTask       = "task"
	CommandFromEffort     = "effort"
	CommandFromAnalytics  = "analytics"
)

func CommandSettingWords(setting string) string {
	switch setting {
	case CommandFromAgents:
		return "Space Settings › Agent"
	case CommandFromEffort:
		return "Space Settings › Agent › Effort"
	case CommandFromSandboxing:
		return "Space Settings › Sandbox"
	case CommandFromMCP:
		return "Space Settings › MCP and permissions"
	case CommandFromAccounts:
		return "Settings › Accounts"
	case CommandFromTask:
		return "the task"
	case CommandFromAnalytics:
		return "Settings › Analytics"
	}
	return "always"
}

type SetPaneCommand struct {
	PaneID  ID
	Lines   []CommandLine
	Wrapped bool
	Bento   string
}

func (SetPaneCommand) isCommand() {}

func CommandText(lines []CommandLine) string {
	var b strings.Builder
	for _, l := range lines {
		b.WriteString(strings.Repeat("  ", l.Depth) + l.Text + "\n")
	}
	return b.String()
}

func CommandOf(lines []CommandLine, setting string) []CommandLine {
	var out []CommandLine
	for _, l := range lines {
		if l.Setting == setting && !l.Ephemeral {
			out = append(out, l)
		}
	}
	return out
}

func CommandDiff(have, want []CommandLine, setting string) (added, removed []CommandLine) {
	h, w := CommandOf(have, setting), CommandOf(want, setting)
	for _, l := range w {
		if !slices.ContainsFunc(h, func(x CommandLine) bool { return CommandLineKey(x) == CommandLineKey(l) }) {
			added = append(added, l)
		}
	}
	for _, l := range h {
		if !slices.ContainsFunc(w, func(x CommandLine) bool { return CommandLineKey(x) == CommandLineKey(l) }) {
			removed = append(removed, l)
		}
	}
	return added, removed
}

func CommandDiffers(a, b []CommandLine) (CommandLine, bool) {
	key := CommandLineKey
	for _, l := range a {
		if l.Ephemeral || l.Setting == "" && sessionLine(l.Text) {
			continue
		}
		if !slices.ContainsFunc(b, func(x CommandLine) bool { return !x.Ephemeral && key(x) == key(l) }) {
			return l, true
		}
	}
	for _, l := range b {
		if l.Ephemeral || l.Setting == "" && sessionLine(l.Text) {
			continue
		}
		if !slices.ContainsFunc(a, func(x CommandLine) bool { return !x.Ephemeral && key(x) == key(l) }) {
			return l, true
		}
	}
	return CommandLine{}, false
}

func CommandChanges(have, want []CommandLine) (added, removed []CommandLine) {
	anew := func(l CommandLine) bool { return l.Ephemeral || l.Setting == "" && sessionLine(l.Text) }
	in := func(lines []CommandLine, l CommandLine) bool {
		return slices.ContainsFunc(lines, func(x CommandLine) bool { return !x.Ephemeral && CommandLineKey(x) == CommandLineKey(l) })
	}
	for _, l := range want {
		if !anew(l) && !in(have, l) {
			added = append(added, l)
		}
	}
	for _, l := range have {
		if !anew(l) && !in(want, l) {
			removed = append(removed, l)
		}
	}
	return added, removed
}

func sessionLine(text string) bool {
	for _, p := range []string{"--session-id ", "--resume ", "resume ", "BENTO_SESSION_ID=", "BENTO_PANE_ID=", "BENTO_RESUME=", "BENTO_HOOK_URL=", "BENTO_CODEX_SIGN_IN="} {
		if strings.HasPrefix(text, p) {
			return true
		}
	}
	return text == "--fork-session"
}

type CommandInputs struct {
	MCP                 *MCPSettings
	Agent, SandboxAgent *string
}

func (c CommandInputs) Zero() bool { return c.MCP == nil && c.Agent == nil && c.SandboxAgent == nil }

func (c CommandInputs) Key() string {
	var b strings.Builder
	if c.MCP != nil {
		b.WriteString("mcp:" + string(c.MCP.Through))
		if c.MCP.NoHold {
			b.WriteString(":nohold")
		}
		for _, k := range sortedKeys(serverWords(c.MCP.Servers)) {
			b.WriteString(":" + k + "=" + serverWords(c.MCP.Servers)[k])
		}
	}
	if c.Agent != nil {
		b.WriteString("\x00agent:" + *c.Agent)
	}
	if c.SandboxAgent != nil {
		b.WriteString("\x00sandbox:" + *c.SandboxAgent)
	}
	return b.String()
}

func serverWords(m map[string]MCPServerSetting) map[string]string {
	out := make(map[string]string, len(m))
	for k, v := range m {
		out[k] = string(v.Through) + "/" + string(v.Hold)
	}
	return out
}
