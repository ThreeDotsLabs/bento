package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/pelletier/go-toml/v2"
	"golang.org/x/net/websocket"

	"github.com/ThreeDotsLabs/bento/internal/crash"
	"github.com/ThreeDotsLabs/bento/internal/term"
)

type SessionSnapshot struct {
	ThreadID    string
	TurnID      string
	Model       string
	ContextUsed int
	Effort      string
	Connected   bool
}

type CodexSnapshot = SessionSnapshot

type SessionController interface {
	Deliver(ctx context.Context, text string, images ...string) error
	Snapshot() SessionSnapshot
	BackgroundCommands(context.Context) ([]string, error)
	Close() error
}

type CodexController = SessionController

type NoteTaker interface {
	Note(ctx context.Context, text string) error
}

type CodexBackend struct {
	endpoint         string
	controlEndpoint  string
	dir              string
	cmd              *exec.Cmd
	conn             *websocket.Conn
	wait             chan error
	reaped           chan struct{}
	done             chan struct{}
	onEvent          func(Event)
	pane             Launch
	writeMu          sync.Mutex
	mu               sync.Mutex
	next             uint64
	pending          map[uint64]chan codexRPC
	snapshot         CodexSnapshot
	err              error
	close            sync.Once
	frontend         *websocket.Conn
	frontendReady    bool
	frontendWrite    sync.Mutex
	forwarded        map[uint64]codexForward
	queued           []json.RawMessage
	initializeResult json.RawMessage
	threadResult     json.RawMessage
	fresh            bool
	hadTurn          bool
	plan             bool
	server           *http.Server
	diagnostics      codexDiagnostics
	diagnosticEnv    []string
	settingsVersion  uint64
	settingsChanged  chan struct{}
	trace            SessionLaunchTrace
	threadConfig     map[string]any
	modelProvider    string
	mcpNames         map[string]bool
}

type codexForward struct {
	ID        json.RawMessage
	Owner     *websocket.Conn
	Method    string
	HookTrust map[string]string
}

const HookSessionControl = "session-control"

type codexRPC struct {
	ID     json.RawMessage `json:"id,omitempty"`
	Method string          `json:"method,omitempty"`
	Params json.RawMessage `json:"params,omitempty"`
	Result json.RawMessage `json:"result,omitempty"`
	Error  *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error,omitempty"`
}

func StartCodexBackend(ctx context.Context, l Launch, onEvent func(Event)) (*CodexBackend, error) {
	overrides := codexBackendOverrides(l)
	return startCodexBackend(ctx, l, func(endpoint string) term.Options { return l.codexBackendOptions(endpoint, overrides) }, overrides, onEvent)
}

func StartCodexBackendConfigured(ctx context.Context, l Launch, overrides, env []string, onEvent func(Event)) (*CodexBackend, error) {
	var processOverrides []string
	for _, o := range overrides {
		if codexDeferredMCPOverride(o) {
			l.CodexMCP = append(l.CodexMCP, o)
		} else {
			processOverrides = append(processOverrides, o)
		}
	}
	return startCodexBackend(ctx, l, func(endpoint string) term.Options {
		bin := l.Command
		if strings.TrimSpace(bin) == "codex" {
			bin = l.codexProgram()
		}
		line := "exec " + shellQuote(bin)
		line += " app-server --listen " + shellQuote(endpoint)
		for _, o := range processOverrides {
			line += " -c " + shellQuote(o)
		}
		return term.Options{Command: "/bin/sh", Args: []string{"-c", "umask 077; " + line}, Dir: l.Dir, Env: env}
	}, processOverrides, onEvent)
}

