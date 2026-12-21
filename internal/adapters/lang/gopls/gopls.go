package gopls

import (
	"context"
	"errors"
	"fmt"
	"go/version"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/adapters/lang/langkit"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/lang/server"
)

const (
	PinnedVersion = "v0.23.0"
	MinVersion    = "v0.19.0"
	Module        = "golang.org/x/tools/gopls"
)

type Adapter struct{}

func New() Adapter { return Adapter{} }

var _ server.Adapter = Adapter{}

func (Adapter) Name() string { return "gopls" }

func (Adapter) Pinned() string { return PinnedVersion }

func (Adapter) InstallNote() string {
	return "installs with your Go into bento's data folder, about 8 s"
}

type goEnv struct {
	Go      string
	Version string
	GOBIN   string
	GOPATH  string
}

func queryGo(ctx context.Context, env server.Env) (goEnv, error) {
	goPath, err := env.LookPath("go")
	if err != nil {
		return goEnv{}, &server.Needs{How: "installs with", What: "Go", Short: "Go", Found: langkit.NotOnPath("go")}
	}
	out, err := langkit.Output(ctx, env, goPath, "env", "GOVERSION", "GOBIN", "GOPATH")
	if err != nil {
		return goEnv{}, err
	}
	lines := strings.Split(strings.TrimRight(out, "\n"), "\n")
	for len(lines) < 3 {
		lines = append(lines, "")
	}
	g := goEnv{Go: goPath, Version: strings.TrimSpace(lines[0]), GOBIN: strings.TrimSpace(lines[1]), GOPATH: strings.TrimSpace(lines[2])}
	if env.GoVersion != "" {
		g.Version = env.GoVersion
	}
	if g.Version == "" {
		return goEnv{}, errors.New("go env did not report GOVERSION")
	}
	return g, nil
}

func ManagedDir(dataDir, goVersion string) string {
	return filepath.Join(dataDir, "lsp", "gopls_"+PinnedVersion+"_go_"+strings.TrimPrefix(goVersion, "go"))
}

func (a Adapter) Locate(ctx context.Context, env server.Env) (server.Binary, error) {
	g, err := queryGo(ctx, env)
	if err != nil {
		return server.Binary{}, err
	}
	var outdated *server.Binary
	var probeErrs []error
	for _, c := range candidates(env, g) {
		bin, err := probe(ctx, env, c.Path, g.Version)
		if err != nil {
			probeErrs = append(probeErrs, err)
			continue
		}
		bin.Managed, bin.Newer = c.Managed, c.Newer
		if !bin.Outdated {
			return bin, nil
		}
		if outdated == nil {
			outdated = &bin
		}
	}
	if outdated != nil {
		return *outdated, nil
	}
	return server.Binary{}, errors.Join(append([]error{server.ErrNotFound}, probeErrs...)...)
}

func candidates(env server.Env, g goEnv) []langkit.Candidate {
	var c []langkit.Candidate
	if env.DataDir != "" {
		c = append(c, langkit.Candidate{Path: filepath.Join(ManagedDir(env.DataDir, g.Version), "gopls"), Managed: true})
		for _, in := range sameMinorInstalls(env.Files, env.DataDir, g.Version) {
			c = append(c, langkit.Candidate{Path: filepath.Join(in.dir, "gopls"), Managed: true, Newer: newerPin(in.gopls)})
		}
	}
	c = append(c, langkit.OnPath(env, "gopls")...)
	if g.GOBIN != "" {
		c = append(c, langkit.Candidate{Path: filepath.Join(g.GOBIN, "gopls")})
	}
	if first := strings.Split(g.GOPATH, string(os.PathListSeparator))[0]; first != "" {
		c = append(c, langkit.Candidate{Path: filepath.Join(first, "bin", "gopls")})
	}
	if env.Home != "" {
		c = append(c, langkit.Candidate{Path: filepath.Join(env.Home, "go", "bin", "gopls")})
	}
	return langkit.Existing(env.Files, c)
}

type install struct {
	dir   string
	gopls string
	goV   string
}

func newerPin(v string) string {
	if langkit.CompareVersions(PinnedVersion, v) > 0 {
		return PinnedVersion
	}
	return ""
}

