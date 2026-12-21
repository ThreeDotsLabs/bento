package remenv

import (
	"path"
	"regexp"
	"strconv"
	"strings"
)

const (
	ServerRoot    = ".local/share/bento/server"
	StateDir      = ".local/state/bento-server"
	OldStateDir   = ".local/state/bento"
	DockerPut     = ".local/share/bento/docker.json"
	ClaudeRoot    = ".local/share/bento/claude"
	OpencodeRoot  = ".local/share/bento/opencode"
	AgentsRoot    = ".local/share/bento/agents"
	SocketName    = "server.sock"
	ProgramName   = "bento-server"
	UnitDir       = ".config/systemd/user"
	ServiceUnit   = "bento-server.service"
	SocketUnit    = "bento-server.socket"
	InstallIDName = "install-id"
	RunningName   = "running.json"
	ReceiptName   = "receipt.json"
	LogName       = "server.log"
)

func RevisionDir(rev uint64) string { return path.Join(ServerRoot, "r"+strconv.FormatUint(rev, 10)) }

func ProgramPath(rev uint64) string { return path.Join(RevisionDir(rev), ProgramName) }

func SocketPath() string { return path.Join(StateDir, SocketName) }

func Tilde(rel string) string { return "~/" + rel }

const SocketUnitText = `[Unit]
Description=bento's server, put here by bento

[Socket]
ListenStream=%h/.local/state/bento-server/server.sock
SocketMode=0600
DirectoryMode=0700

[Install]
WantedBy=sockets.target
`

func ServiceUnitText(prog, home string) string {
	exec := prog
	if rel, ok := strings.CutPrefix(prog, strings.TrimSuffix(home, "/")+"/"); ok && home != "" {
		exec = "%h/" + unitEscape(rel)
	} else {
		exec = unitEscape(prog)
	}
	return `[Unit]
Description=bento's server, put here by bento
Requires=bento-server.socket
StartLimitIntervalSec=300
StartLimitBurst=10

[Service]
ExecStart="` + exec + `" serve
Restart=on-failure
RestartSec=2
`
}

func unitEscape(p string) string {
	return strings.NewReplacer(`%`, `%%`, `\`, `\\`, `"`, `\"`).Replace(p)
}

func OpencodePath(version string) string { return path.Join(OpencodeRoot, version, "opencode") }

func ClaudePath(version string) string { return path.Join(ClaudeRoot, version, "claude") }

const CodexRoot = ".local/share/bento/codex"

func CodexPath(version string) string { return path.Join(CodexRoot, version, "codex") }

const ShareRoot = ".local/share/bento"

var ServerShareNames = []string{"server", "claude", "opencode", "codex", "agents"}

const LingerMarkName = "linger-by-bento"

var OldStateNames = []string{InstallIDName, RunningName, SocketName, LogName, LingerMarkName, "docker-config", "download", "probe"}

const CodexHelperName = "codex-code-mode-host"

func CodexHelperPath(version string) string { return path.Join(CodexRoot, version, CodexHelperName) }

const AgentServerPath = "/opt/bento/bento-server"

const AgentPasteDir = "/home/agent/.claude/bento-paste"

const AgentSessionsDir = "/opt/bento/claude-sessions"

const AgentClaudeDir = "/home/agent/.claude"

const (
	AgentStartSettings = "/home/agent/.bento-start/settings.json"
	AgentStartMCP      = "/home/agent/.bento-start/mcp.json"
)

const AgentStartOpencode = "/home/agent/.bento-start/opencode.json"

const AgentCodexHome = AgentClaudeDir + "/codex"

func AgentCodexProfile(name string) string {
	if !codexProfileName.MatchString(name) {
		return ""
	}
	return path.Join(AgentCodexHome, name+".config.toml")
}

func CodexProfileOf(p string) string {
	dir, file := path.Split(p)
	name, ok := strings.CutSuffix(file, ".config.toml")
	if !ok || path.Clean(dir) != AgentCodexHome || !codexProfileName.MatchString(name) {
		return ""
	}
	return name
}

var codexProfileName = regexp.MustCompile(`^bento-[0-9a-f]{16}$`)

func AgentConfigDir(home, name string) string { return path.Join(home, AgentsRoot, name) }
