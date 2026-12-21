package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/concierge"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/pelletier/go-toml/v2"
)

func (a *App) startCodexConcierge(now time.Time, restricted agent.ConciergeLaunch) {
	l := restricted.SessionLaunch()
	if len(a.State.Settings.Concierge.Tools) > 0 && !a.State.Settings.Concierge.ConciergeFollows() {
		a.conc.state, a.conc.detail = concierge.Failed, "Codex has no equivalent of Claude's extra native-tool allowlist; clear Other tools in Settings › Concierge to use its restricted tool set"
		return
	}
	overrides, err := codexConciergeArguments(restricted.ExtraArgs)
	if err != nil {
		a.conc.state, a.conc.detail = concierge.Failed, err.Error()
		return
	}
	l.CodexConfig = overrides
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	run := &codexStart{cancel: cancel, done: make(chan struct{})}
	if a.codexStarts == nil {
		a.codexStarts = map[core.ID]*codexStart{}
	}
	a.codexStarts[core.CallerConcierge] = run
	a.conc.checking, a.conc.state = true, concierge.Checking
	start := a.StartCodex
	startControl := a.StartController
	if startControl == nil {
		startControl = func(ctx context.Context, l agent.Launch, onEvent func(agent.Event)) (agent.ControlledSession, error) {
			backend, err := start(ctx, l, onEvent)
			if err != nil {
				return nil, err
			}
			return backend, nil
		}
	}
	source := filepath.Join(a.ConciergeDir, "codex")
	l.SourceConfigHome = source
	l.Key.Env = append([]string(nil), l.Key.Env...)
	if a.hooks != nil {
		a.hooks.SetMCPAliases(core.CallerConcierge, agent.CodexMCPAliases(l.MCPConfig, l.ToolsURL))
	}
	a.background(func() {
		if !run.begin() {
			return
		}
		defer close(run.done)
		defer cancel()
		if err := a.Files.MkdirAll(source, 0o700); err != nil {
			a.post(func() { a.codexConciergeFailed(run, err) })
			return
		}
		home, cleanup, err := agent.PrepareCodexRestrictedHome(a.Files, source)
		if err != nil {
			a.post(func() { a.codexConciergeFailed(run, err) })
			return
		}
		l.Key.Env = append(l.Key.Env, "CODEX_HOME="+home)
		l.PrivateCodexHome = home
		backend, err := startControl(ctx, l, nil)
		if err != nil {
			cleanup()
			a.post(func() { a.codexConciergeFailed(run, err) })
			return
		}
		if !run.attach(backend, cleanup) {
			return
		}
		a.post(func() {
			if a.codexStarts[core.CallerConcierge] != run {
				a.background(run.close)
				return
			}
			delete(a.codexStarts, core.CallerConcierge)
			a.conc.checking = false
			snapshot := backend.Snapshot()
			l = backend.PreparedLaunch()
			l.SessionID, l.RemoteURL, l.Resume = snapshot.ThreadID, backend.Endpoint(), true
			opts := l.Options()
			opts.Cols, opts.Rows, opts.OnOutput = 80, 24, a.OnOutput
			opts.Env = append(opts.Env, a.ExtraEnv...)
			terminal, err := a.StartTerminal(opts)
			if err != nil {
				a.background(run.close)
				a.conc.state, a.conc.detail = concierge.Failed, conciergeStartWords(core.AgentCodex, err)
				return
			}
			a.apply(a.now(), core.SetConciergeSession{SessionID: snapshot.ThreadID})
			a.conc.session, a.conc.kind = &session{term: terminal, agent: true, resume: restricted.Resume, started: a.now(), codex: backend, codexRun: run}, l.Kind()
			a.attachRun(a.conc.session, core.CallerConcierge, core.AgentCodex)
			a.conc.state, a.conc.detail, a.conc.ready = concierge.Running, "", false
		})
	})
}

func codexConciergeArguments(raw string) ([]string, error) {
	args, err := splitArgs(raw)
	if err != nil {
		return nil, err
	}
	var out []string
	safe := map[string]bool{"model": true, "model_reasoning_effort": true, "model_reasoning_summary": true, "model_verbosity": true, "personality": true, "service_tier": true}
	for i := 0; i < len(args); i++ {
		name, value, attached := strings.Cut(args[i], "=")
		if !attached {
			if i+1 >= len(args) {
				return nil, fmt.Errorf("%s needs a value", name)
			}
			i++
			value = args[i]
		}
		switch name {
		case "--model", "-m":
			encoded, _ := json.Marshal(value)
			out = append(out, "model="+string(encoded))
		case "--config", "-c":
			key, _, ok := strings.Cut(value, "=")
			if !ok || !safe[strings.TrimSpace(key)] || strings.ContainsAny(value, "\n\r") {
				return nil, errors.New("Codex Concierge extra configuration supports model, reasoning, personality and service-tier settings; permissions and tools stay in bento")
			}
			var cfg map[string]any
			if err := toml.Unmarshal([]byte(value), &cfg); err != nil || len(cfg) != 1 {
				return nil, errors.New("use one valid model configuration value per -c argument")
			}
			out = append(out, value)
		default:
			return nil, fmt.Errorf("%s is unavailable in Codex's restricted Concierge; supported extra arguments are --model and -c model settings", name)
		}
	}
	return out, nil
}

func (a *App) codexConciergeFailed(run *codexStart, err error) {
	if a.codexStarts[core.CallerConcierge] != run {
		return
	}
	delete(a.codexStarts, core.CallerConcierge)
	a.conc.checking = false
	a.conc.state, a.conc.detail = concierge.Failed, controlledStartWords("Codex", err).Error()
}
