package term

import "strings"

const pasteEnd = "\x1b[201~"

func PasteRuns(text string, bracketed bool) bool {
	if strings.Contains(text, pasteEnd) {
		return true
	}
	return !bracketed && strings.ContainsAny(text, "\r\n")
}

func PasteLines(text string) int {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	text = strings.TrimSuffix(text, "\n")
	return strings.Count(text, "\n") + 1
}
