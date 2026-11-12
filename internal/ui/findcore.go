package ui

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

type findOptions struct {
	matchCase, words, regex bool
}

type finder struct {
	re *regexp.Regexp
}

func compileFind(query string, o findOptions) (*finder, error) {
	if query == "" {
		return nil, nil
	}
	pattern := query
	if !o.regex {
		pattern = regexp.QuoteMeta(query)
	}
	if o.words {
		pattern = `\b(?:` + pattern + `)\b`
	}
	if !o.matchCase {
		pattern = "(?i)" + pattern
	}
	re, err := regexp.Compile(pattern)
	if err != nil {
		return nil, err
	}
	return &finder{re: re}, nil
}

type runeSpan struct{ start, end int }

func (f *finder) line(s string) []runeSpan {
	if f == nil {
		return nil
	}
	var out []runeSpan
	for _, m := range f.re.FindAllStringIndex(s, -1) {
		if m[0] == m[1] {
			continue
		}
		start := utf8.RuneCountInString(s[:m[0]])
		out = append(out, runeSpan{start: start, end: start + utf8.RuneCountInString(s[m[0]:m[1]])})
	}
	return out
}

func (f *finder) text(s string) []findMatch {
	if f == nil {
		return nil
	}
	var out []findMatch
	for row, l := range strings.Split(s, "\n") {
		for _, sp := range f.line(l) {
			out = append(out, findMatch{row: row, col: sp.start, length: sp.end - sp.start})
		}
	}
	return out
}
