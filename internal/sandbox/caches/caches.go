package caches

import (
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
)

type Kind struct {
	Name         string
	Label        string
	Path         string
	Env          []core.KeyValue
	ContainerEnv []core.KeyValue
	MacReadEnv   []core.KeyValue
	MacPath      func(home string, getenv func(string) string) string
	Files        []FileRule
	Strategies   []core.CacheStrategy
}

type FileRule struct {
	Name      string
	NotBeside []string
}

const (
	Dir = "{dir}"
	Mac = "{mac}"
)

func EnvAt(env []core.KeyValue, dir, mac string) []core.KeyValue {
	out := make([]core.KeyValue, 0, len(env))
	for _, kv := range env {
		v := dir
		if strings.Contains(kv.Value, Dir) || strings.Contains(kv.Value, Mac) {
			v = strings.NewReplacer(Dir, dir, Mac, mac).Replace(kv.Value)
		}
		out = append(out, core.KeyValue{Key: kv.Key, Value: v})
	}
	return out
}

func inHome(parts ...string) func(string, func(string) string) string {
	return func(home string, _ func(string) string) string {
		return filepath.Join(append([]string{home}, parts...)...)
	}
}

func orEnv(name string, parts ...string) func(string, func(string) string) string {
	return func(home string, getenv func(string) string) string {
		if v := getenv(name); v != "" {
			return v
		}
		return inHome(parts...)(home, getenv)
	}
}

