package remenv

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

func RemEnvWords(s string, max, lines int) string {
	if !utf8.ValidString(s) {
		s = strings.ToValidUTF8(s, "�")
	}
	s = escapes.ReplaceAllString(s, "")
	var b strings.Builder
	blank := 0
	n := 0
	for _, r := range s {
		switch {
		case r == '\r':
			continue
		case r == '\n':
			blank++
			if blank > 2 {
				continue
			}
			n++
			if lines > 0 && n >= lines {
				return strings.TrimRight(b.String(), "\n") + "\n…"
			}
		case r == '\t':
			blank = 0
		case unicode.IsControl(r) || bidiControl(r):
			continue
		default:
			blank = 0
		}
		if b.Len()+utf8.RuneLen(r) > max {
			return b.String() + "…"
		}
		b.WriteRune(r)
	}
	return b.String()
}

var escapes = regexp.MustCompile(`\x1b\[[0-?]*[ -/]*[@-~]|\x1b\][^\x07\x1b]*(\x07|\x1b\\)?|\x1b[@-Z\\-_]|\x9b[0-?]*[ -/]*[@-~]`)

func Line(s string, max int) string {
	return strings.Join(strings.Fields(RemEnvWords(s, max, 0)), " ")
}

func bidiControl(r rune) bool {
	switch {
	case r >= 0x202A && r <= 0x202E, r >= 0x2066 && r <= 0x2069:
		return true
	}
	return r == 0x200E || r == 0x200F || r == 0x061C
}

func CleanPrompt(p string) string { return RemEnvWords(p, 1024, 8) }

const (
	MaxFact   = 512
	MaxDetail = 300
	MaxOutput = 16 << 10
)
