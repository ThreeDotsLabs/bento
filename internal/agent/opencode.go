package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/mcp"
	"github.com/ThreeDotsLabs/bento/internal/term"
	"github.com/junegunn/go-shellwords"
)

const OpencodeMinVersion = "2.4.0"

func ResolveOpencode(fsys files.FS) string {
	if p := fsys.Getenv("BENTO_OPENCODE"); p != "" {
		return p
	}
	if home, err := fsys.UserHomeDir(); err == nil {
		for _, dir := range OpencodeInstallDirs(home) {
			p := filepath.Join(dir, "opencode")
			if st, err := fsys.Stat(p); err == nil && !st.IsDir() {
				return p
			}
		}
	}
	if p, err := lookPath(fsys, "opencode"); err == nil {
		return absIn(fsys, p)
	}
	return "opencode"
}

func OpencodeInstallDirs(home string) []string {
	return []string{filepath.Join(home, ".opencode", "bin"), filepath.Join(home, ".local", "bin")}
}

func IsBareOpencode(command string) bool {
	command = strings.TrimSpace(command)
	return command == "opencode" || filepath.Base(command) == "opencode" && !strings.ContainsAny(command, " \t")
}

type OpencodeStart struct {
	Program string
	Auto    bool
	Server  []string
}

func ParseOpencodeCommand(command string) (OpencodeStart, bool) {
	args, ok := commandWords(command)
	if !ok || filepath.Base(args[0]) != "opencode" {
		return OpencodeStart{}, false
	}
	return opencodeFlags(args)
}

func opencodeFlags(args []string) (OpencodeStart, bool) {
	t, ok := ParseTypedOpencode(args[1:])
	if !ok || t.Folder != "" || t.Continue || t.Session != "" || t.Prompt != "" {
		return OpencodeStart{}, false
	}
	return OpencodeStart{Program: args[0], Auto: t.Auto, Server: t.Screen}, true
}

func commandWords(command string) ([]string, bool) {
	p := shellwords.NewParser()
	p.ParseEnv, p.ParseBacktick = false, false
	args, err := p.Parse(command)
	return args, err == nil && p.Position == -1 && len(args) > 0
}

func (o OpencodeStart) Env() []string {
	var env []string
	for i := 0; i < len(o.Server); i++ {
		switch o.Server[i] {
		case "--print-logs":
			env = append(env, "OPENCODE_PRINT_LOGS=1")
		case "--log-level":
			if i+1 < len(o.Server) {
				i++
				env = append(env, "OPENCODE_LOG_LEVEL="+o.Server[i])
			}
		}
	}
	return env
}

func OpencodeAsTypedWhy(command string) string {
	args, ok := commandWords(command)
	if !ok || filepath.Base(args[0]) != "opencode" {
		return ""
	}
	if _, ok := opencodeFlags(args); ok {
		return ""
	}
	return opencodeAsTyped
}

const opencodeAsTyped = "it runs as typed, without bento's status and tools: bento runs opencode itself only with --auto, --log-level and --print-logs"

func OpencodeVersion(line string) (version string, ok bool) {
	for _, word := range strings.Fields(line) {
		word = strings.TrimPrefix(word, "v")
		if _, _, ok := semver(word); ok {
			return word, true
		}
	}
	return "", false
}

func OpencodeTooOld(version string) string {
	have, _, ok := semver(version)
	if !ok {
		return ""
	}
	want, _, _ := semver(OpencodeMinVersion)
	if compareSemver(have, want) >= 0 {
		return ""
	}
	return fmt.Sprintf("OpenCode %s is too old: bento runs %s or later", version, OpencodeMinVersion)
}

func semver(s string) (nums [3]int, rest string, ok bool) {
	core, rest, _ := strings.Cut(s, "-")
	parts := strings.Split(core, ".")
	if len(parts) != 3 {
		return nums, "", false
	}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return nums, "", false
		}
		nums[i] = n
	}
	return nums, rest, true
}

func compareSemver(a, b [3]int) int {
	for i := range a {
		if a[i] != b[i] {
			if a[i] < b[i] {
				return -1
			}
			return 1
		}
	}
	return 0
}