var Catalogue = []Kind{
	{
		Name: "go-mod", Label: "Go modules",
		Path:       sandbox.CacheRoot + "/go-mod",
		Env:        []core.KeyValue{{Key: "GOMODCACHE", Value: Dir}},
		MacPath:    orEnv("GOMODCACHE", "go", "pkg", "mod"),
		Files:      []FileRule{{Name: "go.mod"}},
		Strategies: []core.CacheStrategy{core.CacheGoMac, core.CacheFresh, core.CacheCopy, core.CacheShared, core.CacheMac},
	},
	{
		Name: "go-build", Label: "Go build",
		Path:       sandbox.CacheRoot + "/go-build",
		Env:        []core.KeyValue{{Key: "GOCACHE", Value: Dir}},
		MacPath:    inHome("Library", "Caches", "go-build"),
		Files:      []FileRule{{Name: "go.mod"}},
		Strategies: []core.CacheStrategy{core.CacheFresh, core.CacheShared},
	},
	{
		Name: "npm", Label: "npm cache",
		Path:       sandbox.CacheRoot + "/npm",
		Env:        []core.KeyValue{{Key: "npm_config_cache", Value: Dir}},
		MacPath:    inHome(".npm"),
		Files:      []FileRule{{Name: "package.json"}},
		Strategies: []core.CacheStrategy{core.CacheFresh, core.CacheCopy, core.CacheShared, core.CacheMac},
	},
	{
		Name: "pnpm", Label: "pnpm store",
		Path: sandbox.CacheRoot + "/pnpm",
		Env: []core.KeyValue{
			{Key: "npm_config_store_dir", Value: Dir},
			{Key: "PNPM_STORE_DIR", Value: Dir},
		},
		MacPath:    inHome("Library", "pnpm", "store"),
		Files:      []FileRule{{Name: "pnpm-lock.yaml"}},
		Strategies: []core.CacheStrategy{core.CacheFresh, core.CacheShared, core.CacheMac},
	},
	{
		Name: "yarn", Label: "Yarn cache",
		Path:       sandbox.CacheRoot + "/yarn",
		Env:        []core.KeyValue{{Key: "YARN_CACHE_FOLDER", Value: Dir}},
		MacPath:    inHome("Library", "Caches", "Yarn"),
		Files:      []FileRule{{Name: "yarn.lock"}},
		Strategies: []core.CacheStrategy{core.CacheFresh, core.CacheShared},
	},
	{
		Name: "uv", Label: "uv cache",
		Path:         sandbox.CacheRoot + "/uv",
		Env:          []core.KeyValue{{Key: "UV_CACHE_DIR", Value: Dir}},
		ContainerEnv: []core.KeyValue{{Key: "UV_LINK_MODE", Value: "copy"}},
		MacPath:      orEnv("UV_CACHE_DIR", ".cache", "uv"),
		Files:        []FileRule{{Name: "uv.lock"}},
		Strategies:   []core.CacheStrategy{core.CacheFresh, core.CacheShared},
	},
	{
		Name: "poetry", Label: "Poetry cache",
		Path:       sandbox.CacheRoot + "/poetry",
		Env:        []core.KeyValue{{Key: "POETRY_CACHE_DIR", Value: Dir}},
		MacPath:    orEnv("POETRY_CACHE_DIR", "Library", "Caches", "pypoetry"),
		Files:      []FileRule{{Name: "poetry.lock"}},
		Strategies: []core.CacheStrategy{core.CacheFresh, core.CacheShared},
	},
	{
		Name: "pip", Label: "pip cache",
		Path:    sandbox.CacheRoot + "/pip",
		Env:     []core.KeyValue{{Key: "PIP_CACHE_DIR", Value: Dir}},
		MacPath: orEnv("PIP_CACHE_DIR", "Library", "Caches", "pip"),
		Files: []FileRule{
			{Name: "requirements*.txt"}, {Name: "setup.py"}, {Name: "setup.cfg"}, {Name: "Pipfile"},
			{Name: "pyproject.toml", NotBeside: []string{"uv.lock", "poetry.lock"}},
		},
		Strategies: []core.CacheStrategy{core.CacheFresh, core.CacheShared},
	},
	{
		Name: "maven", Label: "Maven repository",
		Path: sandbox.CacheRoot + "/maven",
		Env: []core.KeyValue{
			{Key: "MAVEN_USER_HOME", Value: Dir},
			{Key: "MAVEN_OPTS", Value: "-Dmaven.repo.local=" + Dir + "/repository"},
		},
		MacReadEnv: []core.KeyValue{{Key: "MAVEN_ARGS", Value: "-Dmaven.repo.local.tail=" + Mac}},
		MacPath:    inHome(".m2", "repository"),
		Files:      []FileRule{{Name: "pom.xml"}},
		Strategies: []core.CacheStrategy{core.CacheMacRead, core.CacheFresh, core.CacheShared},
	},
	{
		Name: "gradle", Label: "Gradle home",
		Path:       sandbox.CacheRoot + "/gradle",
		Env:        []core.KeyValue{{Key: "GRADLE_USER_HOME", Value: Dir}},
		Files:      []FileRule{{Name: "build.gradle"}, {Name: "build.gradle.kts"}, {Name: "settings.gradle"}, {Name: "settings.gradle.kts"}},
		Strategies: []core.CacheStrategy{core.CacheFresh, core.CacheShared},
	},
	{
		Name: "nuget", Label: "NuGet packages",
		Path:       sandbox.CacheRoot + "/nuget",
		Env:        []core.KeyValue{{Key: "NUGET_PACKAGES", Value: Dir}},
		MacReadEnv: []core.KeyValue{{Key: "NUGET_FALLBACK_PACKAGES", Value: Mac}},
		MacPath:    orEnv("NUGET_PACKAGES", ".nuget", "packages"),
		Files: []FileRule{
			{Name: "*.csproj"}, {Name: "*.fsproj"}, {Name: "*.sln"}, {Name: "*.slnx"},
			{Name: "global.json"}, {Name: "Directory.Packages.props"},
		},
		Strategies: []core.CacheStrategy{core.CacheMacRead, core.CacheFresh, core.CacheCopy, core.CacheShared},
	},
	{
		Name: "composer", Label: "Composer cache",
		Path:       sandbox.CacheRoot + "/composer",
		Env:        []core.KeyValue{{Key: "COMPOSER_CACHE_DIR", Value: Dir}},
		MacPath:    orEnv("COMPOSER_CACHE_DIR", "Library", "Caches", "composer"),
		Files:      []FileRule{{Name: "composer.json"}},
		Strategies: []core.CacheStrategy{core.CacheFresh, core.CacheCopy, core.CacheShared},
	},
	{
		Name: "swiftpm", Label: "SwiftPM cache",
		Path:       "~/.cache/org.swift.swiftpm",
		Files:      []FileRule{{Name: "Package.swift"}},
		Strategies: []core.CacheStrategy{core.CacheFresh, core.CacheShared},
	},
}

func Lookup(name string) (Kind, bool) {
	for _, k := range Catalogue {
		if k.Name == name {
			return k, true
		}
	}
	return Kind{}, false
}

