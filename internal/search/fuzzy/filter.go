package fuzzy

import (
	"slices"
	"strings"

	"github.com/junegunn/fzf/src/algo"
	"github.com/junegunn/fzf/src/util"
)

const minWordScore = 18

type Filter struct {
	words [][]rune
	slab  *util.Slab
}

func NewFilter(query string) *Filter {
	initAlgo()
	f := &Filter{slab: newSlab()}
	for _, w := range strings.Fields(strings.ToLower(query)) {
		f.words = append(f.words, []rune(w))
	}
	return f
}

func (f *Filter) Empty() bool { return len(f.words) == 0 }

func (f *Filter) Match(path string) ([]int, bool) {
	if len(f.words) == 0 {
		return nil, true
	}
	chars := util.ToChars([]byte(path))
	var out []int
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
