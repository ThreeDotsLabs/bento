package csharpls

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

const (
	PinnedVersion = "0.29.0"
	SDKMajor      = 11
)

type Adapter struct{}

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

func dotnet(ctx context.Context, env server.Env) (string, error) {
	needs := &server.Needs{How: "installs with", What: fmt.Sprintf("the .NET %d SDK", SDKMajor), Short: ".NET SDK"}
	path, err := env.LookPath("dotnet")
	if err != nil {
		needs.Found = langkit.NotOnPath("dotnet")
		return "", needs
	}
	out, err := langkit.Output(ctx, env, path, "--list-sdks")
	if err != nil {
		return "", err
	}
	newest := ""
	for _, line := range strings.Split(out, "\n") {
		v, _, _ := strings.Cut(strings.TrimSpace(line), " ")
		if v == "" {
			continue
		}
		if major, ok := langkit.Major(v); ok && major >= SDKMajor {
			return path, nil
		}
		newest = v
	}
	if newest == "" {
		needs.Found = "this Mac's dotnet has no SDK"
	} else {
		needs.Found = "this Mac has " + newest
	}
	return "", needs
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

func withRoot(env server.Env, dn string) server.Env {
	root := filepath.Dir(dn)
	if real, err := env.Files.EvalSymlinks(dn); err == nil {
		root = filepath.Dir(real)
	}
	env.Environ = append(append([]string{}, env.CommandEnv()...), "DOTNET_ROOT="+root)
	return env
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
	tail, err := langkit.RunStreaming(InstallCommand(ctx, env, dn, dir), progress)
	if err != nil {
		return server.Binary{}, fmt.Errorf("dotnet tool install csharp-ls %s: %w\n%s", PinnedVersion, err, tail)
	}
	bin, err := langkit.Probe(ctx, withRoot(env, dn), langkit.Candidate{Path: filepath.Join(dir, "csharp-ls"), Managed: true}, langkit.VersionIn, "--version")
	if err != nil {
		return server.Binary{}, fmt.Errorf("the installed csharp-ls does not run: %w", err)
	}
	managed.Prune(env, progress)
	return bin, nil
}

func (Adapter) Command(bin server.Binary, rootDir string) *exec.Cmd {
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
