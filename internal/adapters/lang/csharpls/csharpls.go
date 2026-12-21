package csharpls

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/adapters/lang/langkit"
	"github.com/ThreeDotsLabs/bento/internal/adapters/lang/runtimes"
	"github.com/ThreeDotsLabs/bento/internal/lang/server"
)

const (
	PinnedVersion = "0.29.0"
	SDKMajor      = 11
)

type Adapter struct {
	Root string
}

func New() Adapter { return Adapter{} }

var _ server.Adapter = Adapter{}

func (Adapter) Name() string   { return "csharp-ls" }
func (Adapter) Pinned() string { return PinnedVersion }

func (Adapter) InstallNote() string {
	return fmt.Sprintf("installs with your .NET %d SDK (dotnet tool install) into bento's data folder", SDKMajor)
}

var managed = langkit.Managed{Name: "csharp-ls", Pinned: PinnedVersion}

func ManagedDir(dataDir string) string { return managed.Dir(dataDir, PinnedVersion) }

func binIn(dir, _ string) string { return filepath.Join(dir, "csharp-ls") }

type sdk struct{ path, root string }

func dotnet(ctx context.Context, env server.Env) (sdk, error) {
	needs := &server.Needs{How: "installs with", What: fmt.Sprintf("the .NET %d SDK", SDKMajor), Short: ".NET SDK"}
	path, err := env.LookPath("dotnet")
	if err != nil {
		needs.Found = langkit.NotOnPath("dotnet")
		return sdk{}, needs
	}
	out, err := langkit.Output(ctx, env, path, "--list-sdks")
	if err != nil {
		return sdk{}, err
	}
	newest := ""
	for _, line := range strings.Split(out, "\n") {
		v, at, _ := strings.Cut(strings.TrimSpace(line), " ")
		if v == "" {
			continue
		}
		if major, ok := langkit.Major(v); ok && major >= SDKMajor {
			root := filepath.Dir(strings.Trim(strings.TrimSpace(at), "[]"))
			if !filepath.IsAbs(root) {
				root = ""
			}
			return sdk{path: path, root: root}, nil
		}
		newest = v
	}
	if newest == "" {
		needs.Found = "this Mac's dotnet has no SDK"
	} else {
		needs.Found = "this Mac has " + newest
	}
	return sdk{}, needs
}

func (a Adapter) Locate(ctx context.Context, env server.Env) (server.Binary, error) {
	dn, err := dotnet(ctx, env)
	if err != nil {
		return server.Binary{}, err
	}
	cands := langkit.OnPath(env, "csharp-ls")
	if env.Home != "" {
		cands = append(cands, langkit.Candidate{Path: filepath.Join(env.Home, ".dotnet", "tools", "csharp-ls")})
	}
	cands = append(cands, managed.Candidates(env, binIn)...)
	return langkit.First(ctx, env, cands, func(c langkit.Candidate) (server.Binary, error) {
		bin, err := langkit.Probe(ctx, withRoot(env, dn), c, langkit.VersionIn, "--version")
		return bin, err
	})
}

func withRoot(env server.Env, dn sdk) server.Env {
	env.Environ = append(append([]string{}, env.CommandEnv()...), "DOTNET_ROOT="+rootOf(env, dn))
	return env
}

func rootOf(env server.Env, dn sdk) string {
	if dn.root != "" {
		return dn.root
	}
	if real, err := env.Files.EvalSymlinks(dn.path); err == nil {
		return filepath.Dir(real)
	}
	return filepath.Dir(dn.path)
}

func InstallCommand(ctx context.Context, env server.Env, dn, dir string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, dn, "tool", "install", "csharp-ls", "--version", PinnedVersion, "--tool-path", dir)
	cmd.Env = env.CommandEnv()
	return cmd
}

func (a Adapter) Install(ctx context.Context, env server.Env, progress func(string)) (server.Binary, error) {
	if env.DataDir == "" {
		return server.Binary{}, errors.New("installing csharp-ls: bento's data dir is not set")
	}
	dn, err := dotnet(ctx, env)
	if err != nil {
		return server.Binary{}, err
	}
	dir := ManagedDir(env.DataDir)
	if err := env.Files.MkdirAll(filepath.Dir(dir), 0o755); err != nil {
		return server.Binary{}, err
	}
	tail, err := langkit.RunStreaming(InstallCommand(ctx, env, dn.path, dir), progress)
	if err != nil {
		return server.Binary{}, &langkit.InstallFailed{Program: "dotnet", Err: err, Output: tail}
	}
	bin, err := langkit.Probe(ctx, withRoot(env, dn), langkit.Candidate{Path: filepath.Join(dir, "csharp-ls"), Managed: true}, langkit.VersionIn, "--version")
	if err != nil {
		return server.Binary{}, fmt.Errorf("the installed csharp-ls does not run: %w", err)
	}
	managed.Prune(env, progress)
	return bin, nil
}

func (a Adapter) Fit(ctx context.Context, env server.Env, _ string) server.Fitted {
	dn, err := dotnet(ctx, env)
	if err != nil {
		return server.Fitted{Adapter: a}
	}
	mac := rootOf(env, dn)
	if root, err := runtimes.DotNetRoot(env, mac); err == nil && root != mac {
		a.Root = root
	}
	return server.Fitted{Adapter: a}
}

func (Adapter) StartFiles() []string { return []string{"global.json"} }

func (a Adapter) Command(bin server.Binary, rootDir string) *exec.Cmd {
	if a.Root != "" {
		path := langkit.EnvValue(server.Env{Environ: bin.Env}, "PATH")
		bin.Env = append(append([]string{}, bin.Env...), "DOTNET_ROOT="+a.Root, "DOTNET_HOST_PATH="+filepath.Join(a.Root, "dotnet"),
			"PATH="+a.Root+string(filepath.ListSeparator)+path)
	}
	return langkit.Command(bin, rootDir)
}

func (Adapter) InitializationOptions() any { return map[string]any{} }
func (Adapter) Settings() any              { return map[string]any{} }

func (Adapter) Capabilities() server.Capabilities {
	return server.Capabilities{SemanticTokens: true}
}

func (Adapter) WatchGlobs() []string {
	return []string{"**/*.{cs,csx,csproj,sln,slnx,props,targets}", "**/global.json"}
}

func (Adapter) Formatter() string { return "Roslyn's formatter" }
