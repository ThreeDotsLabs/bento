package localcmd

import (
	"sort"
	"strings"
)

const (
	saidNot = iota
	saidTypo
	saidStart
	saidWord
	saidWhole
)

var nameNouns = map[string]bool{
	"the": true, "a": true, "that": true, "this": true, "my": true, "our": true,
	"worktree": true, "worktrees": true, "branch": true, "repo": true, "repository": true,
	"space": true, "project": true, "one": true, "thing": true, "checkout": true,
	"gałąź": true, "galaz": true, "gałęzi": true, "galezi": true, "branchu": true, "branch'u": true,
	"worktree'a": true, "worktreea": true, "repozytorium": true, "projekt": true, "projektu": true, "ten": true, "tym": true, "tego": true,
}

var leadWords = map[string]bool{
	"in": true, "on": true, "at": true, "from": true, "off": true, "of": true, "based": true,
	"w": true, "we": true, "na": true, "z": true, "ze": true, "od": true, "do": true,
}

func saidWords(typed string) []string {
	words := asTyped(typed)
	for len(words) > 1 && nameNouns[words[0]] {
		words = words[1:]
	}
	for len(words) > 1 && nameNouns[words[len(words)-1]] {
		words = words[:len(words)-1]
	}
	return words
}

func asTyped(typed string) []string {
	words := strings.Fields(norm(typed))
	for len(words) > 1 && leadWords[words[0]] {
		words = words[1:]
	}
	return words
}

func saidEither(words, full []string, name string, unfinished bool) (int, float64) {
	k, c := said(words, name, unfinished)
	if len(full) != len(words) {
		if k2, c2 := said(full, name, unfinished); k2 > k || k2 == k && c2 > c {
			return k2, c2
		}
	}
	return k, c
}

const (
	WordNot   = saidNot
	WordTypo  = saidTypo
	WordStart = saidStart
	WordSame  = saidWord
)

func WordLike(typed, word string, least int) int { return wordSaid(typed, word, least) }

func Slips(a, b string) int { return slips(a, b) }

func wordSaid(typed, word string, least int) int {
	if typed == word {
		return saidWord
	}
	if len([]rune(typed)) >= least && strings.HasPrefix(word, typed) {
		return saidStart
	}
	n, t := []rune(word), []rune(typed)
	switch d := slips(typed, word); {
	case len(n) >= 5 && len(t) >= 4 && (d == 1 || (len(n) >= 8 && d == 2)):
		return saidTypo
	case len(n) >= 3 && len(t) >= 3 && d == 1 && n[0] == t[0]:
		return saidTypo
	}
	return saidNot
}

func said(typed []string, name string, unfinished bool) (kind int, covered float64) {
	words := strings.Fields(norm(name))
	if len(typed) == 0 || len(words) == 0 {
		return saidNot, 0
	}
	if strings.Join(typed, "") == strings.Join(words, "") {
		return saidWhole, 1
	}
	if len(typed) > len(words) {
		return glued(typed, name)
	}
	used := make([]bool, len(words))
	kind = saidWhole
	for i, t := range typed {
		best, at := saidNot, -1
		for j, w := range words {
			if used[j] {
				continue
			}
			least := 3
			if unfinished && i == len(typed)-1 {
				least = 2
				if len(typed) > 1 {
					least = 1
				}
			}
			if k := wordSaid(t, w, least); k > best {
				best, at = k, j
			}
		}
		if best == saidNot {
			return glued(typed, name)
		}
		used[at] = true
		kind = min(kind, best)
	}
	if kind == saidWhole {
		kind = saidWord
	}
	return kind, float64(len(typed)) / float64(len(words))
}

