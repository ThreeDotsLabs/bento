package core

import (
	"path"
	"slices"
	"strings"
)

func ShellTool(argv []string) string {
	prog, _ := toolProgram(argv)
	if prog == "" {
		return ""
	}
	if t, ok := shellTools[prog]; ok {
		return t
	}
	return shellTools[strings.TrimRight(prog, "0123456789.")]
}

func ShellAgent(argv []string) AgentKind {
	kind, _ := shellAgent(toolProgram(argv))
	return kind
}

func shellAgent(prog string, args []string) (AgentKind, []string) {
	if (prog == "node" || prog == "bun") && len(args) > 0 {
		prog, args = strings.TrimSuffix(path.Base(args[0]), ".cjs"), args[1:]
	}
	switch k := AgentKind(prog); k {
	case AgentClaude, AgentCodex, AgentOpencode:
		return k, args
	}
	return "", nil
}

func toolProgram(argv []string) (string, []string) {
	for len(argv) > 0 {
		prog := path.Base(argv[0])
		args := argv[1:]
		switch prog {
		case "sudo", "doas", "time", "nice", "nohup", "exec", "command", "env":
			argv = skipWrapperArgs(prog, args)
			continue
		case "uv", "poetry", "pipenv":
			if len(args) > 0 && args[0] == "run" {
				argv = args[1:]
				continue
			}
		}
		return prog, args
	}
	return "", nil
}

func skipWrapperArgs(prog string, args []string) []string {
	valued := map[string][]string{
		"sudo": {"-u", "-g", "-C", "-D", "-h", "-p", "-r", "-t", "-U"},
		"doas": {"-u", "-C"},
		"nice": {"-n"},
		"env":  {"-u", "-C", "-S"},
	}[prog]
	for len(args) > 0 {
		a := args[0]
		switch {
		case a == "--":
			return args[1:]
		case slices.Contains(valued, a):
			args = args[min(2, len(args)):]
		case strings.HasPrefix(a, "-"):
			args = args[1:]
		case prog == "env" && strings.Contains(a, "="):
			args = args[1:]
		default:
			return args
		}
	}
	return nil
}

func ShellTools() []string {
	var names []string
	for _, t := range shellTools {
		if !slices.Contains(names, t) {
			names = append(names, t)
		}
	}
	slices.Sort(names)
	return names
}

var shellTools = map[string]string{
	"nvim": "neovim", "vim": "vim", "vi": "vim", "emacs": "gnuemacs", "hx": "helix",
	"go": "go", "node": "nodedotjs", "deno": "deno", "bun": "bun", "bunx": "bun",
	"python": "python", "ipython": "python", "pytest": "python",
	"ruby": "ruby", "irb": "ruby", "bundle": "ruby", "rails": "ruby",
	"cargo": "rust", "rustc": "rust", "php": "php", "composer": "php",
	"elixir": "elixir", "iex": "elixir", "mix": "elixir", "swift": "swift",
	"kotlin": "kotlin", "kotlinc": "kotlin", "dotnet": "dotnet", "lua": "lua", "luajit": "lua", "zig": "zig",
	"npm": "npm", "npx": "npm", "pnpm": "pnpm", "yarn": "yarn", "gradle": "gradle", "gradlew": "gradle", "cmake": "cmake",
	"docker": "docker", "docker-compose": "docker", "kubectl": "kubernetes", "k9s": "kubernetes",
	"terraform": "terraform", "gcloud": "googlecloud", "ansible": "ansible", "ansible-playbook": "ansible",
	"git": "git", "lazygit": "git", "tig": "git", "gh": "github",
	"psql": "postgresql", "pgcli": "postgresql", "mysql": "mysql", "redis-cli": "redis", "sqlite3": "sqlite",
}

func (r ShellRun) Endless() bool {
	if r.None() {
		return false
	}
	if r.FullScreen {
		return true
	}
	prog, args := toolProgram(r.Argv)
	if kind, given := shellAgent(prog, args); kind != "" {
		return !slices.ContainsFunc(given, func(a string) bool { return slices.Contains(agentRuns[kind], a) })
	}
	switch {
	case prog == "":
		return false
	case slices.Contains(endlessPrograms, prog):
		return true
	case slices.Contains(sessionClients, prog):
		return !slices.ContainsFunc(args, func(a string) bool { return slices.Contains(clientRuns, a) })
	case slices.Contains(repls, strings.TrimRight(prog, "0123456789.")):
		return len(args) == 0
	}
	follows := prog == "tail" || prog == "journalctl" || slices.Contains(args, "logs")
	detached := slices.ContainsFunc(args, func(a string) bool { return a == "-d" || a == "--detach" })
	for _, a := range args {
		switch {
		case slices.Contains(serveWords, a):
			return true
		case a == "up" && !detached:
			return true
		case a == "--follow" || a == "--watch":
			return true
		case follows && (a == "-f" || a == "-F"):
			return true
		}
	}
	return false
}

var (
	endlessPrograms = []string{"watch", "nodemon", "ngrok", "k9s", "lazygit", "tig", "top", "htop", "btop", "less", "more", "man"}
	sessionClients  = []string{"psql", "pgcli", "mysql", "redis-cli", "sqlite3", "mongosh", "ssh", "mosh"}
	clientRuns      = []string{"-c", "--command", "-e", "--execute", "-f", "--file"}
	agentRuns       = map[AgentKind][]string{
		AgentClaude:   {"-p", "--print"},
		AgentCodex:    {"exec", "e", "review"},
		AgentOpencode: {"run"},
	}
	repls      = []string{"python", "ipython", "node", "deno", "bun", "irb", "iex", "lua", "luajit", "php"}
	serveWords = []string{"dev", "serve", "server", "start", "watch"}
)
