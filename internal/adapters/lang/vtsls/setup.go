package vtsls

import (
	"encoding/json"
	"path/filepath"

	"github.com/ThreeDotsLabs/bento/internal/adapters/lang/langkit"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/lang/server"
)

var lockfiles = []struct{ file, command string }{
	{"package-lock.json", "npm install"},
	{"npm-shrinkwrap.json", "npm install"},
	{"pnpm-lock.yaml", "pnpm install"},
	{"yarn.lock", "yarn install"},
	{"bun.lock", "bun install"},
	{"bun.lockb", "bun install"},
}

func (Adapter) Setup(fsys files.FS, root, file string) *server.Setup {
	dirs := langkit.Upward(root, file)
	pkg := ""
	for _, d := range dirs {
		if needsPackages(fsys, filepath.Join(d, "package.json")) {
			pkg = d
			break
		}
	}
	if pkg == "" {
		return nil
	}
	if d, _ := langkit.FirstWith(fsys, dirs, "node_modules", ".pnp.cjs", ".pnp.loader.mjs"); d != "" {
		return nil
	}
	out := &server.Setup{Dir: pkg, Missing: "The packages in package.json aren't installed here (no node_modules), so vtsls can't see their types", Name: "npm install", Command: "npm install"}
	for _, d := range langkit.Upward(root, filepath.Join(pkg, "package.json")) {
		for _, l := range lockfiles {
			if _, err := fsys.Stat(filepath.Join(d, l.file)); err == nil {
				out.Dir, out.Name, out.Command = d, l.command, l.command
				return out
			}
		}
	}
	return out
}

func needsPackages(fsys files.FS, path string) bool {
	b, err := fsys.ReadFile(path)
	if err != nil {
		return false
	}
	var p struct {
		Dependencies    map[string]any `json:"dependencies"`
		DevDependencies map[string]any `json:"devDependencies"`
	}
	return json.Unmarshal(b, &p) == nil && len(p.Dependencies)+len(p.DevDependencies) > 0
}
