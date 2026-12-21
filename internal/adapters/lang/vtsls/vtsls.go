package vtsls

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
	PinnedVersion = "0.3.0"
	MinNode       = 18
	Package       = "@vtsls/language-server"
)

type Adapter struct{}

func New() Adapter { return Adapter{} }

var _ server.Adapter = Adapter{}

func (Adapter) Name() string { return "vtsls" }

func (Adapter) Pinned() string { return PinnedVersion }

func (Adapter) InstallNote() string {
	return "installs with npm into bento's data folder and runs on your node"
}

var managed = langkit.Managed{Name: "vtsls", Pinned: PinnedVersion}

func ManagedDir(dataDir string) string { return managed.Dir(dataDir, PinnedVersion) }

func managedBin(dataDir string) string { return binIn(ManagedDir(dataDir), PinnedVersion) }

func binIn(dir, _ string) string {
	return filepath.Join(dir, "node_modules", ".bin", "vtsls")
}

func (a Adapter) Locate(ctx context.Context, env server.Env) (server.Binary, error) {
	if _, err := langkit.Node(ctx, env, MinNode); err != nil {
		return server.Binary{}, err
	}
	cands := managed.Candidates(env, binIn)
	cands = append(cands, langkit.OnPath(env, "vtsls")...)
	return langkit.First(ctx, env, cands, func(c langkit.Candidate) (server.Binary, error) {
		return langkit.Probe(ctx, env, c, ParseVersion, "--version")
	})
}

func ParseVersion(out string) string {
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		fields := strings.Fields(line)
		v := strings.TrimPrefix(fields[len(fields)-1], "v")
		if _, ok := langkit.Major(v); ok && strings.Contains(v, ".") {
			return v
		}
	}
	return ""
}

func InstallCommand(ctx context.Context, env server.Env, npm, dir string) *exec.Cmd {
	return langkit.NpmInstallCommand(ctx, env, npm, dir, Package+"@"+PinnedVersion)
}

func (a Adapter) Install(ctx context.Context, env server.Env, progress func(string)) (server.Binary, error) {
	if env.DataDir == "" {
		return server.Binary{}, errors.New("installing vtsls: bento's data dir is not set")
	}
	if _, err := langkit.Node(ctx, env, MinNode); err != nil {
		return server.Binary{}, err
	}
	if err := langkit.NpmInstall(ctx, env, ManagedDir(env.DataDir), Package+"@"+PinnedVersion, progress); err != nil {
		return server.Binary{}, err
	}
	bin, err := langkit.Probe(ctx, env, langkit.Candidate{Path: managedBin(env.DataDir), Managed: true}, ParseVersion, "--version")
	if err != nil {
		return server.Binary{}, fmt.Errorf("the installed vtsls does not run: %w", err)
	}
	managed.Prune(env, progress)
	return bin, nil
}

func (Adapter) Command(bin server.Binary, rootDir string) *exec.Cmd {
	return langkit.Command(bin, rootDir, "--stdio")
}

func (Adapter) InitializationOptions() any { return map[string]any{} }

func (Adapter) Settings() any {
	return map[string]any{
		"typescript": map[string]any{"referencesCodeLens": map[string]any{"enabled": false}, "implementationsCodeLens": map[string]any{"enabled": false}},
		"javascript": map[string]any{"referencesCodeLens": map[string]any{"enabled": false}},
		"vtsls":      map[string]any{"experimental": map[string]any{"completion": map[string]any{"enableServerSideFuzzyMatch": false}}},
	}
}

func (Adapter) Capabilities() server.Capabilities {
	return server.Capabilities{ImplementationUpwards: false, TypeHierarchy: false, SemanticTokens: true}
}

func (Adapter) WatchGlobs() []string {
	return []string{"**/*.{ts,tsx,mts,cts,js,jsx,mjs,cjs,json}"}
}

func (Adapter) Formatter() string { return "TypeScript's own style" }

func (Adapter) FormatterNote() string {
	return "Not Prettier: files formatted with Prettier change throughout."
}
