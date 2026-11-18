package findview

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

type FindOptions struct {
	MatchCase, Words, Regex bool
}

type Finder struct {
	re *regexp.Regexp
}

func CompileFind(query string, o FindOptions) (*Finder, error) {
	if query == "" {
		return nil, nil
	}
	pattern := query
	if !o.Regex {
		pattern = regexp.QuoteMeta(query)
	}
	if o.Words {
		pattern = `\b(?:` + pattern + `)\b`
	}
	if !o.MatchCase {
		pattern = "(?i)" + pattern
	}
	re, err := regexp.Compile(pattern)
	if err != nil {
		return nil, err
	}
	return &Finder{re: re}, nil
}

type RuneSpan struct{ Start, End int }

func (f *Finder) Line(s string) []RuneSpan {
	if f == nil {
		return nil
	}
	var out []RuneSpan
	for _, m := range f.re.FindAllStringIndex(s, -1) {
		if m[0] == m[1] {
			continue
		}
		start := utf8.RuneCountInString(s[:m[0]])
		out = append(out, RuneSpan{Start: start, End: start + utf8.RuneCountInString(s[m[0]:m[1]])})
	}
	return out
}

func (f *Finder) Text(s string) []FindMatch {
	if f == nil {
		return nil
	}
	var out []FindMatch
	for row, l := range strings.Split(s, "\n") {
		for _, sp := range f.Line(l) {
			out = append(out, FindMatch{Row: row, Col: sp.Start, Length: sp.End - sp.Start})
		}
	}
	return out
}
