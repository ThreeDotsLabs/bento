package sourcekitlsp

import (
	"context"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"

	"github.com/ThreeDotsLabs/bento/internal/adapters/lang/langkit"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/lang/server"
)

type Adapter struct {
	Xcode langkit.Xcode
	GOOS  string
}

func New() Adapter { return Adapter{} }

var _ server.Adapter = Adapter{}

func (Adapter) Name() string { return "sourcekit-lsp" }

func (a Adapter) goos() string {
	if a.GOOS != "" {
		return a.GOOS
	}
	return runtime.GOOS
}

func (a Adapter) needs() *server.Needs {
	if a.goos() == "darwin" {
		return &server.Needs{How: "comes with", What: "Xcode or its Command Line Tools", Short: "Xcode", Found: "neither is on this Mac", Command: "xcode-select --install", Button: "Install Command Line Tools"}
	}
	return &server.Needs{How: "comes with", What: "a Swift toolchain from swift.org", Short: "Swift", Found: "no swift on this computer's PATH"}
}

func (a Adapter) Locate(ctx context.Context, env server.Env) (server.Binary, error) {
	var cands []langkit.Candidate
	if p := a.Xcode.Find(ctx, env, "sourcekit-lsp"); p != "" {
		cands = append(cands, langkit.Candidate{Path: p, Where: langkit.XcodeWhere(p)})
	}
	cands = append(cands, langkit.OffShims(langkit.OnPath(env, "sourcekit-lsp"))...)
	for _, c := range langkit.Existing(env.Files, cands) {
		return server.Binary{Path: c.Path, Version: swiftVersion(ctx, env, c.Path), Where: c.Where, Env: env.CommandEnv()}, nil
	}
	return server.Binary{}, a.needs()
}

var swiftRE = regexp.MustCompile(`Swift version (\d+(?:\.\d+)*)`)

func swiftVersion(ctx context.Context, env server.Env, lsp string) string {
	swift := filepath.Join(filepath.Dir(lsp), "swift")
	if !langkit.IsExecutable(env, swift) {
		return ""
	}
	out, err := langkit.CombinedOutput(ctx, env, swift, "--version")
	if err != nil {
		return ""
	}
	return ParseVersion(out)
}

func ParseVersion(out string) string {
	if m := swiftRE.FindStringSubmatch(out); m != nil {
		return m[1]
	}
	return ""
}

func (a Adapter) Install(context.Context, server.Env, func(string)) (server.Binary, error) {
	return server.Binary{}, a.needs()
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
	return []string{"**/*.swift", "**/Package.swift", "**/Package.resolved"}
}

func (Adapter) NothingFoundHint(fsys files.FS, root, where string) string {
	if _, err := fsys.Stat(filepath.Join(root, "Package.swift")); err == nil {
		return ""
	}
	return "sourcekit-lsp reads Swift packages; an Xcode project needs a build server."
}

func (Adapter) Formatter() string { return "swift-format" }
