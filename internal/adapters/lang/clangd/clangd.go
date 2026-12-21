package clangd

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"regexp"

	"github.com/ThreeDotsLabs/bento/internal/adapters/lang/langkit"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/lang/server"
)

const PinnedVersion = "23.1.0"

var Pins = langkit.Pins{
	langkit.DarwinARM64: mac,
	langkit.DarwinAMD64: mac,
	langkit.LinuxAMD64: {
		URL:    "https://github.com/clangd/clangd/releases/download/" + PinnedVersion + "/clangd-linux-" + PinnedVersion + ".zip",
		SHA256: "e53b1a96196095faedb7642cf64964f7fb9ad4a0c1f00dd2c172a3d9dcbafdfd", Size: 117949007, Format: langkit.Zip,
	},
}

var mac = langkit.Asset{
	URL:    "https://github.com/clangd/clangd/releases/download/" + PinnedVersion + "/clangd-mac-" + PinnedVersion + ".zip",
	SHA256: "1082e6638223b785ca2daf0939f13afcd0bb95c84ee9a4bbaff4745365159253", Size: 100060151, Format: langkit.Zip,
}

type Adapter struct {
	langkit.Source
	Xcode langkit.Xcode
	Brew  []string
}

func New() Adapter { return Adapter{} }

var _ server.Adapter = Adapter{}

func (Adapter) Name() string   { return "clangd" }
func (Adapter) Pinned() string { return PinnedVersion }

func (a Adapter) InstallNote() string {
	pin, ok := a.Pin(Pins)
	if !ok {
		return ""
	}
	return langkit.DownloadNote(pin, "GitHub")
}

var managed = langkit.Managed{Name: "clangd", Pinned: PinnedVersion}

func ManagedDir(dataDir string) string { return managed.Dir(dataDir, PinnedVersion) }

func managedBin(dataDir string) string { return binIn(ManagedDir(dataDir), PinnedVersion) }

func binIn(dir, version string) string {
	return filepath.Join(dir, "clangd_"+version, "bin", "clangd")
}

func (a Adapter) Locate(ctx context.Context, env server.Env) (server.Binary, error) {
	cands := langkit.OffShims(langkit.OnPath(env, "clangd"))
	if p := a.Xcode.Find(ctx, env, "clangd"); p != "" {
		cands = append(cands, langkit.Candidate{Path: p, Where: langkit.XcodeWhere(p)})
	}
	brew := a.Brew
	if brew == nil {
		brew = []string{"/opt/homebrew/opt/llvm/bin", "/usr/local/opt/llvm/bin"}
	}
	for _, dir := range brew {
		cands = append(cands, langkit.Candidate{Path: filepath.Join(dir, "clangd"), Where: "Homebrew's llvm"})
	}
	cands = append(cands, managed.Candidates(env, binIn)...)
	bin, err := langkit.First(ctx, env, cands, func(c langkit.Candidate) (server.Binary, error) {
		return langkit.Probe(ctx, env, c, ParseVersion, "--version")
	})
	if errors.Is(err, server.ErrNotFound) {
		if _, ok := a.Pin(Pins); !ok {
			return server.Binary{}, langkit.NoBuild("clangd", a.On())
		}
	}
	return bin, err
}

var versionRE = regexp.MustCompile(`clangd version (\d+\.\d+\.\d+)`)

func ParseVersion(out string) string {
	if m := versionRE.FindStringSubmatch(out); m != nil {
		return m[1]
	}
	return ""
}

func (a Adapter) Install(ctx context.Context, env server.Env, progress func(string)) (server.Binary, error) {
	if env.DataDir == "" {
		return server.Binary{}, errors.New("installing clangd: bento's data dir is not set")
	}
	pin, ok := a.Pin(Pins)
	if !ok {
		return server.Binary{}, langkit.NoBuild("clangd", a.On())
	}
	if err := langkit.Install(ctx, env.Files, a.Fetch, pin, ManagedDir(env.DataDir), progress); err != nil {
		return server.Binary{}, err
	}
	bin, err := langkit.Probe(ctx, env, langkit.Candidate{Path: managedBin(env.DataDir), Managed: true}, ParseVersion, "--version")
	if err != nil {
		return server.Binary{}, fmt.Errorf("the downloaded clangd does not run: %w", err)
	}
	managed.Prune(env, progress)
	return bin, nil
}

func (Adapter) Command(bin server.Binary, rootDir string) *exec.Cmd {
	return langkit.Command(bin, rootDir, "--log=error")
}

func (Adapter) InitializationOptions() any { return map[string]any{} }
func (Adapter) Settings() any              { return map[string]any{} }

func (Adapter) Capabilities() server.Capabilities {
	return server.Capabilities{TypeHierarchy: true, SemanticTokens: true}
}

func (Adapter) WatchGlobs() []string {
	return []string{"**/*.{c,h,cc,cpp,cxx,c++,hpp,hh,hxx,h++,ipp,tpp,inl}", "**/compile_commands.json", "**/compile_flags.txt", "**/.clangd"}
}

func (Adapter) Downloads() []langkit.Pins { return []langkit.Pins{Pins} }

func (Adapter) NothingFoundHint(fsys files.FS, root, where string) string {
	for _, p := range []string{"compile_commands.json", filepath.Join("build", "compile_commands.json"), "compile_flags.txt"} {
		if _, err := fsys.Stat(filepath.Join(root, p)); err == nil {
			return ""
		}
	}
	return "clangd is guessing the compiler's flags: no compile_commands.json in " + where + "."
}

func (Adapter) Formatter() string { return "clang-format" }

func (Adapter) FormatterNote() string { return "Reads the project's .clang-format." }
