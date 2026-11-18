package codeview

import (
	"fmt"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/markdown"
)

func OldSideOf(neu []string, d gitdiff.FileDiff) []string {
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

type MdPairKind int

const (
	MdSame MdPairKind = iota
	MdFormat
	MdChanged
	MdRemoved
	MdAdded
)

func (k MdPairKind) changed() bool { return k >= MdChanged }

type MdPair struct {
	Kind     MdPairKind
	Old, New int
	Words    mdWords
}

type mdWords struct {
	Old, New [][]gitdiff.Span
}

func MdParts(r MdRow) []string {
	switch r.Kind {
	case MdRowTable:
		row := r.Block.Rows[r.index]
		out := make([]string, len(row))
		for i, c := range row {
			out[i] = plainOf(c)
		}
		return out
	case MdRowCode:
		return []string{MdCodeLine(r)}
	case MdRowItem:
		if len(r.own) == 1 && r.own[0].Kind == markdown.Paragraph {
			return []string{plainOf(r.own[0].Inlines)}
		}
		if len(r.own) == 0 {
			return []string{""}
		}
	case MdRowBlock:
		if r.Block.Kind == markdown.Paragraph || r.Block.Kind == markdown.Heading {
			return []string{plainOf(r.Block.Inlines)}
		}
	}
	return nil
}

func MdKey(r MdRow) string {
	var b strings.Builder
	switch r.Kind {
	case MdRowItem:
		it := r.Block.Items[r.index]
		fmt.Fprintf(&b, "item %d %t", r.Depth, r.Block.Ordered)
		if it.Task != nil {
			fmt.Fprintf(&b, " task %t", *it.Task)
		}
		for _, c := range r.own {
			b.WriteString("\x1e")
			writeBlockKey(&b, c)
		}
	case MdRowTable:
		fmt.Fprintf(&b, "table %t", r.index == 0)
		for ci, c := range r.Block.Rows[r.index] {
			b.WriteString("\x1f")
			if ci < len(r.Block.Aligns) && r.Block.Aligns[ci] != markdown.AlignLeft && r.Block.Aligns[ci] != markdown.AlignNone {
				fmt.Fprintf(&b, "a%d ", r.Block.Aligns[ci])
			}
			writeInlineKey(&b, c)
		}
	case MdRowCode:
		fmt.Fprintf(&b, "code %s\x1f%s", strings.ToLower(r.Block.Lang), MdCodeLine(r))
	default:
		writeBlockKey(&b, r.Block)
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

func mdRowLines(r MdRow) (lo, hi int) {
	lo, hi = r.from, r.to
	switch {
	case r.Kind == MdRowCode && r.First:
		lo = r.Block.From
	case r.Kind == MdRowTable && r.index == 1:
		lo = r.from - 1
	}
	if r.Kind == MdRowCode && r.last {
		hi = r.Block.To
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

func touches(r MdRow, lines map[int]bool) bool {
	lo, hi := mdRowLines(r)
	for l := lo; l <= hi; l++ {
		if lines[l] {
			return true
		}
	}
	return false
}

const mdLCSLimit = 4_000_000

func DiffMDRows(old, neu []MdRow, d gitdiff.FileDiff) []MdPair {
	added, removed := mdLineChanges(d)
	ok, nk := make([]string, len(old)), make([]string, len(neu))
	for i, r := range old {
		ok[i] = MdKey(r)
	}
	for i, r := range neu {
		nk[i] = MdKey(r)
	}
	var out []MdPair
	same := func(i, j int) {
		k := MdSame
		if touches(old[i], removed) || touches(neu[j], added) {
			k = MdFormat
		}
		out = append(out, MdPair{Kind: k, Old: i, New: j})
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

func pairGap(old, neu []MdRow, oi, oj, ni, nj int) []MdPair {
	var out []MdPair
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
			out = append(out, MdPair{Kind: MdRemoved, Old: i, New: -1})
			continue
		}
		for ; j < match; j++ {
			out = append(out, MdPair{Kind: MdAdded, Old: -1, New: j})
		}
		out = append(out, MdPair{Kind: MdChanged, Old: i, New: match, Words: words})
		j = match + 1
	}
	for ; j < nj; j++ {
		out = append(out, MdPair{Kind: MdAdded, Old: -1, New: j})
	}
	return out
}

func mdFamily(r MdRow) string {
	switch r.Kind {
	case MdRowItem:
		return "text"
	case MdRowTable:
		return "table"
	case MdRowCode:
		return "code"
	}
	switch {
	case r.Block.Kind == markdown.Paragraph || r.Block.Kind == markdown.Heading:
		return "text"
	case r.Block.Kind == markdown.Code && isDiagram(r.Block.Lang):
		return "diagram"
	}
	return fmt.Sprintf("block %d", r.Block.Kind)
}

func alike(o, n MdRow) (mdWords, bool) {
	if mdFamily(o) != mdFamily(n) {
		return mdWords{}, false
	}
	op, np := MdParts(o), MdParts(n)
	if op == nil || np == nil {
		return mdWords{}, op == nil && np == nil
	}
	if _, _, ok := gitdiff.WordDiff(strings.Join(op, " "), strings.Join(np, " ")); !ok {
		return mdWords{}, false
	}
	w := mdWords{Old: make([][]gitdiff.Span, len(op)), New: make([][]gitdiff.Span, len(np))}
	for i := range max(len(op), len(np)) {
		switch {
		case i >= len(op):
			w.New[i] = []gitdiff.Span{{Start: 0, End: len(np[i])}}
		case i >= len(np):
			w.Old[i] = []gitdiff.Span{{Start: 0, End: len(op[i])}}
		case op[i] != np[i]:
			a, b, ok := gitdiff.WordDiff(op[i], np[i])
			if !ok {
				a, b = []gitdiff.Span{{Start: 0, End: len(op[i])}}, []gitdiff.Span{{Start: 0, End: len(np[i])}}
			}
			w.Old[i], w.New[i] = a, b
		}
	}
	return w, true
}

const mdContext = 1

type MdLine struct {
	Pair   int
	Fold   int
	Zipped bool
	Beside int
}

func mdFoldsAround(pairs []MdPair) MdPairKind {
	least := MdSame
	for _, p := range pairs {
		switch {
		case p.Kind.changed():
			return MdChanged
		case p.Kind == MdFormat:
			least = MdFormat
		}
	}
	return least
}

func FoldMD(pairs []MdPair, whole bool, keep func(int) bool, opened map[int]bool) []MdLine {
	least := mdFoldsAround(pairs)
	lines := make([]MdLine, 0, len(pairs))
	if whole || least == MdSame {
		for i := range pairs {
			lines = append(lines, MdLine{Pair: i})
		}
		return lines
	}
	shown := make([]bool, len(pairs))
	for i, p := range pairs {
		if p.Kind < least {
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
			lines = append(lines, MdLine{Pair: i})
			i++
			continue
		}
		j := i
		for j < len(pairs) && !shown[j] {
			j++
		}
		if j-i < 2 || opened[i] {
			for k := i; k < j; k++ {
				lines = append(lines, MdLine{Pair: k})
			}
		} else {
			lines = append(lines, MdLine{Pair: i, Fold: j - i})
		}
		i = j
	}
	return lines
}

func ZipMD(lines []MdLine, pairs []MdPair) []MdLine {
	is := func(i int, k MdPairKind) bool {
		return i < len(lines) && lines[i].Fold == 0 && pairs[lines[i].Pair].Kind == k
	}
	out := make([]MdLine, 0, len(lines))
	for i := 0; i < len(lines); {
		j := i
		for is(j, MdRemoved) {
			j++
		}
		k := j
		for is(k, MdAdded) {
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
				out = append(out, MdLine{Pair: lines[i+n].Pair, Zipped: true, Beside: lines[j+n].Pair})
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
