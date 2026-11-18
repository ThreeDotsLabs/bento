package app

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"sync"

	"github.com/ThreeDotsLabs/bento/internal/noio"

	"github.com/ThreeDotsLabs/bento/internal/adapters/spawn"
	"github.com/ThreeDotsLabs/bento/internal/files"
)

type Programs interface {
	Command(ctx context.Context, name string, args ...string) *exec.Cmd
	Spawn(c spawn.Cmd) (stdout, stderr []byte, err error)
}

func RealPrograms(fsys files.FS) Programs { return realPrograms{fsys: fsys} }

type realPrograms struct{ fsys files.FS }

func (p realPrograms) Command(ctx context.Context, name string, args ...string) *exec.Cmd {
	noio.Check("exec")
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Env = p.fsys.Environ()
	return cmd
}

func (p realPrograms) Spawn(c spawn.Cmd) ([]byte, []byte, error) {
	noio.Check("exec")
	if c.Env == nil {
		c.Env = p.fsys.Environ()
	}
	return c.Output()
}

type RefusedPrograms struct {
	mu    sync.Mutex
	asked []string
}

var ErrNoPrograms = errors.New("this world starts no programs")

func (r *RefusedPrograms) Command(_ context.Context, name string, args ...string) *exec.Cmd {
	r.ask(name, args)
	return &exec.Cmd{Path: name, Args: append([]string{name}, args...), Err: fmt.Errorf("%s: %w", name, ErrNoPrograms)}
}

func (r *RefusedPrograms) Spawn(c spawn.Cmd) ([]byte, []byte, error) {
	r.ask(c.Path, c.Args)
	return nil, nil, fmt.Errorf("%s: %w", c.Path, ErrNoPrograms)
}

func (r *RefusedPrograms) ask(name string, args []string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.asked = append(r.asked, strings.TrimSpace(name+" "+strings.Join(args, " ")))
}

func (r *RefusedPrograms) Asked() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), r.asked...)
}

func (a *App) programs() Programs { return a.Programs }

func (a *App) runOutput(name string, args ...string) ([]byte, error) {
	return a.programs().Command(context.Background(), name, args...).Output()
}

type programCmd = exec.Cmd

func exited(err error) bool {
	var exit *exec.ExitError
	return errors.As(err, &exit)
}

func exitCode(err error) int {
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return exit.ExitCode()
	}
	return -1
}
