package uiview

import "strings"

func UpperFirst(s string) string {
	if s == "" || startsWithPath(s) {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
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
