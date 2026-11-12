package buffer

import (
	"strings"
	"time"
)

const (
	maxDiffLines  = 20000
	minDiffBudget = 32
)

func (b *Buffer) Replace(text string, before []Selection) []Edit {
	lines, crlf := splitLines(text)
	if crlf != b.crlf {
		b.crlf = crlf
		b.version++
	}
	edits := lineEdits(b.lines, lines)
	if len(edits) == 0 {
		return nil
	}
	b.merge = false
	b.Edit(edits, before, KindOther, time.Time{})
	b.merge = false
	return edits
}

func lineEdits(old, new []string) []Edit {
	hunks := lineHunks(old, new)
	if len(hunks) == 0 {
		return nil
	}
	edits := make([]Edit, len(hunks))
	for i, h := range hunks {
		edits[i] = hunkEdit(old, new, h)
	}
	return edits
}

func lineHunks(old, new []string) []hunk {
	pre := 0
	for pre < len(old) && pre < len(new) && old[pre] == new[pre] {
		pre++
	}
	suf := 0
	for suf < len(old)-pre && suf < len(new)-pre && old[len(old)-1-suf] == new[len(new)-1-suf] {
		suf++
	}
	whole := hunk{pre, len(old) - suf, pre, len(new) - suf}
	if whole.a0 == whole.a1 && whole.b0 == whole.b1 {
		return nil
	}
	if max(whole.a1-whole.a0, whole.b1-whole.b0) <= maxDiffLines {
		budget := max(max(len(old), len(new))/2, minDiffBudget)
		if hs, ok := diffLines(old[whole.a0:whole.a1], new[whole.b0:whole.b1], budget); ok {
			for i := range hs {
				hs[i].a0 += pre
				hs[i].a1 += pre
				hs[i].b0 += pre
				hs[i].b1 += pre
			}
			return hs
		}
	}
	return []hunk{whole}
}

func hunkEdit(old, new []string, h hunk) Edit {
	text := strings.Join(new[h.b0:h.b1], "\n")
	endOf := func(line int) Pos { return Pos{Line: line, Col: len([]rune(old[line]))} }
	switch {
	case h.a0 < h.a1 && h.b0 < h.b1:
		return Edit{Range: Range{Start: Pos{Line: h.a0}, End: endOf(h.a1 - 1)}, Text: text}
	case h.a0 == h.a1 && h.a0 > 0:
		return Edit{Range: Range{Start: endOf(h.a0 - 1), End: endOf(h.a0 - 1)}, Text: "\n" + text}
	case h.a0 == h.a1:
		return Edit{Range: Range{}, Text: text + "\n"}
	case h.a1 < len(old):
		return Edit{Range: Range{Start: Pos{Line: h.a0}, End: Pos{Line: h.a1}}}
	default:
		return Edit{Range: Range{Start: endOf(h.a0 - 1), End: endOf(h.a1 - 1)}}
	}
}
