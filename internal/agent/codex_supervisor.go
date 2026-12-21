package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/crash"
	"github.com/ThreeDotsLabs/bento/internal/files"
)

type CodexControlledLaunch struct {
	Program, SessionID, Mode, HookURL, ToolsURL, MCPConfig string
	ForkFrom                                               string `json:",omitempty"`
	Args, Overrides, AskMCP, DenyMCP                       []string
	Resume, MustResume, HomePrepared                       bool
	SourceConfigHome, ControlDir, Profile                  string
	SettingsTimes                                          string `json:",omitempty"`
	KeepControl                                            bool   `json:",omitempty"`
}

const CodexControlledEnv = "BENTO_CODEX_LAUNCH"

func (l Launch) ControlledCodexEnvironment() string {
	spec := CodexControlledLaunch{
		SessionID: l.SessionID, Resume: l.Resume, MustResume: l.MustResume, ForkFrom: l.ForkFrom, Mode: l.PermissionMode,
		HookURL: l.HookURL, ToolsURL: l.ToolsURL, MCPConfig: l.MCPConfig,
		AskMCP: l.AskMCP, DenyMCP: l.DenyMCP, Overrides: l.CodexOverrides(),
		HomePrepared: l.PrivateCodexHome != "", ControlDir: l.ControlDir,
		Profile: l.Profile, KeepControl: l.KeepControl, SettingsTimes: l.SettingsTimes,
	}
	if spec.HomePrepared {
		spec.SourceConfigHome = l.SourceConfigHome
	}
	b, _ := json.Marshal(spec)
	return CodexControlledEnv + "=" + string(b)
}

func RunControlledCodexFromEnv(fsys files.FS, args, env []string, in io.Reader, out, stderr io.Writer) error {
	var spec CodexControlledLaunch
	if err := json.Unmarshal([]byte(envValue(env, CodexControlledEnv)), &spec); err != nil {
		return errors.New("bento's Codex launch configuration is missing or invalid; forward BENTO_CODEX_LAUNCH from the agent tab")
	}
	spec.Args = append(spec.Args, args...)
	return RunControlledCodex(fsys, context.Background(), spec, env, in, out, stderr)
}

func RunControlledCodex(fsys files.FS, parent context.Context, spec CodexControlledLaunch, env []string, in io.Reader, out, stderr io.Writer) error {
	if spec.HookURL == "" {
		return errors.New("Codex's controlled launch requires the pane's authenticated hook URL")
	}
	program := spec.Program
	if program == "" {
		program = ResolveCodex(fsys)
	}
	if !strings.Contains(program, "/") {
		var err error
		program, err = exec.LookPath(program)
		if err != nil {
			return fmt.Errorf("finding Codex inside this environment: %w", err)
		}
	}
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	dir, err := fsys.Getwd()
	if err != nil {
		return err
	}
	env = append([]string(nil), env...)
	if !spec.HomePrepared {
		source := spec.SourceConfigHome
		if source == "" {
			source = envValue(env, "CODEX_HOME")
		}
		if source == "" {
			source = CodexHome(fsys)
		}
		if !filepath.IsAbs(source) {
			source = filepath.Join(dir, source)
		}
		home, cleanup, err := PrepareCodexHomeTimed(fsys, source, nil, spec.SettingsTimes)
		if err != nil {
			return err
		}
		defer cleanup()
		spec.SourceConfigHome, err = fsys.EvalSymlinks(source)
		if err != nil {
			return err
		}
		env = replaceEnv(env, "CODEX_HOME", home)
	}
	if spec.ControlDir != "" {
		if err := fsys.MkdirAll(spec.ControlDir, 0o700); err != nil {
			return err
		}
	}
	args, profile, err := codexProfileArguments(spec.Args)
	if err != nil {
		return err
	}
	if profile != "" {
		spec.Profile = profile
	}
	more, err := CodexNativeOverrides(args)
	if err != nil {
		return err
	}
	overrides := append(more, spec.Overrides...)
	resume, err := controlledResume(fsys, spec, envValue(env, "CODEX_HOME"))
	if err != nil {
		return err
	}
	l := Launch{Files: fsys, Command: program, AgentKind: core.AgentCodex, SessionID: spec.SessionID, Resume: resume, ForkFrom: spec.ForkFrom,
		PermissionMode: spec.Mode, PaneID: core.ID(envValue(env, "BENTO_PANE_ID")), Dir: dir, Shell: "/bin/sh",
		HookURL: spec.HookURL, MCPConfig: spec.MCPConfig, ToolsURL: spec.ToolsURL,
		AskMCP: spec.AskMCP, DenyMCP: spec.DenyMCP, ControlDir: spec.ControlDir}
	l.Profile = spec.Profile
	if note := envValue(env, CodexSignInEnv); note != "" {
		l.Key.Env = []string{CodexSignInEnv + "=" + note}
	}
	l.PrivateCodexHome = envValue(env, "CODEX_HOME")
	l.SourceConfigHome = spec.SourceConfigHome
	l.ConfigureCodexMCP = CodexMCPCallback(spec.HookURL)
	events := make(chan Event, 16)
	crash.Go("reporting supervised Codex's metrics", func() {
		for {
			select {
			case <-ctx.Done():
				return
			case e := <-events:
				payload, _ := json.Marshal(map[string]any{"session_id": e.SessionID, "model": map[string]string{"display_name": e.Model}, "effort": map[string]string{"level": e.Effort}, "context_window": map[string]int{"used_percentage": e.ContextUsed}})
				req, err := http.NewRequestWithContext(ctx, http.MethodPost, spec.HookURL+"/"+HookStatusLine, bytes.NewReader(payload))
				if err == nil {
					req.Header.Set("Content-Type", "application/json")
					resp, err := (&http.Client{Timeout: 2 * time.Second}).Do(req)
					if err == nil {
						resp.Body.Close()
					}
				}
			}
		}
	})
	startup, finishStartup := context.WithTimeout(ctx, 30*time.Second)
	backend, err := StartCodexBackendConfigured(startup, l, overrides, env, func(e Event) {
		if e.Hook == HookStatusLine {
			select {
			case events <- e:
			default:
			}
		}
	})
	finishStartup()
	if err != nil {
		return err
	}
	defer backend.Close()
	controlErr := make(chan error, 1)
	control := RunCodexControl
	if spec.KeepControl {
		control = KeepCodexControl
	}
	crash.Go("relaying supervised Codex's controls", func() { controlErr <- control(ctx, spec.HookURL, backend) })
	tuiArgs := []string{"--remote", backend.Endpoint(), "-c", codexTitleOverride, "resume", backend.Snapshot().ThreadID}
	if spec.Profile != "" {
		tuiArgs = append([]string{"--profile", spec.Profile}, tuiArgs...)
	}
	terminal := exec.Command(program, tuiArgs...)
	terminal.Env, terminal.Stdin, terminal.Stdout, terminal.Stderr = env, in, out, stderr
	if err := terminal.Start(); err != nil {
		return err
	}
	wait := make(chan error, 1)
	crash.Go("waiting for supervised Codex's terminal", func() { wait <- terminal.Wait() })
	signals := make(chan os.Signal, 8)
	signal.Notify(signals, syscall.SIGWINCH, syscall.SIGTERM, syscall.SIGINT, syscall.SIGHUP)
	defer signal.Stop(signals)
	stop := func() { _ = terminal.Process.Kill(); <-wait }
	for {
		select {
		case err := <-wait:
			return err
		case <-ctx.Done():
			stop()
			return ctx.Err()
		case err := <-controlErr:
			stop()
			return fmt.Errorf("Codex's connection to bento ended: %w", err)
		case sig := <-signals:
			_ = terminal.Process.Signal(sig)
		}
	}
}

