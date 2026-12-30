package core

import (
	"regexp"
	"strings"
)

var pastedContent = regexp.MustCompile(`(?m)^</?pasted_content id="[^"\n]*">[ \t]*$`)

func PlainPrompt(prompt string) string {
	return strings.TrimSpace(pastedContent.ReplaceAllString(prompt, ""))
}

func promptWords(prompt string) string {
	return strings.Join(strings.Fields(PlainPrompt(prompt)), " ")
}

func SamePrompt(a, b string) bool { return promptWords(a) == promptWords(b) }

var imageTokens = regexp.MustCompile(`\[Image #\d+\]`)

func TookWords(typed, prompt string) bool {
	const any = "[Image]"
	return strings.TrimSpace(imageTokens.ReplaceAllString(typed, "")) != "" &&
		SamePrompt(imageTokens.ReplaceAllString(typed, any), imageTokens.ReplaceAllString(prompt, any))
}
