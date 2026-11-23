package gitlab

import (
	"regexp"
	"strings"
)

var (
	traceStamp   = regexp.MustCompile(`^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d(\.\d+)?Z \d+[OE]\+?`)
	traceSection = regexp.MustCompile(`section_(start|end):\d+:[A-Za-z0-9_.-]+(\[[^\]]*\])?`)
	traceEscape  = regexp.MustCompile("\x1b\\[[0-9;]*[A-Za-z]")
)

func plainTrace(raw string) string {
	var out []string
	for _, line := range strings.Split(raw, "\n") {
		stamped := traceStamp.MatchString(line)
		line = traceStamp.ReplaceAllString(line, "")
		line = traceSection.ReplaceAllString(line, "")
		line = traceEscape.ReplaceAllString(line, "")
		line = strings.TrimRight(strings.ReplaceAll(line, "\r", ""), " \t")
		if stamped {
			line = strings.TrimPrefix(line, " ")
		}
		if strings.TrimSpace(line) == "" {
			continue
		}
		out = append(out, line)
	}
	text := strings.Join(out, "\n")
	if text != "" && strings.HasSuffix(raw, "\n") {
		text += "\n"
	}
	return text
}
