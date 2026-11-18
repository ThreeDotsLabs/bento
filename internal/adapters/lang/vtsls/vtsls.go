package vtsls

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/crash"
	"github.com/ThreeDotsLabs/bento/internal/lang/server"
)

const (
	PinnedVersion = "0.3.0"
	MinNode       = 18
	Package       = "@vtsls/language-server"
)

const probeTimeout = 15 * time.Second

type Adapter struct{}

func New() Adapter { return Adapter{} }

var _ server.Adapter = Adapter{}

func (Adapter) Name() string { return "vtsls" }

func (Adapter) Pinned() string { return PinnedVersion }

func (Adapter) InstallNote() string {
	return "installs with npm into bento's data folder and runs on your node"
}

func ManagedDir(dataDir string) string {
	return filepath.Join(dataDir, "lsp", "vtsls_"+PinnedVersion)
}

func managedBin(dataDir string) string {
	return filepath.Join(ManagedDir(dataDir), "node_modules", ".bin", "vtsls")
}

func nodeVersion(ctx context.Context, env server.Env) (string, error) {
	node, err := env.LookPath("node")
	if err != nil {
		return "", fmt.Errorf("node was not found on PATH; vtsls runs on node %d or newer: %w", MinNode, err)
	}
	ctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, node, "--version")
	cmd.Env = env.CommandEnv()
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("node --version: %w", withStderr(err))
	}
	v := strings.TrimSpace(string(out))
	major, ok := majorOf(v)
	if !ok {
		return "", fmt.Errorf("node --version said %q", v)
	}
	if major < MinNode {
		return "", fmt.Errorf("node %s is too old; vtsls needs node %d or newer", v, MinNode)
	}
	return node, nil
}

func majorOf(v string) (int, bool) {
	v = strings.TrimPrefix(strings.TrimSpace(v), "v")
	head, _, _ := strings.Cut(v, ".")
	n, err := strconv.Atoi(head)
	return n, err == nil
}

func withStderr(err error) error {
	var ee *exec.ExitError
	if errors.As(err, &ee) && len(ee.Stderr) > 0 {
		return fmt.Errorf("%w: %s", err, strings.TrimSpace(string(ee.Stderr)))
	}
	return err
}

func (a Adapter) Locate(ctx context.Context, env server.Env) (server.Binary, error) {
	if _, err := nodeVersion(ctx, env); err != nil {
		return server.Binary{}, err
	}
	var probeErrs []error
	for _, c := range candidates(env) {
		bin, err := probe(ctx, env, c.path)
		if err != nil {
			probeErrs = append(probeErrs, err)
			continue
		}
		bin.Managed = c.managed
		return bin, nil
	}
	return server.Binary{}, errors.Join(append([]error{server.ErrNotFound}, probeErrs...)...)
}

type candidate struct {
	path    string
	managed bool
}

func candidates(env server.Env) []candidate {
	var out []candidate
	add := func(p string, managed bool) {
		if st, err := env.Files.Stat(p); err != nil || st.IsDir() {
			return
		}
		out = append(out, candidate{p, managed})
	}
	if env.DataDir != "" {
		add(managedBin(env.DataDir), true)
	}
	if p, err := env.LookPath("vtsls"); err == nil {
		add(p, false)
	}
	return out
}

func probe(ctx context.Context, env server.Env, path string) (server.Binary, error) {
	ctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, "--version")
	cmd.Env = env.CommandEnv()
	out, err := cmd.Output()
	if err != nil {
		return server.Binary{}, fmt.Errorf("%s --version: %w", path, withStderr(err))
	}
	v := ParseVersion(string(out))
	if v == "" {
		return server.Binary{}, fmt.Errorf("%s --version said %q", path, strings.TrimSpace(string(out)))
	}
	return server.Binary{Path: path, Version: v, Env: env.CommandEnv()}, nil
}

func ParseVersion(out string) string {
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		fields := strings.Fields(line)
		v := strings.TrimPrefix(fields[len(fields)-1], "v")
		if _, ok := majorOf(v); ok && strings.Contains(v, ".") {
			return v
		}
	}
	return ""
}

func InstallCommand(ctx context.Context, env server.Env, npm, dir string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, npm, "install", "--no-fund", "--no-audit", "--loglevel", "info", "--prefix", dir, Package+"@"+PinnedVersion)
	cmd.Env = env.CommandEnv()
	return cmd
}

func (a Adapter) Install(ctx context.Context, env server.Env, progress func(string)) (server.Binary, error) {
	if env.DataDir == "" {
		return server.Binary{}, errors.New("installing vtsls: bento's data dir is not set")
	}
	if _, err := nodeVersion(ctx, env); err != nil {
		return server.Binary{}, err
	}
	npm, err := env.LookPath("npm")
	if err != nil {
		return server.Binary{}, fmt.Errorf("npm was not found on PATH: %w", err)
	}
	dir := ManagedDir(env.DataDir)
	if err := env.Files.MkdirAll(dir, 0o755); err != nil {
		return server.Binary{}, fmt.Errorf("installing vtsls: %w", err)
	}
	if progress == nil {
		progress = func(string) {}
	}
	tail, err := runStreaming(InstallCommand(ctx, env, npm, dir), progress)
	if err != nil {
		return server.Binary{}, fmt.Errorf("npm install %s@%s: %w\n%s", Package, PinnedVersion, err, tail)
	}
	bin, err := probe(ctx, env, managedBin(env.DataDir))
	if err != nil {
		return server.Binary{}, fmt.Errorf("the installed vtsls does not run: %w", err)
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
	crash.Go("vtsls: reading npm install output", func() {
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
	cmd := exec.Command(bin.Path, "--stdio")
	cmd.Dir = rootDir
	if bin.Env != nil {
		cmd.Env = bin.Env
	}
	return cmd
}

func (Adapter) InitializationOptions() any { return map[string]any{} }

func (Adapter) Settings() any {
	return map[string]any{
		"typescript": map[string]any{"referencesCodeLens": map[string]any{"enabled": false}, "implementationsCodeLens": map[string]any{"enabled": false}},
		"javascript": map[string]any{"referencesCodeLens": map[string]any{"enabled": false}},
		"vtsls":      map[string]any{"experimental": map[string]any{"completion": map[string]any{"enableServerSideFuzzyMatch": false}}},
	}
}

func (Adapter) Capabilities() server.Capabilities {
	return server.Capabilities{ImplementationUpwards: false, TypeHierarchy: false, SemanticTokens: true}
}

func (Adapter) WatchGlobs() []string {
	return []string{"**/*.{ts,tsx,mts,cts,js,jsx,mjs,cjs,json}"}
}
