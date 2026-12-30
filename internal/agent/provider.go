package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/term"
)

type Provider interface {
	Kind() core.AgentKind
	Configure(Launch) NativeLaunch
	SessionExists(files.FS, string) bool
}

type MCPProvider interface {
	MCP() MCPKind
}

type SessionControlProvider interface {
	CanControl(Launch) bool
	StartController(context.Context, Launch, func(Event)) (ControlledSession, error)
}

type ControlledSession interface {
	SessionController
	Endpoint() string
	PreparedLaunch() Launch
}

type TurnInterrupter interface {
	InterruptTurn(ctx context.Context) error
}

type SelfAwake interface {
	KeepsMacAwakeWith() string
}

func KeepsMacAwakeWith(kind core.AgentKind) string {
	if p, ok := ProviderFor(kind).(SelfAwake); ok {
		return p.KeepsMacAwakeWith()
	}
	return ""
}

type BoxServer interface {
	BoxServe() (program string, args []string)
}

func BoxServe(kind core.AgentKind) (program string, args []string, ok bool) {
	p, ok := ProviderFor(kind).(BoxServer)
	if !ok {
		return "", nil, false
	}
	program, args = p.BoxServe()
	return program, args, true
}

type BoxCommander interface {
	BoxCommand(command string) (words string, serverEnv []string)
}

func BoxCommand(kind core.AgentKind, command string) (words string, serverEnv []string) {
	if p, ok := ProviderFor(kind).(BoxCommander); ok {
		return p.BoxCommand(command)
	}
	return kind.Name(), nil
}

func CanControlSession(l Launch) bool {
	p, ok := ProviderFor(l.Kind()).(SessionControlProvider)
	return ok && p.CanControl(l)
}

var ErrNotInstalled = errors.New("its program isn't installed")

func notFoundExit(err error) bool {
	var ee *exec.ExitError
	return errors.As(err, &ee) && ee.ExitCode() == 127
}

func StartProviderController(ctx context.Context, l Launch, onEvent func(Event)) (ControlledSession, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	p, ok := ProviderFor(l.Kind()).(SessionControlProvider)
	if !ok || !p.CanControl(l) {
		return nil, fmt.Errorf("%s doesn't provide native session control for this command", l.Kind().Name())
	}
	return p.StartController(ctx, l, onEvent)
}

type Forker interface {
	CanFork(l Launch) bool
}

func Forks(kind core.AgentKind) bool {
	_, ok := ProviderFor(kind).(Forker)
	return ok
}

type HookPublisher interface{ ControllerPublishesHooks() bool }

func ControllerPublishesHooks(kind core.AgentKind) bool {
	p, ok := ProviderFor(kind).(HookPublisher)
	return ok && p.ControllerPublishesHooks()
}

type BackgroundToolProvider interface{ BackgroundToolResults() bool }

func CanBackgroundToolResults(kind core.AgentKind) bool {
	p, ok := ProviderFor(kind).(BackgroundToolProvider)
	return ok && p.BackgroundToolResults()
}

type SteadyDrawer interface {
	StillAfter() time.Duration
}

func StillAfter(kind core.AgentKind) time.Duration {
	if p, ok := ProviderFor(kind).(SteadyDrawer); ok {
		return p.StillAfter()
	}
	return core.MayBeDoneAfter
}

type MainCheckoutReader interface {
	MainCheckoutReads() []string
}

func MainCheckoutReads() []string {
	kinds := slices.Sorted(maps.Keys(providers))
	var out []string
	for _, k := range kinds {
		if r, ok := providers[k].(MainCheckoutReader); ok {
			for _, name := range r.MainCheckoutReads() {
				if !slices.Contains(out, name) {
					out = append(out, name)
				}
			}
		}
	}
	return out
}

type SignInRenewer interface {
	RenewsSignInAt(host string) bool
}

func RenewsSignInAt(host string) bool {
	for _, p := range providers {
		if r, ok := p.(SignInRenewer); ok && r.RenewsSignInAt(host) {
			return true
		}
	}
	return false
}

type OwnSignInner interface {
	OwnSignInHosts() []string
}

func OwnSignInHosts(kind core.AgentKind) []string {
	if s, ok := ProviderFor(kind).(OwnSignInner); ok {
		return s.OwnSignInHosts()
	}
	return nil
}

type OwnSignInsReader interface {
	ReadOwnSignIns(ctx context.Context, l Launch) ([]core.ProviderConnection, error)
}

