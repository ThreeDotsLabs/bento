package codeview

import (
	"slices"
	"sort"
	"strings"
	"time"

	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/crash"
	"github.com/ThreeDotsLabs/bento/internal/markdown"
)

const livePoll = 40 * time.Millisecond

func (l *mdLive) follow() {
	buf := l.st.Buf
	was, n := len(l.lines), buf.LineCount()
	a := 0
	for a < was && a < n && l.lines[a] == buf.Line(a) {
		a++
	}
	end := 0
	for end < was-a && end < n-a && l.lines[was-1-end] == buf.Line(n-1-end) {
		end++
	}
	b := was - end
	now := make([]string, 0, n-end-a)
	for i := a; i < n-end; i++ {
		now = append(now, buf.Line(i))
	}
	by := len(now) - (b - a)
	for a == b && len(now) > 0 && l.shown.to > 0 && b > l.shown.to && l.lines[a-1] == now[len(now)-1] {
		a, b = a-1, b-1
		now = append([]string{l.lines[a]}, now[:len(now)-1]...)
	}
	inside := l.shown.to > 0 && a+1 >= l.shown.from && b <= l.shown.to
	if !inside {
		l.clean()
	}
	l.lines = slices.Replace(l.lines, a, b, now...)
	l.ver = buf.Version()
	if a == b && len(now) == 0 {
		return
	}
	if len(l.doc.Parts) == 0 {
		l.take(readLive(slices.Clone(l.lines), l.ver))
		return
	}
	if inside {
		l.shown.to += by
		if l.stretch(a, b, by) {
			return
		}
		l.dirty = false
	}
	l.reread(a, b, by)
	if len(l.doc.Parts) == 0 {
		l.take(readLive(slices.Clone(l.lines), l.ver))
	}
}

func (l *mdLive) reread(a, b, by int) {
	parts := l.doc.Parts
	lo, hi := a+1, b
	i := sort.Search(len(parts), func(i int) bool { return parts[i].To >= min(lo, hi) })
	j := i + 1
	if i == len(parts) || parts[i].From > min(lo, hi) || max(lo, hi) > parts[i].To {
		i = sort.Search(len(parts), func(i int) bool { return parts[i].To >= lo-1 })
		j = max(i, sort.Search(len(parts), func(i int) bool { return parts[i].From > hi+1 }))
	} else if l.rereadItems(i, min(lo, hi), max(lo, hi), hi, by) {
		return
	}
	from, to := lo, hi
	if i < j {
		from, to = min(lo, parts[i].From), max(hi, parts[j-1].To)
	}
	n := l.doc.Reread(i, j, from, by, strings.Join(l.lines[from-1:to+by], "\n"))
	from, to = partsReach(&l.doc, i, i+n, l.lines)
	l.putRows(from, to-by, by, liveRows(&l.doc, i, i+n, l.lines))
}

func (l *mdLive) rereadItems(p, lo, hi, last, by int) bool {
	part := l.doc.Parts[p]
	if part.End != part.First+1 || l.doc.Blocks[part.First].Kind != markdown.List {
		return false
	}
	items := l.doc.Blocks[part.First].Items
	of := func(line int) int {
		return max(sort.Search(len(items), func(i int) bool { return items[i].From > line })-1, 0)
	}
	i, j := of(lo), of(max(lo, min(hi, last)))+1
	from, to := items[i].From, part.To
	if j < len(items) {
		to = items[j].From - 1
	}
	if end := part.To + by; from > lo || end < part.From || max(lo, hi) >= part.To && strings.TrimSpace(l.lines[end-1]) == "" {
		return false
	}
	was := len(items)
	n, ok := l.doc.RereadItems(p, i, j, by, strings.Join(l.lines[from-1:to+by], "\n"))
	if !ok && i > 0 {
		i--
		from = items[i].From
		n, ok = l.doc.RereadItems(p, i, j, by, strings.Join(l.lines[from-1:to+by], "\n"))
	}
	if !ok {
		return false
	}
	list := &l.doc.Blocks[l.doc.Parts[p].First]
	var rows []MdRow
	for k := i; k < i+n; k++ {
		one := *list
		one.Items = list.Items[k : k+1]
		end := part.To + by
		if k+1 < len(list.Items) {
			end = list.Items[k+1].From - 1
		}
		fillBlock(&one, end, l.lines)
		fillEmptyItems([]markdown.Block{one})
		of := MdRowsOf([]markdown.Block{one})
		of[0].Block, of[0].index = *list, k
		rows = append(rows, of...)
	}
	l.putRows(from, to, by, rows)
	if len(list.Items) != was || by != 0 {
		k := 0
		for r := sort.Search(len(l.base), func(r int) bool { return l.base[r].from >= list.Items[0].From }); k < len(list.Items) && r < len(l.base); r++ {
			if row := &l.base[r]; row.Kind == MdRowItem && row.Depth == 0 {
				row.Block, row.index = *list, k
				k++
			}
		}
	}
	return true
}