func startCodexBackend(ctx context.Context, l Launch, options func(string) term.Options, overrides []string, onEvent func(Event)) (*CodexBackend, error) {
	if l.Profile != "" {
		return nil, &UnsupportedCodexCapability{Feature: "named profile selection for controlled sessions", Reason: "Codex's app-server rejects --profile and the legacy profile config selector; use equivalent settings in the selected account's CODEX_HOME"}
	}
	if !IsBareCodex(l.Command) {
		return nil, errors.New("Codex's session control requires a bare codex executable; a launch script owns its backend")
	}
	controlDir := l.ControlDir
	if controlDir == "" {
		controlDir = "/tmp"
	}
	dir, err := l.Files.MkdirTemp(controlDir, "bento-codex-")
	if err != nil {
		return nil, fmt.Errorf("bento couldn't make the folder of its session controls: %w", err)
	}
	b := &CodexBackend{endpoint: "unix://" + filepath.Join(dir, "terminal.sock"), controlEndpoint: "unix://" + filepath.Join(dir, "control.sock"), dir: dir, done: make(chan struct{}), wait: make(chan error, 1), reaped: make(chan struct{}), pending: map[uint64]chan codexRPC{}, forwarded: map[uint64]codexForward{}, onEvent: onEvent, pane: l, fresh: !l.Resume, snapshot: CodexSnapshot{ContextUsed: -1}}
	opts := options(b.controlEndpoint)
	b.trace = SessionLaunchTrace{Process: cloneControlOptions(opts), ProcessOverrides: append([]string(nil), overrides...)}
	b.cmd = exec.Command(opts.Command, opts.Args...)
	b.cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	b.cmd.Dir, b.cmd.Env = opts.Dir, append(l.Files.Environ(), opts.Env...)
	b.cmd.Stdout, b.cmd.Stderr = io.Discard, &b.diagnostics
	b.diagnosticEnv = append(append([]string(nil), opts.Env...), l.Key.Env...)
	if err := b.cmd.Start(); err != nil {
		_ = l.Files.RemoveAll(dir)
		return nil, err
	}
	crash.Go("waiting for Codex's session backend", func() { b.wait <- b.cmd.Wait(); close(b.reaped) })
	if err := b.connect(ctx); err != nil {
		_ = b.Close()
		return nil, err
	}
	crash.Go("reading Codex's session backend", b.read)
	var init json.RawMessage
	if err := b.Call(ctx, "initialize", map[string]any{"clientInfo": map[string]string{"name": "bento", "version": "1"}, "capabilities": map[string]bool{"experimentalApi": true}}, &init); err != nil {
		_ = b.Close()
		return nil, b.startFailed(err)
	}
	b.initializeResult = init
	if err := b.send(map[string]any{"method": "initialized"}); err != nil {
		_ = b.Close()
		return nil, b.startFailed(err)
	}
	params := map[string]any{"cwd": l.Dir}
	for _, override := range overrides {
		if key, _, _ := strings.Cut(override, "="); strings.TrimSpace(key) != "model_provider" {
			continue
		}
		var cfg struct {
			Provider string `toml:"model_provider"`
		}
		if toml.Unmarshal([]byte(override), &cfg) == nil && cfg.Provider != "" {
			b.modelProvider = cfg.Provider
		}
	}
	if b.modelProvider != "" {
		params["modelProvider"] = b.modelProvider
	}
	aliases := CodexMCPAliases(l.MCPConfig, l.ToolsURL)
	permissions := append(append([]string(nil), l.CodexMCP...), CodexMCPPermissions(l.AskMCP, l.DenyMCP)...)
	if len(aliases) > 0 || len(permissions) > 0 || l.ConfigureCodexMCP != nil || l.Restricted {
		initialAliases := aliases
		var effective codexConfigRead
		if err := b.Call(ctx, "config/read", map[string]any{"includeLayers": true, "cwd": l.Dir}, &effective); err != nil {
			_ = b.Close()
			return nil, b.startFailed(err)
		}
		b.mcpNames = map[string]bool{}
		for name := range effective.Config.Servers {
			b.mcpNames[name] = true
		}
		if l.ConfigureCodexMCP != nil && !l.Restricted {
			setup, err := l.ConfigureCodexMCP(ctx, effective.mcp(aliases))
			if err != nil {
				_ = b.Close()
				return nil, fmt.Errorf("bento couldn't set up its MCP servers: %w", err)
			}
			l.MCPConfig, l.AskMCP, l.DenyMCP = setup.Config, setup.Ask, setup.Deny
			aliases = CodexMCPAliases(l.MCPConfig, l.ToolsURL)
			permissions = append(append([]string(nil), l.CodexMCP...), CodexMCPPermissions(l.AskMCP, l.DenyMCP)...)
		}
		config := map[string]any{}
		if l.Restricted {
			for name := range effective.Config.Servers {
				if _, explicit := aliases[name]; !explicit {
					config["mcp_servers."+tomlKey(name)+".enabled"] = false
				}
			}
		}
		for alias := range initialAliases {
			if _, desired := aliases[alias]; !desired {
				if _, exists := effective.Config.Servers[alias]; exists {
					config["mcp_servers."+tomlKey(alias)+".enabled"] = false
				}
			}
		}
		for _, override := range CodexMCPOverrides(l.MCPConfig) {
			var native struct {
				Servers map[string]map[string]any `toml:"mcp_servers"`
			}
			if err := toml.Unmarshal([]byte(override), &native); err != nil {
				_ = b.Close()
				return nil, err
			}
			for alias, settings := range native.Servers {
				original := aliases[alias]
				for _, key := range []string{"enabled", "enabled_tools", "disabled_tools", "required", "startup_timeout_sec"} {
					if value, ok := effective.Config.Servers[original][key]; ok {
						settings[key] = value
					}
				}
				config["mcp_servers."+tomlKey(alias)] = settings
			}
		}
		for _, original := range aliases {
			if _, found := effective.Config.Servers[original]; found {
				config["mcp_servers."+tomlKey(original)+".enabled"] = false
			}
		}
		for _, o := range permissions {
			var parsed struct {
				Servers map[string]map[string]any `toml:"mcp_servers"`
			}
			if err := toml.Unmarshal([]byte(o), &parsed); err != nil {
				_ = b.Close()
				return nil, fmt.Errorf("bento couldn't read its MCP permissions: %w", err)
			}
			for name, settings := range parsed.Servers {
				if _, found := effective.Config.Servers[name]; !found {
					continue
				}
				for key, value := range settings {
					config["mcp_servers."+tomlKey(name)+"."+tomlKey(key)] = value
				}
			}
		}
		if len(config) > 0 {
			params["config"] = config
		}
		if l.PrivateCodexHome != "" {
			swapped := map[string]bool{}
			for _, name := range aliases {
				swapped[name] = true
			}
			if err := ScrubCodexHomeMCP(l.Files, l.PrivateCodexHome, swapped); err != nil {
				_ = b.Close()
				return nil, err
			}
		}
	}
	method, thread := codexThreadMethod(l)
	if thread != "" {
		params["threadId"] = thread
	}
	var res struct {
		Thread struct {
			ID string `json:"id"`
		} `json:"thread"`
		Model  string `json:"model"`
		Effort string `json:"reasoningEffort"`
	}
	var threadResult json.RawMessage
	threadParams, _ := json.Marshal(params)
	b.mu.Lock()
	b.trace.ThreadMethod, b.trace.ThreadParams = method, threadParams
	b.threadConfig, _ = params["config"].(map[string]any)
	b.mu.Unlock()
	err = b.Call(ctx, method, params, &threadResult)
	if l.Resume && err != nil && err.Error() == "Codex thread/resume: no rollout found for thread id "+l.SessionID && l.MustResume {
		_ = b.Close()
		return nil, fmt.Errorf("%w: Codex has no rollout of thread %s to resume", ErrConversationGone, l.SessionID)
	}
	if l.Resume && err != nil && err.Error() == "Codex thread/resume: no rollout found for thread id "+l.SessionID {
		delete(params, "threadId")
		method = "thread/start"
		l.Resume = false
		b.mu.Lock()
		b.fresh = true
		b.trace.ThreadMethod = method
		b.trace.ThreadParams, _ = json.Marshal(params)
		b.mu.Unlock()
		err = b.Call(ctx, method, params, &threadResult)
	}
	if err != nil {
		_ = b.Close()
		return nil, b.startFailed(err)
	}
	if method != "thread/start" {
		if threadResult, err = b.asStarted(ctx, params, overrides, threadResult); err != nil {
			_ = b.Close()
			return nil, err
		}
	}
	if err := json.Unmarshal(threadResult, &res); err != nil {
		_ = b.Close()
		return nil, err
	}
	if res.Thread.ID == "" {
		_ = b.Close()
		return nil, errors.New("Codex opened a conversation without its thread id")
	}
	b.mu.Lock()
	b.snapshot.ThreadID, b.snapshot.Model, b.snapshot.Effort, b.snapshot.Connected = res.Thread.ID, res.Model, res.Effort, true
	b.threadResult = threadResult
	b.pane = l
	b.mu.Unlock()
	if l.PermissionMode == "plan" && !l.Resume {
		if err := b.SetPlan(ctx, true); err != nil {
			_ = b.Close()
			return nil, fmt.Errorf("starting Codex in plan mode: %w", err)
		}
		s := b.Snapshot()
		setup, _ := json.Marshal(codexPlanParams(s, true))
		b.mu.Lock()
		b.trace.SetupCalls = append(b.trace.SetupCalls, SessionSetupCall{Method: "thread/settings/update", Params: setup})
		b.mu.Unlock()
	}
	if err := b.startFrontend(); err != nil {
		_ = b.Close()
		return nil, err
	}
	return b, nil
}

