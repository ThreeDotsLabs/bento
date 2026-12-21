package ty

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/adapters/lang/langkit"
	"github.com/ThreeDotsLabs/bento/internal/lang/server"
)

const PinnedVersion = "0.0.112"

var Pins = langkit.Pins{
	langkit.DarwinARM64: asset("aarch64-apple-darwin", 14293711, "f41132683a2ed9f05af9b8863578768e1aec2f57a61eb966aa48fb56b940634c"),
	langkit.DarwinAMD64: asset("x86_64-apple-darwin", 14859589, "da218f2eabb207d9b0a69ac2aef7d84381aa96f6d7206fa3f9cadfe77b51ad40"),
	langkit.LinuxARM64:  asset("aarch64-unknown-linux-gnu", 14639850, "ebf30609c29fdf1198fe86b99206ca1c469c3fbe17e1e42f06ddc2d77f7824eb"),
	langkit.LinuxAMD64:  asset("x86_64-unknown-linux-gnu", 17859891, "660b429933023f19f3c02516e58efbcc81745702a235a209030318e0629eaa25"),
}

var targets = map[langkit.Platform]string{
	langkit.DarwinARM64: "aarch64-apple-darwin",
	langkit.DarwinAMD64: "x86_64-apple-darwin",
	langkit.LinuxARM64:  "aarch64-unknown-linux-gnu",
	langkit.LinuxAMD64:  "x86_64-unknown-linux-gnu",
}

func asset(target string, size int64, sum string) langkit.Asset {
	return langkit.Asset{
		URL:    "https://github.com/astral-sh/ty/releases/download/" + PinnedVersion + "/ty-" + target + ".tar.gz",
		SHA256: sum, Size: size, Format: langkit.TarGz,
	}
}

type Adapter struct{ langkit.Source }

func New() Adapter { return Adapter{} }

var _ server.Adapter = Adapter{}

func (Adapter) Name() string   { return "ty" }
func (Adapter) Pinned() string { return PinnedVersion }

func (a Adapter) InstallNote() string {
	pin, ok := a.Pin(Pins)
	if !ok {
		return ""
	}
	return langkit.DownloadNote(pin, "GitHub")
}

var managed = langkit.Managed{Name: "ty", Pinned: PinnedVersion}

func ManagedDir(dataDir string) string { return managed.Dir(dataDir, PinnedVersion) }

func (a Adapter) managedBin(dataDir string) string {
	return a.binIn(ManagedDir(dataDir), PinnedVersion)
}

func (a Adapter) binIn(dir, _ string) string {
	return filepath.Join(dir, "ty-"+targets[a.On()], "ty")
}

func (a Adapter) Locate(ctx context.Context, env server.Env) (server.Binary, error) {
	cands := langkit.OnPath(env, "ty")
	if env.Home != "" {
		cands = append(cands, langkit.Candidate{Path: filepath.Join(env.Home, ".local", "bin", "ty")})
	}
	cands = append(cands, managed.Candidates(env, a.binIn)...)
	bin, err := langkit.First(ctx, env, cands, a.probe(ctx, env))
	if errors.Is(err, server.ErrNotFound) {
		if _, ok := a.Pin(Pins); !ok {
			return server.Binary{}, langkit.NoBuild("ty", a.On())
		}
	}
	return bin, err
}

func (a Adapter) probe(ctx context.Context, env server.Env) func(langkit.Candidate) (server.Binary, error) {
	return func(c langkit.Candidate) (server.Binary, error) {
		return langkit.Probe(ctx, env, c, ParseVersion, "--version")
	}
}

func ParseVersion(out string) string {
	f := strings.Fields(out)
	if len(f) < 2 || f[0] != "ty" {
		return ""
	}
	return f[1]
}

func (a Adapter) Install(ctx context.Context, env server.Env, progress func(string)) (server.Binary, error) {
	if env.DataDir == "" {
		return server.Binary{}, errors.New("installing ty: bento's data dir is not set")
	}
	pin, ok := a.Pin(Pins)
	if !ok {
		return server.Binary{}, langkit.NoBuild("ty", a.On())
	}
	if err := langkit.Install(ctx, env.Files, a.Fetch, pin, ManagedDir(env.DataDir), progress); err != nil {
		return server.Binary{}, err
	}
	bin, err := a.probe(ctx, env)(langkit.Candidate{Path: a.managedBin(env.DataDir), Managed: true})
	if err != nil {
		return server.Binary{}, fmt.Errorf("the downloaded ty does not run: %w", err)
	}
	managed.Prune(env, progress)
	return bin, nil
}

func (Adapter) Command(bin server.Binary, rootDir string) *exec.Cmd {
	return langkit.Command(bin, rootDir, "server")
}

func (Adapter) InitializationOptions() any { return map[string]any{} }

func (Adapter) Settings() any { return map[string]any{} }

func (Adapter) Capabilities() server.Capabilities {
	return server.Capabilities{SemanticTokens: true}
}

func (Adapter) WatchGlobs() []string {
	return []string{"**/*.{py,pyi}", "**/pyproject.toml", "**/ty.toml"}
}

func (Adapter) Downloads() []langkit.Pins { return []langkit.Pins{Pins} }

func (Adapter) Formatter() string { return "" }
