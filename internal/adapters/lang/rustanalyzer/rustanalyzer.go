package rustanalyzer

import (
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/lang/server"
)

const (
	PinnedRelease = "2026-09-21"
	Repo          = "rust-lang/rust-analyzer"
)

const probeTimeout = 15 * time.Second

type Adapter struct {
	Download func(ctx context.Context, url string) (io.ReadCloser, error)
}

func New() Adapter { return Adapter{} }

var _ server.Adapter = Adapter{}

func (Adapter) Name() string { return "rust-analyzer" }

func (Adapter) Pinned() string { return PinnedRelease }

func (Adapter) InstallNote() string {
	return "downloads the release from GitHub into bento's data folder, about 40 MB · rustup's copy is used when you have one"
}

func ManagedDir(dataDir string) string {
	return filepath.Join(dataDir, "lsp", "rust-analyzer_"+PinnedRelease)
}

func managedBin(dataDir string) string { return filepath.Join(ManagedDir(dataDir), "rust-analyzer") }

func AssetName() string {
	arch := runtime.GOARCH
	switch arch {
	case "arm64":
		arch = "aarch64"
	case "amd64":
		arch = "x86_64"
	}
	os := runtime.GOOS
	switch os {
	case "darwin":
		os = "apple-darwin"
	case "linux":
		os = "unknown-linux-gnu"
	}
	return "rust-analyzer-" + arch + "-" + os + ".gz"
}

func AssetURL() string {
	return "https://github.com/" + Repo + "/releases/download/" + PinnedRelease + "/" + AssetName()
}

func withStderr(err error) error {
	var ee *exec.ExitError
	if errors.As(err, &ee) && len(ee.Stderr) > 0 {
		return fmt.Errorf("%w: %s", err, strings.TrimSpace(string(ee.Stderr)))
	}
	return err
}

func (a Adapter) Locate(ctx context.Context, env server.Env) (server.Binary, error) {
	var probeErrs []error
	for _, c := range candidates(ctx, env) {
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

func candidates(ctx context.Context, env server.Env) []candidate {
	var out []candidate
	seen := map[string]bool{}
	add := func(p string, managed bool) {
		if p == "" || seen[p] {
			return
		}
		if st, err := env.Files.Stat(p); err != nil || st.IsDir() {
			return
		}
		seen[p] = true
		out = append(out, candidate{p, managed})
	}
	if rustup, err := env.LookPath("rustup"); err == nil {
		add(rustupWhich(ctx, env, rustup), false)
	}
	if p, err := env.LookPath("rust-analyzer"); err == nil {
		add(p, false)
	}
	if env.Home != "" {
		add(filepath.Join(env.Home, ".cargo", "bin", "rust-analyzer"), false)
	}
	if env.DataDir != "" {
		add(managedBin(env.DataDir), true)
	}
	return out
}

func rustupWhich(ctx context.Context, env server.Env, rustup string) string {
	ctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, rustup, "which", "rust-analyzer")
	cmd.Env = env.CommandEnv()
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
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
	line := strings.TrimSpace(strings.SplitN(out, "\n", 2)[0])
	rest, ok := strings.CutPrefix(line, "rust-analyzer ")
	if !ok || rest == "" {
		return ""
	}
	return rest
}

func (a Adapter) Install(ctx context.Context, env server.Env, progress func(string)) (server.Binary, error) {
	if env.DataDir == "" {
		return server.Binary{}, errors.New("installing rust-analyzer: bento's data dir is not set")
	}
	if progress == nil {
		progress = func(string) {}
	}
	dir := ManagedDir(env.DataDir)
	if err := env.Files.MkdirAll(dir, 0o755); err != nil {
		return server.Binary{}, fmt.Errorf("installing rust-analyzer: %w", err)
	}
	url := AssetURL()
	progress("Downloading " + AssetName())
	download := a.Download
	if download == nil {
		download = httpDownload
	}
	body, err := download(ctx, url)
	if err != nil {
		return server.Binary{}, fmt.Errorf("downloading %s: %w", url, err)
	}
	defer body.Close()
	gz, err := gzip.NewReader(body)
	if err != nil {
		return server.Binary{}, fmt.Errorf("%s is not gzip: %w", AssetName(), err)
	}
	tmp := managedBin(env.DataDir) + ".part"
	f, err := env.Files.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o755)
	if err != nil {
		return server.Binary{}, err
	}
	n, err := io.Copy(f, gz)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		env.Files.Remove(tmp)
		return server.Binary{}, fmt.Errorf("unpacking %s: %w", AssetName(), err)
	}
	progress(fmt.Sprintf("Unpacked %d MB", n>>20))
	if err := env.Files.Rename(tmp, managedBin(env.DataDir)); err != nil {
		return server.Binary{}, err
	}
	bin, err := probe(ctx, env, managedBin(env.DataDir))
	if err != nil {
		return server.Binary{}, fmt.Errorf("the downloaded rust-analyzer does not run: %w", err)
	}
	bin.Managed = true
	return bin, nil
}

func httpDownload(ctx context.Context, url string) (io.ReadCloser, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, fmt.Errorf("HTTP %s", resp.Status)
	}
	return resp.Body, nil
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
	return map[string]any{
		"lens":       map[string]any{"enable": false},
		"inlayHints": map[string]any{"enable": false},
	}
}

func (Adapter) InitializationOptions() any { return options() }

func (Adapter) Settings() any { return options() }

func (Adapter) Capabilities() server.Capabilities {
	return server.Capabilities{ImplementationUpwards: true, TypeHierarchy: false, SemanticTokens: true}
}

func (Adapter) WatchGlobs() []string { return []string{"**/*.rs", "**/Cargo.toml", "**/Cargo.lock"} }