func (l Launch) CodexBackendOptions(endpoint string) term.Options {
	return l.codexBackendOptions(endpoint, codexBackendOverrides(l))
}

func codexBackendOverrides(l Launch) []string {
	l.CodexMCP, l.AskMCP, l.DenyMCP = nil, nil, nil
	overrides := l.CodexOverrides()
	return overrides
}

func (l Launch) codexBackendOptions(endpoint string, overrides []string) term.Options {
	bin := l.Command
	if strings.TrimSpace(bin) == "codex" {
		bin = l.codexProgram()
	}
	line := "exec " + shellQuote(bin)
	line += " app-server --listen " + shellQuote(endpoint)
	for _, o := range overrides {
		line += " -c " + shellQuote(o)
	}
	shell := l.Shell
	if shell == "" {
		shell = defaultShell(l.Files)
	}
	return term.Options{Command: shell, Args: []string{"-lc", "umask 077; " + l.MacKey().Prelude() + line}, Env: l.env(), Dir: l.Dir}
}

func codexDeferredMCPOverride(o string) bool {
	if !strings.HasPrefix(o, "mcp_servers.") {
		return false
	}
	key, _, ok := strings.Cut(o, "=")
	return ok && (strings.HasSuffix(key, ".enabled") || strings.HasSuffix(key, ".disabled_tools") || strings.HasSuffix(key, ".default_tools_approval_mode"))
}

