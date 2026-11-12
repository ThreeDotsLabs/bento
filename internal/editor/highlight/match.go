package highlight

import (
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"

	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/lexers"
)

func match(base string) chroma.Lexer {
	idx := matchIndex()
	if l := idx.primary.match(base); l != nil {
		return l
	}
	return idx.alias.match(base)
}

var ignoredSuffixes = [...]string{
	"~", ".bak", ".old", ".orig",
	".dpkg-dist", ".dpkg-old", ".ucf-dist", ".ucf-new", ".ucf-old",
	".rpmnew", ".rpmorig", ".rpmsave",
	".in",
}

type patternRef struct {
	lexer, glob int
}

type patternSet struct {
	lexers  []chroma.Lexer
	globs   [][]string
	byEnd   map[string][]patternRef
	byName  map[string][]patternRef
	complex []patternRef
}

type patternIndex struct{ primary, alias patternSet }

var (
	indexOnce sync.Once
	index     patternIndex
)

func matchIndex() *patternIndex {
	indexOnce.Do(func() {
		ls := lexers.GlobalLexerRegistry.Lexers
		index.primary = newPatternSet(ls, func(c *chroma.Config) []string { return c.Filenames })
		index.alias = newPatternSet(ls, func(c *chroma.Config) []string { return c.AliasFilenames })
	})
	return &index
}

func simpleEnding(glob string) (string, bool) {
	rest, ok := strings.CutPrefix(glob, "*")
	if !ok || rest == "" || strings.ContainsAny(rest, `*?[\`) {
		return "", false
	}
	return rest, true
}

func endKey(s string) string {
	if i := strings.LastIndexByte(s, '.'); i >= 0 {
		return s[i:]
	}
	return ""
}

func newPatternSet(ls []chroma.Lexer, globsOf func(*chroma.Config) []string) patternSet {
	ps := patternSet{lexers: ls, byEnd: map[string][]patternRef{}, byName: map[string][]patternRef{}}
	file := func(m map[string][]patternRef, k string, ref patternRef) {
		if !slices.Contains(m[k], ref) {
			m[k] = append(m[k], ref)
		}
	}
	for li, l := range ls {
		globs := globsOf(l.Config())
		ps.globs = append(ps.globs, globs)
		for gi, g := range globs {
			ref := patternRef{li, gi}
			if !strings.ContainsAny(g, `*?[\`) {
				file(ps.byName, g, ref)
				for _, suf := range ignoredSuffixes {
					file(ps.byName, g+suf, ref)
				}
				continue
			}
			end, simple := simpleEnding(g)
			if !simple || endKey(end) == "" {
				ps.complex = append(ps.complex, ref)
				continue
			}
			file(ps.byEnd, endKey(end), ref)
			for _, suf := range ignoredSuffixes {
				file(ps.byEnd, endKey(end+suf), ref)
			}
		}
	}
	return ps
}

func (ps *patternSet) match(name string) chroma.Lexer {
	byEnd, byName := ps.byEnd[endKey(name)], ps.byName[name]
	refs := make([]patternRef, 0, len(byEnd)+len(byName)+len(ps.complex))
	refs = append(append(append(refs, byEnd...), byName...), ps.complex...)
	if len(refs) == 0 {
		return nil
	}
	slices.SortFunc(refs, func(a, b patternRef) int {
		if a.lexer != b.lexer {
			return a.lexer - b.lexer
		}
		return a.glob - b.glob
	})
	matched := chroma.PrioritisedLexers{}
	for _, r := range refs {
		glob := ps.globs[r.lexer][r.glob]
		if ok, _ := filepath.Match(glob, name); ok {
			matched = append(matched, ps.lexers[r.lexer])
			continue
		}
		for _, suf := range ignoredSuffixes {
			if ok, _ := filepath.Match(glob+suf, name); ok {
				matched = append(matched, ps.lexers[r.lexer])
				break
			}
		}
	}
	if len(matched) == 0 {
		return nil
	}
	sort.Sort(matched)
	return matched[0]
}
