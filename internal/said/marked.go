package said

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

func Unseen(r rune) bool {
	switch {
	case unicode.IsControl(r), Bidi(r), r == 0x2028, r == 0x2029:
		return true
	case r != ' ' && unicode.Is(unicode.Zs, r), r == 0x2800:
		return true
	case r == 0x2044, r == 0x2215, r == 0x29F8, r == 0xFF0F, r == 0x2571, r == 0x27CB, r == 0x0338:
		return true
	case r == 0x2216, r == 0x29F5, r == 0x29F9, r == 0xFF3C, r == 0x27CD:
		return true
	case r == 0x2024, r == 0x2027, r == 0xFE52, r == 0xFF0E:
		return true
	}
	return unicode.Is(unicode.Cf, r) || unicode.Is(unicode.Other_Default_Ignorable_Code_Point, r) || unicode.Is(unicode.Variation_Selector, r)
}

const StackedMarks = 2

func combining(r rune) bool { return unicode.In(r, unicode.Mn, unicode.Me) }

func Bidi(r rune) bool {
	switch {
	case r >= 0x202A && r <= 0x202E, r >= 0x2066 && r <= 0x2069:
		return true
	}
	return r == 0x200E || r == 0x200F || r == 0x061C
}

var Escapes = regexp.MustCompile(`\x1b\[[0-?]*[ -/]*[@-~]|\x1b\][^\x07\x1b]*(\x07|\x1b\\)?|\x1b[@-Z\\-_]|\x9b[0-?]*[ -/]*[@-~]`)

func Marked(s string) string {
	look := lookalikes(s)
	clean, marks := true, 0
	for i, r := range s {
		if combining(r) {
			marks++
		} else {
			marks = 0
		}
		if r == utf8.RuneError || Unseen(r) || marks > StackedMarks || (i == 0 && marks > 0) || look != nil {
			clean = false
			break
		}
	}
	if clean {
		return s
	}
	var b strings.Builder
	marks = 0
	for i := 0; i < len(s); {
		r, n := utf8.DecodeRuneInString(s[i:])
		if combining(r) {
			marks++
		} else {
			marks = 0
		}
		switch {
		case combining(r) && (i == 0 || marks > StackedMarks):
			writeEscape(&b, r)
		case r == utf8.RuneError && n <= 1:
			fmt.Fprintf(&b, `\x%02x`, s[i])
		case r == '\n':
			b.WriteString(`\n`)
		case r == '\r':
			b.WriteString(`\r`)
		case r == '\t':
			b.WriteString(`\t`)
		case Unseen(r), look != nil && look[i]:
			writeEscape(&b, r)
		default:
			b.WriteRune(r)
		}
		i += n
	}
	return b.String()
}

func writeEscape(b *strings.Builder, r rune) {
	switch {
	case r < 0x80:
		fmt.Fprintf(b, `\x%02x`, r)
	case r <= 0xFFFF:
		fmt.Fprintf(b, `\u%04x`, r)
	default:
		fmt.Fprintf(b, `\U%08x`, r)
	}
}

func Cut(s string, max int) string {
	if max < 8 || utf8.RuneCountInString(s) <= max {
		return s
	}
	r := []rune(s)
	head := max * 2 / 3
	tail := max - head
	return string(r[:head]) + "…(" + strconv.Itoa(len(r)-head-tail) + " characters left out)…" + string(r[len(r)-tail:])
}
