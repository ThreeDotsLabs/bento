package grep

import (
	"bytes"
	"fmt"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

type matcher struct {
	q      Query
	needle []byte
	re     *regexp.Regexp
	fold   *regexp.Regexp
}

func compile(q Query) (*matcher, error) {
	m := &matcher{q: q}
	if q.Regex {
		expr := q.Text
		if !q.CaseSensitive {
			expr = "(?i)" + expr
		}
		re, err := regexp.Compile(expr)
		if err != nil {
			return nil, fmt.Errorf("the regular expression: %w", err)
		}
		m.re = re
		return m, nil
	}
	if q.CaseSensitive {
		m.needle = []byte(q.Text)
	} else {
		m.needle = []byte(strings.ToLower(q.Text))
		m.fold = regexp.MustCompile("(?i)" + regexp.QuoteMeta(q.Text))
	}
	return m, nil
}

type file struct {
	data    []byte
	hay     []byte
	useFold bool
}

func (m *matcher) prepare(data []byte, buf *[]byte) file {
	f := file{data: data, hay: data}
	if m.re != nil || m.q.CaseSensitive {
		return f
	}
	if isASCII(data) {
		if cap(*buf) < len(data) {
			*buf = make([]byte, len(data))
		}
		low := (*buf)[:len(data)]
		for i, c := range data {
			if 'A' <= c && c <= 'Z' {
				c += 'a' - 'A'
			}
			low[i] = c
		}
		f.hay = low
		return f
	}
	low := bytes.ToLower(data)
	if len(low) != len(data) {
		f.useFold = true
		return f
	}
	f.hay = low
	return f
}

func (m *matcher) next(f file, from int) (int, int) {
	for from <= len(f.data) {
		var s, e int
		switch {
		case m.re != nil || f.useFold:
			re := m.re
			if re == nil {
				re = m.fold
			}
			loc := re.FindIndex(f.data[from:])
			if loc == nil {
				return -1, -1
			}
			s, e = from+loc[0], from+loc[1]
		default:
			if len(m.needle) == 0 {
				return -1, -1
			}
			i := bytes.Index(f.hay[from:], m.needle)
			if i < 0 {
				return -1, -1
			}
			s, e = from+i, from+i+len(m.needle)
		}
		if s == e || (m.q.WholeWord && !wholeWord(f.data, s, e)) {
			_, size := utf8.DecodeRune(f.data[s:])
			from = s + max(size, 1)
			continue
		}
		return s, e
	}
	return -1, -1
}

func wholeWord(data []byte, s, e int) bool {
	first, _ := utf8.DecodeRune(data[s:])
	last, _ := utf8.DecodeLastRune(data[:e])
	if isWord(first) && s > 0 {
		if before, _ := utf8.DecodeLastRune(data[:s]); isWord(before) {
			return false
		}
	}
	if isWord(last) && e < len(data) {
		if after, _ := utf8.DecodeRune(data[e:]); isWord(after) {
			return false
		}
	}
	return true
}

func isWord(r rune) bool { return r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r) }

func isASCII(b []byte) bool {
	for _, c := range b {
		if c >= utf8.RuneSelf {
			return false
		}
	}
	return true
}
