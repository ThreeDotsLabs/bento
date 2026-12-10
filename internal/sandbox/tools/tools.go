package tools

import (
	"path"
	"slices"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

type Platform string

const (
	LinuxArm64 Platform = "linux-arm64"
	LinuxX64   Platform = "linux-x64"
	MacArm64   Platform = "macos-arm64"
)

var Platforms = []Platform{LinuxArm64, LinuxX64, MacArm64}

func LinuxPlatform(arch string) Platform {
	switch arch {
	case "arm64", "aarch64":
		return LinuxArm64
	}
	return LinuxX64
}

type LTS int

const (
	NoLTS LTS = iota
	LTSEven
	LTSJava
)

type Tool struct {
	Name       string
	Title      string
	About      string
	Prefix     string
	LTS        LTS
	Bins       []string
	Also       []string
	InstallEnv []string
	Checked    string
	MiseKey    string
	Link       string
	Notes      string
}

var Catalogue = []Tool{
	{Name: "node", Title: "Node", About: "JavaScript runtime, with npm and corepack", LTS: LTSEven, Notes: "https://github.com/nodejs/node/releases/tag/v{v}"},
	{Name: "python", Title: "Python", About: "prebuilt CPython (python-build-standalone)", Also: []string{"python3"}, Notes: "https://www.python.org/downloads/release/python-{vv}/"},
	{Name: "go", Title: "Go", About: "the Go toolchain from go.dev", Notes: "https://go.dev/doc/devel/release#go{v}"},
	{Name: "java", Title: "Java", About: "Temurin JDK", Prefix: "temurin-", LTS: LTSJava, Notes: "https://adoptium.net/temurin/release-notes/"},
	{Name: "rust", Title: "Rust", About: "rustc and cargo through rustup", Checked: "rustup checks each part's SHA-256", Bins: []string{"."},
		InstallEnv: []string{"MISE_RUSTUP_HOME={store}/rustup", "MISE_CARGO_HOME={store}/cargo"}, Notes: "https://github.com/rust-lang/rust/releases/tag/{v}"},
	{Name: "ruby", Title: "Ruby", About: "prebuilt CRuby", Notes: "https://www.ruby-lang.org/en/news/"},
	{Name: "bun", Title: "Bun", About: "JavaScript runtime and package manager", Notes: "https://bun.sh/blog/bun-v{v}"},
	{Name: "deno", Title: "Deno", About: "JavaScript and TypeScript runtime", Notes: "https://github.com/denoland/deno/releases/tag/v{v}"},
	{Name: "uv", Title: "uv", About: "Python packages and projects", Notes: "https://github.com/astral-sh/uv/releases/tag/{v}"},
	{Name: "pnpm", Title: "pnpm", About: "Node package manager", Notes: "https://github.com/pnpm/pnpm/releases/tag/v{v}"},
	{Name: "maven", Title: "Maven", About: "Java's build tool, mvn", Bins: []string{"apache-maven-{v}/bin"}, Also: []string{"mvn"}, Notes: "https://maven.apache.org/docs/{v}/release-notes.html"},
	{Name: "zig", Title: "Zig", About: "the Zig compiler", Notes: "https://ziglang.org/download/{v}/release-notes.html"},
	{Name: "terraform", Title: "Terraform", About: "infrastructure as code", Notes: "https://github.com/hashicorp/terraform/releases/tag/v{v}"},
	{Name: "kubectl", Title: "kubectl", About: "Kubernetes' command line", Notes: "https://github.com/kubernetes/kubernetes/releases/tag/v{v}"},
	{Name: "helm", Title: "Helm", About: "Kubernetes package manager", Notes: "https://github.com/helm/helm/releases/tag/v{v}"},
}

func NotesURL(name, version string, ft core.FrozenTool) string {
	if t, ok := Find(name); ok && t.Notes != "" {
		return strings.NewReplacer("{vv}", strings.ReplaceAll(version, ".", ""), "{v}", version).Replace(t.Notes)
	}
	for _, p := range Platforms {
		f, ok := ft.Files[string(p)]
		if !ok {
			continue
		}
		rest, ok := strings.CutPrefix(f.URL, "https://github.com/")
		parts := strings.Split(rest, "/")
		if ok && len(parts) >= 5 && parts[2] == "releases" && parts[3] == "download" {
			return "https://github.com/" + parts[0] + "/" + parts[1] + "/releases/tag/" + parts[4]
		}
		return ""
	}
	return ""
}

func Find(name string) (Tool, bool) {
	i := slices.IndexFunc(Catalogue, func(t Tool) bool { return t.Name == name })
	if i < 0 {
		return Tool{}, false
	}
	return Catalogue[i], true
}

func Titles() []string {
	out := make([]string, len(Catalogue))
	for i, t := range Catalogue {
		out[i] = t.Title
	}
	return out
}

func (t Tool) miseArg(version string) string { return t.miseKey() + "@" + t.Prefix + version }

func (t Tool) InstallDir(store, version string) string {
	if t.Link != "" {
		return path.Join(store, t.Link)
	}
	return path.Join(store, "installs", t.Name, t.Prefix+version)
}

func Paths(store string, lock Lock) (bins, env []string) {
	for _, name := range lock.Names() {
		e := lock[name]
		t, ok := ToolIn(lock, name)
		if !ok || e.Version == "" {
			continue
		}
		dirs := t.Bins
		if len(dirs) == 0 {
			dirs = []string{"bin"}
		}
		for _, d := range dirs {
			bins = append(bins, path.Join(t.InstallDir(store, e.Version), BinAt(d, e.Version)))
		}
		if t.Name == "rust" {
			env = append(env, "RUSTUP_HOME="+path.Join(store, "rustup"), "RUSTUP_TOOLCHAIN="+e.Version)
		}
	}
	return bins, env
}

func BinAt(dir, version string) string { return strings.ReplaceAll(dir, "{v}", version) }

func (t Tool) installEnv(store string) []string {
	out := make([]string, len(t.InstallEnv))
	for i, kv := range t.InstallEnv {
		out[i] = strings.ReplaceAll(kv, "{store}", store)
	}
	return out
}
