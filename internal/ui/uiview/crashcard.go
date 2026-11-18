package uiview

import "strings"

func UpperFirst(s string) string {
	if s == "" || startsWithPath(s) {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

func startsWithPath(s string) bool {
	word, _, _ := strings.Cut(s, " ")
	word = strings.TrimRight(word, ".,:;")
	return strings.ContainsAny(word, "/~") || strings.Contains(word, ".")
}

type CrashInfo struct {
	Version string
	ShowLog func()
	Restart func()
}
