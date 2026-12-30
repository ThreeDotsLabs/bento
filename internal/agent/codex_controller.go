package agent

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/junegunn/go-shellwords"
)

func nativeCodexCommand(command string) ([]string, bool) {
	p := shellwords.NewParser()
	p.ParseEnv, p.ParseBacktick = false, false
	args, err := p.Parse(command)
	return args, err == nil && p.Position == -1 && len(args) > 0 && filepath.Base(args[0]) == "codex"
}

func (codexProvider) CanControl(l Launch) bool {
	_, ok := nativeCodexCommand(l.Command)
	return ok
}

func (p codexProvider) CanFork(l Launch) bool { return p.CanControl(l) }

func normalizeCodexCommand(l Launch) (Launch, error) {
	args, ok := nativeCodexCommand(l.Command)
	if !ok {
		return l, errors.New("Codex's session control requires a native codex command; a launch script owns its backend")
	}
	native, profile, err := codexProfileArguments(args[1:])
	if err != nil {
		return l, err
	}
	overrides, err := CodexNativeOverrides(native)
	if err != nil {
		return l, err
	}
	l.Command = args[0]
	l.CodexConfig = append(l.CodexConfig, overrides...)
	if profile != "" {
		l.Profile = profile
	}
	return l, nil
}

func (codexProvider) StartController(ctx context.Context, l Launch, onEvent func(Event)) (ControlledSession, error) {
	var err error
	l, err = normalizeCodexCommand(l)
	if err != nil {
		return nil, err
	}
	if l.PrivateCodexHome != "" {
		backend, err := StartCodexBackend(ctx, l, onEvent)
		if err != nil {
			return nil, err
		}
		return backend, nil
	}
	source := CodexConfigHome(l)
	if l.Restricted && l.SourceConfigHome == "" {
		return nil, errors.New("Codex's restricted session requires an explicit configuration data home")
	}
	var home string
	var cleanup func()
	if l.Restricted {
		home, cleanup, err = PrepareCodexRestrictedHome(l.Files, source)
	} else {
		home, cleanup, err = PrepareCodexHomeTimed(l.Files, source, nil, l.SettingsTimes)
	}
	if err != nil {
		return nil, err
	}
	if ctx.Err() != nil {
		cleanup()
		return nil, ctx.Err()
	}
	env := make([]string, 0, len(l.Key.Env)+1)
	for _, kv := range l.Key.Env {
		if !strings.HasPrefix(kv, "CODEX_HOME=") {
			env = append(env, kv)
		}
	}
	source, err = l.Files.EvalSymlinks(source)
	if err != nil {
		cleanup()
		return nil, err
	}
	l.Key.Env = append(env, "CODEX_HOME="+home)
	l.PrivateCodexHome, l.SourceConfigHome = home, source
	backend, err := StartCodexBackend(ctx, l, onEvent)
	if err != nil {
		cleanup()
		return nil, err
	}
	return &ownedCodexSession{CodexBackend: backend, cleanup: cleanup}, nil
}

type ownedCodexSession struct {
	*CodexBackend
	cleanup func()
	once    sync.Once
}

func (s *ownedCodexSession) Close() error {
	var err error
	s.once.Do(func() { err = s.CodexBackend.Close(); s.cleanup() })
	return err
}

func CodexConfigHome(l Launch) string {
	source := l.SourceConfigHome
	if source == "" {
		for _, kv := range l.Key.Env {
			if v, ok := strings.CutPrefix(kv, "CODEX_HOME="); ok {
				source = v
			}
		}
	}
	if source == "" {
		source = CodexHome(l.Files)
	}
	if source == "" {
		return ""
	}
	if !filepath.IsAbs(source) {
		base := l.Dir
		if base == "" {
			base, _ = l.Files.Getwd()
		}
		source = filepath.Join(base, source)
	}
	return filepath.Clean(source)
}

func CodexControllable(args []string) bool {
	native, _, err := codexProfileArguments(args)
	if err != nil {
		return false
	}
	_, err = CodexNativeOverrides(native)
	return err == nil
}

func CodexCommandLine(args []string) string {
	line := "codex"
	for _, a := range args {
		line += " " + shellQuote(a)
	}
	return line
}

func (l Launch) InMacSandbox(codexState string) Launch {
	if l.Kind() != core.AgentCodex {
		return l
	}
	env := slices.DeleteFunc(slices.Clone(l.Key.Env), func(kv string) bool { return strings.HasPrefix(kv, "CODEX_HOME=") })
	l.Key.Env = append(env, "CODEX_HOME="+codexState)
	l.PrivateCodexHome = codexState
	l.CodexMCP = append(slices.Clone(l.CodexMCP), `sandbox_mode="danger-full-access"`)
	return l
}
