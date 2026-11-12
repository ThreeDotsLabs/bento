package cmdresult

import (
	"regexp"
	"strings"
	"time"
)

const Quiet = 20 * time.Second

var promptShapes = []*regexp.Regexp{
	regexp.MustCompile(`(?i)\[y/n\]|\[y/n/\w+\]|\(y/n\)|\(y\)|\(yes/no\)|\(yes/no/\[[^\]]*\]\)`),
	regexp.MustCompile(`(?i)password( for [^:]+)?:\s*$|passphrase`),
	regexp.MustCompile(`(?i)enter a value:\s*$`),
	regexp.MustCompile(`(?i)continue\?`),
	regexp.MustCompile(`^\?\s+\S`),
}

func PromptShape(line string) bool {
	t := strings.TrimSpace(line)
	if t == "" {
		return false
	}
	for _, re := range promptShapes {
		if re.MatchString(t) {
			return true
		}
	}
	return strings.HasSuffix(t, ":") || strings.HasSuffix(t, "?")
}

func MayWait(last string, cursorAtEnd bool, quiet time.Duration) bool {
	return quiet >= Quiet && cursorAtEnd && PromptShape(last)
}
