package filelist

import (
	"io/fs"
	"path"
	"path/filepath"
	"slices"
	"strings"
)

const maxEmptyDirs = 256

func (l *List) emptyDirs(dirs []string, untracked map[string]bool, ignored []string) []string {
	var candidates []string
	for _, d := range dirs {
		if strings.HasSuffix(d, "/") {
			candidates = append(candidates, strings.TrimSuffix(d, "/"))
		}
	}
	if len(candidates) == 0 {
		return nil
	}
	holding := map[string]bool{}
	for p := range untracked {
		for d := path.Dir(strings.TrimSuffix(p, "/")); d != "."; d = path.Dir(d) {
			holding[d] = true
		}
		if strings.HasSuffix(p, "/") {
			holding[strings.TrimSuffix(p, "/")] = true
		}
	}
	skip := map[string]bool{}
	for _, p := range ignored {
		if strings.HasSuffix(p, "/") {
			skip[strings.TrimSuffix(p, "/")] = true
		}
	}
	var empty []string
	for _, d := range candidates {
		if holding[d] {
			continue
		}
		_ = l.fsys.WalkDir(filepath.Join(l.root, filepath.FromSlash(d)), func(p string, e fs.DirEntry, err error) error {
			if err != nil || !e.IsDir() {
				return nil
			}
			rel, _ := filepath.Rel(l.root, p)
			rel = filepath.ToSlash(rel)
			if skip[rel] || e.Name() == ".git" {
				return filepath.SkipDir
			}
			if len(empty) == maxEmptyDirs {
				return filepath.SkipAll
			}
			empty = append(empty, rel)
			return nil
		})
	}
	slices.Sort(empty)
	return empty
}

func notHolding(dirs, paths []string) []string {
	holding := map[string]bool{}
	for _, p := range paths {
		for d := path.Dir(p); d != "."; d = path.Dir(d) {
			holding[d] = true
		}
	}
	var empty []string
	for _, d := range dirs {
		if !holding[d] {
			empty = append(empty, d)
		}
	}
	slices.Sort(empty)
	return empty
}

func keepEmpty(old, gone, added []string) []string {
	if len(old) == 0 || len(gone)+len(added) == 0 {
		return old
	}
	under := func(p, dir string) bool { return p == dir || strings.HasPrefix(p, dir+"/") }
	drop := func(d string) bool {
		for _, g := range gone {
			if under(d, g) {
				return true
			}
		}
		for _, a := range added {
			if strings.HasPrefix(a, d+"/") {
				return true
			}
		}
		return false
	}
	if !slices.ContainsFunc(old, drop) {
		return old
	}
	return slices.DeleteFunc(slices.Clone(old), drop)
}