func (b *CodexBackend) connect(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	tick := time.NewTicker(20 * time.Millisecond)
	defer tick.Stop()
	for {
		conn, err := (&net.Dialer{}).DialContext(ctx, "unix", strings.TrimPrefix(b.controlEndpoint, "unix://"))
		if err == nil {
			cfg, _ := websocket.NewConfig("ws://localhost/", "http://localhost/")
			if deadline, ok := ctx.Deadline(); ok {
				_ = conn.SetDeadline(deadline)
			}
			b.conn, err = websocket.NewClient(cfg, conn)
			if err == nil {
				_ = conn.SetDeadline(time.Time{})
				return nil
			}
			_ = conn.Close()
			return b.diagnostics.failed("Codex", "codex", err, b.diagnosticEnv)
		}
		select {
		case <-ctx.Done():
			return b.diagnostics.failed("Codex", "codex", ctx.Err(), b.diagnosticEnv)
		case err := <-b.wait:
			return b.diagnostics.exited(err, b.diagnosticEnv)
		case <-tick.C:
		}
	}
}

func (b *CodexBackend) Endpoint() string { return b.endpoint }

func (b *CodexBackend) PreparedLaunch() Launch {
	b.mu.Lock()
	defer b.mu.Unlock()
	l := b.pane
	l.Key.Env = append([]string(nil), l.Key.Env...)
	return l
}

func cloneControlOptions(opts term.Options) term.Options {
	opts.Args = append([]string(nil), opts.Args...)
	opts.Env = append([]string(nil), opts.Env...)
	return opts
}

func (b *CodexBackend) LaunchTrace() SessionLaunchTrace {
	b.mu.Lock()
	defer b.mu.Unlock()
	t := b.trace
	t.Process = cloneControlOptions(t.Process)
	t.ProcessOverrides = append([]string(nil), t.ProcessOverrides...)
	t.ThreadParams = append(json.RawMessage(nil), t.ThreadParams...)
	t.SetupCalls = append([]SessionSetupCall(nil), t.SetupCalls...)
	for i := range t.SetupCalls {
		t.SetupCalls[i].Params = append(json.RawMessage(nil), t.SetupCalls[i].Params...)
	}
	return t
}

