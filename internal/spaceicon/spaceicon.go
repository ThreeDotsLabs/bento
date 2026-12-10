package spaceicon

import (
	_ "embed"
	"math"
	"slices"
	"sort"
	"strings"
	"sync"
	"unicode"

	"github.com/ThreeDotsLabs/bento/internal/phosphor"
)

const (
	Auto    = "auto"
	Letters = "letters"
)

//go:embed words.txt
var wordsFile string

const Suggestions = 10

const minSuggestion = 4

type index struct {
	words map[string][]string
	vocab map[string]bool
	icons []entry
}

type entry struct {
	phosphor.Icon
	parts    []string
	tagWords [][]string
}

var idx = sync.OnceValue(func() *index {
	x := &index{words: map[string][]string{}, vocab: map[string]bool{}}
	for _, line := range strings.Split(wordsFile, "\n") {
		f := strings.Fields(line)
		if len(f) < 2 || strings.HasPrefix(f[0], "#") {
			continue
		}
		x.words[f[0]] = f[1:]
		x.vocab[f[0]] = true
	}
	for _, ic := range phosphor.All() {
		e := entry{Icon: ic, parts: ic.Parts()}
		for _, p := range e.parts {
			if len(p) >= 3 {
				x.vocab[p] = true
			}
		}
		for _, t := range ic.Tags {
			ws := strings.Fields(t)
			e.tagWords = append(e.tagWords, ws)
			for _, w := range ws {
				if len(w) >= 3 {
					x.vocab[w] = true
				}
			}
		}
		x.icons = append(x.icons, e)
	}
	return x
})

func Words(word string) []string { return idx().words[word] }

func WordList() map[string][]string { return idx().words }

