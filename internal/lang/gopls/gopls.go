package gopls

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"go/version"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/crash"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/lang/server"
)

const (
	PinnedVersion = "v0.23.0"
	MinVersion    = "v0.19.0"
	Module        = "golang.org/x/tools/gopls"
)

const probeTimeout = 15 * time.Second

type Adapter struct{}

func New() Adapter { return Adapter{} }

var _ server.Adapter = Adapter{}

func (Adapter) Name() string { return "gopls" }

func (Adapter) Pinned() string { return PinnedVersion }

func (Adapter) InstallNote() string {
	return "installs with your Go into bento's data folder, about 8 s"
}

type goEnv struct {
	Go      string
	Version string
	GOBIN   string
	GOPATH  string
}

func queryGo(ctx context.Context, env server.Env) (goEnv, error) {
	goPath, err := env.LookPath("go")
	if err != nil {
		return goEnv{}, fmt.Errorf("go was not found on PATH; gopls needs it: %w", err)
	}
	ctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, goPath, "env", "GOVERSION", "GOBIN", "GOPATH")
	cmd.Env = env.CommandEnv()
	out, err := cmd.Output()
	if err != nil {
		return goEnv{}, fmt.Errorf("go env: %w", withStderr(err))
	}
	lines := strings.Split(strings.TrimRight(string(out), "\n"), "\n")
	for len(lines) < 3 {
		lines = append(lines, "")
	}
	g := goEnv{Go: goPath, Version: strings.TrimSpace(lines[0]), GOBIN: strings.TrimSpace(lines[1]), GOPATH: strings.TrimSpace(lines[2])}
	if env.GoVersion != "" {
		g.Version = env.GoVersion
	}
	if g.Version == "" {
		return goEnv{}, errors.New("go env did not report GOVERSION")
	}
	return g, nil
}

func withStderr(err error) error {
	var ee *exec.ExitError
	if errors.As(err, &ee) && len(ee.Stderr) > 0 {
		return fmt.Errorf("%w: %s", err, strings.TrimSpace(string(ee.Stderr)))
	}
	return err
}

func ManagedDir(dataDir, goVersion string) string {
	return filepath.Join(dataDir, "lsp", "gopls_"+PinnedVersion+"_go_"+strings.TrimPrefix(goVersion, "go"))
}

func (a Adapter) Locate(ctx context.Context, env server.Env) (server.Binary, error) {
	g, err := queryGo(ctx, env)
	if err != nil {
		return server.Binary{}, err
	}
	var outdated *server.Binary
	var probeErrs []error
	for _, c := range candidates(env, g) {
		bin, err := probe(ctx, env, c.path, g.Version)
		if err != nil {
			probeErrs = append(probeErrs, err)
			continue
		}
		bin.Managed = c.managed
		if !bin.Outdated {
			return bin, nil
		}
		if outdated == nil {
			outdated = &bin
		}
	}
	if outdated != nil {
		return *outdated, nil
	}
	return server.Binary{}, errors.Join(append([]error{server.ErrNotFound}, probeErrs...)...)
}

type candidate struct {
	path    string
	managed bool
}

func candidates(env server.Env, g goEnv) []candidate {
	var out []candidate
	seen := map[string]bool{}
	add := func(p string, managed bool) {
		if p == "" {
			return
		}
		key := p
		if r, err := env.Files.EvalSymlinks(p); err == nil {
			key = r
		}
		if seen[key] {
			return
		}
		if st, err := env.Files.Stat(p); err != nil || st.IsDir() {
			return
		}
		seen[key] = true
		out = append(out, candidate{p, managed})
	}
	if env.DataDir != "" {
		add(filepath.Join(ManagedDir(env.DataDir, g.Version), "gopls"), true)
		for _, p := range sameMinorInstalls(env.Files, env.DataDir, g.Version) {
			add(p, true)
		}
	}
	if p, err := env.LookPath("gopls"); err == nil {
		add(p, false)
	}
	if g.GOBIN != "" {
		add(filepath.Join(g.GOBIN, "gopls"), false)
	}
	if first := strings.Split(g.GOPATH, string(os.PathListSeparator))[0]; first != "" {
		add(filepath.Join(first, "bin", "gopls"), false)
	}
	if env.Home != "" {
		add(filepath.Join(env.Home, "go", "bin", "gopls"), false)
	}
	return out
}

