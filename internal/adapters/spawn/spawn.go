package spawn

import (
	"context"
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
}

func (c Cmd) Output() (stdout, stderr []byte, err error) {
	return c.OutputContext(context.Background())
}

func (c Cmd) OutputContext(ctx context.Context) (stdout, stderr []byte, err error) {
	noio.Check("exec")
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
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
