package fuzzy

import (
	"runtime"
	"slices"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/junegunn/fzf/src/algo"
	"github.com/junegunn/fzf/src/util"

	"github.com/ThreeDotsLabs/bento/internal/crash"
)

const DefaultLimit = 50

const ParallelAbove = 30_000

const (
	scoreScale    = 100
	lengthPenalty = 1
)

type Options struct {
	Limit    int
	Parallel bool
}

type Result struct {
	Index     int
	Score     int
	Positions []int
}

var cpus = runtime.NumCPU

var initOnce sync.Once

func initAlgo() { initOnce.Do(func() { algo.Init("path") }) }

func Match(query string, paths []string, opts Options) []Result {
	initAlgo()
	pattern := []rune(strings.ToLower(strings.Join(strings.Fields(query), "")))
	if len(pattern) == 0 || len(paths) == 0 {
		return nil
	}
	limit := opts.Limit
	if limit <= 0 {
		limit = DefaultLimit
	}
	nameBonus := !slices.Contains(pattern, '/')

	var hits []hit
	workers := 1
	if opts.Parallel || len(paths) > ParallelAbove {
		workers = cpus()
	}
	if workers <= 1 {
		hits = scan(paths, 0, len(paths), pattern, nameBonus, newSlab())
	} else {
		hits = scanParallel(paths, pattern, nameBonus, workers)
	}

	slices.SortFunc(hits, func(a, b hit) int { return compare(paths, a, b) })
	if len(hits) > limit {
		hits = hits[:limit]
	}
	slab := newSlab()
	out := make([]Result, len(hits))
	for i, h := range hits {
		out[i] = Result{Index: h.index, Score: h.score, Positions: positions(paths[h.index], pattern, slab)}
	}
	return out
}

type hit struct {
	index int
	score int
}

func compare(paths []string, a, b hit) int {
	if a.score != b.score {
		return b.score - a.score
	}
	pa, pb := paths[a.index], paths[b.index]
	if len(pa) != len(pb) {
		return len(pa) - len(pb)
	}
	return strings.Compare(pa, pb)
}

func newSlab() *util.Slab { return util.MakeSlab(100*1024, 2048) }

func scan(paths []string, lo, hi int, pattern []rune, nameBonus bool, slab *util.Slab) []hit {
	var hits []hit
	for i := lo; i < hi; i++ {
		if s, ok := score(paths[i], pattern, nameBonus, slab); ok {
			hits = append(hits, hit{i, s})
		}
	}
	return hits
}

func scanParallel(paths []string, pattern []rune, nameBonus bool, workers int) []hit {
	chunk := (len(paths) + workers - 1) / workers
	parts := make([][]hit, workers)
	var wg sync.WaitGroup
	for w := range workers {
		lo, hi := w*chunk, min((w+1)*chunk, len(paths))
		if lo >= hi {
			break
		}
		wg.Add(1)
		crash.Go("matching file names", func() {
			defer wg.Done()
			parts[w] = scan(paths, lo, hi, pattern, nameBonus, newSlab())
		})
	}
	wg.Wait()
	return slices.Concat(parts...)
}

func score(path string, pattern []rune, nameBonus bool, slab *util.Slab) (int, bool) {
	chars := util.ToChars([]byte(path))
	r, _ := algo.FuzzyMatchV2(false, false, true, &chars, pattern, false, slab)
	if r.Start < 0 {
		return 0, false
	}
	total := r.Score
	if nameBonus {
		name := path[strings.LastIndexByte(path, '/')+1:]
		if len(name) < len(path) {
			nc := util.ToChars([]byte(name))
			if nr, _ := algo.FuzzyMatchV2(false, false, true, &nc, pattern, false, slab); nr.Start >= 0 {
				total += nr.Score
			}
		} else {
			total += r.Score
		}
	}
	return total*scoreScale - lengthPenalty*len(path), true
}

func positions(path string, pattern []rune, slab *util.Slab) []int {
	chars := util.ToChars([]byte(path))
	_, pos := algo.FuzzyMatchV2(false, false, true, &chars, pattern, true, slab)
	if pos == nil {
		return nil
	}
	out := slices.Clone(*pos)
	slices.Sort(out)
	if !isASCII(path) {
		byteAt := make([]int, 0, len(path))
		for i := range path {
			byteAt = append(byteAt, i)
		}
		for i, p := range out {
			out[i] = byteAt[p]
		}
	}
	return out
}

func isASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= utf8.RuneSelf {
			return false
		}
	}
	return true
}