func sameMinorInstalls(fsys files.FS, dataDir, goVersion string) []string {
	prefix := "gopls_" + PinnedVersion + "_go_"
	lang := strings.TrimPrefix(goVersion, "go")
	if i := strings.Index(lang, "."); i >= 0 {
		if j := strings.Index(lang[i+1:], "."); j >= 0 {
			lang = lang[:i+1+j]
		}
	}
	entries, _ := fsys.ReadDir(filepath.Join(dataDir, "lsp"))
	var out []string
	for _, e := range entries {
		v, ok := strings.CutPrefix(e.Name(), prefix)
		if ok && (v == lang || strings.HasPrefix(v, lang+".")) {
			out = append(out, filepath.Join(dataDir, "lsp", e.Name(), "gopls"))
		}
	}
	sort.Slice(out, func(i, j int) bool {
		vi := "go" + strings.TrimPrefix(filepath.Base(filepath.Dir(out[i])), prefix)
		vj := "go" + strings.TrimPrefix(filepath.Base(filepath.Dir(out[j])), prefix)
		return version.Compare(vi, vj) > 0
	})
	return out
}

func probe(ctx context.Context, env server.Env, path, goVersion string) (server.Binary, error) {
	ctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, "version", "-json")
	cmd.Env = env.CommandEnv()
	out, err := cmd.Output()
	if err != nil {
		return server.Binary{}, fmt.Errorf("%s version: %w", path, withStderr(err))
	}
	v, err := ParseVersion(out)
	if err != nil {
		return server.Binary{}, fmt.Errorf("%s: %w", path, err)
	}
	bin := server.Binary{Path: path, Version: v.Gopls, BuildGo: v.Go, Env: env.CommandEnv()}
	if why := Check(v, goVersion); why != "" {
		bin.Outdated, bin.Reason = true, why
	}
	return bin, nil
}

func InstallCommand(ctx context.Context, env server.Env, goPath, dir string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, goPath, "install", "-v", Module+"@"+PinnedVersion)
	cmd.Env = append(append([]string{}, env.CommandEnv()...), "GOBIN="+dir)
	return cmd
}

func (a Adapter) Install(ctx context.Context, env server.Env, progress func(string)) (server.Binary, error) {
	if env.DataDir == "" {
		return server.Binary{}, errors.New("installing gopls: bento's data dir is not set")
	}
	g, err := queryGo(ctx, env)
	if err != nil {
		return server.Binary{}, err
	}
	dir := ManagedDir(env.DataDir, g.Version)
	if err := env.Files.MkdirAll(dir, 0o755); err != nil {
		return server.Binary{}, fmt.Errorf("installing gopls: %w", err)
	}
	if progress == nil {
		progress = func(string) {}
	}
	cmd := InstallCommand(ctx, env, g.Go, dir)
	tail, err := runStreaming(cmd, progress)
	if err != nil {
		return server.Binary{}, fmt.Errorf("go install %s@%s: %w\n%s", Module, PinnedVersion, err, tail)
	}
	bin, err := probe(ctx, env, filepath.Join(dir, "gopls"), g.Version)
	if err != nil {
		return server.Binary{}, fmt.Errorf("the installed gopls does not run: %w", err)
	}
	bin.Managed = true
	return bin, nil
}

func runStreaming(cmd *exec.Cmd, progress func(string)) (string, error) {
	r, w := io.Pipe()
	cmd.Stdout, cmd.Stderr = w, w
	if err := cmd.Start(); err != nil {
		return "", err
	}
	var (
		mu   sync.Mutex
		tail []string
		done = make(chan struct{})
	)
	crash.Go("gopls: reading go install output", func() {
		defer close(done)
		sc := bufio.NewScanner(r)
		for sc.Scan() {
			line := sc.Text()
			mu.Lock()
			tail = append(tail, line)
			if len(tail) > 20 {
				tail = tail[1:]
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
	return strings.Join(tail, "\n"), err
}

func (Adapter) Command(bin server.Binary, rootDir string) *exec.Cmd {
	cmd := exec.Command(bin.Path)
	cmd.Dir = rootDir
	if bin.Env != nil {
		cmd.Env = bin.Env
	}
	return cmd
}

func options() map[string]any {
	return map[string]any{"semanticTokens": true}
}

func (Adapter) InitializationOptions() any { return options() }

func (Adapter) Settings() any { return options() }

func (Adapter) Capabilities() server.Capabilities {
	return server.Capabilities{ImplementationUpwards: true, TypeHierarchy: true, SemanticTokens: true}
}

func (Adapter) WatchGlobs() []string { return []string{"**/*.{go,mod,sum,work}"} }