func slips(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	prev2, prev := []int(nil), make([]int, len(rb)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(ra); i++ {
		cur := make([]int, len(rb)+1)
		cur[0] = i
		for j := 1; j <= len(rb); j++ {
			cost := 1
			if ra[i-1] == rb[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
			if i > 1 && j > 1 && ra[i-1] == rb[j-2] && ra[i-2] == rb[j-1] {
				cur[j] = min(cur[j], prev2[j-2]+1)
			}
		}
		prev2, prev = prev, cur
	}
	return prev[len(rb)]
}

func glued(typed []string, name string) (int, float64) {
	t, n := strings.Join(typed, ""), strings.Join(strings.Fields(norm(name)), "")
	if len([]rune(n)) < 6 {
		return saidNot, 0
	}
	if len(typed) > 1 && len([]rune(t)) >= 6 && strings.HasPrefix(n, t) {
		return saidStart, float64(len([]rune(t))) / float64(len([]rune(n)))
	}
	if d := slips(t, n); d <= 1 || (len([]rune(n)) >= 10 && d == 2) {
		return saidTypo, 1
	}
	return saidNot, 0
}

func PartOf(typed, name string) bool {
	kind, _ := said(saidWords(typed), name, true)
	return kind >= saidStart
}

type saidPlace struct {
	Place
	kind    int
	covered float64
	here    bool
}

func pick(all []saidPlace) (one Place, several []Place) {
	if len(all) == 0 {
		return Place{}, nil
	}
	sort.SliceStable(all, func(i, j int) bool {
		a, b := all[i], all[j]
		if a.kind != b.kind {
			return a.kind > b.kind
		}
		if a.covered != b.covered {
			return a.covered > b.covered
		}
		return a.here && !b.here
	})
	top := all[0]
	var same []saidPlace
	for _, p := range all {
		if p.kind == top.kind && (top.covered < 1 || p.covered == 1) {
			same = append(same, p)
		}
	}
	if len(same) == 1 || (top.covered == 1 && top.here && !same[1].here) {
		return top.Place, nil
	}
	sort.SliceStable(same, func(i, j int) bool { return same[i].here && !same[j].here })
	for _, p := range same {
		several = append(several, p.Place)
	}
	return Place{}, several
}

func worktreesSaid(w World, typed, space string, unfinished bool) (one Place, several []Place, whole bool) {
	return worktreesNamed(w, typed, space, unfinished, saidTypo)
}

func worktreesNamed(w World, typed, space string, unfinished bool, least int) (one Place, several []Place, whole bool) {
	words, full := saidWords(typed), asTyped(typed)
	var all []saidPlace
	for _, sp := range w.Spaces {
		if space != "" && sp.Name != space {
			continue
		}
		for _, wt := range sp.Worktrees {
			if k, c := saidEither(words, full, wt, unfinished); k >= least {
				all = append(all, saidPlace{Place{sp.Name, wt}, k, c, sp.Name == w.Current.Space})
			}
		}
	}
	one, several = pick(all)
	return one, several, len(all) > 0 && all[0].covered == 1 && all[0].kind >= saidWord
}

func worktreeAmong(w World, typed, space string) (Place, []Place) {
	words := saidWords(typed)
	var all []saidPlace
	most := 0
	for _, sp := range w.Spaces {
		if space != "" && sp.Name != space {
			continue
		}
		for _, wt := range sp.Worktrees {
			n := wholeAmong(words, wt)
			if n == 0 || n < most {
				continue
			}
			if n > most {
				most, all = n, nil
			}
			all = append(all, saidPlace{Place{sp.Name, wt}, saidWord, 1, sp.Name == w.Current.Space})
		}
	}
	return pick(all)
}

func wholeAmong(typed []string, name string) int {
	words := strings.Fields(norm(name))
	if len(words) < 2 || len(words) >= len(typed) {
		return 0
	}
	for at := 0; at+len(words) <= len(typed); at++ {
		same := true
		for i, w := range words {
			same = same && typed[at+i] == w
		}
		if same {
			return len(words)
		}
	}
	return 0
}

func spacesSaid(w World, typed string, unfinished bool) (one string, several []string, whole bool) {
	words, full := saidWords(typed), asTyped(typed)
	var all []saidPlace
	for _, sp := range w.Spaces {
		if k, c := saidEither(words, full, sp.Name, unfinished); k != saidNot {
			all = append(all, saidPlace{Place{Space: sp.Name}, k, c, sp.Name == w.Current.Space})
		}
	}
	p, many := pick(all)
	for _, m := range many {
		several = append(several, m.Space)
	}
	return p.Space, several, len(all) > 0 && all[0].covered == 1 && all[0].kind >= saidWord
}

func inSaidSpace(w World, sentence string, several []Place) []Place {
	words := strings.Fields(norm(sentence))
	var kept []Place
	for _, p := range several {
		name := strings.Fields(norm(p.Space))
		said := wholeAmong(words, p.Space) > 0
		if len(name) == 1 {
			for _, word := range words {
				said = said || word == name[0]
			}
		}
		if said {
			kept = append(kept, p)
		}
	}
	return kept
}
