package agent

import (
	"path"
	"strings"
)

func Pushed(e Event) bool {
	return e.Hook == HookPostToolUse && e.ToolName == "Bash" && IsGitPush(e.ToolCommand)
}

func WroteToGitHub(e Event) bool {
	return e.Hook == HookPostToolUse && e.ToolName == "Bash" && IsGHWrite(e.ToolCommand)
}

func IsGHWrite(line string) bool {
	split := func(r rune) bool { return r == ';' || r == '&' || r == '|' || r == '\n' || r == '(' || r == ')' }
	for _, cmd := range strings.FieldsFunc(line, split) {
		w := strings.Fields(cmd)
		for len(w) > 0 && strings.Contains(w[0], "=") && !strings.HasPrefix(w[0], "-") {
			w = w[1:]
		}
		if len(w) >= 3 && path.Base(w[0]) == "gh" && w[1] == "pr" && (w[2] == "create" || w[2] == "merge") {
			return true
		}
	}
	return false
}

func Committing(e Event) bool {
	return (e.Hook == HookPreToolUse || e.Hook == HookPostToolUse) && e.ToolName == "Bash" && IsGitCommitting(e.ToolCommand)
}

func IsGitCommitting(line string) bool {
	split := func(r rune) bool { return r == ';' || r == '&' || r == '|' || r == '\n' || r == '(' || r == ')' }
	for _, cmd := range strings.FieldsFunc(line, split) {
		switch gitSubcommand(strings.Fields(cmd)) {
		case "commit", "merge", "pull", "cherry-pick", "revert", "rebase", "am":
			return true
		}
	}
	return false
}

func IsGitPush(line string) bool {
	split := func(r rune) bool { return r == ';' || r == '&' || r == '|' || r == '\n' || r == '(' || r == ')' }
	for _, cmd := range strings.FieldsFunc(line, split) {
		if gitSubcommand(strings.Fields(cmd)) == "push" {
			return true
		}
	}
	return false
}

func gitSubcommand(words []string) string {
	for len(words) > 0 && strings.Contains(words[0], "=") && !strings.HasPrefix(words[0], "-") {
		words = words[1:]
	}
	if len(words) == 0 || path.Base(words[0]) != "git" {
		return ""
	}
	for i := 1; i < len(words); i++ {
		w := words[i]
		switch {
		case w == "-C" || w == "-c" || w == "--git-dir" || w == "--work-tree" || w == "--namespace":
			i++
		case strings.HasPrefix(w, "-"):
		default:
			return w
		}
	}
	return ""
}
