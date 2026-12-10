package fuzzy

import (
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/junegunn/fzf/src/algo"
	"github.com/junegunn/fzf/src/util"
)

const minWordScore = 18

type Filter struct {
	words  [][]rune
	starts []string
	slab   *util.Slab
}

func NewFilter(query string) *Filter {
	initAlgo()
	f := &Filter{slab: newSlab()}
	for _, w := range strings.Fields(strings.ToLower(query)) {
		if start, ok := strings.CutPrefix(w, "^"); ok && start != "" {
			f.starts = append(f.starts, start)
			continue
		}
		f.words = append(f.words, []rune(w))
	}
	return f
}

func (f *Filter) Empty() bool { return len(f.words) == 0 && len(f.starts) == 0 }

func (f *Filter) Match(path string) ([]int, bool) {
	if f.Empty() {
		return nil, true
	}
	var out []int
	for _, start := range f.starts {
		if len(path) < len(start) || !strings.EqualFold(path[:len(start)], start) {
			return nil, false
		}
		for i := range utf8.RuneCountInString(path[:len(start)]) {
			out = append(out, i)
		}
	}
	chars := util.ToChars([]byte(path))
	for _, w := range f.words {
		r, pos := algo.FuzzyMatchV2(false, false, true, &chars, w, true, f.slab)
		if r.Start < 0 || r.Score < minWordScore*len(w) || pos == nil {
			return nil, false
		}
		out = append(out, *pos...)
	}
	slices.Sort(out)
	out = slices.Compact(out)
	if !isASCII(path) {
		byteAt := make([]int, 0, len(path))
		for i := range path {
			byteAt = append(byteAt, i)
		}
		for i, p := range out {
			out[i] = byteAt[p]
		}
	}
	return out, true
}
