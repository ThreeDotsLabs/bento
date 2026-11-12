package ui

import (
	"fmt"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/markdown"
)

func oldSideOf(neu []string, d gitdiff.FileDiff) []string {
	var old []string
	next := 1
	for _, h := range d.Hunks {
		first := hunkFirst(h.NewStart, h.NewLines)
		for ; next < first && next <= len(neu); next++ {
			old = append(old, neu[next-1])
		}
		for _, l := range h.Lines {
			if l.Kind != gitdiff.AddedLine {
				old = append(old, l.Text)
			}
		}
		next = first + h.NewLines
	}
	for ; next <= len(neu); next++ {
		old = append(old, neu[next-1])
	}
	return old
}

type mdPairKind int

const (
	mdSame mdPairKind = iota
	mdFormat
	mdChanged
	mdRemoved
	mdAdded
)

func (k mdPairKind) changed() bool { return k >= mdChanged }

type mdPair struct {
	kind     mdPairKind
	old, new int
	words    mdWords
}

type mdWords struct {
	old, new [][]gitdiff.Span
}

func mdParts(r mdRow) []string {
	switch r.kind {
	case mdRowTable:
		row := r.block.Rows[r.index]
		out := make([]string, len(row))
		for i, c := range row {
			out[i] = plainOf(c)
		}
		return out
	case mdRowCode:
		return []string{mdCodeLine(r)}
	case mdRowItem:
		if len(r.own) == 1 && r.own[0].Kind == markdown.Paragraph {
			return []string{plainOf(r.own[0].Inlines)}
		}
		if len(r.own) == 0 {
			return []string{""}
		}
	case mdRowBlock:
		if r.block.Kind == markdown.Paragraph || r.block.Kind == markdown.Heading {
			return []string{plainOf(r.block.Inlines)}
		}
	}
	return nil
}

func mdKey(r mdRow) string {
	var b strings.Builder
	switch r.kind {
	case mdRowItem:
		it := r.block.Items[r.index]
		fmt.Fprintf(&b, "item %d %t", r.depth, r.block.Ordered)
		if it.Task != nil {
			fmt.Fprintf(&b, " task %t", *it.Task)
		}
		for _, c := range r.own {
			b.WriteString("\x1e")
			writeBlockKey(&b, c)
		}
	case mdRowTable:
		fmt.Fprintf(&b, "table %t", r.index == 0)
		for ci, c := range r.block.Rows[r.index] {
			b.WriteString("\x1f")
			if ci < len(r.block.Aligns) && r.block.Aligns[ci] != markdown.AlignLeft && r.block.Aligns[ci] != markdown.AlignNone {
				fmt.Fprintf(&b, "a%d ", r.block.Aligns[ci])
			}
			writeInlineKey(&b, c)
		}
	case mdRowCode:
		fmt.Fprintf(&b, "code %s\x1f%s", strings.ToLower(r.block.Lang), mdCodeLine(r))
	default:
		writeBlockKey(&b, r.block)
	}
	return b.String()
}

func writeBlockKey(b *strings.Builder, bl markdown.Block) {
	fmt.Fprintf(b, "%d %d %t %d", bl.Kind, bl.Level, bl.Ordered, len(bl.Items))
	writeInlineKey(b, bl.Inlines)
	if bl.Kind == markdown.Code || bl.Kind == markdown.Suggestion {
		fmt.Fprintf(b, "\x1f%s\x1f%s", strings.ToLower(bl.Lang), bl.Text)
	}
	b.WriteString("\x1f" + bl.Summary)
	for _, c := range bl.Children {
		b.WriteString("\x1d")
		writeBlockKey(b, c)
	}
	for _, it := range bl.Items {
		b.WriteString("\x1c")
		if it.Task != nil {
			fmt.Fprintf(b, "task %t", *it.Task)
		}
		for _, c := range it.Blocks {
			writeBlockKey(b, c)
		}
	}
	for _, row := range bl.Rows {
		for _, c := range row {
			b.WriteString("\x1f")
			writeInlineKey(b, c)
		}
	}
}

func writeInlineKey(b *strings.Builder, in []markdown.Inline) {
	var runs []markdown.Inline
	for _, x := range in {
		if n := len(runs); n > 0 && sameInlineStyle(runs[n-1], x) {
			runs[n-1].Text += x.Text
			continue
		}
		runs = append(runs, x)
	}
	for _, x := range runs {
		fmt.Fprintf(b, "\x1f%t%t%t%t%s\x1f%s", x.Bold, x.Italic, x.Strike, x.Code, x.Link, strings.Join(strings.Fields(x.Text), " "))
	}
}

