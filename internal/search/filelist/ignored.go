package filelist

import (
	"path/filepath"
	"slices"
	"strings"
)

func (l *List) Ignored() []string { return l.snap.Load().ignored }

func (l *List) LoadIgnoredDir(dir string) {
	dir = strings.Trim(dir, "/")
	l.mu.Lock()
	defer l.mu.Unlock()
	old := l.snap.Load()
	if _, ok := slices.BinarySearch(old.ignored, dir+"/"); !ok || l.loaded[dir] {
		return
	}
	if l.loaded == nil {
		l.loaded = map[string]bool{}
	}
	l.loaded[dir] = true
	entries := l.readDir(dir)
	if len(entries) == 0 {
		return
	}
	ignored := append(slices.Clone(old.ignored), entries...)
	slices.Sort(ignored)
	l.snap.Store(&snapshot{paths: old.paths, untracked: old.untracked, ignored: slices.Compact(ignored), version: old.version + 1})
}

func (l *List) readDir(dir string) []string {
	entries, err := l.fsys.ReadDir(filepath.Join(l.root, filepath.FromSlash(dir)))
	if err != nil {
		return nil
	}
	out := make([]string, 0, len(entries))
	for _, e := range entries {
		p := dir + "/" + e.Name()
		if e.IsDir() {
			p += "/"
		}
		out = append(out, p)
	}
	return out
}

func foldIgnored(entries []string) []string {
	slices.Sort(entries)
	out := entries[:0]
	dir := ""
	for _, e := range entries {
		if dir != "" && strings.HasPrefix(e, dir) {
			continue
		}
		out = append(out, e)
		if strings.HasSuffix(e, "/") {
			dir = e
		}
	}
	return out
}

func (l *List) withLoaded(ignored []string) []string {
	if len(l.loaded) == 0 {
		return ignored
	}
	dirs := make([]string, 0, len(l.loaded))
	for d := range l.loaded {
		dirs = append(dirs, d)
	}
	slices.Sort(dirs)
	have := make(map[string]bool, len(ignored))
	for _, e := range ignored {
		have[e] = true
	}
	for _, d := range dirs {
		if !have[d+"/"] {
			delete(l.loaded, d)
			continue
		}
		for _, e := range l.readDir(d) {
			if !have[e] {
				have[e] = true
				ignored = append(ignored, e)
			}
		}
	}
	slices.Sort(ignored)
	return ignored
}

func (l *List) dropIgnored(ignored []string, gone []string) []string {
	if len(gone) == 0 || len(ignored) == 0 {
		return ignored
	}
	out := ignored
	for _, p := range gone {
		inside := p + "/"
		if !slices.ContainsFunc(out, func(e string) bool { return e == p || strings.HasPrefix(e, inside) }) {
			continue
		}
		out = slices.DeleteFunc(slices.Clone(out), func(e string) bool { return e == p || strings.HasPrefix(e, inside) })
		for d := range l.loaded {
			if d == p || strings.HasPrefix(d, inside) {
				delete(l.loaded, d)
			}
		}
	}
	return out
}
