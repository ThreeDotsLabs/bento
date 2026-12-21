package agent

import (
	"context"
	"encoding/json"
	"os/exec"
	"slices"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/term"
)

type ConciergeLaunch struct {
	FS           files.FS
	AgentKind    core.AgentKind
	Key          AccountKey
	ToolsURL     string
	Files        core.FilesAccess
	Command      string
	SessionID    string
	Resume       bool
	Dir          string
	Shell        string
	HookURL      string
	Hooks        HookTransport
	MCPConfig    string
	UserSettings string
	ManagedMCP   bool
	Tools        []string
	Allowed      []string
	AddDirs      []string
	ExtraArgs    string
	NoTrack      bool
}

var FileTools = []string{"Read", "Grep", "Glob"}

func (l ConciergeLaunch) Args() []string {
	return l.args(Launch{Files: l.FS, HookURL: l.HookURL, Hooks: l.Hooks, UserSettings: l.UserSettings, Key: l.Key}.Settings())
}

func (l ConciergeLaunch) args(settings string) []string {
	var args []string
	if l.Resume {
		args = append(args, "--resume", l.SessionID)
	} else {
		args = append(args, "--session-id", l.SessionID)
	}
	args = append(args, "--settings", withAdditionalDirs(settings, l.AddDirs), "--setting-sources", "project")
	allowed := l.Allowed
	if !l.ManagedMCP {
		args = append(args, "--mcp-config", l.MCPConfig, "--strict-mcp-config")
		allowed = append([]string{"mcp__bento__*"}, l.Allowed...)
	}
	args = append(args, "--tools", strings.Join(l.Tools, ","))
	if len(allowed) > 0 {
		args = append(args, "--allowedTools", strings.Join(allowed, ","))
	}
	return args
}

func withAdditionalDirs(settings string, dirs []string) string {
	if len(dirs) == 0 {
		return settings
	}
	var s map[string]any
	if err := json.Unmarshal([]byte(settings), &s); err != nil || s == nil {
		return settings
	}
	perms, _ := s["permissions"].(map[string]any)
	if perms == nil {
		perms = map[string]any{}
	}
	list, _ := perms["additionalDirectories"].([]any)
	for _, d := range dirs {
		if !slices.Contains(list, any(d)) {
			list = append(list, d)
		}
	}
	perms["additionalDirectories"] = list
	s["permissions"] = perms
	b, _ := json.Marshal(s)
	return string(b)
}

func (l ConciergeLaunch) CommandLine() string {
	if l.controlled() {
		return l.SessionLaunch().Resolve(Provenance{}).Options().Args[1]
	}
	bin := strings.TrimSpace(l.Command)
	if bin == "" || bin == "claude" {
		bin = shellQuote(ResolveClaude(l.FS))
	}
	line := Launch{Files: l.FS, HookURL: l.HookURL, Hooks: l.Hooks, Key: l.Key}.MacKey().Prelude() + bin
	for _, a := range l.Args() {
		line += " " + shellQuote(a)
	}
	if extra := strings.TrimSpace(l.ExtraArgs); extra != "" {
		line += " " + extra
	}
	return line
}

func (l ConciergeLaunch) DisplayLine() string {
	switch l.AgentKind {
	case core.AgentCodex:
		return "codex · restricted tools · bento MCP only · account through bento"
	case core.AgentOpencode:
		return "opencode · bento's tools only · no plugins or settings of yours · bento's accounts or your OpenCode sign-in"
	}
	bin := strings.TrimSpace(l.Command)
	if bin == "" {
		bin = "claude"
	}
	parts := []string{bin}
	args := l.args("")
	for i := 0; i < len(args); i++ {
		a := args[i]
		parts = append(parts, a)
		if i+1 >= len(args) {
			break
		}
		switch a {
		case "--settings":
			elided := "{…hooks…}"
			if len(l.AddDirs) > 0 {
				elided = "{…hooks…, additionalDirectories: " + strings.Join(l.AddDirs, ", ") + "}"
			}
			parts = append(parts, "'"+elided+"'")
			i++
		case "--mcp-config":
			parts = append(parts, "'{…bento…}'")
			i++
		case "--session-id", "--resume":
			id := args[i+1]
			if len(id) > 8 {
				id = id[:8] + "…"
			}
			parts = append(parts, id)
			i++
		default:
			if !strings.HasPrefix(args[i+1], "--") {
				parts = append(parts, shellQuote(args[i+1]))
				i++
			}
		}
	}
	if extra := strings.TrimSpace(l.ExtraArgs); extra != "" {
		parts = append(parts, extra)
	}
	return strings.Join(parts, " ")
}