func (b *CodexBackend) Snapshot() CodexSnapshot {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.snapshot
}

type codexCallError struct{ Method, Message string }

func (e *codexCallError) Error() string { return "Codex " + e.Method + ": " + e.Message }

func (b *CodexBackend) startFailed(err error) error {
	var started *StartFailed
	var unsupported *UnsupportedCodexCapability
	var call *codexCallError
	switch {
	case errors.Is(err, ErrConversationGone), errors.Is(err, ErrNotInstalled), errors.As(err, &started), errors.As(err, &unsupported):
		return err
	case errors.As(err, &call):
		f := b.diagnostics.failed("Codex", "codex", err, b.diagnosticEnv)
		f.Said, f.Update = call.Message, false
		return f
	}
	return b.diagnostics.failed("Codex", "codex", err, b.diagnosticEnv)
}

func (b *CodexBackend) Call(ctx context.Context, method string, params, result any) error {
	b.mu.Lock()
	if b.err != nil {
		err := b.err
		b.mu.Unlock()
		return err
	}
	b.next++
	id := b.next
	wait := make(chan codexRPC, 1)
	b.pending[id] = wait
	b.mu.Unlock()
	defer func() { b.mu.Lock(); delete(b.pending, id); b.mu.Unlock() }()
	if err := b.send(map[string]any{"id": id, "method": method, "params": params}); err != nil {
		return err
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-b.done:
		b.mu.Lock()
		err := b.err
		b.mu.Unlock()
		return err
	case res := <-wait:
		if res.Error != nil {
			if res.Error.Code == -32601 {
				return &UnsupportedCodexCapability{Feature: codexMethodFeature(method), Method: method}
			}
			return &codexCallError{Method: method, Message: res.Error.Message}
		}
		if result != nil {
			if err := json.Unmarshal(res.Result, result); err != nil {
				return fmt.Errorf("reading Codex %s: %w", method, err)
			}
		}
		return nil
	}
}

func (b *CodexBackend) send(v any) error {
	b.writeMu.Lock()
	defer b.writeMu.Unlock()
	_ = b.conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
	return websocket.JSON.Send(b.conn, v)
}

func (b *CodexBackend) read() {
	defer close(b.done)
	for {
		var wire string
		if err := websocket.Message.Receive(b.conn, &wire); err != nil {
			b.mu.Lock()
			b.err, b.snapshot.Connected = fmt.Errorf("Codex's session controls disconnected: %w", err), false
			paneID := b.pane.PaneID
			b.mu.Unlock()
			if b.onEvent != nil {
				b.onEvent(Event{Hook: HookSessionControl, PaneID: paneID, At: time.Now()})
			}
			return
		}
		var msg codexRPC
		if json.Unmarshal([]byte(wire), &msg) != nil {
			continue
		}
		if len(msg.ID) > 0 && msg.Method == "" {
			var id uint64
			if json.Unmarshal(msg.ID, &id) == nil {
				b.mu.Lock()
				wait := b.pending[id]
				original := b.forwarded[id]
				delete(b.forwarded, id)
				b.mu.Unlock()
				if original.Owner != nil {
					if msg.Error == nil && (original.Method == "thread/start" || original.Method == "thread/resume" || original.Method == "thread/fork") {
						b.followNativeThread(msg.Result, original.Method == "thread/start")
					}
					var res map[string]json.RawMessage
					if json.Unmarshal([]byte(wire), &res) == nil {
						res["id"] = original.ID
						if msg.Error == nil && len(original.HookTrust) > 0 {
							b.finishHookTrust(original, res)
							continue
						}
						data, _ := json.Marshal(res)
						_ = b.writeFrontend(original.Owner, data)
					}
					continue
				}
				if wait != nil {
					select {
					case wait <- msg:
					default:
					}
				}
			}
			continue
		}
		b.observe(msg)
		b.forward(json.RawMessage(wire))
	}
}

