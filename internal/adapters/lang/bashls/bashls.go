package bashls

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
	PinnedVersion = "5.8.1"
	MinNode       = 20
	Package       = "bash-language-server"
)

type Adapter struct{}

func New() Adapter { return Adapter{} }

var _ server.Adapter = Adapter{}

func (Adapter) Name() string   { return "bash-language-server" }
func (Adapter) Pinned() string { return PinnedVersion }

func (Adapter) InstallNote() string {
	return "installs with npm into bento's data folder and runs on your node"
}

var managed = langkit.Managed{Name: "bash-language-server", Pinned: PinnedVersion}

func ManagedDir(dataDir string) string { return managed.Dir(dataDir, PinnedVersion) }

func managedBin(dataDir string) string { return binIn(ManagedDir(dataDir), PinnedVersion) }

func binIn(dir, _ string) string {
	return filepath.Join(dir, "node_modules", ".bin", "bash-language-server")
}

func (a Adapter) Locate(ctx context.Context, env server.Env) (server.Binary, error) {
	if _, err := langkit.Node(ctx, env, MinNode); err != nil {
		return server.Binary{}, err
	}
	cands := managed.Candidates(env, binIn)
	cands = append(cands, langkit.OnPath(env, "bash-language-server")...)
	return langkit.First(ctx, env, cands, func(c langkit.Candidate) (server.Binary, error) {
		return langkit.Probe(ctx, env, c, langkit.VersionIn, "--version")
	})
}

func (a Adapter) Install(ctx context.Context, env server.Env, progress func(string)) (server.Binary, error) {
	if env.DataDir == "" {
		return server.Binary{}, errors.New("installing bash-language-server: bento's data dir is not set")
	}
	if _, err := langkit.Node(ctx, env, MinNode); err != nil {
		return server.Binary{}, err
	}
	if err := langkit.NpmInstall(ctx, env, ManagedDir(env.DataDir), Package+"@"+PinnedVersion, progress); err != nil {
		return server.Binary{}, err
	}
	bin, err := langkit.Probe(ctx, env, langkit.Candidate{Path: managedBin(env.DataDir), Managed: true}, langkit.VersionIn, "--version")
	if err != nil {
		return server.Binary{}, fmt.Errorf("the installed bash-language-server does not run: %w", err)
	}
	managed.Prune(env, progress)
	return bin, nil
}

func (Adapter) Command(bin server.Binary, rootDir string) *exec.Cmd {
	return langkit.Command(bin, rootDir, "start")
}

func (Adapter) InitializationOptions() any { return map[string]any{} }

func (Adapter) Settings() any {
	return map[string]any{"bashIde": map[string]any{"shellcheckPath": ""}}
}

func (Adapter) Capabilities() server.Capabilities {
	return server.Capabilities{SemanticTokens: false}
}

func (Adapter) WatchGlobs() []string { return []string{"**/*.{sh,bash,zsh}"} }

func (Adapter) Formatter() string { return "shfmt" }

func (Adapter) FormatterNote() string { return "Needs shfmt on this computer's PATH." }
