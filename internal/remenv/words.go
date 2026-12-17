package remenv

import (
	"strings"
	"unicode/utf8"

	"github.com/ThreeDotsLabs/bento/internal/said"
)

func RemEnvWords(s string, max, lines int) string {
	if !utf8.ValidString(s) {
		s = strings.ToValidUTF8(s, "�")
	}
	s = said.Escapes.ReplaceAllString(s, "")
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
		case said.Unseen(r):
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

func Line(s string, max int) string {
	return strings.Join(strings.Fields(RemEnvWords(s, max, 0)), " ")
}

func CleanPrompt(p string) string { return RemEnvWords(p, 1024, 8) }

const (
	MaxFact   = 512
	MaxDetail = 300
	MaxOutput = 16 << 10
)