func ReadOwnSignIns(ctx context.Context, l Launch) ([]core.ProviderConnection, error) {
	if r, ok := ProviderFor(l.AgentKind).(OwnSignInsReader); ok {
		return r.ReadOwnSignIns(ctx, l)
	}
	return nil, nil
}

type ThroughBentoer interface {
	ThroughBentoHosts() map[string][]string
}

func ThroughBentoHosts(kind core.AgentKind) map[string][]string {
	if t, ok := ProviderFor(kind).(ThroughBentoer); ok {
		return t.ThroughBentoHosts()
	}
	return nil
}

func ThroughBentoHost(kind core.AgentKind, host string) bool {
	for _, hosts := range ThroughBentoHosts(kind) {
		for _, h := range hosts {
			if strings.EqualFold(h, host) {
				return true
			}
		}
	}
	return false
}

type NativeLaunch struct {
	Program string
	Own     []string
	Args    []string
	Env     []string
	Bare    bool
	AsTyped string
}

var providers = map[core.AgentKind]Provider{
	core.AgentClaude:   claudeProvider{},
	core.AgentCodex:    codexProvider{},
	core.AgentOpencode: opencodeProvider{},
}

func ProviderFor(kind core.AgentKind) Provider {
	if kind == "" {
		kind = core.AgentClaude
	}
	if p, ok := providers[kind]; ok {
		return p
	}
	return commandProvider{kind}
}

type claudeProvider struct{}

func (claudeProvider) BackgroundToolResults() bool { return true }

func (claudeProvider) StillAfter() time.Duration { return 30 * time.Second }

func (claudeProvider) MainCheckoutReads() []string {
	return []string{".claude/settings.local.json"}
}

func (claudeProvider) RenewsSignInAt(host string) bool {
	return strings.EqualFold(host, "platform.claude.com") || strings.EqualFold(host, "console.anthropic.com")
}

func (claudeProvider) CanFork(l Launch) bool { return IsClaudeCommand(l.Command) }

func (claudeProvider) KeepsMacAwakeWith() string { return "caffeinate" }

func (claudeProvider) Kind() core.AgentKind                        { return core.AgentClaude }
func (claudeProvider) SessionExists(fsys files.FS, id string) bool { return SessionExists(fsys, id) }
func (claudeProvider) MCP() MCPKind                                { return claudeMCP{} }
func (claudeProvider) Configure(l Launch) NativeLaunch {
	n := NativeLaunch{Program: l.Command, Bare: IsBareClaude(l.Command)}
	if n.Bare {
		if strings.TrimSpace(l.Command) == "claude" {
			n.Program = l.claudeProgram()
		}
		n.Args = l.claudeArgs()
	} else if program, own, ok := ClaudeWithArgs(l.Command); ok {
		l, own = l.WithOwnArgs(own)
		n.Bare, n.Program, n.Own = true, program, own
		if program == "claude" {
			n.Program = l.claudeProgram()
		}
		n.Args = l.claudeArgs()
	}
	n.Env = append(n.Env, "BENTO_CLAUDE_SETTINGS="+l.Settings())
	if l.Key.Ask {
		n.Env = append(n.Env, l.Key.TTLEnv())
	}
	mcp, _ := l.mcpAndChannel()
	if l.ManagedMCP {
		n.Env = append(n.Env, "BENTO_MCP_CONFIG=")
	}
	if mcp != "" {
		n.Env = append(n.Env, "BENTO_MCP_CONFIG="+mcp)
	}
	if n.Bare {
		n.Env = append(n.Env, "BENTO_HOOKS=http")
	}
	return n
}

type codexProvider struct{}

func (codexProvider) Kind() core.AgentKind { return core.AgentCodex }
func (codexProvider) SessionExists(fsys files.FS, id string) bool {
	return CodexSessionExists(fsys, CodexHome(fsys), id)
}
func (codexProvider) MCP() MCPKind { return codexMCP{} }
func (codexProvider) Configure(l Launch) NativeLaunch {
	n := NativeLaunch{Program: l.Command, Bare: IsBareCodex(l.Command)}
	if n.Bare {
		if strings.TrimSpace(l.Command) == "codex" {
			n.Program = l.codexProgram()
		}
		if l.RemoteURL != "" {
			n.Args = []string{"--remote", l.RemoteURL}
			for _, o := range core.CodexNoTrack(l.NoTrack) {
				n.Args = append(n.Args, "-c", o)
			}
			n.Args = append(n.Args, "-c", codexTitleOverride, "resume", l.SessionID)
			n.Env = append(n.Env, "BENTO_HOOKS=http", "BENTO_CODEX_REMOTE="+l.RemoteURL)
			return n
		}
		if l.Resume {
			n.Args = append(n.Args, "resume", l.SessionID)
		}
		for _, o := range l.CodexOverrides() {
			n.Args = append(n.Args, "-c", o)
		}
		n.Args = append(n.Args, "--no-daemon")
		n.Env = append(n.Env, "BENTO_HOOKS=http")
	}
	n.Env = append(n.Env, "BENTO_CODEX_ARGS="+l.CodexArgs())
	if !n.Bare {
		n.Env = append(n.Env, l.ControlledCodexEnvironment())
	}
	return n
}