func (l ConciergeLaunch) Options() term.Options {
	if l.controlled() {
		return l.SessionLaunch().Options()
	}
	shell := l.Shell
	if shell == "" {
		shell = defaultShell(l.FS)
	}
	return term.Options{
		Command: shell,
		Args:    []string{"-lc", l.CommandLine()},
		Dir:     l.Dir,
		Env:     append([]string{"BENTO_HOOKS=http", "BENTO_AGENT=concierge", "BENTO_HOOK_URL=" + l.HookURL}, core.NoTrackEnv(l.NoTrack)...),
	}
}

func (l ConciergeLaunch) controlled() bool {
	return l.AgentKind == core.AgentCodex || l.AgentKind == core.AgentOpencode
}

func (l ConciergeLaunch) SessionLaunch() Launch {
	command := strings.TrimSpace(l.Command)
	if command == "" {
		command = l.AgentKind.Name()
	}
	return Launch{Files: l.FS, AgentKind: l.AgentKind, Command: command, SessionID: l.SessionID, Resume: l.Resume, Dir: l.Dir, Shell: l.Shell,
		PaneID: core.CallerConcierge, HookURL: l.HookURL, Hooks: l.Hooks, Key: l.Key, ToolsURL: l.ToolsURL, MCPConfig: l.MCPConfig,
		Restricted: true, ProjectFiles: l.Files, NoTrack: l.NoTrack}
}

func CheckProvider(fsys files.FS, kind core.AgentKind, command string) CheckResult {
	switch kind {
	case core.AgentCodex:
	case core.AgentOpencode:
		res := CheckOpencode(fsys, command)
		res.Restrictable = res.Found && res.Err == "" && (strings.TrimSpace(command) == "" || IsBareOpencode(command))
		return res
	default:
		return CheckClaude(fsys, command)
	}
	if command != "" && !IsBareCodex(command) {
		return CheckResult{Found: true, Restrictable: true, Version: command}
	}
	bin := strings.TrimSpace(command)
	if bin == "" || bin == "codex" {
		bin = ResolveCodex(fsys)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	version, err := exec.CommandContext(ctx, bin, "--version").Output()
	if err != nil {
		return CheckResult{Err: "Codex could not report its version"}
	}
	help, err := exec.CommandContext(ctx, bin, "--help").Output()
	return CheckResult{Found: true, Version: strings.TrimSpace(string(version)), Restrictable: err == nil && strings.Contains(string(help), "--remote")}
}

type CheckResult struct {
	Found        bool
	Version      string
	Restrictable bool
	NoEffort     bool
	NoFork       bool
	Missing      bool
	Err          string
}

func CheckClaude(fsys files.FS, command string) CheckResult {
	command = strings.TrimSpace(command)
	if command != "" && command != "claude" && !IsBareClaude(command) {
		return CheckResult{Found: true, Restrictable: true, Version: command}
	}
	bin := command
	if bin == "" || bin == "claude" {
		bin = ResolveClaude(fsys)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, bin, "--version").Output()
	if err != nil {
		return CheckResult{Err: err.Error()}
	}
	res := CheckResult{Found: true, Version: strings.TrimSpace(strings.SplitN(string(out), "\n", 2)[0])}
	help, err := exec.CommandContext(ctx, bin, "--help").Output()
	if err != nil {
		res.Err = err.Error()
		return res
	}
	res.Restrictable = strings.Contains(string(help), "--tools ") && strings.Contains(string(help), "--strict-mcp-config")
	res.NoEffort = !strings.Contains(string(help), "--effort")
	res.NoFork = !strings.Contains(string(help), "--fork-session")
	return res
}
