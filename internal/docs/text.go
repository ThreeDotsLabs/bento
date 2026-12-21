package docs

import (
	"html"
	"regexp"
	"strings"
	"unicode"
)

type token struct {
	term   string
	weight float64
	word   string
}

func isWordRune(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }

func isJoiner(r rune) bool { return r == '.' || r == '_' || r == '-' || r == '/' || r == ':' }

var (
	mdLink    = regexp.MustCompile(`\]\([^)]*\)`)
	anchorTag = regexp.MustCompile(` \{#[^}]+\}`)
	quotes    = strings.NewReplacer("\u2019", "'", "\u2018", "'", "\u201c", `"`, "\u201d", `"`, "\u200b", "")
)

func clean(s string) string {
	s = quotes.Replace(unescape(s))
	s = mdLink.ReplaceAllString(s, "]")
	return anchorTag.ReplaceAllString(s, "")
}

func tokens(text string) []token {
	var out []token
	for _, raw := range words(clean(text)) {
		parts := strings.FieldsFunc(raw, isJoiner)
		if len(parts) > 1 {
			out = append(out, token{term: raw, weight: 1})
			for _, p := range parts {
				if t := term(p); t != "" {
					out = append(out, token{term: t, weight: 0.5})
				}
			}
			continue
		}
		if t := term(raw); t != "" {
			out = append(out, token{term: t, weight: 1, word: raw})
		}
	}
	return out
}

func words(text string) []string {
	rs := []rune(strings.ToLower(text))
	var out []string
	var cur []rune
	emit := func() {
		w := strings.TrimSuffix(string(cur), "'s")
		w = strings.ReplaceAll(w, "'", "")
		if w != "" {
			out = append(out, w)
		}
		cur = cur[:0]
	}
	for i, r := range rs {
		switch {
		case isWordRune(r):
			cur = append(cur, r)
		case (isJoiner(r) || r == '\'') && len(cur) > 0 && i+1 < len(rs) && isWordRune(rs[i+1]):
			cur = append(cur, r)
		default:
			emit()
		}
	}
	emit()
	return out
}

func term(w string) string {
	if stop[w] {
		return ""
	}
	return stem(w)
}

var stop = func() map[string]bool {
	m := map[string]bool{}
	for _, w := range strings.Fields(`a an the and or but if then so than as of to in on at by for from with into
		onto over under about is are was were be been being am do does did doing done has have had having
		i me my mine you your yours we our us it its this that these those there here
		can could should would will shall may might must
		what which who whom whose when where
		also just very too more most some any each every all other such own same only`) {
		m[w] = true
	}
	return m
}()

func stem(w string) string {
	if len([]rune(w)) <= 3 || !isLetters(w) {
		return w
	}
	switch {
	case strings.HasSuffix(w, "ies") && len(w) > 4:
		w = w[:len(w)-3] + "y"
	case strings.HasSuffix(w, "sses"):
		w = w[:len(w)-2]
	case strings.HasSuffix(w, "xes"), strings.HasSuffix(w, "ches"), strings.HasSuffix(w, "shes"), strings.HasSuffix(w, "zes"):
		w = w[:len(w)-2]
	case strings.HasSuffix(w, "s") && !strings.HasSuffix(w, "ss") && !strings.HasSuffix(w, "us") && !strings.HasSuffix(w, "is"):
		w = w[:len(w)-1]
	}
	for _, suffix := range []string{"ing", "ed"} {
		if base, ok := strings.CutSuffix(w, suffix); ok && len(base) >= 3 && hasVowel(base) {
			w = undouble(base)
			break
		}
	}
	if strings.HasSuffix(w, "e") && len(w) > 4 {
		w = w[:len(w)-1]
	}
	return w
}

func isLetters(w string) bool {
	for _, r := range w {
		if r < 'a' || r > 'z' {
			return false
		}
	}
	return true
}

func hasVowel(w string) bool { return strings.ContainsAny(w, "aeiouy") }

func undouble(w string) string {
	n := len(w)
	if n >= 2 && w[n-1] == w[n-2] && !strings.ContainsRune("lsz", rune(w[n-1])) {
		return w[:n-1]
	}
	return w
}

func distance(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	prev2 := make([]int, len(rb)+1)
	prev := make([]int, len(rb)+1)
	cur := make([]int, len(rb)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(ra); i++ {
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
		prev2, prev, cur = prev, cur, prev2
	}
	return prev[len(rb)]
}

func flat(s string) string {
	s = strings.ToLower(clean(s))
	s = strings.NewReplacer("`", "", "**", "", "*", "", "|", " ", "\\", "").Replace(s)
	return strings.Join(strings.Fields(s), " ")
}

var charRef = regexp.MustCompile(`&#[xX]?[0-9a-fA-F]+;`)

func unescape(s string) string {
	return charRef.ReplaceAllStringFunc(s, html.UnescapeString)
}
