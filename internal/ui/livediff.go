package ui

import (
	"strconv"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
)

func rowKey(r diffRow) string {
	if r.kind != diffLine {
		return "fold\x00" + r.header
	}
	var b strings.Builder
	side := func(l *gitdiff.Line) {
		if l == nil {
			b.WriteString("\x01")
			return
		}
		b.WriteByte(byte('0' + l.Kind))
		b.WriteString(l.Text)
		b.WriteByte(0)
	}
	if r.line != nil {
		side(r.line)
		return b.String()
	}
	side(r.left)
	side(r.right)
	return b.String()
}

func changedRow(r diffRow) bool {
	if r.kind != diffLine {
		return false
	}
	for _, l := range []*gitdiff.Line{r.line, r.left, r.right} {
		if l != nil && l.Kind != gitdiff.Context {
			return true
		}
	}
	return false
}

func occurrences(rows []diffRow) []string {
	seen := map[string]int{}
	out := make([]string, len(rows))
	for i, r := range rows {
		k := rowKey(r)
		out[i] = k + "\x02" + strconv.Itoa(seen[k])
		seen[k]++
	}
	return out
}

func liveChanges(old, neu []diffRow) (added, removed []bool) {
	oldOcc, newOcc := occurrences(old), occurrences(neu)
	inOld := make(map[string]bool, len(old))
	for _, k := range oldOcc {
		inOld[k] = true
	}
	inNew := make(map[string]int, len(neu))
	added = make([]bool, len(neu))
	for i, k := range newOcc {
		inNew[k] = i
		added[i] = changedRow(neu[i]) && !inOld[k]
	}
	removed = make([]bool, len(neu)+1)
	for i, k := range oldOcc {
		if _, kept := inNew[k]; kept || !changedRow(old[i]) {
			continue
		}
		at := len(neu)
		for j := i + 1; j < len(old); j++ {
			if n, ok := inNew[oldOcc[j]]; ok {
				at = n
				break
			}
		}
		removed[at] = true
	}
	return added, removed
}

func anchorRow(old, neu []diffRow, i int) int {
	if i < 0 || i >= len(old) {
		return -1
	}
	want := occurrences(old)[i]
	for j, k := range occurrences(neu) {
		if k == want {
			return j
		}
	}
	return -1
}
