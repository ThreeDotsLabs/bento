package caches

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
)

type Kind struct {
	Name       string
	Label      string
	Path       string
	Env        []core.KeyValue
	MacPath    func(home string, getenv func(string) string) string
	Strategies []core.CacheStrategy
}

var Catalogue = []Kind{
	{
		Name: "go-mod", Label: "Go modules",
		Path: sandbox.CacheRoot + "/go-mod",
		Env:  []core.KeyValue{{Key: "GOMODCACHE", Value: sandbox.CacheRoot + "/go-mod"}},
		MacPath: func(home string, getenv func(string) string) string {
			if gp := getenv("GOMODCACHE"); gp != "" {
				return gp
			}
			return filepath.Join(home, "go", "pkg", "mod")
		},
		Strategies: []core.CacheStrategy{core.CacheGoMac, core.CacheFresh, core.CacheCopy, core.CacheShared, core.CacheMac},
	},
	{
		Name: "go-build", Label: "Go build",
		Path: sandbox.CacheRoot + "/go-build",
		Env:  []core.KeyValue{{Key: "GOCACHE", Value: sandbox.CacheRoot + "/go-build"}},
		MacPath: func(home string, _ func(string) string) string {
			return filepath.Join(home, "Library", "Caches", "go-build")
		},
		Strategies: []core.CacheStrategy{core.CacheFresh, core.CacheShared},
	},
	{
		Name: "npm", Label: "npm cache",
		Path:       sandbox.CacheRoot + "/npm",
		Env:        []core.KeyValue{{Key: "npm_config_cache", Value: sandbox.CacheRoot + "/npm"}},
		MacPath:    func(home string, _ func(string) string) string { return filepath.Join(home, ".npm") },
		Strategies: []core.CacheStrategy{core.CacheFresh, core.CacheCopy, core.CacheShared, core.CacheMac},
	},
	{
		Name: "pnpm", Label: "pnpm store",
		Path: sandbox.CacheRoot + "/pnpm",
		Env: []core.KeyValue{
			{Key: "npm_config_store_dir", Value: sandbox.CacheRoot + "/pnpm"},
			{Key: "PNPM_STORE_DIR", Value: sandbox.CacheRoot + "/pnpm"},
		},
		MacPath: func(home string, _ func(string) string) string {
			return filepath.Join(home, "Library", "pnpm", "store")
		},
		Strategies: []core.CacheStrategy{core.CacheFresh, core.CacheShared, core.CacheMac},
	},
	{
		Name: "yarn", Label: "Yarn cache",
		Path: sandbox.CacheRoot + "/yarn",
		Env:  []core.KeyValue{{Key: "YARN_CACHE_FOLDER", Value: sandbox.CacheRoot + "/yarn"}},
		MacPath: func(home string, _ func(string) string) string {
			return filepath.Join(home, "Library", "Caches", "Yarn")
		},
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

var (
	envName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
	nonName = regexp.MustCompile(`[^a-z0-9]+`)
)

func Own(path, env string, existing []core.CacheChoice) (core.CacheChoice, error) {
	path, env = strings.TrimSpace(path), strings.TrimSpace(env)
	if !strings.HasPrefix(path, "/") {
		return core.CacheChoice{}, errors.New("the folder is a path inside the sandbox, starting with /")
	}
	path = filepath.Clean(path)
	if env != "" && !envName.MatchString(env) {
		return core.CacheChoice{}, fmt.Errorf("%s isn't a variable name", env)
	}
	taken := map[string]bool{}
	for _, k := range Catalogue {
		taken[k.Name] = true
	}
	for _, c := range existing {
		if c.Path == path {
			return core.CacheChoice{}, fmt.Errorf("%s is already a cache of this space", path)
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

func Detect(fsys files.FS, root string) ([]Found, []Folder) {
	counts := map[string]int{}
	var lockfiles = map[string]string{"pnpm-lock.yaml": "pnpm", "package-lock.json": "npm", "yarn.lock": "yarn"}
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
		switch d.Name() {
		case "go.mod":
			counts["go"]++
		case "package.json":
			counts["node"]++
		default:
			if k, ok := lockfiles[d.Name()]; ok {
				counts[k]++
			}
		}
		return nil
	})
	var out []Found
	if n := counts["go"]; n > 0 {
		from := "go.mod"
		if n > 1 {
			from = "go.mod in " + itoa(n) + " folders"
		}
		out = append(out, Found{"go-mod", from}, Found{"go-build", from})
	}
	if counts["node"] > 0 {
		switch {
		case counts["pnpm"] > 0:
			out = append(out, Found{"pnpm", "pnpm-lock.yaml"})
		case counts["yarn"] > 0:
			out = append(out, Found{"yarn", "yarn.lock"})
		default:
			out = append(out, Found{"npm", "package.json"})
		}
	}
	sort.SliceStable(folders, func(i, j int) bool { return folders[i].Path < folders[j].Path })
	return out, folders
}

func folderWhy(name string) string {
	switch name {
	case "node_modules":
		return "native modules built for macOS break on Linux, and the other way round"
	case ".venv":
		return "a virtualenv points at your Mac's Python"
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
		if len(m.Env) == 0 && known && c.Path == "" {
			m.Env = k.Env
		}
		if m.Target == "" {
			continue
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
		if c.Strategy == core.CacheGoMac {
			m.GoDownloads = goDownloads
		}
		out = append(out, m)
	}
	return out
}
