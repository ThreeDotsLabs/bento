package agent

import (
	"path"
	"slices"
	"strings"
)

func Pushed(e Event) bool {
	return e.Hook == HookPostToolUse && !e.Failed && e.ToolName == "Bash" && IsGitPush(e.ToolCommand)
}

func WroteToGitHub(e Event) bool {
	return e.Hook == HookPostToolUse && !e.Failed && e.ToolName == "Bash" && IsGHWrite(e.ToolCommand)
}

var hostCLIs = map[string]string{"gh": "pr", "glab": "mr"}

func IsGHWrite(line string) bool {
	split := func(r rune) bool { return r == ';' || r == '&' || r == '|' || r == '\n' || r == '(' || r == ')' }
	for _, cmd := range strings.FieldsFunc(line, split) {
		w := strings.Fields(cmd)
		for len(w) > 0 && strings.Contains(w[0], "=") && !strings.HasPrefix(w[0], "-") {
			w = w[1:]
		}
		if len(w) < 3 {
			continue
		}
		if noun, ok := hostCLIs[path.Base(w[0])]; ok && w[1] == noun && (w[2] == "create" || w[2] == "merge") {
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

func IsGitWrite(line string) bool { return len(GitWriteDirs(line, "/")) > 0 }

func GitWriteDirs(line, cwd string) []string {
	var out []string
	split := func(r rune) bool { return r == ';' || r == '&' || r == '|' || r == '\n' || r == '(' || r == ')' }
	for _, cmd := range strings.FieldsFunc(line, split) {
		words := strings.Fields(cmd)
		for i := range words {
			words[i] = strings.Trim(words[i], `"'`)
		}
		if len(words) >= 2 && words[0] == "cd" {
			cwd = joinDir(cwd, words[1])
			continue
		}
		sub, args, dir := gitInvocation(words)
		if sub != "" && gitWrites(sub, args) {
			out = append(out, joinDir(cwd, dir))
		}
	}
	return out
}

func joinDir(cwd, dir string) string {
	if dir == "" || dir == "." {
		return cwd
	}
	if path.IsAbs(dir) || cwd == "" {
		return path.Clean(dir)
	}
	return path.Join(cwd, dir)
}

func gitInvocation(words []string) (sub string, args []string, dir string) {
	for len(words) > 0 && strings.Contains(words[0], "=") && !strings.HasPrefix(words[0], "-") {
		words = words[1:]
	}
	if len(words) == 0 || path.Base(words[0]) != "git" {
		return "", nil, ""
	}
	for i := 1; i < len(words); i++ {
		w := words[i]
		switch {
		case w == "-C" && i+1 < len(words):
			dir = joinDir(dir, words[i+1])
			i++
		case w == "-c" || w == "--git-dir" || w == "--work-tree" || w == "--namespace":
			i++
		case strings.HasPrefix(w, "-"):
		default:
			return w, words[i+1:], dir
		}
	}
	return "", nil, ""
}

func gitWrites(sub string, args []string) bool {
	has := func(opts ...string) bool {
		return slices.ContainsFunc(args, func(a string) bool {
			return slices.ContainsFunc(opts, func(o string) bool { return a == o || strings.HasPrefix(o, "--") && strings.HasPrefix(a, o+"=") })
		})
	}
	listing := func(opts ...string) bool {
		return slices.ContainsFunc(args, func(a string) bool {
			return slices.ContainsFunc(opts, func(o string) bool { return a == o || strings.HasPrefix(a, o) && strings.HasPrefix(o, "--") })
		})
	}
	named := slices.ContainsFunc(args, func(a string) bool { return !strings.HasPrefix(a, "-") })
	switch sub {
	case "commit", "merge", "pull", "cherry-pick", "revert", "rebase", "am", "reset", "update-ref":
		return true
	case "stash":
		return len(args) == 0 || args[0] != "list" && args[0] != "show"
	case "checkout":
		return has("-b", "-B", "--orphan")
	case "switch":
		return has("-c", "-C", "--create", "--force-create", "--orphan")
	case "branch":
		if has("-d", "-D", "--delete", "-m", "-M", "--move", "-c", "-C", "--copy", "-f", "--force", "-u", "--set-upstream-to", "--unset-upstream", "--edit-description", "-t", "--track", "--no-track") {
			return true
		}
		return named && !listing("-l", "--list", "-a", "--all", "-r", "--remotes", "--contains", "--no-contains", "--merged", "--no-merged", "--points-at", "--show-current", "-v", "-vv", "--verbose", "--format", "--sort", "--column")
	case "tag":
		if has("-d", "--delete", "-a", "--annotate", "-s", "--sign", "-m", "--message", "-F", "--file", "-f", "--force", "-u", "--local-user") {
			return true
		}
		return named && !listing("-l", "--list", "-n", "--contains", "--no-contains", "--merged", "--no-merged", "--points-at", "--sort", "--format", "--column", "-v", "--verify")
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
