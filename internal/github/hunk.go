package github

import (
	"strconv"
	"strings"
)

type CodeLine struct {
	No   int
	Text string
}

func HunkTail(hunk string, n int) []CodeLine {
	lines := strings.Split(strings.TrimRight(hunk, "\n"), "\n")
	if len(lines) == 0 || !strings.HasPrefix(lines[0], "@@") {
		return nil
	}
	no, ok := hunkNewStart(lines[0])
	if !ok {
		return nil
	}
	var out []CodeLine
	for _, l := range lines[1:] {
		switch {
		case strings.HasPrefix(l, "-"), strings.HasPrefix(l, `\`):
			continue
		case l == "":
			out = append(out, CodeLine{No: no})
		default:
			out = append(out, CodeLine{No: no, Text: l[1:]})
		}
		no++
	}
	if len(out) > n {
		out = out[len(out)-n:]
	}
	return out
}

func hunkNewStart(head string) (int, bool) {
	i := strings.Index(head, " +")
	if i < 0 {
		return 0, false
	}
	rest := head[i+2:]
	if j := strings.IndexAny(rest, ", "); j >= 0 {
		rest = rest[:j]
	}
	no, err := strconv.Atoi(rest)
	return no, err == nil
}