func CodexMCPCallback(hookURL string) func(context.Context, CodexEffectiveMCP) (CodexMCPSetup, error) {
	return func(ctx context.Context, effective CodexEffectiveMCP) (CodexMCPSetup, error) {
		var setup CodexMCPSetup
		data, err := json.Marshal(effective)
		if err != nil {
			return setup, err
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, hookURL+"/mcp-config", bytes.NewReader(data))
		if err != nil {
			return setup, err
		}
		req.Header.Set("Content-Type", "application/json")
		resp, err := (&http.Client{Timeout: 30 * time.Second}).Do(req)
		if err != nil {
			return setup, errors.New("bento could not be reached to configure this session's MCP permissions")
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			why, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<10))
			if reason := strings.TrimSpace(string(why)); reason != "" {
				return setup, fmt.Errorf("bento refused this session's MCP startup: %s (%s)", reason, resp.Status)
			}
			return setup, fmt.Errorf("bento refused this session's MCP startup (%s)", resp.Status)
		}
		if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&setup); err != nil {
			return setup, errors.New("bento returned invalid MCP startup configuration")
		}
		return setup, nil
	}
}

func CodexNativeOverrides(args []string) ([]string, error) {
	var overrides []string
	for i := 0; i < len(args); i++ {
		key := ""
		switch args[i] {
		case "--model", "-m":
			key = "model"
		case "--ask-for-approval", "-a":
			key = "approval_policy"
		case "--sandbox", "-s":
			key = "sandbox_mode"
		case "--config", "-c":
			if i+1 >= len(args) {
				return nil, errors.New("Codex's config flag needs a value")
			}
			i++
			overrides = append(overrides, args[i])
			continue
		case "--no-daemon", "--":
			continue
		case "--yolo", "--dangerously-bypass-approvals-and-sandbox":
			overrides = append(overrides, `approval_policy="never"`)
			continue
		default:
			return nil, fmt.Errorf("Codex's session controls do not support the argument %q", args[i])
		}
		if i+1 >= len(args) {
			return nil, fmt.Errorf("Codex's %s flag needs a value", args[i])
		}
		i++
		overrides = append(overrides, key+"="+strconv.Quote(args[i]))
	}
	return overrides, nil
}

func codexProfileArguments(args []string) ([]string, string, error) {
	var out []string
	profile := ""
	for i := 0; i < len(args); i++ {
		if args[i] == "--profile" || args[i] == "-p" {
			if i+1 >= len(args) {
				return nil, "", errors.New("Codex's profile flag needs a value")
			}
			i++
			profile = args[i]
			continue
		}
		if value, ok := strings.CutPrefix(args[i], "--profile="); ok {
			profile = value
			continue
		}
		out = append(out, args[i])
	}
	return out, profile, nil
}

func envValue(env []string, key string) string {
	for i := len(env) - 1; i >= 0; i-- {
		if value, ok := strings.CutPrefix(env[i], key+"="); ok {
			return value
		}
	}
	return ""
}

func replaceEnv(env []string, key, value string) []string {
	out := make([]string, 0, len(env)+1)
	for _, kv := range env {
		if !strings.HasPrefix(kv, key+"=") {
			out = append(out, kv)
		}
	}
	return append(out, key+"="+value)
}

func controlledResume(fsys files.FS, spec CodexControlledLaunch, home string) (bool, error) {
	resume := spec.Resume && CodexSessionExists(fsys, home, spec.SessionID)
	if spec.Resume && !resume && spec.MustResume {
		return false, fmt.Errorf("%w: Codex has no rollout of thread %s in %s", ErrConversationGone, spec.SessionID, home)
	}
	return resume, nil
}
