package rustanalyzer

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"path"
	"path/filepath"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/adapters/lang/langkit"
	"github.com/ThreeDotsLabs/bento/internal/lang/server"
)

const (
	PinnedRelease = "2026-09-21"
	Repo          = "rust-lang/rust-analyzer"
)

var Pins = langkit.Pins{
	langkit.DarwinARM64: asset("aarch64-apple-darwin", 13874039, "eb474adfd12b6e66a6d0a7c25ed51210a64a0237f326f898e32e25164c9b11ad"),
	langkit.DarwinAMD64: asset("x86_64-apple-darwin", 14625353, "1e2f706ee97d9f931ea36ed4e83f839efd0ac09870e18ec8350877d7b98ad8a0"),
	langkit.LinuxARM64:  asset("aarch64-unknown-linux-gnu", 14315613, "32a75657041a7a2ebf635c1e3968753e2639778b68dd4fb13c4b2584255f2ba8"),
	langkit.LinuxAMD64:  asset("x86_64-unknown-linux-gnu", 14843571, "b2d24ce2bda2ea05b1ad7c2917d205f8111775f703ccd908e6061803ae8257d0"),
}

func asset(target string, size int64, sum string) langkit.Asset {
	return langkit.Asset{
		URL:    "https://github.com/" + Repo + "/releases/download/" + PinnedRelease + "/rust-analyzer-" + target + ".gz",
		SHA256: sum, Size: size, Format: langkit.Gz, File: "rust-analyzer",
	}
}

type Adapter struct {
	Download langkit.Fetch
	Platform langkit.Platform
	Assets   langkit.Pins
}

func (a Adapter) pin() (langkit.Asset, bool) {
	pins := a.Assets
	if pins == nil {
		pins = Pins
	}
	p, ok := pins[a.platform()]
	return p, ok
}

func New() Adapter { return Adapter{} }

var _ server.Adapter = Adapter{}

func (Adapter) Name() string { return "rust-analyzer" }

func (Adapter) Pinned() string { return PinnedRelease }

func (a Adapter) InstallNote() string {
	pin, ok := a.pin()
	if !ok {
		return ""
	}
	return langkit.DownloadNote(pin, "GitHub") + " · rustup's copy is used when you have one"
}

func (a Adapter) platform() langkit.Platform {
	if a.Platform != "" {
		return a.Platform
	}
	return langkit.ThisPlatform()
}

var managed = langkit.Managed{Name: "rust-analyzer", Pinned: PinnedRelease}

func ManagedDir(dataDir string) string { return managed.Dir(dataDir, PinnedRelease) }

func managedBin(dataDir string) string { return binIn(ManagedDir(dataDir), PinnedRelease) }

func binIn(dir, _ string) string { return filepath.Join(dir, "rust-analyzer") }

func AssetName() string {
	pin, ok := Pins[langkit.ThisPlatform()]
	if !ok {
		return ""
	}
	return path.Base(pin.URL)
}

func (a Adapter) Locate(ctx context.Context, env server.Env) (server.Binary, error) {
	var cands []langkit.Candidate
	if rustup, err := env.LookPath("rustup"); err == nil {
		cands = append(cands, langkit.Candidate{Path: rustupWhich(ctx, env, rustup)})
	}
	cands = append(cands, langkit.OnPath(env, "rust-analyzer")...)
	if env.Home != "" {
		cands = append(cands, langkit.Candidate{Path: filepath.Join(env.Home, ".cargo", "bin", "rust-analyzer")})
	}
	cands = append(cands, managed.Candidates(env, binIn)...)
	bin, err := langkit.First(ctx, env, cands, func(c langkit.Candidate) (server.Binary, error) {
		return langkit.Probe(ctx, env, c, ParseVersion, "--version")
	})
	if errors.Is(err, server.ErrNotFound) {
		if _, ok := a.pin(); !ok {
			return server.Binary{}, langkit.NoBuild("rust-analyzer", a.platform())
		}
	}
	return bin, err
}

func rustupWhich(ctx context.Context, env server.Env, rustup string) string {
	out, err := langkit.Output(ctx, env, rustup, "which", "rust-analyzer")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(out)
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
	pin, ok := a.pin()
	if !ok {
		return server.Binary{}, langkit.NoBuild("rust-analyzer", a.platform())
	}
	if err := langkit.Install(ctx, env.Files, a.Download, pin, ManagedDir(env.DataDir), progress); err != nil {
		return server.Binary{}, err
	}
	bin, err := langkit.Probe(ctx, env, langkit.Candidate{Path: managedBin(env.DataDir), Managed: true}, ParseVersion, "--version")
	if err != nil {
		return server.Binary{}, fmt.Errorf("the downloaded rust-analyzer does not run: %w", err)
	}
	managed.Prune(env, progress)
	return bin, nil
}

func (Adapter) Command(bin server.Binary, rootDir string) *exec.Cmd {
	return langkit.Command(bin, rootDir)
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

func (Adapter) Downloads() []langkit.Pins { return []langkit.Pins{Pins} }
