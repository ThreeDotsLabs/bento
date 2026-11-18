package gitdiff

import (
	"unicode"
	"unicode/utf8"
)

type Span struct{ Start, End int }

const wordLimit = 250_000

const wordSimilarity = 0.4

const codeSimilarity = 0.6

type token struct {
	start, end int
	text       string
	blank      bool
}

func tokens(s string) []token {
	out := make([]token, 0, len(s)/3+1)
	kind := func(r rune) int {
		switch {
		case r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r):
			return 1
		case unicode.IsSpace(r):
			return 2
		}
		return 0
	}
	for i := 0; i < len(s); {
		r, n := utf8.DecodeRuneInString(s[i:])
		k := kind(r)
		j := i + n
		if k != 0 {
			for j < len(s) {
				r2, n2 := utf8.DecodeRuneInString(s[j:])
				if kind(r2) != k {
					break
				}
				j += n2
			}
		}
		out = append(out, token{start: i, end: j, text: s[i:j], blank: k == 2})
		i = j
	}
	return out
}

func WordDiff(a, b string) (old, neu []Span, ok bool) {
	return wordDiff(a, b, wordSimilarity)
}

func CodeWordDiff(a, b string) (old, neu []Span, ok bool) {
	old, neu, ok = wordDiff(a, b, codeSimilarity)
	if !ok {
		return nil, nil, false
	}
	return solidSpans(a, old), solidSpans(b, neu), true
}

func solidSpans(s string, spans []Span) []Span {
	var out []Span
	for _, sp := range spans {
		for sp.Start < sp.End && isBlank(s[sp.Start]) {
			sp.Start++
		}
		for sp.End > sp.Start && isBlank(s[sp.End-1]) {
			sp.End--
		}
		if sp.Start < sp.End {
			out = append(out, sp)
		}
	}
	return out
}

func isBlank(b byte) bool { return b == ' ' || b == '\t' }

func wordDiff(a, b string, alike float64) (old, neu []Span, ok bool) {
	ta, tb := tokens(a), tokens(b)
	if len(ta) == 0 || len(tb) == 0 || len(ta)*len(tb) > wordLimit {
		return nil, nil, false
	}
	w := len(tb) + 1
	table := make([]int32, (len(ta)+1)*w)
	lcs := func(i, j int) *int32 { return &table[i*w+j] }
	for i := len(ta) - 1; i >= 0; i-- {
		for j := len(tb) - 1; j >= 0; j-- {
			switch {
			case ta[i].text == tb[j].text:
				*lcs(i, j) = *lcs(i+1, j+1) + 1
			case *lcs(i+1, j) >= *lcs(i, j+1):
				*lcs(i, j) = *lcs(i+1, j)
			default:
				*lcs(i, j) = *lcs(i, j+1)
			}
		}
	}
	keepA := make([]bool, len(ta))
	keepB := make([]bool, len(tb))
	matched := 0
	for i, j := 0, 0; i < len(ta) && j < len(tb); {
		switch {
		case ta[i].text == tb[j].text:
			keepA[i], keepB[j] = true, true
			if !ta[i].blank {
				matched++
			}
			i++
			j++
		case *lcs(i+1, j) >= *lcs(i, j+1):
			i++
		default:
			j++
		}
	}
	solid := func(ts []token) int {
		n := 0
		for _, t := range ts {
			if !t.blank {
				n++
			}
		}
		return n
	}
	total := solid(ta) + solid(tb)
	if total > 0 && float64(2*matched)/float64(total) < alike {
		return nil, nil, false
	}
	return spans(ta, keepA), spans(tb, keepB), true
}

func spans(ts []token, keep []bool) []Span {
	var out []Span
	for i, t := range ts {
		if keep[i] {
			continue
		}
		if n := len(out); n > 0 && out[n-1].End == t.start {
			out[n-1].End = t.end
			continue
		}
		out = append(out, Span{Start: t.start, End: t.end})
	}
	return out
}
