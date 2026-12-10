package term

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/dlclark/regexp2/v2"
	"github.com/dlclark/regexp2/v2/syntax"
)

func linkMatchAt(line string, at int) (LinkMatch, bool) {
	runes := []rune(line)
	if at < 0 || at >= len(runes) {
		return LinkMatch{}, false
	}
	look := at
	if runes[at] == '…' && at+1 < len(runes) {
		look = at + 1
	}
	from, to := linkWindow(runes, look)
	if from >= to || !linkMark(runes[from:to]) {
		return LinkMatch{}, false
	}
	m, err := linkRE.FindRunesMatchStartingAt(runes[:to], from)
	for err == nil && m != nil {
		if m.RuneIndex-1 > at {
			break
		}
		if lm := linkMatchOf(runes, m); lm.Start <= at && at < lm.End {
			return lm, true
		}
		m, err = linkRE.FindNextMatch(m)
	}
	return LinkMatch{}, false
}

func linkMatchOf(runes []rune, m *regexp2.Match) LinkMatch {
	text, start := m.String(), m.RuneIndex
	if start > 0 && (text[0] == '/' || text[0] == '.') && elisionBefore(runes, start, text) {
		start--
		text = string(runes[start]) + text
	}
	return LinkMatch{Start: start, End: m.RuneIndex + m.RuneLength, Text: text, Kind: linkKind(text)}
}

func linkWindow(runes []rune, at int) (from, to int) {
	if !linkRune(runes[at]) {
		return at, at
	}
	lo, hi := at, at+1
	for lo > 0 && linkRune(runes[lo-1]) {
		lo--
	}
	for hi < len(runes) && linkRune(runes[hi]) {
		hi++
	}
	wordEnd := at
	for wordEnd < hi && runes[wordEnd] != ' ' {
		wordEnd++
	}
	slash := -1
	for i := lo; i < hi; i++ {
		if runes[i] == '/' {
			slash = i
			break
		}
	}
	if slash < 0 || slash >= wordEnd {
		if runes[at] == ' ' {
			return at, at
		}
		wordStart := at
		for wordStart > lo && runes[wordStart-1] != ' ' {
			wordStart--
		}
		return wordStart, wordEnd
	}
	from = slash
	for from > lo && runes[from-1] != ' ' {
		from--
	}
	return from, hi
}

func linkRune(r rune) bool {
	if r < 0x80 {
		return r == ' ' || r == '_' || 'a' <= r && r <= 'z' || 'A' <= r && r <= 'Z' || '0' <= r && r <= '9' ||
			strings.ContainsRune(`-.~:/?#@!$&*+,;=%()[]`, r)
	}
	return syntax.IsWordChar(r) || unicode.IsLetter(r) || unicode.IsMark(r) || unicode.IsNumber(r) || unicode.Is(unicode.Pc, r)
}

func linkMark(runes []rune) bool {
	for _, r := range runes {
		if r == '/' || r == ':' || r == '.' {
			return true
		}
	}
	return false
}

func cellRune(snap Snapshot, col, row int) (r rune, own bool) {
	if col < 0 || row < 0 || col >= snap.Cols || row >= snap.Rows {
		return 0, false
	}
	cell := snap.At(col, row)
	if cell.Continuation {
		return 0, false
	}
	if cell.Text == "" {
		return ' ', true
	}
	r, _ = utf8.DecodeRuneInString(cell.Text)
	return r, true
}
