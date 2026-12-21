package kotlinlsp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/adapters/lang/langkit"
	"github.com/ThreeDotsLabs/bento/internal/adapters/lang/runtimes"
	"github.com/ThreeDotsLabs/bento/internal/lang/server"
)

const PinnedVersion = "271.3588.0"

const ReleasesAPI = "https://api.github.com/repos/Kotlin/kotlin-lsp/releases/latest"

const downloads = "https://download.jetbrains.com/language-server/kotlin-server/"

func archiveBase(version string) string {
	return downloads + version + "/kotlin-server-" + version
}

const base = downloads + PinnedVersion + "/kotlin-server-" + PinnedVersion

var Pins = langkit.Pins{
	langkit.DarwinARM64: {URL: base + "-aarch64.sit", SHA256: "db72f02b4a70936133d66ffbe7540bbed1da3740ab4822dc6684edd04e51b296", Size: 365630939, Format: langkit.Zip},
	langkit.DarwinAMD64: {URL: base + ".sit", SHA256: "75685e727b7bb0adcc9d17d9a955d108e4bf6e6c19a6ec838d97315da50cb85a", Size: 367589528, Format: langkit.Zip},
	langkit.LinuxARM64:  {URL: base + "-aarch64.tar.gz", SHA256: "a31835754904fb6286a974bb415edbde971a19fb81646fd431601f57cf33ff52", Size: 374031720, Format: langkit.TarGz},
	langkit.LinuxAMD64:  {URL: base + ".tar.gz", SHA256: "0232cf959ff59e138c7ce2e8665018ca4622cad1088d63aa727e5b4f6ce73717", Size: 375052873, Format: langkit.TarGz},
}

type Adapter struct {
	langkit.Source
	JDKs []runtimes.JDK
}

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
	version := PinnedVersion
	if a.Pins == nil {
		if v, err := a.latestVersion(ctx); err == nil {
			if langkit.IsExecutable(env, binIn(managed.Dir(env.DataDir, v), v)) {
				return server.Binary{}, fmt.Errorf("JetBrains has no build newer than %s yet", v)
			}
			asset, err := a.latestAsset(ctx, v, pin)
			if errors.Is(err, server.ErrHashMismatch) {
				return server.Binary{}, err
			}
			if err == nil {
				version, pin = v, asset
			}
		}
	}
	dir := managed.Dir(env.DataDir, version)
	if err := langkit.Install(ctx, env.Files, a.Fetch, pin, dir, progress); err != nil {
		return server.Binary{}, err
	}
	if !langkit.IsExecutable(env, binIn(dir, version)) {
		return server.Binary{}, fmt.Errorf("the archive has no %s", filepath.Join("kotlin-server-"+version, "bin", "intellij-server"))
	}
	langkit.Managed{Name: managed.Name, Pinned: version}.Prune(env, progress)
	return installed(env, dir, version), nil
}

func (a Adapter) read(ctx context.Context, url string) ([]byte, error) {
	fetch := a.Fetch
	if fetch == nil {
		fetch = langkit.HTTPFetch
	}
	body, err := fetch(ctx, url)
	if err != nil {
		return nil, err
	}
	defer body.Close()
	return io.ReadAll(io.LimitReader(body, 1<<20))
}

func (a Adapter) latestVersion(ctx context.Context) (string, error) {
	b, err := a.read(ctx, ReleasesAPI)
	if err != nil {
		return "", err
	}
	var release struct {
		Tag string `json:"tag_name"`
	}
	if err := json.Unmarshal(b, &release); err != nil {
		return "", err
	}
	_, v, _ := strings.Cut(release.Tag, "/v")
	if !versionRE.MatchString(v) {
		return "", fmt.Errorf("kotlin-lsp's latest release is tagged %q", release.Tag)
	}
	return v, nil
}

func (a Adapter) latestAsset(ctx context.Context, v string, pin langkit.Asset) (langkit.Asset, error) {
	asset := pin
	asset.URL = archiveBase(v) + strings.TrimPrefix(pin.URL, base)
	sum, err := a.read(ctx, asset.URL+".sha256")
	if err != nil {
		return pin, err
	}
	fields := strings.Fields(string(sum))
	if len(fields) == 0 || !hashRE.MatchString(fields[0]) {
		return pin, fmt.Errorf("JetBrains' SHA-256 of kotlin-lsp %s reads %q: %w", v, strings.TrimSpace(string(sum)), server.ErrHashMismatch)
	}
	asset.SHA256 = strings.ToLower(fields[0])
	return asset, nil
}

var (
	versionRE = regexp.MustCompile(`^\d+(\.\d+)+$`)
	hashRE    = regexp.MustCompile(`^[0-9a-fA-F]{64}$`)
)

func (a Adapter) Command(bin server.Binary, rootDir string) *exec.Cmd {
	if len(a.JDKs) > 0 && bin.Env != nil {
		var bins []string
		for _, j := range a.JDKs {
			bins = append(bins, filepath.Join(j.Home, "bin"))
		}
		path := langkit.EnvValue(server.Env{Environ: bin.Env}, "PATH")
		bin.Env = append(append([]string{}, bin.Env...), "PATH="+strings.Join(append([]string{path}, bins...), string(filepath.ListSeparator)))
	}
	return langkit.Command(bin, rootDir, "--stdio")
}

func (a Adapter) Fit(_ context.Context, env server.Env, rootDir string) server.Fitted {
	a.JDKs = runtimes.JDKs(env)
	_, need, why := runtimes.GradleJDK(env.Files, rootDir, a.JDKs)
	return server.Fitted{Adapter: a, Need: need, Why: why}
}

func (Adapter) StartFiles() []string { return []string{runtimes.GradleWrapper} }

func (Adapter) InitializationOptions() any { return map[string]any{} }
func (Adapter) Settings() any              { return map[string]any{} }

func (Adapter) Capabilities() server.Capabilities {
	return server.Capabilities{TypeHierarchy: true, SemanticTokens: true}
}

func (Adapter) WatchGlobs() []string {
	return []string{"**/*.{kt,kts,java}", "**/build.gradle", "**/settings.gradle", "**/pom.xml"}
}

func (Adapter) Downloads() []langkit.Pins { return []langkit.Pins{Pins} }

func (Adapter) Formatter() string { return "IntelliJ's Kotlin style" }
