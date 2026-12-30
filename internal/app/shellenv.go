package app

import (
	"bytes"
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
)

const (
	shellEnvTimeout = 10 * time.Second
	shellEnvRetry   = time.Minute
	shellEnvMark    = "__BENTO_ENV__"
)

type shellEnv struct {
	reading        sync.Mutex
	mu             sync.Mutex
	env            []string
	failed         time.Time
	started        bool
	readAt, looked time.Time
}

func (s *shellEnv) known() ([]string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.env, s.env != nil
}

func (a *App) userShellEnv() []string {
	s := &a.shellEnv
	s.reading.Lock()
	defer s.reading.Unlock()
	s.mu.Lock()
	env, failed := s.env, s.failed
	s.mu.Unlock()
	if env != nil || !failed.IsZero() && a.now().Sub(failed) < shellEnvRetry {
		return env
	}
	return a.readUserShellEnv()
}

func (a *App) readUserShellEnv() []string {
	s := &a.shellEnv
	s.mu.Lock()
	s.readAt = a.now()
	s.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), shellEnvTimeout)
	defer cancel()
	env, err := readShellEnv(a.Files, ctx, a.programs(), a.loginShell())
	s.mu.Lock()
	defer s.mu.Unlock()
	if err != nil {
		s.failed = a.now()
		return nil
	}
	s.env, s.failed = env, time.Time{}
	return env
}

func (a *App) rereadShellEnv(then func()) {
	asked := a.now()
	a.background(func() {
		s := &a.shellEnv
		s.reading.Lock()
		s.mu.Lock()
		env, fresh := s.env, !s.readAt.Before(asked) && s.env != nil
		s.mu.Unlock()
		if !fresh {
			env = a.readUserShellEnv()
		}
		s.reading.Unlock()
		a.post(func() {
			if env != nil && a.AdoptEnv != nil {
				a.AdoptEnv(env)
			}
			then()
		})
	})
}

const shellLookEvery = time.Minute

const noAgentLookEvery = 2 * time.Second

func (a *App) lookAgainForPrograms(now time.Time) {
	every := shellLookEvery
	switch {
	case a.noAgentFound():
		every = noAgentLookEvery
	case !a.programMissingShown():
		return
	}
	a.lookPastTheShell(now, every)
}

func (a *App) LookForInstalledAgent() {
	if !a.lookPastTheShell(a.now(), shellLookEvery) {
		a.RefreshInstalledAgents()
	}
}

func (a *App) lookPastTheShell(now time.Time, every time.Duration) bool {
	s := &a.shellEnv
	s.mu.Lock()
	due := s.looked.IsZero() || now.Sub(s.looked) >= every
	if due {
		s.looked = now
	}
	s.mu.Unlock()
	if due {
		a.rereadShellEnv(a.RefreshInstalledAgents)
	}
	return due
}

func (a *App) noAgentFound() bool {
	return a.agents.known && !slices.ContainsFunc(a.agents.list, core.FoundAgent.Installed)
}

func (a *App) programMissingShown() bool {
	if r := a.signIn; r != nil && r.view.State == core.SignInNoProgram {
		return true
	}
	for _, acc := range a.State.Settings.Accounts {
		if acc.BrowserSignIn() && a.State.ProgramMissing(acc.Agent) != "" {
			return true
		}
	}
	return false
}

func (a *App) warmShellEnv(then func()) {
	s := &a.shellEnv
	s.mu.Lock()
	started := s.started
	s.started = true
	s.mu.Unlock()
	if started {
		return
	}
	a.background(func() {
		if a.userShellEnv() != nil {
			a.post(then)
		}
	})
}

func (a *App) loginShell() string {
	if a.Shell != "" {
		return a.Shell
	}
	if s := a.Files.Getenv("SHELL"); s != "" {
		return s
	}
	return "/bin/sh"
}

func readShellEnv(fsys files.FS, ctx context.Context, progs Programs, shell string) ([]string, error) {
	cmd := progs.Command(ctx, shell, "-l", "-i", "-c", "printf %s "+shellEnvMark+"; env -0; printf %s "+shellEnvMark)
	if home, err := fsys.UserHomeDir(); err == nil {
		cmd.Dir = home
	}
	cmd.Stdin = nil
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	cmd.WaitDelay = time.Second
	out, err := cmd.Output()
	_, rest, found := bytes.Cut(out, []byte(shellEnvMark))
	body, _, closed := bytes.Cut(rest, []byte(shellEnvMark))
	if !found || !closed {
		if err == nil {
			err = errors.New("the shell did not print its environment")
		}
		return nil, err
	}
	var env []string
	for kv := range strings.SplitSeq(string(body), "\x00") {
		name, _, ok := strings.Cut(kv, "=")
		if !ok || name == "" || name == "_" || name == "SHLVL" || name == "PWD" || name == "OLDPWD" {
			continue
		}
		env = append(env, kv)
	}
	if len(env) == 0 {
		return nil, errors.New("the shell printed an empty environment")
	}
	return env, nil
}