func sameInlineStyle(a, b markdown.Inline) bool {
	return a.Bold == b.Bold && a.Italic == b.Italic && a.Strike == b.Strike && a.Code == b.Code && a.Link == b.Link
}

func mdRowLines(r mdRow) (lo, hi int) {
	lo, hi = r.from, r.to
	switch {
	case r.kind == mdRowCode && r.first:
		lo = r.block.From
	case r.kind == mdRowTable && r.index == 1:
		lo = r.from - 1
	}
	if r.kind == mdRowCode && r.last {
		hi = r.block.To
	}
	return lo, hi
}

func mdLineChanges(d gitdiff.FileDiff) (added, removed map[int]bool) {
	added, removed = map[int]bool{}, map[int]bool{}
	for _, h := range d.Hunks {
		for _, l := range h.Lines {
			switch l.Kind {
			case gitdiff.AddedLine:
				added[l.NewNo] = true
			case gitdiff.Removed:
				removed[l.OldNo] = true
			}
		}
	}
	return added, removed
}

func touches(r mdRow, lines map[int]bool) bool {
	lo, hi := mdRowLines(r)
	for l := lo; l <= hi; l++ {
		if lines[l] {
			return true
		}
	}
	return false
}

const mdLCSLimit = 4_000_000

func diffMDRows(old, neu []mdRow, d gitdiff.FileDiff) []mdPair {
	added, removed := mdLineChanges(d)
	ok, nk := make([]string, len(old)), make([]string, len(neu))
	for i, r := range old {
		ok[i] = mdKey(r)
	}
	for i, r := range neu {
		nk[i] = mdKey(r)
	}
	var out []mdPair
	same := func(i, j int) {
		k := mdSame
		if touches(old[i], removed) || touches(neu[j], added) {
			k = mdFormat
		}
		out = append(out, mdPair{kind: k, old: i, new: j})
	}
	gap := func(oi, oj, ni, nj int) {
		out = append(out, pairGap(old, neu, oi, oj, ni, nj)...)
	}
	head := 0
	for head < len(old) && head < len(neu) && ok[head] == nk[head] {
		head++
	}
	tail := 0
	for tail < len(old)-head && tail < len(neu)-head && ok[len(old)-1-tail] == nk[len(neu)-1-tail] {
		tail++
	}
	for i := range head {
		same(i, i)
	}
	a, b := ok[head:len(old)-tail], nk[head:len(neu)-tail]
	if len(a)*len(b) > mdLCSLimit {
		gap(head, len(old)-tail, head, len(neu)-tail)
	} else {
		lcs := make([][]int32, len(a)+1)
		for i := range lcs {
			lcs[i] = make([]int32, len(b)+1)
		}
		for i := len(a) - 1; i >= 0; i-- {
			for j := len(b) - 1; j >= 0; j-- {
				switch {
				case a[i] == b[j]:
					lcs[i][j] = lcs[i+1][j+1] + 1
				case lcs[i+1][j] >= lcs[i][j+1]:
					lcs[i][j] = lcs[i+1][j]
				default:
					lcs[i][j] = lcs[i][j+1]
				}
			}
		}
		i, j, gi, gj := 0, 0, 0, 0
		for i < len(a) && j < len(b) {
			switch {
			case a[i] == b[j]:
				gap(head+gi, head+i, head+gj, head+j)
				same(head+i, head+j)
				i++
				j++
				gi, gj = i, j
			case lcs[i+1][j] >= lcs[i][j+1]:
				i++
			default:
				j++
			}
		}
		gap(head+gi, head+len(a), head+gj, head+len(b))
	}
	for t := tail; t > 0; t-- {
		same(len(old)-t, len(neu)-t)
	}
	return out
}

func pairGap(old, neu []mdRow, oi, oj, ni, nj int) []mdPair {
	var out []mdPair
	j := ni
	for i := oi; i < oj; i++ {
		match := -1
		var words mdWords
		for k := j; k < nj; k++ {
			if w, ok := alike(old[i], neu[k]); ok {
				match, words = k, w
				break
			}
		}
		if match < 0 {
			out = append(out, mdPair{kind: mdRemoved, old: i, new: -1})
			continue
		}
		for ; j < match; j++ {
			out = append(out, mdPair{kind: mdAdded, old: -1, new: j})
		}
		out = append(out, mdPair{kind: mdChanged, old: i, new: match, words: words})
		j = match + 1
	}
	for ; j < nj; j++ {
		out = append(out, mdPair{kind: mdAdded, old: -1, new: j})
	}
	return out
}