func (l *mdLive) putRows(from, to, by int, rows []MdRow) {
	i := sort.Search(len(l.base), func(i int) bool { return l.base[i].from >= from })
	j := sort.Search(len(l.base), func(j int) bool { return l.base[j].from > to })
	l.reads++
	l.noteRows(l.base[i:j])
	l.noteRows(rows)
	if by != 0 {
		for k := j; k < len(l.base); k++ {
			l.base[k].shift(by)
		}
		l.moveKept(to, by)
	}
	if by == 0 && len(rows) == j-i && l.asBase() {
		copy(l.base[i:j], rows)
		return
	}
	l.base = slices.Concat(l.base[:i], rows, l.base[j:])
	l.stale = true
}

func (l *mdLive) noteRows(rows []MdRow) {
	for _, r := range rows {
		switch {
		case r.Kind == MdRowBlock && r.Block.Kind == markdown.Heading:
			l.pane.outline.stale = true
		case r.Kind == MdRowCode:
			l.pane.Md.codes = nil
		}
	}
}

func (r *MdRow) shift(by int) {
	r.from += by
	r.to += by
	r.Block.From += by
	r.Block.To += by
	if r.Block.TextLine > 0 {
		r.Block.TextLine += by
	}
	if r.Block.HTMLFrom > 0 {
		r.Block.HTMLFrom += int32(by)
		r.Block.HTMLTo += int32(by)
	}
	if kind, ok := liveMark(r.Block); ok && (kind == markBlank || kind <= markSource) {
		m := &r.Block.Src.Marks[0].Range
		m.Start.Line += by
		m.End.Line += by
	}
}

func (l *mdLive) take(r liveRead) {
	l.doc, l.ver, l.whole, l.read = r.doc, r.ver, r.ver, true
	l.reads++
	l.dirty = false
	if len(r.rows) != len(l.base) || !l.asBase() {
		l.base, l.stale = r.rows, true
		return
	}
	copy(l.base, r.rows)
	l.pane.outline.stale, l.pane.Md.codes = true, nil
}

func (l *mdLive) readWhole(u *CodeView, gtx layout.Context) {
	if !l.holdsRows(gtx) {
		select {
		case r := <-l.result:
			l.reading = false
			if r.ver == l.ver {
				l.take(r)
				l.show()
			}
		default:
		}
	}
	l.drag.fresh = false
	if l.whole == l.ver {
		return
	}
	if l.dueFor != l.ver {
		l.dueFor, l.due = l.ver, gtx.Now.Add(mdRerender)
	}
	switch {
	case l.reading:
		u.WakeAt(gtx.Now.Add(livePoll))
	case gtx.Now.Before(l.due):
		u.WakeAt(l.due)
	default:
		if l.result == nil {
			l.result = make(chan liveRead, 1)
		}
		out, lines, ver := l.result, slices.Clone(l.lines), l.ver
		l.reading = true
		u.WakeAt(gtx.Now.Add(livePoll))
		crash.Go("reading "+l.st.Path, func() { out <- readLive(lines, ver) })
	}
}