func sameMinorInstalls(fsys files.FS, dataDir, goVersion string) []install {
	lang := strings.TrimPrefix(goVersion, "go")
	if i := strings.Index(lang, "."); i >= 0 {
		if j := strings.Index(lang[i+1:], "."); j >= 0 {
			lang = lang[:i+1+j]
		}
	}
	entries, _ := fsys.ReadDir(filepath.Join(dataDir, "lsp"))
	var out []install
	for _, e := range entries {
		rest, ok := strings.CutPrefix(e.Name(), "gopls_")
		if !ok {
			continue
		}
		gopls, goV, ok := strings.Cut(rest, "_go_")
		if ok && (goV == lang || strings.HasPrefix(goV, lang+".")) {
			out = append(out, install{dir: filepath.Join(dataDir, "lsp", e.Name()), gopls: gopls, goV: goV})
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if pi, pj := out[i].gopls == PinnedVersion, out[j].gopls == PinnedVersion; pi != pj {
			return pi
		}
		if c := langkit.CompareVersions(out[i].gopls, out[j].gopls); c != 0 {
			return c > 0
		}
		return version.Compare("go"+out[i].goV, "go"+out[j].goV) > 0
	})
	return out
}

func pruneOlder(env server.Env, goVersion string, progress func(string)) {
	for _, in := range sameMinorInstalls(env.Files, env.DataDir, goVersion) {
		if in.gopls == PinnedVersion {
			continue
		}
		if err := env.Files.RemoveAll(in.dir); err != nil && progress != nil {
			progress("couldn't remove the older gopls " + in.gopls + ": " + err.Error())
		}
	}
}

func probe(ctx context.Context, env server.Env, path, goVersion string) (server.Binary, error) {
	out, err := langkit.Output(ctx, env, path, "version", "-json")
	if err != nil {
		return server.Binary{}, err
	}
	v, err := ParseVersion([]byte(out))
	if err != nil {
		return server.Binary{}, fmt.Errorf("%s: %w", path, err)
	}
	bin := server.Binary{Path: path, Version: v.Gopls, BuildGo: v.Go, Env: env.CommandEnv()}
	if why := Check(v, goVersion); why != "" {
		bin.Outdated, bin.Reason = true, "answers wrong on this module: "+why
	}
	return bin, nil
}

func InstallCommand(ctx context.Context, env server.Env, goPath, dir string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, goPath, "install", "-v", Module+"@"+PinnedVersion)
	cmd.Env = append(append([]string{}, env.CommandEnv()...), "GOBIN="+dir)
	return cmd
}

func (a Adapter) Install(ctx context.Context, env server.Env, progress func(string)) (server.Binary, error) {
	if env.DataDir == "" {
		return server.Binary{}, errors.New("installing gopls: bento's data dir is not set")
	}
	g, err := queryGo(ctx, env)
	if err != nil {
		return server.Binary{}, err
	}
	dir := ManagedDir(env.DataDir, g.Version)
	if err := env.Files.MkdirAll(dir, 0o755); err != nil {
		return server.Binary{}, fmt.Errorf("installing gopls: %w", err)
	}
	cmd := InstallCommand(ctx, env, g.Go, dir)
	tail, err := langkit.RunStreaming(cmd, progress)
	if err != nil {
		return server.Binary{}, &langkit.InstallFailed{Program: "go", Err: err, Output: tail}
	}
	bin, err := probe(ctx, env, filepath.Join(dir, "gopls"), g.Version)
	if err != nil {
		return server.Binary{}, fmt.Errorf("the installed gopls does not run: %w", err)
	}
	bin.Managed = true
	pruneOlder(env, g.Version, progress)
	return bin, nil
}

func (Adapter) Command(bin server.Binary, rootDir string) *exec.Cmd {
	if langkit.EnvValue(server.Env{Environ: bin.Env}, "GOTOOLCHAIN") == "" && bin.Env != nil {
		bin.Env = append(append([]string{}, bin.Env...), "GOTOOLCHAIN=auto")
	}
	return langkit.Command(bin, rootDir)
}

func options() map[string]any {
	return map[string]any{"semanticTokens": true}
}

func (Adapter) InitializationOptions() any { return options() }

func (Adapter) Settings() any { return options() }

func (Adapter) Capabilities() server.Capabilities {
	return server.Capabilities{ImplementationUpwards: true, TypeHierarchy: true, SemanticTokens: true}
}

func (Adapter) WatchGlobs() []string { return []string{"**/*.{go,mod,sum,work}"} }

func (Adapter) Formatter() string { return "gofmt" }
