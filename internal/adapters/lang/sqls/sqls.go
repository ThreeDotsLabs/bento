package sqls

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"

	"github.com/ThreeDotsLabs/bento/internal/adapters/lang/langkit"
	"github.com/ThreeDotsLabs/bento/internal/lang/server"
)

const (
	PinnedVersion = "0.2.48"
	Module        = "github.com/sqls-server/sqls"
)

var Pins = langkit.Pins{
	langkit.DarwinAMD64: {URL: "https://github.com/sqls-server/sqls/releases/download/v" + PinnedVersion + "/sqls-darwin-" + PinnedVersion + ".zip",
		SHA256: "b44165ca597a4b4298d56657bc911aa3ca8a591befefde4e29566923c6229f3d", Size: 10731807, Format: langkit.Zip},
	langkit.LinuxAMD64: {URL: "https://github.com/sqls-server/sqls/releases/download/v" + PinnedVersion + "/sqls-linux-" + PinnedVersion + ".zip",
		SHA256: "30047b92c41658c821b7803d2c2a3a1ce4e17ee769ceff6f24bb9e3daaf5d4dc", Size: 10736904, Format: langkit.Zip},
}

type Adapter struct{ langkit.Source }

func New() Adapter { return Adapter{} }

var _ server.Adapter = Adapter{}

func (Adapter) Name() string   { return "sqls" }
func (Adapter) Pinned() string { return PinnedVersion }

func (a Adapter) InstallNote() string {
	if pin, ok := a.Pin(Pins); ok {
		return langkit.DownloadNote(pin, "GitHub")
	}
	return "builds with your Go into bento's data folder"
}

var managed = langkit.Managed{Name: "sqls", Pinned: PinnedVersion}

func ManagedDir(dataDir string) string { return managed.Dir(dataDir, PinnedVersion) }

func binIn(dir, _ string) string { return filepath.Join(dir, "sqls") }

func (a Adapter) Locate(ctx context.Context, env server.Env) (server.Binary, error) {
	cands := langkit.OnPath(env, "sqls")
	if env.Home != "" {
		cands = append(cands, langkit.Candidate{Path: filepath.Join(env.Home, "go", "bin", "sqls")})
	}
	cands = append(cands, managed.Candidates(env, binIn)...)
	bin, err := langkit.First(ctx, env, cands, a.probe(ctx, env))
	if errors.Is(err, server.ErrNotFound) {
		if _, ok := a.Pin(Pins); !ok {
			if _, gerr := env.LookPath("go"); gerr != nil {
				return server.Binary{}, &server.Needs{How: "builds with", What: "Go", Short: "Go", Found: langkit.NotOnPath("go")}
			}
		}
	}
	return bin, err
}

func (a Adapter) probe(ctx context.Context, env server.Env) func(langkit.Candidate) (server.Binary, error) {
	return func(c langkit.Candidate) (server.Binary, error) {
		return langkit.Probe(ctx, env, c, langkit.VersionIn, "--version")
	}
}

func InstallCommand(ctx context.Context, env server.Env, goPath, dir string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, goPath, "install", "-v", Module+"@v"+PinnedVersion)
	cmd.Env = append(append([]string{}, env.CommandEnv()...), "GOBIN="+dir)
	return cmd
}

func (a Adapter) Install(ctx context.Context, env server.Env, progress func(string)) (server.Binary, error) {
	if env.DataDir == "" {
		return server.Binary{}, errors.New("installing sqls: bento's data dir is not set")
	}
	dir := ManagedDir(env.DataDir)
	if pin, ok := a.Pin(Pins); ok {
		if err := langkit.Install(ctx, env.Files, a.Fetch, pin, dir, progress); err != nil {
			return server.Binary{}, err
		}
	} else {
		goPath, err := env.LookPath("go")
		if err != nil {
			return server.Binary{}, &server.Needs{How: "builds with", What: "Go", Short: "Go", Found: langkit.NotOnPath("go")}
		}
		if err := env.Files.MkdirAll(dir, 0o755); err != nil {
			return server.Binary{}, err
		}
		if tail, err := langkit.RunStreaming(InstallCommand(ctx, env, goPath, dir), progress); err != nil {
			return server.Binary{}, &langkit.InstallFailed{Program: "go", Err: err, Output: tail}
		}
	}
	bin, err := a.probe(ctx, env)(langkit.Candidate{Path: filepath.Join(dir, "sqls"), Managed: true})
	if err != nil {
		return server.Binary{}, fmt.Errorf("the installed sqls does not run: %w", err)
	}
	managed.Prune(env, progress)
	return bin, nil
}

func (Adapter) Command(bin server.Binary, rootDir string) *exec.Cmd {
	return langkit.Command(bin, rootDir)
}

func (Adapter) InitializationOptions() any { return map[string]any{} }

func (Adapter) Settings() any { return map[string]any{"sqls": map[string]any{"connections": []any{}}} }

func (Adapter) Capabilities() server.Capabilities { return server.Capabilities{} }

func (Adapter) WatchGlobs() []string { return []string{"**/*.sql"} }

func (Adapter) Downloads() []langkit.Pins { return []langkit.Pins{Pins} }

func (Adapter) Formatter() string { return "sqls's formatter" }
