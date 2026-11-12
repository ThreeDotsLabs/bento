package tools

import (
	"path"
	"slices"
	"strings"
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
	InstallEnv []string
	Checked    string
	MiseKey    string
}

var Catalogue = []Tool{
	{Name: "node", Title: "Node", About: "JavaScript runtime, with npm and corepack", LTS: LTSEven},
	{Name: "python", Title: "Python", About: "prebuilt CPython (python-build-standalone)"},
	{Name: "go", Title: "Go", About: "the Go toolchain from go.dev"},
	{Name: "java", Title: "Java", About: "Temurin JDK", Prefix: "temurin-", LTS: LTSJava},
	{Name: "rust", Title: "Rust", About: "rustc and cargo through rustup", Checked: "rustup checks each part's SHA-256", Bins: []string{"."},
		InstallEnv: []string{"MISE_RUSTUP_HOME={store}/rustup", "MISE_CARGO_HOME={store}/cargo"}},
	{Name: "ruby", Title: "Ruby", About: "prebuilt CRuby"},
	{Name: "bun", Title: "Bun", About: "JavaScript runtime and package manager"},
	{Name: "deno", Title: "Deno", About: "JavaScript and TypeScript runtime"},
	{Name: "uv", Title: "uv", About: "Python packages and projects"},
	{Name: "pnpm", Title: "pnpm", About: "Node package manager"},
	{Name: "zig", Title: "Zig", About: "the Zig compiler"},
	{Name: "terraform", Title: "Terraform", About: "infrastructure as code"},
	{Name: "kubectl", Title: "kubectl", About: "Kubernetes' command line"},
	{Name: "helm", Title: "Helm", About: "Kubernetes package manager"},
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
	return path.Join(store, "installs", t.Name, t.Prefix+version)
}

func Paths(store string, lock Lock) (bins, env []string) {
	for _, name := range lock.Names() {
		e := lock[name]
		t, ok := ToolOf(name, e)
		if !ok || e.Version == "" {
			continue
		}
		dirs := t.Bins
		if len(dirs) == 0 {
			dirs = []string{"bin"}
		}
		for _, d := range dirs {
			bins = append(bins, path.Join(t.InstallDir(store, e.Version), d))
		}
		if t.Name == "rust" {
			env = append(env, "RUSTUP_HOME="+path.Join(store, "rustup"), "RUSTUP_TOOLCHAIN="+e.Version)
		}
	}
	return bins, env
}

func (t Tool) installEnv(store string) []string {
	out := make([]string, len(t.InstallEnv))
	for i, kv := range t.InstallEnv {
		out[i] = strings.ReplaceAll(kv, "{store}", store)
	}
	return out
}