func mdFamily(r mdRow) string {
	switch r.kind {
	case mdRowItem:
		return "text"
	case mdRowTable:
		return "table"
	case mdRowCode:
		return "code"
	}
	switch {
	case r.block.Kind == markdown.Paragraph || r.block.Kind == markdown.Heading:
		return "text"
	case r.block.Kind == markdown.Code && isDiagram(r.block.Lang):
		return "diagram"
	}
	return fmt.Sprintf("block %d", r.block.Kind)
}

func alike(o, n mdRow) (mdWords, bool) {
	if mdFamily(o) != mdFamily(n) {
		return mdWords{}, false
	}
	op, np := mdParts(o), mdParts(n)
	if op == nil || np == nil {
		return mdWords{}, op == nil && np == nil
	}
	if _, _, ok := gitdiff.WordDiff(strings.Join(op, " "), strings.Join(np, " ")); !ok {
		return mdWords{}, false
	}
	w := mdWords{old: make([][]gitdiff.Span, len(op)), new: make([][]gitdiff.Span, len(np))}
	for i := range max(len(op), len(np)) {
		switch {
		case i >= len(op):
			w.new[i] = []gitdiff.Span{{Start: 0, End: len(np[i])}}
		case i >= len(np):
			w.old[i] = []gitdiff.Span{{Start: 0, End: len(op[i])}}
		case op[i] != np[i]:
			a, b, ok := gitdiff.WordDiff(op[i], np[i])
			if !ok {
				a, b = []gitdiff.Span{{Start: 0, End: len(op[i])}}, []gitdiff.Span{{Start: 0, End: len(np[i])}}
			}
			w.old[i], w.new[i] = a, b
		}
	}
	return w, true
}

const mdContext = 1

type mdLine struct {
	pair   int
	fold   int
	zipped bool
	beside int
}

func mdFoldsAround(pairs []mdPair) mdPairKind {
	least := mdSame
	for _, p := range pairs {
		switch {
		case p.kind.changed():
			return mdChanged
		case p.kind == mdFormat:
			least = mdFormat
		}
	}
	return least
}

func foldMD(pairs []mdPair, whole bool, keep func(int) bool, opened map[int]bool) []mdLine {
	least := mdFoldsAround(pairs)
	lines := make([]mdLine, 0, len(pairs))
	if whole || least == mdSame {
		for i := range pairs {
			lines = append(lines, mdLine{pair: i})
		}
		return lines
	}
	shown := make([]bool, len(pairs))
	for i, p := range pairs {
		if p.kind < least {
			continue
		}
		for k := max(i-mdContext, 0); k <= min(i+mdContext, len(pairs)-1); k++ {
			shown[k] = true
		}
	}
	for i := range pairs {
		if keep != nil && keep(i) {
			shown[i] = true
		}
	}
	for i := 0; i < len(pairs); {
		if shown[i] {
			lines = append(lines, mdLine{pair: i})
			i++
			continue
		}
		j := i
		for j < len(pairs) && !shown[j] {
			j++
		}
		if j-i < 2 || opened[i] {
			for k := i; k < j; k++ {
				lines = append(lines, mdLine{pair: k})
			}
		} else {
			lines = append(lines, mdLine{pair: i, fold: j - i})
		}
		i = j
	}
	return lines
}

func zipMD(lines []mdLine, pairs []mdPair) []mdLine {
	is := func(i int, k mdPairKind) bool {
		return i < len(lines) && lines[i].fold == 0 && pairs[lines[i].pair].kind == k
	}
	out := make([]mdLine, 0, len(lines))
	for i := 0; i < len(lines); {
		j := i
		for is(j, mdRemoved) {
			j++
		}
		k := j
		for is(k, mdAdded) {
			k++
		}
		if j == i || k == j {
			out = append(out, lines[i])
			i++
			continue
		}
		for n := range max(j-i, k-j) {
			switch {
			case n < j-i && n < k-j:
				out = append(out, mdLine{pair: lines[i+n].pair, zipped: true, beside: lines[j+n].pair})
			case n < j-i:
				out = append(out, lines[i+n])
			default:
				out = append(out, lines[j+n])
			}
		}
		i = k
	}
	return out
}
