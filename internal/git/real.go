package git

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/adapters/gitcmd"
	"github.com/ThreeDotsLabs/bento/internal/adapters/spawn"
	"github.com/ThreeDotsLabs/bento/internal/files"
)

type Git struct{ fsys files.FS }

func New(fsys files.FS) Git { return Git{fsys: fsys} }

type Real interface {
	Repo
	Surgery
}

var _ Real = (*repo)(nil)

func (g Git) Open(dir string) (Repo, error) { return OpenReal(g.fsys, dir) }

func OpenReal(fsys files.FS, dir string) (Real, error) {
	if st, err := fsys.Stat(dir); err != nil || !st.IsDir() {
		return nil, fmt.Errorf("%s: %w", dir, ErrNotARepository)
	}
	out, err := runNow(fsys, dir, "rev-parse", "--path-format=absolute", "--show-toplevel", "--absolute-git-dir", "--git-common-dir", "--show-object-format")
	if err != nil {
		if errors.Is(err, ErrNotARepository) {
			return nil, err
		}
		return nil, fmt.Errorf("%s: %w", dir, err)
	}
	f := strings.Split(strings.TrimRight(out, "\n"), "\n")
	if len(f) < 4 {
		return nil, fmt.Errorf("%s: git rev-parse said %q: %w", dir, out, ErrNotARepository)
	}
	return &repo{fsys: fsys, top: f[0], gitDir: f[1], common: f[2], format: f[3]}, nil
}

type repo struct {
	fsys                files.FS
	top, gitDir, common string
	format              string
}

type urgentKey struct{}

func Urgent(ctx context.Context) context.Context { return context.WithValue(ctx, urgentKey{}, true) }

func (r *repo) read(ctx context.Context, args ...string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if ctx.Value(urgentKey{}) != nil {
		return runNow(r.fsys, r.top, args...)
	}
	out, err := gitcmd.Run(r.fsys, r.top, args...)
	if err != nil {
		return "", classified(err.Error(), err)
	}
	return out, nil
}

func runNow(fsys files.FS, dir string, args ...string) (string, error) {
	out, err := gitcmd.RunNow(fsys, dir, args...)
	if err != nil {
		return "", classified(err.Error(), err)
	}
	return out, nil
}

func (r *repo) exit(ctx context.Context, args ...string) (stdout, stderr string, code int, err error) {
	if err := ctx.Err(); err != nil {
		return "", "", 0, err
	}
	out, errOut, err := spawn.Cmd{
		Path:     "git",
		Args:     gitcmd.Args(args...),
		Dir:      r.top,
		Env:      append(r.fsys.Environ(), "GIT_TERMINAL_PROMPT=0", "GIT_OPTIONAL_LOCKS=0"),
		PipeWait: gitcmd.PipeWait,
	}.Output()
	var ex *exec.ExitError
	if errors.As(err, &ex) {
		return string(out), string(errOut), ex.ExitCode(), nil
	}
	return string(out), string(errOut), 0, err
}

func (r *repo) input(ctx context.Context, stdin io.Reader, env []string, args ...string) (string, error) {
	cmd := gitcmd.CommandContext(r.fsys, ctx, r.top, args...)
	cmd.Stdin = stdin
	cmd.Env = append(cmd.Env, env...)
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	err := cmd.Run()
	if errors.Is(err, exec.ErrWaitDelay) {
		err = nil
	}
	if err != nil {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		msg := strings.TrimSpace(errOut.String())
		return "", classified(msg, fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), err, msg))
	}
	return out.String(), nil
}

func (r *repo) abs(path string) string {
	if filepath.IsAbs(path) {
		return path
	}
	return filepath.Join(r.top, path)
}

func lines(out string) []string {
	var list []string
	for _, s := range strings.Split(strings.TrimRight(out, "\n"), "\n") {
		if s != "" {
			list = append(list, s)
		}
	}
	return list
}

func zeroOid(s string) bool { return strings.Trim(s, "0") == "" }

func oidOf(s string) Oid {
	if zeroOid(s) {
		return ""
	}
	return Oid(s)
}
