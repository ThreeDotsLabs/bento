package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/term"
)

const KeptServerEnv = "BENTO_OPENCODE_KEPT"

const KeptControlSocket = "control.sock"

type KeptServerStart struct {
	ServerCommand string   `json:"server_command"`
	ServerArgs    []string `json:"server_args"`
	ServerEnv     []string `json:"server_env"`
	ServerDir     string   `json:"server_dir"`
	ServerOnlyEnv bool     `json:"server_only_env,omitempty"`
	Screen        string   `json:"screen"`
	ScreenArgv    []string `json:"screen_argv,omitempty"`
	ScreenEnv     []string `json:"screen_env"`
	ScreenOnlyEnv bool     `json:"screen_only_env,omitempty"`
	ControlDir    string   `json:"control_dir"`
}

func KeepsServer(kind core.AgentKind, command string) bool {
	if kind != core.AgentOpencode {
		return false
	}
	_, ok := Launch{AgentKind: kind, Command: command}.opencodeStart()
	return ok
}

func KeptServerLaunch(l Launch, self, controlDir string, screenArgs ...string) (kept Launch, password string, err error) {
	if !KeepsServer(l.Kind(), l.Command) || self == "" || controlDir == "" {
		return Launch{}, "", errors.New("only an opencode bento runs under its controls runs kept in bento's helper")
	}
	config, err := l.opencodeConfig()
	if err != nil {
		return Launch{}, "", err
	}
	password = newToken()
	opts := l.opencodeServerOptions(password, config)
	screenOf := l
	screenOf.RemoteURL, screenOf.SessionID = "http://127.0.0.1", ""
	screenOf.RemoteEnv = append(append([]string(nil), l.RemoteEnv...), "OPENCODE_PASSWORD="+password)
	screen := opencodeProvider{}.Configure(screenOf)
	spec := KeptServerStart{
		ServerCommand: opts.Command, ServerArgs: opts.Args, ServerEnv: opts.Env, ServerDir: opts.Dir, ServerOnlyEnv: opts.OnlyEnv,
		Screen: screen.Program, ScreenEnv: screen.Env, ControlDir: controlDir,
	}
	if len(screenArgs) > 0 {
		spec.ScreenArgv = append([]string{"opencode"}, screenArgs...)
	}
	if l.TerminalWrap != nil {
		w := l.TerminalWrap(term.Options{Command: "/bin/sh", Args: []string{"-c", `exec "$0" "$@"`}, Env: screen.Env, Dir: l.Dir})
		spec.Screen, spec.ScreenEnv, spec.ScreenOnlyEnv = w.Command, w.Env, w.OnlyEnv
		spec.ScreenArgv = append(append(append([]string{filepath.Base(w.Command)}, w.Args...), screen.Program), screenArgs...)
	}
	b, err := json.Marshal(spec)
	if err != nil {
		return Launch{}, "", err
	}
	kept = l
	kept.Command = shellQuote(self) + " opencode-controlled"
	kept.KeptServer = KeptServerEnv + "=" + string(b)
	return kept, password, nil
}

const KeptPasswordFile = "server.password"

type KeptServerDial struct {
	Dial       func(ctx context.Context) (io.ReadWriteCloser, error)
	Password   string
	Up         time.Duration
	Ended      <-chan struct{}
	FromRemEnv func(Event) Event
}

func AttachKeptServer(ctx context.Context, l Launch, d KeptServerDial, onEvent func(Event)) (ControlledSession, error) {
	if !KeepsServer(l.Kind(), l.Command) {
		return nil, fmt.Errorf("%s keeps no server in bento's helper", l.Kind().Display())
	}
	srv, err := StartRemoteOpencode(ctx, l, OpencodeRemote{Dial: d.Dial, Password: d.Password, Up: d.Up, Ended: d.Ended, FromRemEnv: d.FromRemEnv}, onEvent)
	if err != nil {
		return nil, err
	}
	return srv, nil
}

func (s KeptServerStart) Commands(environ []string) (server *exec.Cmd, screen string, screenArgv, screenEnv []string) {
	own := withoutEnv(environ, KeptServerEnv)
	server = exec.Command(s.ServerCommand, s.ServerArgs...)
	server.Dir, server.Env = s.ServerDir, append(slices.Clone(own), s.ServerEnv...)
	if s.ServerOnlyEnv {
		server.Env = slices.Clone(s.ServerEnv)
	}
	screenArgv = s.ScreenArgv
	if len(screenArgv) == 0 {
		screenArgv = []string{"opencode"}
	}
	screenEnv = append(slices.Clone(own), s.ScreenEnv...)
	if s.ScreenOnlyEnv {
		screenEnv = slices.Clone(s.ScreenEnv)
	}
	return server, s.Screen, slices.Clone(screenArgv), screenEnv
}

func withoutEnv(env []string, name string) []string {
	out := make([]string, 0, len(env))
	for _, kv := range env {
		if !strings.HasPrefix(kv, name+"=") {
			out = append(out, kv)
		}
	}
	return out
}

func KeptServerStartOf(env []string) (KeptServerStart, error) {
	var spec KeptServerStart
	if err := json.Unmarshal([]byte(envValue(env, KeptServerEnv)), &spec); err != nil || spec.ServerCommand == "" || spec.Screen == "" || spec.ControlDir == "" {
		return KeptServerStart{}, errors.New("bento's OpenCode start is missing or invalid: bento's helper starts this command, not a person")
	}
	return spec, nil
}