func CheckOpencode(fsys files.FS, command string) CheckResult {
	command = strings.TrimSpace(command)
	o, ok := ParseOpencodeCommand(command)
	if command != "" && !ok {
		return CheckResult{Found: true, Version: command}
	}
	bin := o.Program
	if bin == "" || bin == "opencode" {
		bin = ResolveOpencode(fsys)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, bin, "--version").Output()
	if err != nil {
		return CheckResult{Err: "OpenCode could not report its version", Missing: term.IsMissingProgram(err)}
	}
	line := strings.TrimSpace(strings.SplitN(string(out), "\n", 2)[0])
	res := CheckResult{Found: true, Version: line}
	if v, ok := OpencodeVersion(line); ok {
		res.Version = v
		res.Err = OpencodeTooOld(v)
	}
	return res
}

func (l Launch) opencodeConfig() (string, error) {
	config := map[string]any{}
	servers := OpencodeMCPServers(l.MCPConfig)
	if len(servers) == 0 && l.ToolsURL != "" {
		servers = OpencodeMCPServers(`{"mcpServers":{"` + opencodeToolServer + `":{"type":"http","url":` + strconv.Quote(l.ToolsURL) + `}}}`)
	}
	if repo := opencodeRepoServers(l.RepoMCP, servers); len(repo) > 0 {
		if servers == nil {
			servers = map[string]any{}
		}
		maps.Copy(servers, repo)
	}
	if len(servers) > 0 {
		config["mcp"] = map[string]any{"servers": servers}
	}
	var rules []map[string]any
	rules = append(rules, OpencodeMCPRules(l.AskMCP, "ask")...)
	rules = append(rules, OpencodeMCPRules(l.DenyMCP, "deny")...)
	if l.ToolsURL != "" {
		rules = append(rules, map[string]any{"action": "shell", "resource": "git push*", "effect": "ask"})
	}
	if len(rules) > 0 {
		config["permissions"] = rules
	}
	if l.Restricted {
		l.opencodeRestricted(config, servers)
	}
	if providers := l.opencodeProviders(); len(providers) > 0 {
		config["providers"] = providers
	}
	if len(config) == 0 {
		return "", nil
	}
	b, err := json.Marshal(config)
	if err != nil {
		return "", fmt.Errorf("writing OpenCode's configuration: %w", err)
	}
	return string(b), nil
}

func OpencodeConfig(l Launch) (string, error) { return l.opencodeConfig() }

const OpencodeStandIn = "bento-puts-the-accounts-key-here"

func (l Launch) opencodeProviders() map[string]any {
	if l.HookURL == "" {
		return nil
	}
	out := map[string]any{}
	for _, p := range l.Key.Opencode {
		var entry map[string]any
		switch core.Provider(p) {
		case core.ProviderAnthropic:
			entry = map[string]any{"settings": map[string]any{"baseURL": l.HookURL + AnthropicPath + "/v1", "apiKey": OpencodeStandIn}}
		case core.ProviderOpenAI:
			entry = map[string]any{"settings": map[string]any{"baseURL": l.HookURL + ResponsesPath + "/v1", "apiKey": OpencodeStandIn, "transport": "http"}}
		default:
			continue
		}
		if names := l.Key.OpencodeModels[p]; len(names) > 0 {
			models := map[string]any{}
			for _, n := range names {
				models[n] = map[string]any{"name": n}
			}
			entry["models"] = models
		}
		out[p] = entry
	}
	return out
}

func OpencodeHostConfig(mcpConfig, toolsURL string, ask, deny []string, repo mcp.Answers) (string, error) {
	return Launch{MCPConfig: mcpConfig, ToolsURL: toolsURL, AskMCP: ask, DenyMCP: deny, RepoMCP: repo}.opencodeConfig()
}

func (l Launch) withOpencodeCommand() Launch {
	if o, ok := l.opencodeStart(); ok && o.Auto {
		l.DecidePermission = OpencodeAuto(l.DecidePermission)
	}
	return l
}

func (l Launch) opencodeStart() (OpencodeStart, bool) {
	if o, ok := ParseOpencodeCommand(l.Command); ok {
		return o, true
	}
	args, ok := commandWords(l.Command)
	if !ok || l.Kind() != core.AgentOpencode || core.AgentKindOf(l.Command) == core.AgentOpencode {
		return OpencodeStart{}, false
	}
	return opencodeFlags(args)
}
