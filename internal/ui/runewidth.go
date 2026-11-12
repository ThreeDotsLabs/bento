package ui

import (
	"sort"
	"unicode"
	"unicode/utf8"

	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

const (
	cellsPerTab         = 4
	firstMark           = 0x0300
	zeroWidthJoiner     = '‍'
	variationSelector16 = '️'
)

func cells(text string) int {
	width := 0
	for text != "" {
		var w int
		_, w, text = cluster(text)
		width += w
	}
	return width
}

func appendSegments(dst []string, text string) []string {
	out := dst
	start, pos, rest := 0, 0, text
	for rest != "" {
		glyph, width, tail := cluster(rest)
		next := len(text) - len(tail)
		if width >= 2 {
			if pos > start {
				out = append(out, text[start:pos])
			}
			out = append(out, glyph)
			start = next
		}
		pos, rest = next, tail
	}
	if start < len(text) {
		out = append(out, text[start:])
	}
	return out
}

func cluster(text string) (glyph string, width int, rest string) {
	if len(text) > 0 && text[0] < utf8.RuneSelf && text[0] != '\t' &&
		(len(text) == 1 || text[1] < utf8.RuneSelf) {
		return text[:1], 1, text[1:]
	}
	r, n := utf8.DecodeRuneInString(text)
	if n == 0 {
		return "", 0, ""
	}
	switch {
	case r == '\t':
		return text[:n], cellsPerTab, text[n:]
	case isRegionalIndicator(r):
		if next, size := utf8.DecodeRuneInString(text[n:]); isRegionalIndicator(next) {
			return text[:n+size], 2, text[n+size:]
		}
		width = 1
	case isZeroWidth(r):
		width = 0
	case isWide(r):
		width = 2
	default:
		width = 1
	}
	for n < len(text) {
		next, size := utf8.DecodeRuneInString(text[n:])
		switch {
		case next == variationSelector16:
			if width == 1 {
				width = 2
			}
			n += size
		case isZeroWidth(next):
			n += size
		case next == zeroWidthJoiner:
			_, joined := utf8.DecodeRuneInString(text[n+size:])
			if joined == 0 {
				return text[:n], width, text[n:]
			}
			n += size + joined
		default:
			return text[:n], width, text[n:]
		}
	}
	return text, width, ""
}

func isRegionalIndicator(r rune) bool { return r >= 0x1f1e6 && r <= 0x1f1ff }

func isZeroWidth(r rune) bool {
	if r < firstMark {
		return false
	}
	switch {
	case r >= 0x1f3fb && r <= 0x1f3ff,
		r >= 0xfe00 && r <= 0xfe0f,
		r >= 0xe0020 && r <= 0xe007f:
		return true
	}
	return unicode.Is(unicode.Mn, r) || unicode.Is(unicode.Me, r)
}

func isWide(r rune) bool {
	if isRegionalIndicator(r) {
		return false
	}
	if theme.IsEmoji(r) {
		return true
	}
	if r < wideTextRanges[0][0] {
		return false
	}
	i := sort.Search(len(wideTextRanges), func(i int) bool { return wideTextRanges[i][1] >= r })
	return i < len(wideTextRanges) && r >= wideTextRanges[i][0]
}

var wideTextRanges = [][2]rune{
	{0x1100, 0x115f},
	{0x2329, 0x232a},
	{0x2e80, 0x303e},
	{0x3041, 0x33ff},
	{0x3400, 0x4dbf},
	{0x4e00, 0x9fff},
	{0xa000, 0xa4cf},
	{0xa960, 0xa97f},
	{0xac00, 0xd7a3},
	{0xf900, 0xfaff},
	{0xfe10, 0xfe19},
	{0xfe30, 0xfe6f},
	{0xff00, 0xff60},
	{0xffe0, 0xffe6},
	{0x20000, 0x2fffd},
	{0x30000, 0x3fffd},
}

func wrapStarts(text string, width int) []int {
	starts := []int{0}
	if width <= 0 {
		return starts
	}
	start, col, brk := 0, 0, 0
	for text != "" {
		glyph, w, rest := cluster(text)
		for col+w-start > width && col > start {
			if brk > start {
				start = brk
			} else {
				start = col
			}
			starts = append(starts, start)
		}
		col += w
		if glyph == " " || glyph == "\t" {
			brk = col
		}
		text = rest
	}
	return starts
}