func KindOf(c core.CacheChoice) Kind {
	if k, ok := Lookup(c.Name); ok {
		return k
	}
	return Kind{Name: c.Name, Label: c.Name, Path: c.Path, Env: c.Env, Strategies: []core.CacheStrategy{core.CacheFresh, core.CacheShared}}
}

func EnvOf(c core.CacheChoice, dir string) []core.KeyValue {
	env := c.Env
	if len(env) == 0 && c.Path == "" {
		env = KindOf(c).Env
	}
	return EnvAt(env, dir, "")
}

var (
	envName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
	nonName = regexp.MustCompile(`[^a-z0-9]+`)
)

func Own(path, env string, existing []core.CacheChoice) (core.CacheChoice, error) {
	path, env = strings.TrimSpace(path), strings.TrimSpace(env)
	if !strings.HasPrefix(path, "/") {
		return core.CacheChoice{}, errors.New("folder must be an absolute path inside the sandbox, starting with /")
	}
	path = filepath.Clean(path)
	if env != "" && !envName.MatchString(env) {
		return core.CacheChoice{}, fmt.Errorf("%s isn't a valid environment variable name", env)
	}
	taken := map[string]bool{}
	for _, k := range Catalogue {
		taken[k.Name] = true
	}
	for _, c := range existing {
		if c.Path == path {
			return core.CacheChoice{}, fmt.Errorf("%s is already cached in this space", path)
		}
		taken[c.Name] = true
	}
	base := strings.Trim(nonName.ReplaceAllString(strings.ToLower(filepath.Base(path)), "-"), "-")
	if base == "" {
		base = "cache"
	}
	name := base
	for i := 2; taken[name]; i++ {
		name = base + "-" + strconv.Itoa(i)
	}
	c := core.CacheChoice{Name: name, Path: path}
	if env != "" {
		c.Env = []core.KeyValue{{Key: env, Value: path}}
	}
	return c, nil
}

type Found struct {
	Name string
	From string
}

type Folder struct {
	Path string
	Why  string
}

type match struct{ dir, name string }

func Detect(fsys files.FS, root string) ([]Found, []Folder) {
	matched := map[string][]match{}
	var folders []Folder
	seenFolder := map[string]bool{}
	_ = fsys.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		rel, _ := filepath.Rel(root, p)
		depth := 0
		if rel != "." {
			depth = strings.Count(rel, string(filepath.Separator)) + 1
		}
		if d.IsDir() {
			name := d.Name()
			switch {
			case rel == ".":
				return nil
			case name == "node_modules" || name == ".venv" || name == ".terraform":
				if !seenFolder[rel] {
					seenFolder[rel] = true
					folders = append(folders, Folder{Path: rel, Why: folderWhy(name)})
				}
				return filepath.SkipDir
			case strings.HasPrefix(name, ".") || name == "vendor" || name == "dist" || name == "build" || depth > 3:
				return filepath.SkipDir
			}
			return nil
		}
		dir := filepath.Dir(p)
		for _, k := range Catalogue {
			if ruleTakes(fsys, k.Files, dir, d.Name()) {
				matched[k.Name] = append(matched[k.Name], match{dir: dir, name: d.Name()})
			}
		}
		return nil
	})
	node := len(matched["npm"]) > 0
	switch {
	case !node:
		delete(matched, "pnpm")
		delete(matched, "yarn")
	case len(matched["pnpm"]) > 0:
		delete(matched, "npm")
		delete(matched, "yarn")
	case len(matched["yarn"]) > 0:
		delete(matched, "npm")
	}
	var out []Found
	for _, k := range Catalogue {
		if ms := matched[k.Name]; len(ms) > 0 {
			out = append(out, Found{Name: k.Name, From: fromWords(ms)})
		}
	}
	sort.SliceStable(folders, func(i, j int) bool { return folders[i].Path < folders[j].Path })
	return out, folders
}

func ruleTakes(fsys files.FS, rules []FileRule, dir, name string) bool {
	for _, r := range rules {
		if ok, _ := path.Match(r.Name, name); !ok {
			continue
		}
		beside := slices.ContainsFunc(r.NotBeside, func(n string) bool {
			_, err := fsys.Stat(filepath.Join(dir, n))
			return err == nil
		})
		if !beside {
			return true
		}
	}
	return false
}

