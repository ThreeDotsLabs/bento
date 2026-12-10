package uiview

import "strings"

func NameFirst(s string, names ...string) string {
	for _, n := range append(names, "bento") {
		if n == "" {
			continue
		}
		rest, ok := strings.CutPrefix(s, n)
		if ok && (rest == "" || strings.ContainsAny(rest[:1], " ':,;.")) {
			return s
		}
	}
	return UpperFirst(s)
}
