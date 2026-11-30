package kotlinlsp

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

const PinnedVersion = "271.2085.0"

const base = "https://download.jetbrains.com/language-server/kotlin-server/" + PinnedVersion + "/kotlin-server-" + PinnedVersion

var Pins = langkit.Pins{
	langkit.DarwinARM64: {URL: base + "-aarch64.sit", SHA256: "2d22388f58be6f4dfa7a8f18c1e231871164dcacc16e407559029d7232816b4a", Size: 364034034, Format: langkit.Zip},
	langkit.DarwinAMD64: {URL: base + ".sit", SHA256: "68457ab1825331e3eac85191b7c32737cbd8993867f5a9c50dfe012c5509e8f7", Size: 366007900, Format: langkit.Zip},
	langkit.LinuxARM64:  {URL: base + "-aarch64.tar.gz", SHA256: "877aee612a17dab48144466282a6414ec58ab428a10b97c7e13edd9b6b3dc96e", Size: 372388749, Format: langkit.TarGz},
	langkit.LinuxAMD64:  {URL: base + ".tar.gz", SHA256: "e398e799027f41749ea33faa57470307d13d40f910961858c7e30adbd778ae08", Size: 373436172, Format: langkit.TarGz},
}

type Adapter struct{ langkit.Source }

func New() Adapter { return Adapter{} }

var _ server.Adapter = Adapter{}

func (Adapter) Name() string   { return "kotlin-lsp" }
func (Adapter) Pinned() string { return PinnedVersion }

func (a Adapter) InstallNote() string {
	pin, ok := a.Pin(Pins)
	if !ok {
		return ""
	}
	return langkit.DownloadNote(pin, "JetBrains") + "; it brings its own Java"
}

var managed = langkit.Managed{Name: "kotlin-lsp", Pinned: PinnedVersion}

func ManagedDir(dataDir string) string { return managed.Dir(dataDir, PinnedVersion) }

func managedBin(dataDir string) string { return binIn(ManagedDir(dataDir), PinnedVersion) }

func binIn(dir, version string) string {
	return filepath.Join(dir, "kotlin-server-"+version, "bin", "intellij-server")
}

func (a Adapter) Locate(ctx context.Context, env server.Env) (server.Binary, error) {
	if p, err := env.LookPath("kotlin-lsp"); err == nil {
		return server.Binary{Path: p, Env: env.CommandEnv()}, nil
	}
	if v, dir, ok := managed.Find(env, func(dir, v string) bool { return langkit.IsExecutable(env, binIn(dir, v)) }); ok {
		return installed(env, dir, v), nil
	}
	if _, ok := a.Pin(Pins); !ok {
		return server.Binary{}, langkit.NoBuild("kotlin-lsp", a.On())
	}
	return server.Binary{}, server.ErrNotFound
}

func installed(env server.Env, dir, version string) server.Binary {
	v := version
	if b, err := env.Files.ReadFile(filepath.Join(dir, "kotlin-server-"+version, "build.txt")); err == nil {
		if _, after, ok := strings.Cut(strings.TrimSpace(string(b)), "-"); ok {
			v = after
		}
	}
	return server.Binary{Path: binIn(dir, version), Version: v, Managed: true, Newer: managed.Newer(version), Env: env.CommandEnv()}
}

func (a Adapter) Install(ctx context.Context, env server.Env, progress func(string)) (server.Binary, error) {
	if env.DataDir == "" {
		return server.Binary{}, errors.New("installing kotlin-lsp: bento's data dir is not set")
	}
	pin, ok := a.Pin(Pins)
	if !ok {
		return server.Binary{}, langkit.NoBuild("kotlin-lsp", a.On())
	}
	if err := langkit.Install(ctx, env.Files, a.Fetch, pin, ManagedDir(env.DataDir), progress); err != nil {
		return server.Binary{}, err
	}
	if !langkit.IsExecutable(env, managedBin(env.DataDir)) {
		return server.Binary{}, fmt.Errorf("the archive has no %s", filepath.Join("kotlin-server-"+PinnedVersion, "bin", "intellij-server"))
	}
	managed.Prune(env, progress)
	return installed(env, ManagedDir(env.DataDir), PinnedVersion), nil
}

func (Adapter) Command(bin server.Binary, rootDir string) *exec.Cmd {
	return langkit.Command(bin, rootDir, "--stdio")
}

func (Adapter) InitializationOptions() any { return map[string]any{} }
func (Adapter) Settings() any              { return map[string]any{} }

func (Adapter) Capabilities() server.Capabilities {
	return server.Capabilities{TypeHierarchy: true, SemanticTokens: true}
}

func (Adapter) WatchGlobs() []string {
	return []string{"**/*.{kt,kts,java}", "**/build.gradle", "**/settings.gradle", "**/pom.xml"}
}

func (Adapter) Downloads() []langkit.Pins { return []langkit.Pins{Pins} }
