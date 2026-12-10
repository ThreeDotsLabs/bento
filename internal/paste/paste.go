package paste

import (
	"strings"
	"unicode"
)

const (
	Start = "\x1b[200~"
	End   = "\x1b[201~"
)

func Text(text string) string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	return strings.Map(func(r rune) rune {
		switch {
		case r == '\r':
			return '\n'
		case r == '\t' || r == '\n':
			return r
		case unicode.IsControl(r):
			return -1
		}
		return r
	}, text)
}

func Bracketed(text string) string {
	return Start + Text(text) + End
}

func Safe(p string) bool {
	inner, ok := strings.CutPrefix(p, Start)
	if !ok {
		return false
	}
	inner, ok = strings.CutSuffix(inner, End)
	return ok && inner == Text(inner)
}
