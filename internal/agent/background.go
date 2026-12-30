package agent

import (
	"path"
	"slices"
	"strings"
)

const (
	shellSnapshot = "/shell-snapshots/snapshot-"
	hiddenCommand = `\eval "\builtin unset -v __CLAUDE_CC_COMMAND_TEXT;`
)

type ShellProc struct {
	Pid, Parent int
	Argv        []string
}

func (p ShellProc) isBashTool() bool {
	if len(p.Argv) < 3 || p.Argv[1] != "-c" {
		return false
	}
	switch path.Base(p.Argv[0]) {
	case "sh", "bash", "zsh", "-sh", "-bash", "-zsh":
	default:
		return false
	}
	return strings.Contains(p.Argv[2], shellSnapshot) || strings.HasPrefix(p.Argv[2], hiddenCommand)
}

func BackgroundShellCommands(procs []ShellProc) []string {
	shells := map[int][]string{}
	for _, p := range procs {
		if p.isBashTool() {
			shells[p.Pid] = p.Argv
		}
	}
	var cmds []string
	for _, p := range procs {
		if !p.isBashTool() {
			continue
		}
		if parent, ok := shells[p.Parent]; ok && slices.Equal(parent, p.Argv) {
			continue
		}
		cmds = append(cmds, evalCommand(p.Argv[2]))
	}
	return cmds
}

func evalCommand(script string) string {
	const mark = "eval '"
	i := strings.LastIndex(script, mark)
	if i < 0 {
		return ""
	}
	var b strings.Builder
	rest := script[i+len(mark):]
	for {
		end := strings.IndexByte(rest, '\'')
		if end < 0 {
			return ""
		}
		b.WriteString(rest[:end])
		rest = rest[end+1:]
		after, ok := strings.CutPrefix(rest, `\''`)
		if !ok {
			after, ok = strings.CutPrefix(rest, `"'"'`)
		}
		if !ok {
			return b.String()
		}
		b.WriteByte('\'')
		rest = after
	}
}