func (b *CodexBackend) observe(msg codexRPC) {
	var p struct {
		ThreadID       string `json:"threadId"`
		ThreadSettings struct {
			Model  string  `json:"model"`
			Effort *string `json:"effort"`
			Mode   struct {
				Mode string `json:"mode"`
			} `json:"collaborationMode"`
		} `json:"threadSettings"`
		ToModel string `json:"toModel"`
		Turn    struct {
			ID     string          `json:"id"`
			Status string          `json:"status"`
			Error  *codexTurnError `json:"error"`
		} `json:"turn"`
		TokenUsage struct {
			Last struct {
				Total int `json:"totalTokens"`
			} `json:"last"`
			Window int `json:"modelContextWindow"`
		} `json:"tokenUsage"`
	}
	if json.Unmarshal(msg.Params, &p) != nil {
		return
	}
	b.mu.Lock()
	if p.ThreadID != "" && p.ThreadID != b.snapshot.ThreadID {
		b.mu.Unlock()
		return
	}
	e := Event{PaneID: b.pane.PaneID, SessionID: b.snapshot.ThreadID, Agent: "codex", ContextUsed: -1, At: time.Now()}
	switch msg.Method {
	case "thread/settings/updated":
		if p.ThreadSettings.Model != "" && p.ThreadSettings.Model != b.snapshot.Model {
			b.snapshot.Model = p.ThreadSettings.Model
			b.snapshot.ContextUsed = -1
		}
		b.snapshot.Effort = ""
		if p.ThreadSettings.Effort != nil {
			b.snapshot.Effort = *p.ThreadSettings.Effort
		}
		b.plan = p.ThreadSettings.Mode.Mode == "plan"
		b.settingsVersion++
		if b.settingsChanged != nil {
			close(b.settingsChanged)
			b.settingsChanged = make(chan struct{})
		}
	case "model/rerouted":
		if p.ToModel != "" {
			b.snapshot.Model = p.ToModel
			b.snapshot.ContextUsed = -1
		}
	case "turn/started":
		b.snapshot.TurnID = p.Turn.ID
		b.hadTurn = true
	case "turn/completed":
		if b.snapshot.TurnID == p.Turn.ID {
			b.snapshot.TurnID = ""
		}
		if p.Turn.Error.refused() {
			e.Hook, e.StopFailed, e.StopRefused = HookStop, true, true
		}
	case "thread/tokenUsage/updated":
		if p.TokenUsage.Window > 0 {
			b.snapshot.ContextUsed = min(100, max(0, p.TokenUsage.Last.Total*100/p.TokenUsage.Window))
			e.Hook, e.Model, e.Effort, e.ContextUsed = HookStatusLine, b.snapshot.Model, b.snapshot.Effort, b.snapshot.ContextUsed
		}
	}
	b.mu.Unlock()
	if e.Hook != "" && b.onEvent != nil {
		b.onEvent(e)
	} else if b.onEvent != nil && (msg.Method == "turn/started" || msg.Method == "turn/completed" || msg.Method == "thread/settings/updated" || msg.Method == "model/rerouted") {
		e.Hook = HookSessionControl
		b.onEvent(e)
	}
}

func (b *CodexBackend) followNativeThread(result json.RawMessage, fresh bool) {
	var r struct {
		Thread struct {
			ID        string `json:"id"`
			Ephemeral bool   `json:"ephemeral"`
		} `json:"thread"`
		Model  string `json:"model"`
		Effort string `json:"reasoningEffort"`
	}
	if json.Unmarshal(result, &r) != nil || r.Thread.ID == "" || r.Thread.Ephemeral {
		return
	}
	b.mu.Lock()
	if r.Thread.ID != b.snapshot.ThreadID {
		b.snapshot.TurnID = ""
		b.snapshot.ContextUsed = -1
		b.hadTurn = false
	}
	b.snapshot.ThreadID = r.Thread.ID
	if r.Model != "" {
		b.snapshot.Model, b.snapshot.Effort = r.Model, r.Effort
	}
	b.pane.SessionID = r.Thread.ID
	b.threadResult = append(json.RawMessage(nil), result...)
	b.fresh = fresh
	paneID := b.pane.PaneID
	b.mu.Unlock()
	if b.onEvent != nil {
		b.onEvent(Event{Hook: HookSessionControl, PaneID: paneID, At: time.Now()})
	}
}

