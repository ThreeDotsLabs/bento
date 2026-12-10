package term

import (
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

var imageTokenRegex = regexp.MustCompile(`\[Image #(\d{1,6})\]`)

func FindImageToken(snap Snapshot, col, row int) (l Link, n int, line string, ok bool) {
	if r, own := cellRune(snap, col, row); own && !strings.ContainsRune("[Image #0123456789]", r) {
		return Link{}, 0, "", false
	}
	return readImageToken(snap, col, row)
}

func readImageToken(snap Snapshot, col, row int) (l Link, n int, line string, ok bool) {
	if l, n, line, ok = findImageToken(snap, col, row, -1); ok {
		return l, n, line, true
	}
	for margin := 0; margin <= hardWrapMargin; margin++ {
		if l, n, line, ok = findImageToken(snap, col, row, snap.Cols-1-margin); ok {
			return l, n, line, true
		}
	}
	return Link{}, 0, "", false
}

func findImageToken(snap Snapshot, col, row, cutCol int) (Link, int, string, bool) {
	line, owners, cuts, at, ok := lineAt(snap, col, row, cutCol)
	if !ok || (cutCol >= 0 && len(cuts) == 0) {
		return Link{}, 0, "", false
	}
	for _, m := range imageTokenRegex.FindAllStringSubmatchIndex(line, -1) {
		start := utf8.RuneCountInString(line[:m[0]])
		end := start + utf8.RuneCountInString(line[m[0]:m[1]])
		if at < start || at >= end {
			continue
		}
		n, err := strconv.Atoi(line[m[2]:m[3]])
		if err != nil || n < 1 {
			return Link{}, 0, "", false
		}
		return linkOver(snap, owners, start, end, line[m[0]:m[1]], LinkImage), n, strings.TrimSpace(line), true
	}
	return Link{}, 0, "", false
}
