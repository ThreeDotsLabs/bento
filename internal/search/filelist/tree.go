package filelist

import (
	"slices"
	"strings"
	"sync"
)

type Entry struct {
	Name string
	Path string
	Dir  bool
}

type Tree struct {
	list *List

	mu      sync.Mutex
	version uint64
	cache   map[string][]Entry
}

func (t *Tree) Children(dir string) []Entry {
	snap := t.list.snap.Load()
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.cache == nil || t.version != snap.version {
		t.cache = map[string][]Entry{}
		t.version = snap.version
	}
	if e, ok := t.cache[dir]; ok {
		return e
	}
	e := children(snap.paths, strings.Trim(dir, "/"))
	t.cache[dir] = e
	return e
}

func children(paths []string, dir string) []Entry {
	prefix := ""
	if dir != "" {
		prefix = dir + "/"
	}
	var out []Entry
	i, _ := slices.BinarySearch(paths, prefix)
	for i < len(paths) && strings.HasPrefix(paths[i], prefix) {
		rest := paths[i][len(prefix):]
		slash := strings.IndexByte(rest, '/')
		if slash < 0 {
			out = append(out, Entry{Name: rest, Path: paths[i]})
			i++
			continue
		}
		name := rest[:slash]
		sub := prefix + name
		out = append(out, Entry{Name: name, Path: sub, Dir: true})
		next := sub + "0"
		i, _ = slices.BinarySearch(paths, next)
	}
	slices.SortFunc(out, func(a, b Entry) int {
		if a.Dir != b.Dir {
			if a.Dir {
				return -1
			}
			return 1
		}
		if c := strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)); c != 0 {
			return c
		}
		return strings.Compare(a.Name, b.Name)
	})
	return out
}