func (b *CodexBackend) Deliver(ctx context.Context, text string, images ...string) error {
	s := b.Snapshot()
	if !s.Connected {
		return errors.New("Codex's session controls are disconnected")
	}
	params := map[string]any{"threadId": s.ThreadID, "input": codexInput(text, images)}
	method := "turn/start"
	if s.TurnID != "" {
		method, params["expectedTurnId"] = "turn/steer", s.TurnID
	}
	return b.Call(ctx, method, params, nil)
}

func (b *CodexBackend) SetPlan(ctx context.Context, plan bool) error {
	s := b.Snapshot()
	if s.Model == "" {
		return errors.New("Codex did not report the model needed to select its planning mode")
	}
	b.mu.Lock()
	before := b.settingsVersion
	if b.settingsChanged == nil {
		b.settingsChanged = make(chan struct{})
	}
	b.mu.Unlock()
	err := b.Call(ctx, "thread/settings/update", codexPlanParams(s, plan), nil)
	if err != nil {
		return err
	}
	timer := time.NewTimer(3 * time.Second)
	defer timer.Stop()
	for {
		b.mu.Lock()
		confirmed := b.settingsVersion > before
		actual := b.plan
		changed := b.settingsChanged
		b.mu.Unlock()
		if confirmed && actual == plan {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-b.done:
			return errors.New("Codex disconnected before confirming its planning mode")
		case <-changed:
		case <-timer.C:
			return &UnsupportedCodexCapability{Feature: codexMethodFeature("thread/settings/update"), Method: "thread/settings/updated collaborationMode", Reason: "Codex did not confirm the requested mode."}
		}
	}
}

func codexPlanParams(s SessionSnapshot, plan bool) map[string]any {
	mode := "default"
	if plan {
		mode = "plan"
	}
	return map[string]any{"threadId": s.ThreadID, "collaborationMode": map[string]any{"mode": mode, "settings": map[string]any{"model": s.Model, "reasoning_effort": nil, "developer_instructions": nil}}}
}

func (b *CodexBackend) BackgroundCommands(ctx context.Context) ([]string, error) {
	var res struct {
		Data []struct {
			Command string `json:"command"`
		} `json:"data"`
		Next *string `json:"nextCursor"`
	}
	var out []string
	params := map[string]any{"threadId": b.Snapshot().ThreadID}
	seen := map[string]bool{}
	for {
		res.Data, res.Next = nil, nil
		if err := b.Call(ctx, "thread/backgroundTerminals/list", params, &res); err != nil {
			return nil, err
		}
		for _, p := range res.Data {
			out = append(out, p.Command)
		}
		if res.Next == nil || *res.Next == "" {
			return out, nil
		}
		if seen[*res.Next] {
			return nil, errors.New("Codex repeated a background process page cursor")
		}
		seen[*res.Next] = true
		params["cursor"] = *res.Next
	}
}

func (b *CodexBackend) Close() error {
	var err error
	b.close.Do(func() {
		if b.server != nil {
			_ = b.server.Close()
		}
		if b.conn != nil {
			_ = b.conn.Close()
		}
		if b.cmd != nil && b.cmd.Process != nil {
			if syscall.Kill(-b.cmd.Process.Pid, syscall.SIGKILL) != nil {
				_ = b.cmd.Process.Kill()
			}
			if b.reaped != nil {
				select {
				case <-b.reaped:
				case <-time.After(2 * time.Second):
				}
			}
		}
		err = b.pane.Files.RemoveAll(b.dir)
	})
	return err
}

func codexThreadMethod(l Launch) (method, threadID string) {
	switch {
	case l.ForkFrom != "":
		return "thread/fork", l.ForkFrom
	case l.Resume:
		return "thread/resume", l.SessionID
	}
	return "thread/start", ""
}

func codexInput(text string, images []string) []map[string]any {
	elements := []any{}
	for i := range images {
		token := "[Image #" + strconv.Itoa(i+1) + "]"
		for at := 0; ; {
			j := strings.Index(text[at:], token)
			if j < 0 {
				break
			}
			start := at + j
			elements = append(elements, map[string]any{"byteRange": map[string]any{"start": start, "end": start + len(token)}, "placeholder": token})
			at = start + len(token)
		}
	}
	input := []map[string]any{{"type": "text", "text": text, "text_elements": elements}}
	for _, path := range images {
		input = append(input, map[string]any{"type": "localImage", "path": path})
	}
	return input
}
