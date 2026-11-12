package secrets

import (
	"strings"
	"unicode"
)

var leads = []string{
	"uncovered ", "identified ", "detected ", "discovered ", "found ", "possible ",
	"a pattern that resembles ", "a pattern resembling ", "a pattern that may indicate ",
	"an ", "a ", "potential ", "possible ",
}

func nameOf(id, description string) string {
	s := strings.TrimSpace(description)
	if i := strings.Index(s, ", "); i >= 0 {
		s = s[:i]
	}
	if i := strings.Index(s, ". "); i >= 0 {
		s = s[:i]
	}
	s = strings.TrimSuffix(s, ".")
	s = strings.TrimSuffix(s, " detected")
	for again := true; again; {
		again = false
		for _, l := range leads {
			if len(s) > len(l) && strings.EqualFold(s[:len(l)], l) {
				s = s[len(l):]
				again = true
			}
		}
	}
	if s == "" || strings.Contains(s, " is ") || len(strings.Fields(s)) > 9 {
		return idWords(id)
	}
	return s
}

func idWords(id string) string {
	words := strings.FieldsFunc(id, func(r rune) bool { return r == '-' || r == '_' })
	for i, w := range words {
		switch w {
		case "api", "id", "url", "jwt", "pat", "ci", "cd":
			words[i] = strings.ToUpper(w)
		default:
			r := []rune(w)
			r[0] = unicode.ToUpper(r[0])
			words[i] = string(r)
		}
	}
	return strings.Join(words, " ")
}
