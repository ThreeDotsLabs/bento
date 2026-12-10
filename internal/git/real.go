package git

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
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
	if st, err := fsys.Stat(dir); errors.Is(err, fs.ErrPermission) {
	} else if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("%s: %w (%w)", dir, ErrNotARepository, err)
	} else if err != nil || !st.IsDir() {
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

func IsUrgent(ctx context.Context) bool { return ctx.Value(urgentKey{}) != nil }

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

func (r *repo) turn(ctx context.Context) (release func(), err error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if ctx.Value(urgentKey{}) != nil {
		return func() {}, nil
	}
	return gitcmd.TurnFor(ctx, r.fsys, r.top)
}

func runNow(fsys files.FS, dir string, args ...string) (string, error) {
	out, err := gitcmd.RunNow(fsys, dir, args...)
	if err != nil {
		return "", classified(err.Error(), err)
	}
	return out, nil
}

func (r *repo) exit(ctx context.Context, args ...string) (stdout, stderr string, code int, err error) {
	release, err := r.turn(ctx)
	if err != nil {
		return "", "", 0, err
	}
	defer release()
	cmd := gitcmd.Spawn(r.fsys, r.top, args...)
	cmd.Low = !IsUrgent(ctx)
	out, errOut, err := cmd.OutputContext(ctx)
	if code, ok := spawn.ExitCodeOf(err); ok {
		return string(out), string(errOut), code, nil
	}
	return string(out), string(errOut), 0, err
}

func (r *repo) input(ctx context.Context, stdin io.Reader, env []string, args ...string) (string, error) {
	release, err := r.turn(ctx)
	if err != nil {
		return "", err
	}
	defer release()
	cmd := gitcmd.Spawn(r.fsys, r.top, args...)
	cmd.Low = !IsUrgent(ctx)
	cmd.Stdin = stdin
	cmd.Env = append(cmd.Env, env...)
	out, errOut, err := cmd.OutputContext(ctx)
	if err != nil {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		return "", classified(gitcmd.Said(string(errOut)), &gitcmd.Error{Args: args, Err: err, Stderr: string(errOut)})
	}
	return string(out), nil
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

func FoldersOf(r Repo) (top, gitDir, common string, ok bool) {
	x, ok := r.(*repo)
	if !ok {
		return "", "", "", false
	}
	return x.top, x.gitDir, x.common, true
}
