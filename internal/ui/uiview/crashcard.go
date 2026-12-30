package uiview

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

func UpperFirst(s string) string {
	if s == "" || startsWithPath(s) {
		return s
	}
	r, n := utf8.DecodeRuneInString(s)
	if u := unicode.ToUpper(r); u != r {
		return string(u) + s[n:]
	}
	return s
}

func Sentence(s string) string {
	if s == "" {
		return ""
	}
	return strings.TrimSuffix(UpperFirst(s), ".") + "."
}

func startsWithPath(s string) bool {
	word, _, _ := strings.Cut(s, " ")
	word = strings.TrimRight(word, ".,:;")
	return strings.ContainsAny(word, "/~") || strings.Contains(word, ".")
}

type CrashInfo struct {
	Version                       string
	Release, Commit, System, Arch string
	ShowLog                       func()
	Restart                       func()
	OpenURL                       func(url string)
}
