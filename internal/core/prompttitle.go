package core

import (
	"strings"
	"unicode"
)

const PromptTitleRunes = 72

func PromptTitle(text string) string {
	var b strings.Builder
	space := false
	for _, r := range text {
		switch {
		case unicode.IsSpace(r):
			space = b.Len() > 0
			continue
		case unicode.IsControl(r), r == unicode.ReplacementChar:
			continue
		}
		if space {
			b.WriteByte(' ')
			space = false
		}
		b.WriteRune(r)
	}
	runes := []rune(b.String())
	if len(runes) <= PromptTitleRunes {
		return string(runes)
	}
	cut := PromptTitleRunes
	for cut > 0 && (joins(runes[cut]) || runes[cut-1] == zwj) {
		cut--
	}
	return strings.TrimRight(string(runes[:cut]), " ") + "…"
}

const zwj = '‍'

func joins(r rune) bool {
	switch {
	case unicode.Is(unicode.Mn, r), unicode.Is(unicode.Me, r), unicode.Is(unicode.Mc, r):
		return true
	case r == zwj, r >= 0xfe00 && r <= 0xfe0f, r >= 0x1f3fb && r <= 0x1f3ff, r >= 0xe0020 && r <= 0xe007f:
		return true
	}
	return false
}

func BentosOwnPrompt(text string) bool {
	t := strings.TrimSpace(text)
	return strings.HasPrefix(t, bentoSign) || strings.HasPrefix(t, "bento moved you to another machine ") ||
		strings.HasPrefix(t, "The move to ") && strings.Contains(t, "didn't happen: you are still on ")
}

func SlashCommandOnly(text string) bool {
	t := strings.TrimSpace(text)
	if !strings.HasPrefix(t, "/") || len(t) < 2 {
		return false
	}
	name, _, _ := strings.Cut(t[1:], " ")
	for _, r := range name {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '-' && r != '_' && r != ':' {
			return false
		}
	}
	return !strings.Contains(t, "\n")
}