func fromWords(ms []match) string {
	var names []string
	for _, m := range ms {
		if !slices.Contains(names, m.name) {
			names = append(names, m.name)
		}
	}
	if len(names) == 1 {
		if len(ms) > 1 {
			return names[0] + " in " + itoa(len(ms)) + " folders"
		}
		return names[0]
	}
	if len(names) > 3 {
		return strings.Join(names[:2], ", ") + " and " + itoa(len(names)-2) + " more files"
	}
	return strings.Join(names, ", ")
}

func folderWhy(name string) string {
	switch name {
	case "node_modules":
		return "native modules built for macOS don't work on Linux, and vice versa"
	case ".venv":
		return "virtualenv points to your Mac's Python"
	}
	return "providers downloaded for macOS"
}

func itoa(n int) string { return strconv.Itoa(n) }

func Choices(saved []core.CacheChoice, found []Found) []core.CacheChoice {
	out := append([]core.CacheChoice(nil), saved...)
	have := map[string]bool{}
	for _, c := range saved {
		have[c.Name] = true
	}
	for _, f := range found {
		if have[f.Name] {
			continue
		}
		k, ok := Lookup(f.Name)
		if !ok {
			continue
		}
		out = append(out, core.CacheChoice{Name: f.Name, Strategy: k.Strategies[0]})
	}
	return out
}

func MacWords(name string) string {
	k, ok := Lookup(name)
	if !ok || k.MacPath == nil {
		return "your Mac's own"
	}
	return "your Mac's " + k.MacPath("~", func(string) string { return "" })
}

func StrategyWords(name string, s core.CacheStrategy) string {
	switch s {
	case core.CacheGoMac:
		return "per space + your Go downloads, read-only"
	case core.CacheMacRead:
		return "per space + " + MacWords(name) + ", read-only"
	case core.CacheCopy:
		return "copied from your Mac once"
	case core.CacheShared:
		return "shared by all spaces"
	case core.CacheMac:
		return "your Mac's own, writable"
	}
	return "fresh per space"
}

func MountsWords(ms []sandbox.CacheMount) string {
	var names, macs []string
	for _, m := range ms {
		names = append(names, KindOf(core.CacheChoice{Name: m.Name}).Label)
		switch {
		case m.Strategy == core.CacheGoMac && m.GoDownloads != "":
			macs = append(macs, "your Mac's Go downloads read-only")
		case m.Strategy == core.CacheMacRead && m.MacRead != "":
			macs = append(macs, MacWords(m.Name)+" read-only")
		case m.Strategy == core.CacheMac:
			macs = append(macs, MacWords(m.Name)+" writable")
		}
	}
	out := strings.Join(names, ", ")
	if len(macs) > 0 {
		out += " · " + strings.Join(macs, ", ")
	}
	return out
}

func MacReadAt(name string) string { return sandbox.MacReadRoot + "/" + name }

func Resolve(install string, space core.ID, choices []core.CacheChoice, home, goDownloads string, getenv func(string) string) []sandbox.CacheMount {
	var out []sandbox.CacheMount
	for _, c := range choices {
		if c.Off {
			continue
		}
		k, known := Lookup(c.Name)
		m := sandbox.CacheMount{Name: c.Name, Target: c.Path, Env: c.Env, Strategy: c.Strategy, Volume: c.Volume}
		if m.Target == "" && known {
			m.Target = k.Path
		}
		if m.Target == "" {
			continue
		}
		if len(m.Env) == 0 && known && c.Path == "" {
			m.Env = append(EnvAt(k.Env, m.Target, ""), k.ContainerEnv...)
		}
		if known && k.MacPath != nil {
			m.MacPath = k.MacPath(home, getenv)
		}
		switch {
		case m.Volume != "":
		case c.Strategy == core.CacheShared:
			m.Volume, m.Owned = sandbox.VolumeName(install, "", "cache", c.Name), true
		default:
			m.Volume, m.Owned = sandbox.VolumeName(install, space, "cache", c.Name), true
		}
		switch c.Strategy {
		case core.CacheGoMac:
			m.GoDownloads = goDownloads
		case core.CacheMacRead:
			if known && len(k.MacReadEnv) > 0 {
				m.MacRead = m.MacPath
				m.MacReadEnv = EnvAt(k.MacReadEnv, m.Target, MacReadAt(c.Name))
			}
		}
		out = append(out, m)
	}
	return out
}
