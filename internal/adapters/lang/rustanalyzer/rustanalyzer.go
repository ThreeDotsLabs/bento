package rustanalyzer

import (
	"cmp"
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
	return assetOf(PinnedRelease, target, size, sum)
}

func assetOf(release, target string, size int64, sum string) langkit.Asset {
	return langkit.Asset{
		URL:    "https://github.com/" + Repo + "/releases/download/" + release + "/rust-analyzer-" + target + ".gz",
		SHA256: sum, Size: size, Format: langkit.Gz, File: "rust-analyzer",
	}
}

const (
	PinnedNeeds  = "1.98"
	OlderRelease = "2026-05-25"
	OlderNeeds   = "1.78"
)

var OlderPins = langkit.Pins{
	langkit.DarwinARM64: assetOf(OlderRelease, "aarch64-apple-darwin", 16399991, "66c4ef8e018770ea77bad0fd7110207aafbcf9a286cf4c12bb40fc17a108b389"),
	langkit.DarwinAMD64: assetOf(OlderRelease, "x86_64-apple-darwin", 16887292, "e5f2f368c6b18fa3b6d1cb6fe2cedfbbdffa50469822cb07219f042cb10f4ce7"),
	langkit.LinuxARM64:  assetOf(OlderRelease, "aarch64-unknown-linux-gnu", 17123175, "d010d21e0328bd2193e50601867bcbdc41d9a14b3636c5e420ba8dd89cd2a322"),
	langkit.LinuxAMD64:  assetOf(OlderRelease, "x86_64-unknown-linux-gnu", 17388746, "1f5b5dbd12109b9959c56092a0ca4222b834094b66fba2998422adf6c5a1b51c"),
}

func rustc(ctx context.Context, env server.Env) string {
	path, err := env.LookPath("rustc")
	if err != nil {
		return ""
	}
	out, err := langkit.Output(ctx, env, path, "--version")
	if err != nil {
		return ""
	}
	fields := strings.Fields(out)
	if len(fields) < 2 || fields[0] != "rustc" {
		return ""
	}
	return fields[1]
}

func releaseFor(rust string) string {
	switch {
	case rust == "" || langkit.CompareVersions(rust, PinnedNeeds) >= 0:
		return PinnedRelease
	case langkit.CompareVersions(rust, OlderNeeds) >= 0:
		return OlderRelease
	}
	return ""
}

func shortRust(rust string) string {
	parts := strings.SplitN(rust, ".", 3)
	if len(parts) < 2 {
		return rust
	}
	return parts[0] + "." + parts[1]
}

func tooOld(rust string) *server.Needs {
	return &server.Needs{How: "works with", What: "Rust " + OlderNeeds + " or newer", Short: "a newer Rust", Found: "this Mac's Rust is " + rust}
}

type Adapter struct {
	Download      langkit.Fetch
	Platform      langkit.Platform
	Assets, Older langkit.Pins
}

func (a Adapter) pin(release string) (langkit.Asset, bool) {
	pins, own := a.Assets, Pins
	if release == OlderRelease {
		pins, own = a.Older, OlderPins
	}
	if pins == nil {
		pins = own
	}
	p, ok := pins[a.platform()]
	return p, ok
}

func New() Adapter { return Adapter{} }

var _ server.Adapter = Adapter{}

func (Adapter) Name() string { return "rust-analyzer" }

func (Adapter) Pinned() string { return PinnedRelease }

func (a Adapter) InstallNote() string {
	return a.note(PinnedRelease)
}

func (a Adapter) note(release string) string {
	pin, ok := a.pin(release)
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

func managed(release string) langkit.Managed {
	return langkit.Managed{Name: "rust-analyzer", Pinned: release}
}

func ManagedDir(dataDir string) string { return managed(PinnedRelease).Dir(dataDir, PinnedRelease) }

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
	rust := rustc(ctx, env)
	release := releaseFor(rust)
	cands = append(cands, managed(cmp.Or(release, PinnedRelease)).Candidates(env, binIn)...)
	bin, err := langkit.First(ctx, env, cands, func(c langkit.Candidate) (server.Binary, error) {
		return langkit.Probe(ctx, env, c, ParseVersion, "--version")
	})
	if errors.Is(err, server.ErrNotFound) {
		if release == "" {
			return server.Binary{}, tooOld(rust)
		}
		if _, ok := a.pin(release); !ok {
			return server.Binary{}, langkit.NoBuild("rust-analyzer", a.platform())
		}
		if release != PinnedRelease {
			return server.Binary{}, &server.Missing{Version: release, Note: "the newest release for this Mac's Rust " + rust + " · " + a.note(release)}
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

func (a Adapter) Fit(ctx context.Context, env server.Env, _ string) server.Fitted {
	fit := server.Fitted{Adapter: a}
	rust := rustc(ctx, env)
	release := releaseFor(rust)
	bin, err := a.Locate(ctx, env)
	if err != nil || !bin.Managed || rust == "" {
		return fit
	}
	have := strings.TrimPrefix(filepath.Base(filepath.Dir(bin.Path)), "rust-analyzer_")
	if have == release || release == PinnedRelease {
		return fit
	}
	fit.Why = "rust-analyzer " + have + " works with Rust " + PinnedNeeds + " and newer; this Mac's Rust is " + rust
	if release != "" {
		pin, _ := a.pin(release)
		fit.Release = &server.Release{Version: release, For: "Rust " + shortRust(rust), Note: langkit.DownloadNote(pin, "GitHub")}
	}
	return fit
}

func (Adapter) StartFiles() []string { return []string{"rust-toolchain", "rust-toolchain.toml"} }

func (a Adapter) Install(ctx context.Context, env server.Env, progress func(string)) (server.Binary, error) {
	if env.DataDir == "" {
		return server.Binary{}, errors.New("installing rust-analyzer: bento's data dir is not set")
	}
	rust := rustc(ctx, env)
	release := releaseFor(rust)
	if release == "" {
		return server.Binary{}, tooOld(rust)
	}
	pin, ok := a.pin(release)
	if !ok {
		return server.Binary{}, langkit.NoBuild("rust-analyzer", a.platform())
	}
	m := managed(release)
	dir := m.Dir(env.DataDir, release)
	if err := langkit.Install(ctx, env.Files, a.Download, pin, dir, progress); err != nil {
		return server.Binary{}, err
	}
	bin, err := langkit.Probe(ctx, env, langkit.Candidate{Path: binIn(dir, release), Managed: true}, ParseVersion, "--version")
	if err != nil {
		return server.Binary{}, fmt.Errorf("the downloaded rust-analyzer does not run: %w", err)
	}
	m.Prune(env, progress)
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

func (Adapter) Formatter() string { return "rustfmt" }

func (Adapter) FormatterNote() string { return "Needs rustfmt: rustup component add rustfmt." }
