package uiview

import "github.com/ThreeDotsLabs/bento/internal/core"

func Plural3(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

func PossessiveOf(name string) string {
	return core.Possessive(name)
}
