package spawn

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/noio"
)

type Cmd struct {
	Path     string
	Args     []string
	Dir      string
	Env      []string
	PipeWait time.Duration
	Stdin    io.Reader
	Runner   Runner
	Low      bool
}

const LowNice = 10

type Runner interface {
	Output(ctx context.Context, c Cmd) (stdout, stderr []byte, err error)
}

type StreamRunner interface {
	OutputTo(ctx context.Context, c Cmd, stdout io.Writer) (stderr []byte, err error)
}

func (c Cmd) OutputToContext(ctx context.Context, w io.Writer) (stderr []byte, err error) {
	if sr, ok := c.Runner.(StreamRunner); ok {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		return sr.OutputTo(ctx, c, w)
	}
	out, errOut, err := c.OutputContext(ctx)
	if len(out) > 0 {
		if _, werr := w.Write(out); werr != nil && err == nil {
			err = werr
		}
	}
	return errOut, err
}

type ExitError struct {
	Code   int
	Stderr []byte
}

func (e *ExitError) Error() string { return fmt.Sprintf("exit status %d", e.Code) }

func (e *ExitError) ExitCode() int { return e.Code }

func ExitCodeOf(err error) (int, bool) {
	var coded interface{ ExitCode() int }
	if errors.As(err, &coded) {
		return coded.ExitCode(), true
	}
	return 0, false
}

func (c Cmd) Output() (stdout, stderr []byte, err error) {
	return c.OutputContext(context.Background())
}

func (c Cmd) OutputContext(ctx context.Context) (stdout, stderr []byte, err error) {
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	if c.Runner != nil {
		return c.Runner.Output(ctx, c)
	}
	noio.Check("exec")
	path, err := lookPath(c.Path, c.Env)
	if err != nil {
		return nil, nil, err
	}
	return c.output(ctx, path, lastOfEach(c.Env))
}

func lookPath(name string, env []string) (string, error) {
	if strings.Contains(name, "/") {
		return exec.LookPath(name)
	}
	path := ""
	for _, kv := range env {
		if v, ok := strings.CutPrefix(kv, "PATH="); ok {
			path = v
		}
	}
	for _, dir := range filepath.SplitList(path) {
		if dir == "" {
			dir = "."
		}
		if p, err := exec.LookPath(filepath.Join(dir, name)); err == nil {
			return p, nil
		}
	}
	return "", &exec.Error{Name: name, Err: exec.ErrNotFound}
}

func lastOfEach(env []string) []string {
	seen := make(map[string]bool, len(env))
	out := make([]string, 0, len(env))
	for i := len(env) - 1; i >= 0; i-- {
		name, _, _ := strings.Cut(env[i], "=")
		if seen[name] {
			continue
		}
		seen[name] = true
		out = append(out, env[i])
	}
	slices.Reverse(out)
	return out
}
