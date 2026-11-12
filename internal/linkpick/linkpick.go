package linkpick

import (
	"path"
	"sort"
	"strings"
	"unicode"
)

type Match struct {
	Path string
	Dir  bool
}

func (m Match) EndsWith(rel string) bool {
	rel = path.Clean(rel)
	return m.Path == rel || strings.HasSuffix(m.Path, "/"+rel)
}

type Index struct {
	files map[string][]string
	dirs  map[string][]string
}

func NewIndex(paths []string) *Index {
	ix := &Index{files: map[string][]string{}, dirs: map[string][]string{}}
	seen := map[string]bool{}
	for _, p := range paths {
		ix.files[path.Base(p)] = append(ix.files[path.Base(p)], p)
		for d := path.Dir(p); d != "." && d != "/" && !seen[d]; d = path.Dir(d) {
			seen[d] = true
			ix.dirs[path.Base(d)] = append(ix.dirs[path.Base(d)], d)
		}
	}
	for _, m := range []map[string][]string{ix.files, ix.dirs} {
		for _, v := range m {
			sort.Strings(v)
		}
	}
	return ix
}

func (ix *Index) Find(rel string) []Match {
	if rel == "" || strings.HasPrefix(rel, "/") || strings.HasPrefix(rel, ".") || strings.ContainsAny(rel, "~$") {
		return nil
	}
	onlyDirs := strings.HasSuffix(rel, "/")
	rel = path.Clean(rel)
	if !strings.Contains(rel, "/") && !onlyDirs {
		if !Name(rel) {
			return nil
		}
		return ix.ending(rel, true, false)
	}
	for {
		if out := ix.ending(rel, !onlyDirs, true); len(out) > 0 {
			return out
		}
		_, rest, ok := strings.Cut(rel, "/")
		if !ok || (!strings.Contains(rest, "/") && !onlyDirs && !Name(rest)) {
			return nil
		}
		rel = rest
	}
}

func (ix *Index) ending(rel string, files, dirs bool) []Match {
	var out []Match
	base := path.Base(rel)
	if files {
		for _, p := range ix.files[base] {
			if p == rel || strings.HasSuffix(p, "/"+rel) {
				out = append(out, Match{Path: p})
			}
		}
	}
	if dirs {
		for _, p := range ix.dirs[base] {
			if p == rel || strings.HasSuffix(p, "/"+rel) {
				out = append(out, Match{Path: p, Dir: true})
			}
		}
	}
	return out
}

func Name(word string) bool {
	if word == "" {
		return false
	}
	if i := strings.LastIndex(word, "."); i > 0 && i < len(word)-1 {
		return true
	}
	first := []rune(word)[0]
	return unicode.IsUpper(first) && !strings.Contains(word, ".")
}
