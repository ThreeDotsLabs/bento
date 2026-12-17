package windowview

import "unicode/utf8"

const cutMark = "…"

func endCut(s string, max int, width func(string) int) (keep int) {
	if width(s) <= max {
		return len(s)
	}
	runes := utf8.RuneCountInString(s)
	lo, hi := 0, runes-1
	for lo < hi {
		mid := (lo + hi + 1) / 2
		if width(endCutText(s, runeBytes(s, mid))) <= max {
			lo = mid
		} else {
			hi = mid - 1
		}
	}
	return runeBytes(s, lo)
}

func runeBytes(s string, n int) (b int) {
	for i := 0; i < n && b < len(s); i++ {
		_, size := utf8.DecodeRuneInString(s[b:])
		b += size
	}
	return b
}

func endCutText(s string, keep int) string {
	if keep >= len(s) {
		return s
	}
	return s[:keep] + cutMark
}

func cutMarks(marks []int, n, keep int) []int {
	if keep >= n || len(marks) == 0 {
		return marks
	}
	out := make([]int, 0, len(marks))
	for _, m := range marks {
		if m < keep {
			out = append(out, m)
		}
	}
	return out
}
