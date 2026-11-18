package uiview

import "strings"

func Plural3(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

func PossessiveOf(name string) string {
	if strings.HasSuffix(name, "s") {
		return name + "'"
	}
	return name + "'s"
}
