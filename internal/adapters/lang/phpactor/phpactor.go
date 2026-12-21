package phpactor

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/adapters/lang/langkit"
	"github.com/ThreeDotsLabs/bento/internal/lang/server"
)

const (
	PinnedVersion = "2026.11.22.0"
	MinPHP        = "8.2"
)

var phar = langkit.Asset{
	URL:    "https://github.com/phpactor/phpactor/releases/download/" + PinnedVersion + "/phpactor.phar",
	SHA256: "1ae84e18348754a94ad28b14d3ec341aded0d2c082be61e155bc33fc42690659", Size: 4816289, Format: langkit.Raw, File: "phpactor.phar",
}

var Pins = langkit.Pins{langkit.DarwinARM64: phar, langkit.DarwinAMD64: phar, langkit.LinuxARM64: phar, langkit.LinuxAMD64: phar}

type Adapter struct{ langkit.Source }

func New() Adapter { return Adapter{} }

var _ server.Adapter = Adapter{}

func (Adapter) Name() string   { return "phpactor" }
func (Adapter) Pinned() string { return PinnedVersion }

func (a Adapter) InstallNote() string {
	pin, ok := a.Pin(Pins)
	if !ok {
		return ""
	}
	return langkit.DownloadNote(pin, "GitHub") + " · runs on your PHP"
}

var managed = langkit.Managed{Name: "phpactor", Pinned: PinnedVersion}

func ManagedDir(dataDir string) string { return managed.Dir(dataDir, PinnedVersion) }

func managedPhar(dataDir string) string { return pharIn(ManagedDir(dataDir)) }

func pharIn(dir string) string { return filepath.Join(dir, "phpactor.phar") }

func php(ctx context.Context, env server.Env) (string, error) {
	needs := &server.Needs{How: "runs on", What: "PHP " + MinPHP + " or newer", Short: "PHP"}
	path, err := env.LookPath("php")
	if err != nil {
		needs.Found = langkit.NotOnPath("php")
		return "", needs
	}
	out, err := langkit.Output(ctx, env, path, "-r", "echo PHP_VERSION;")
	if err != nil {
		return "", err
	}
	v := strings.TrimSpace(out)
	if !atLeast(v, MinPHP) {
		needs.Found = "this Mac has PHP " + v
		return "", needs
	}
	return path, nil
}

func atLeast(v, min string) bool {
	parse := func(s string) (int, int) {
		parts := strings.SplitN(s, ".", 3)
		major, _ := strconv.Atoi(parts[0])
		minor := 0
		if len(parts) > 1 {
			minor, _ = strconv.Atoi(parts[1])
		}
		return major, minor
	}
	a, b := parse(v)
	x, y := parse(min)
	return a > x || (a == x && b >= y)
}

func (a Adapter) Locate(ctx context.Context, env server.Env) (server.Binary, error) {
	phpPath, err := php(ctx, env)
	if err != nil {
		return server.Binary{}, err
	}
	if p, err := env.LookPath("phpactor"); err == nil {
		out, err := langkit.CombinedOutput(ctx, env, p, "--version")
		if v := langkit.VersionIn(out); err == nil && v != "" {
			return server.Binary{Path: p, Version: v, Env: env.CommandEnv()}, nil
		}
	}
	if v, dir, ok := managed.Find(env, func(dir, _ string) bool { return langkit.Exists(env, pharIn(dir)) }); ok {
		return installed(env, phpPath, dir, v), nil
	}
	return server.Binary{}, server.ErrNotFound
}

func installed(env server.Env, phpPath, dir, version string) server.Binary {
	return server.Binary{Path: pharIn(dir), Runtime: phpPath, Version: version, Managed: true, Newer: managed.Newer(version), Env: env.CommandEnv()}
}

func (a Adapter) Install(ctx context.Context, env server.Env, progress func(string)) (server.Binary, error) {
	if env.DataDir == "" {
		return server.Binary{}, errors.New("installing phpactor: bento's data dir is not set")
	}
	phpPath, err := php(ctx, env)
	if err != nil {
		return server.Binary{}, err
	}
	pin, ok := a.Pin(Pins)
	if !ok {
		return server.Binary{}, langkit.NoBuild("phpactor", a.On())
	}
	if err := langkit.Install(ctx, env.Files, a.Fetch, pin, ManagedDir(env.DataDir), progress); err != nil {
		return server.Binary{}, err
	}
	if _, err := langkit.Output(ctx, env, phpPath, managedPhar(env.DataDir), "--version"); err != nil {
		return server.Binary{}, fmt.Errorf("the downloaded phpactor does not run: %w", err)
	}
	managed.Prune(env, progress)
	return installed(env, phpPath, ManagedDir(env.DataDir), PinnedVersion), nil
}

func (Adapter) Command(bin server.Binary, rootDir string) *exec.Cmd {
	if bin.Runtime != "" {
		return langkit.Command(server.Binary{Path: bin.Runtime, Env: bin.Env}, rootDir, bin.Path, "language-server")
	}
	return langkit.Command(bin, rootDir, "language-server")
}

func (Adapter) InitializationOptions() any { return map[string]any{} }
func (Adapter) Settings() any              { return map[string]any{} }

func (Adapter) Capabilities() server.Capabilities {
	return server.Capabilities{ImplementationUpwards: false}
}

func (Adapter) WatchGlobs() []string {
	return []string{"**/*.{php,phtml}", "**/composer.json", "**/composer.lock"}
}

func (Adapter) Downloads() []langkit.Pins { return []langkit.Pins{Pins} }

func (Adapter) Formatter() string { return "" }
