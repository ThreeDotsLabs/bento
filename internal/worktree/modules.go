package worktree

import (
	"errors"
	"io/fs"
	"path/filepath"
	"slices"

	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/said"
)

const modulesDepth = 4

func Modules(fsys files.FS, path string, subs []string) (lines []string, has bool) {
	admin, ok := adminOf(fsys, path)
	if !ok {
		return nil, false
	}
	modules := filepath.Join(admin, "modules")
	reg, err := files.OpenFenced(fsys, admin)
	if err != nil {
		return []string{" M modules (a submodule's repository; couldn't be read: " + said.Of(err) + ")"}, true
	}
	defer reg.Close()
	fi, err := reg.Lstat("modules")
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil, false
	case err != nil:
		return []string{" M modules (a submodule's repository; couldn't be read: " + said.Of(err) + ")"}, true
	case !fi.IsDir():
		return nil, true
	}
	used := map[string]bool{}
	for _, s := range subs {
		if dir, ok := adminOf(fsys, filepath.Join(path, filepath.FromSlash(s))); ok {
			used[dir] = true
		}
	}
	for _, name := range repositoriesUnder(reg, "modules", "", modulesDepth) {
		dir := filepath.Join(modules, filepath.FromSlash(name))
		if used[filepath.Clean(dir)] {
			continue
		}
		lines = append(lines, " M "+name+" (a submodule no longer checked out)")
	}
	return lines, true
}

func repositoriesUnder(reg files.Root, dir, rel string, depth int) []string {
	entries, err := files.ReadDirIn(reg, filepath.Join(dir, filepath.FromSlash(rel)))
	if err != nil {
		return nil
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		names = append(names, e.Name())
	}
	if rel != "" && slices.Contains(names, "HEAD") && slices.Contains(names, "objects") {
		return []string{rel}
	}
	if depth == 0 {
		return nil
	}
	var out []string
	for _, e := range entries {
		if !e.IsDir() || e.Type()&fs.ModeSymlink != 0 {
			continue
		}
		out = append(out, repositoriesUnder(reg, dir, filepath.ToSlash(filepath.Join(rel, e.Name())), depth-1)...)
	}
	return out
}
