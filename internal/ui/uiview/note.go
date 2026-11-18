package uiview

import "strings"

func SuggestionFrom(quote []string) string {
	return strings.ReplaceAll(strings.Join(quote, "\n"), "\t", "    ")
}