func words(name string) []string {
	return strings.FieldsFunc(strings.ToLower(name), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
}

type token struct {
	text   string
	weight float64
	from   string
	whole  bool
}

func split(w string) []string {
	x := idx()
	if len(w) < 7 || x.vocab[w] {
		return []string{w}
	}
	best := make([][]string, len(w)+1)
	best[0] = []string{}
	for i := 0; i < len(w); i++ {
		if best[i] == nil {
			continue
		}
		for j := i + 3; j <= len(w); j++ {
			s := w[i:j]
			if x.vocab[s] && (best[j] == nil || len(best[j]) > len(best[i])+1) {
				best[j] = append(slices.Clone(best[i]), s)
			}
		}
	}
	if best[len(w)] == nil {
		return []string{w}
	}
	return best[len(w)]
}

func nameTokens(name string, all []string) []token {
	ws := words(name)
	if len(ws) == 0 {
		return nil
	}
	allWords := make([][]string, len(all))
	for i, n := range all {
		allWords[i] = words(n)
	}
	count := func(w string) int {
		c := 0
		for _, aw := range allWords {
			if slices.Contains(aw, w) {
				c++
			}
		}
		return max(1, c)
	}
	least := math.MaxInt
	for _, w := range ws {
		least = min(least, count(w))
	}
	var out []token
	for _, w := range ws {
		n := count(w)
		ps := split(w)
		for _, p := range ps {
			out = append(out, token{text: p, weight: float64(least) / float64(n), from: w, whole: len(ps) == 1 && n == least})
		}
	}
	return out
}

func stems(t string) []string {
	var out []string
	add := func(s string) {
		if s != t && !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	for _, suf := range []string{"ations", "ation", "ings", "ing", "ers", "er", "ments", "ment", "ions", "ion", "ies", "es", "s", "ed", "ly"} {
		if !strings.HasSuffix(t, suf) || len(t)-len(suf) < 3 {
			continue
		}
		b := t[:len(t)-len(suf)]
		add(b)
		add(b + "e")
		if suf == "ies" {
			add(b + "y")
		}
		if n := len(b); b[n-1] == b[n-2] {
			add(b[:n-1])
		}
	}
	return out
}

func subseq(q, s string) bool {
	i := 0
	for j := 0; j < len(s) && i < len(q); j++ {
		if s[j] == q[i] {
			i++
		}
	}
	return i == len(q)
}

func oneTypo(a, b string) bool {
	if a == b || abs(len(a)-len(b)) > 1 {
		return false
	}
	i, j, e := 0, 0, 0
	for i < len(a) && j < len(b) {
		if a[i] == b[j] {
			i++
			j++
			continue
		}
		e++
		if e > 1 {
			return false
		}
		switch {
		case i+1 < len(a) && j+1 < len(b) && a[i] == b[j+1] && a[i+1] == b[j]:
			i += 2
			j += 2
		case len(a) > len(b):
			i++
		case len(b) > len(a):
			j++
		default:
			i++
			j++
		}
	}
	return e+(len(a)-i)+(len(b)-j) <= 1
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

func (x *index) score(e *entry, t string, typos bool) float64 {
	s := 0.0
	switch {
	case e.Name == t:
		s += 14
	case slices.Contains(e.parts, t):
		s += 10
	case (typos || len(t) >= 3) && slices.ContainsFunc(e.parts, func(p string) bool { return strings.HasPrefix(p, t) }):
		s += 5
	}
	switch {
	case slices.Contains(e.Tags, t):
		s += 6
	case slices.ContainsFunc(e.tagWords, func(ws []string) bool { return slices.Contains(ws, t) }):
		s += 4
	case len(t) >= 4 && slices.ContainsFunc(e.Tags, func(tag string) bool { return strings.HasPrefix(tag, t) }):
		s += 2
	}
	if s == 0 && len(t) >= 5 {
		for _, st := range stems(t) {
			if slices.Contains(e.parts, st) || slices.ContainsFunc(e.tagWords, func(ws []string) bool { return slices.Contains(ws, st) }) {
				s += 4
				break
			}
		}
	}
	if s == 0 && len(t) >= 4 && subseq(t, strings.ReplaceAll(e.Name, "-", "")) {
		s++
	}
	if s == 0 && typos && len(t) >= 4 && slices.ContainsFunc(e.parts, func(p string) bool { return oneTypo(t, p) }) {
		s += 3
	}
	listed := x.words[t]
	if k := slices.Index(listed, e.Name); k >= 0 {
		s += float64(12 - k)
	}
	if s > 0 && strings.HasSuffix(e.Name, "-logo") && !slices.Contains(e.parts, t) && !slices.Contains(listed, e.Name) {
		return 0
	}
	return s
}

func (x *index) sure(e *entry, t string) bool {
	return e.Name == t || e.Name == t+"-logo" || slices.Contains(x.words[t], e.Name)
}

type ranked struct {
	e        *entry
	score    float64
	from     []string
	sure     bool
	sureWord string
}

func (x *index) rank(tokens []token, typos bool) []ranked {
	var out []ranked
	for i := range x.icons {
		e := &x.icons[i]
		r := ranked{e: e}
		for _, t := range tokens {
			v := x.score(e, t.text, typos)
			if v == 0 {
				continue
			}
			r.score += v * t.weight
			if !slices.Contains(r.from, t.from) {
				r.from = append(r.from, t.from)
			}
			if t.whole && x.sure(e, t.text) && !r.sure {
				r.sure, r.sureWord = true, t.from
			}
		}
		if r.score > 0 {
			r.score -= 0.3 * float64(len(e.parts)-1)
			out = append(out, r)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.score != b.score {
			return a.score > b.score
		}
		if len(a.e.Name) != len(b.e.Name) {
			return len(a.e.Name) < len(b.e.Name)
		}
		return a.e.Name < b.e.Name
	})
	return out
}

func Guess(name string, all []string) string {
	icon, _ := GuessFrom(name, all)
	return icon
}

func GuessFrom(name string, all []string) (icon, word string) {
	x := idx()
	r := x.rank(nameTokens(name, all), false)
	if len(r) == 0 || !r[0].sure {
		return "", ""
	}
	return r[0].e.Name, r[0].sureWord
}

func Suggest(name string, all []string) (icons, from []string) {
	x := idx()
	for _, r := range x.rank(nameTokens(name, all), false) {
		if r.score < minSuggestion || len(icons) == Suggestions {
			break
		}
		icons = append(icons, r.e.Name)
		for _, f := range r.from {
			if !slices.Contains(from, f) {
				from = append(from, f)
			}
		}
	}
	return icons, from
}

func Search(query string) []string {
	x := idx()
	ws := words(query)
	if len(ws) == 0 {
		return nil
	}
	tokens := make([]token, len(ws))
	for i, w := range ws {
		tokens[i] = token{text: w, weight: 1, from: w}
	}
	var out []string
	for _, r := range x.rank(tokens, true) {
		out = append(out, r.e.Name)
	}
	if len(out) == 0 {
		if q := strings.Join(ws, ""); len(q) >= 3 {
			for _, e := range x.icons {
				if subseq(q, strings.ReplaceAll(e.Name, "-", "")) {
					out = append(out, e.Name)
				}
			}
		}
	}
	return out
}

func Closest(name string) string {
	if r := Search(name); len(r) > 0 {
		return r[0]
	}
	return ""
}
