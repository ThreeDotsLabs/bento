package langkit

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/crash"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/lang/server"
	"github.com/ThreeDotsLabs/bento/internal/said"
)

const ProbeTimeout = 15 * time.Second

type Candidate struct {
	Path    string
	Managed bool
	Where   string
	Newer   string
}

func Existing(fsys files.FS, cands []Candidate) []Candidate {
	var out []Candidate
	seen := map[string]bool{}
	for _, c := range cands {
		if c.Path == "" {
			continue
		}
		key := c.Path
		if r, err := fsys.EvalSymlinks(c.Path); err == nil {
			key = r
		}
		if seen[key] {
			continue
		}
		if st, err := fsys.Stat(c.Path); err != nil || st.IsDir() {
			continue
		}
		seen[key] = true
		out = append(out, c)
	}
	return out
}

func OnPath(env server.Env, name string) []Candidate {
	p, err := env.LookPath(name)
	if err != nil {
		return nil
	}
	return []Candidate{{Path: p}}
}

func Output(ctx context.Context, env server.Env, path string, args ...string) (string, error) {
	out, err := run(ctx, env, false, path, args...)
	if err != nil {
		return "", fmt.Errorf("%s %s: %w", path, strings.Join(args, " "), err)
	}
	return out, nil
}

func CombinedOutput(ctx context.Context, env server.Env, path string, args ...string) (string, error) {
	out, err := run(ctx, env, true, path, args...)
	if err != nil {
		return out, fmt.Errorf("%s %s: %w", path, strings.Join(args, " "), err)
	}
	return out, nil
}

func run(ctx context.Context, env server.Env, combined bool, path string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, ProbeTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, args...)
	cmd.Env = env.CommandEnv()
	var out []byte
	var err error
	if combined {
		out, err = cmd.CombinedOutput()
	} else {
		out, err = cmd.Output()
	}
	return string(out), WithStderr(err)
}

func WithStderr(err error) error {
	var ee *exec.ExitError
	if errors.As(err, &ee) && len(ee.Stderr) > 0 {
		return fmt.Errorf("%w: %s", err, strings.TrimSpace(string(ee.Stderr)))
	}
	return err
}

func Probe(ctx context.Context, env server.Env, c Candidate, parse func(string) string, args ...string) (server.Binary, error) {
	out, err := CombinedOutput(ctx, env, c.Path, args...)
	if err != nil {
		return server.Binary{}, err
	}
	v := parse(out)
	if v == "" {
		return server.Binary{}, fmt.Errorf("%s %s said %q", c.Path, strings.Join(args, " "), strings.TrimSpace(out))
	}
	return server.Binary{Path: c.Path, Version: v, Managed: c.Managed, Where: c.Where, Newer: c.Newer, Env: env.CommandEnv()}, nil
}

func First(ctx context.Context, env server.Env, cands []Candidate, probe func(Candidate) (server.Binary, error)) (server.Binary, error) {
	var errs []error
	for _, c := range Existing(env.Files, cands) {
		bin, err := probe(c)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		return bin, nil
	}
	return server.Binary{}, errors.Join(append([]error{server.ErrNotFound}, errs...)...)
}

func Command(bin server.Binary, rootDir string, args ...string) *exec.Cmd {
	cmd := exec.Command(bin.Path, args...)
	cmd.Dir = rootDir
	if bin.Env != nil {
		cmd.Env = bin.Env
	}
	return cmd
}

const MaxOutput = 16 << 10

func RunStreaming(cmd *exec.Cmd, progress func(string)) (string, error) {
	if progress == nil {
		progress = func(string) {}
	}
	r, w := io.Pipe()
	cmd.Stdout, cmd.Stderr = w, w
	if err := cmd.Start(); err != nil {
		return "", err
	}
	var (
		mu   sync.Mutex
		kept []byte
		done = make(chan struct{})
	)
	crash.Go("langkit: reading an install's output", func() {
		defer close(done)
		sc := bufio.NewScanner(r)
		for sc.Scan() {
			line := sc.Text()
			mu.Lock()
			kept = append(append(kept, line...), '\n')
			if over := len(kept) - MaxOutput; over > 0 {
				kept = append(kept[:0], kept[over:]...)
			}
			mu.Unlock()
			progress(line)
		}
		_, _ = io.Copy(io.Discard, r)
	})
	err := cmd.Wait()
	w.Close()
	<-done
	mu.Lock()
	defer mu.Unlock()
	return string(kept), err
}

type InstallFailed struct {
	Program string
	Err     error
	Output  string
}

func (e *InstallFailed) Error() string {
	if why := said.Why(e.Output); why != "" {
		return e.Program + " said: " + why
	}
	w := said.Of(e.Err)
	if rest, ok := strings.CutPrefix(w, "it "); ok {
		return e.Program + " " + rest + " and said nothing."
	}
	return e.Program + " said nothing (" + w + ")."
}

func (e *InstallFailed) Unwrap() error { return e.Err }

type Platform string

const (
	DarwinARM64 Platform = "darwin-arm64"
	DarwinAMD64 Platform = "darwin-amd64"
	LinuxARM64  Platform = "linux-arm64"
	LinuxAMD64  Platform = "linux-amd64"
)

func ThisPlatform() Platform { return Platform(runtime.GOOS + "-" + runtime.GOARCH) }

func (p Platform) Arch() string {
	_, arch, _ := strings.Cut(string(p), "-")
	if arch == "amd64" {
		return "x86_64"
	}
	return arch
}

func NoBuild(name string, p Platform) *server.Needs {
	return &server.Needs{How: "runs on", What: "a build for this Mac", Short: "a build", Found: "no " + name + " build for this Mac (" + p.Arch() + ")"}
}

func NotOnPath(program string) string { return "no " + program + " on this Mac's PATH" }
