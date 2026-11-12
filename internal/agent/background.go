package agent

import (
	"path"
	"strings"
)

const shellSnapshot = "/shell-snapshots/snapshot-"

func BackgroundShells(procs [][]string) int {
	return len(BackgroundShellCommands(procs))
}

func BackgroundShellCommands(procs [][]string) []string {
	var cmds []string
	seen := map[string]bool{}
	for _, argv := range procs {
		if len(argv) < 3 || argv[1] != "-c" || !strings.Contains(argv[2], shellSnapshot) {
			continue
		}
		switch path.Base(argv[0]) {
		case "sh", "bash", "zsh", "-sh", "-bash", "-zsh":
		default:
			continue
		}
		key := strings.Join(argv, "\x00")
		if seen[key] {
			continue
		}
		seen[key] = true
		cmds = append(cmds, evalCommand(argv[2]))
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
		if !strings.HasPrefix(rest, `\''`) {
			return b.String()
		}
		b.WriteByte('\'')
		rest = rest[len(`\''`):]
	}
}