type commandProvider struct{ kind core.AgentKind }

func (p commandProvider) Kind() core.AgentKind              { return p.kind }
func (commandProvider) SessionExists(files.FS, string) bool { return true }
func (commandProvider) Configure(l Launch) NativeLaunch     { return NativeLaunch{Program: l.Command} }

type ResolvedLaunch struct {
	Invocation Invocation
	args       []string
	line       string
	key        AccountKey
	shell      string
	dir        string
	env        []string
}

func (l Launch) Kind() core.AgentKind {
	if l.AgentKind != "" {
		return l.AgentKind
	}
	return core.AgentKindOf(l.Command)
}

func (l Launch) Resolve(from Provenance) ResolvedLaunch {
	p := ProviderFor(l.Kind())
	n := p.Configure(l)
	env := append(l.commonEnv(), n.Env...)
	key := l.MacKey()
	if from.Words == "" {
		from.Words = strings.TrimSpace(l.Command)
	}
	if from.Effort == "" {
		from.Effort = l.EffortFrom
	}
	if from.Model == "" {
		from.Model = l.Model
	}
	from.NoAsking = from.NoAsking || l.NoAsking
	inv := Invocation{Kind: p.Kind(), From: from, Env: append(append([]string(nil), env...), key.shown()...)}.WithServers(l.MCPConfig, l.ToolsURL)
	line := n.Program
	var args []string
	if n.Bare {
		inv.Program, inv.Own, inv.Args = n.Program, n.Own, n.Args
		args = n.Args
		if l.ArgsDir != "" {
			args = argFiles(l.Files, l.ArgsDir, n.Args)
		}
		line = shellQuote(n.Program)
		for _, arg := range append(slices.Clone(n.Own), args...) {
			line += " " + shellQuote(arg)
		}
		if l.OpencodeHome != "" && l.RemoteURL != "" && p.Kind() == core.AgentOpencode {
			line = l.OpencodeHome.screenLine() + line
		}
	} else if fields := strings.Fields(l.Command); len(fields) > 0 {
		inv.Program, inv.Own, inv.Wrapped = fields[0], fields[1:], true
	}
	inv.AsTyped = n.AsTyped
	shell := l.Shell
	if shell == "" {
		shell = defaultShell(l.Files)
	}
	return ResolvedLaunch{Invocation: inv, args: args, line: line, key: key, shell: shell, dir: l.Dir, env: env}
}

func (r ResolvedLaunch) Options() term.Options {
	return term.Options{Command: r.shell, Args: []string{"-lc", r.key.Prelude() + r.line}, Dir: r.dir, Env: append([]string(nil), r.env...)}
}

type ConversationExporter interface {
	ExportConversation(ctx context.Context) (json.RawMessage, error)
}

func argFiles(fsys files.FS, dir string, args []string) []string {
	names := map[string]string{"--settings": "bento-settings", "--mcp-config": "bento-mcp"}
	out := slices.Clone(args)
	n := map[string]int{}
	made := false
	for i := 0; i+1 < len(out); i++ {
		name, ok := names[out[i]]
		if !ok || !strings.HasPrefix(strings.TrimSpace(out[i+1]), "{") {
			continue
		}
		if !made {
			_ = fsys.MkdirAll(dir, 0o700)
			_ = fsys.Chmod(dir, 0o700)
			made = true
		}
		n[name]++
		if n[name] > 1 {
			name += "-" + strconv.Itoa(n[name])
		}
		p := filepath.Join(dir, name+".json")
		_ = fsys.WriteFile(p, []byte(out[i+1]), 0o600)
		_ = fsys.Chmod(p, 0o600)
		out[i+1] = p
		i++
	}
	return out
}
