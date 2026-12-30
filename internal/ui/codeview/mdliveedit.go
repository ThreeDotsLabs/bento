package codeview

import (
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	"gioui.org/io/key"

	"github.com/ThreeDotsLabs/bento/internal/editor/buffer"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/markdown"
)

func (l *mdLive) begin(now time.Time) {
	l.goal, l.reveal = -1, true
	l.st.lastInput = now
}

func (t liveText) inBox(p buffer.Pos) bool {
	if t.item == nil || len(t.item.Marks) == 0 {
		return false
	}
	m := t.item.Marks[len(t.item.Marks)-1]
	return m.Kind == markdown.MarkTask && strictly(m.Range, p)
}

func (l *mdLive) apply(v *EditorPane, u *CodeView, edits []buffer.Edit, kind buffer.EditKind, p buffer.Pos, bias buffer.Bias, now time.Time) {
	if len(edits) == 0 {
		return
	}
	l.st.SetCaret(p)
	v.applyEdits(u, l.st, edits, kind, now)
	l.st.SetCaret(buffer.MapPos(p, edits, bias))
	l.st.Buf.SetSelectionsAfter(l.st.Sels)
}

func (v *EditorPane) liveType(u *CodeView, st *EditorState, text string, now time.Time) {
	l := st.live
	if text == "" {
		return
	}
	l.ready()
	if l.selected() {
		l.begin(now)
		v.typeText(u, st, text, now)
		return
	}
	_, t, p, ok := l.caret()
	if !ok {
		return
	}
	raw := st.Caret()
	if !t.inBox(raw) {
		if l.blankLost(t, p, text) {
			return
		}
		raw = p
	}
	l.begin(now)
	st.SetCaret(raw)
	st.Buf.AsOneStep(func() {
		l.setApart(v, u, t, editKindOf(text), now)
		v.typeText(u, st, text, now)
	})
}

func (l *mdLive) blankLost(t liveText, p buffer.Pos, text string) bool {
	if strings.TrimSpace(text) != "" || t.kind != liveProse && t.kind != liveBlank || t.view(l.st.Buf, p, true).offset(p) > 0 {
		return false
	}
	before := []rune(l.st.Buf.Line(p.Line))[:p.Col]
	return len(before) == 0 || strings.TrimSpace(string(before[len(before)-1])) == ""
}

func (l *mdLive) setApart(v *EditorPane, u *CodeView, t liveText, kind buffer.EditKind, now time.Time) {
	if t.kind != liveBlank || t.item != nil {
		return
	}
	buf, p := l.st.Buf, t.from
	lead := strings.TrimRight(buf.Line(p.Line), " \t")
	underBar := l.goesOnBar(p.Line, p.Line-1)
	joins := func(line int, after bool) bool {
		if line < 0 || line >= buf.LineCount() || strings.Trim(buf.Line(line), "> \t") == "" {
			return false
		}
		if _, t, ok := l.textAt(l.base, line); ok && t.kind == liveHead {
			return after && !strings.HasPrefix(strings.TrimLeft(buf.Line(line), "> \t"), "#")
		}
		if b, ok := coverOf(l.base, line+1); ok {
			indented := b.Kind == markdown.Code && b.HTMLFrom == 0 && b.TextLine == b.From
			if b.Kind == markdown.Code && !(after && indented) || b.Kind == markdown.Rule && !after {
				return false
			}
		}
		return true
	}
	if joins(p.Line+1, true) && !(underBar && l.goesOnBar(p.Line, p.Line+1)) {
		at := buffer.Range{Start: p, End: p}
		l.apply(v, u, []buffer.Edit{{Range: at, Text: "\n" + lead}}, kind, p, buffer.Left, now)
	}
	if joins(p.Line-1, false) && !underBar {
		at := buffer.Pos{Line: p.Line}
		l.apply(v, u, []buffer.Edit{{Range: buffer.Range{Start: at, End: at}, Text: lead + "\n"}}, kind, p, buffer.Right, now)
	}
}

func barLead(line string) (lead string, ok bool) {
	i := strings.IndexFunc(line, func(r rune) bool { return r != ' ' && r != '\t' && r != '>' })
	if i < 0 || line[i] != '|' {
		return "", false
	}
	return line[:i], true
}

func (l *mdLive) goesOnBar(blank, other int) bool {
	buf := l.st.Buf
	if other < 0 || other >= buf.LineCount() {
		return false
	}
	lead, ok := barLead(buf.Line(other))
	if !ok || strings.Count(lead, ">") != strings.Count(buf.Line(blank), ">") {
		return false
	}
	_, t, ok := l.textAt(l.base, other)
	return ok && t.kind == liveProse
}

func (l *mdLive) barReturn(t liveText, p buffer.Pos) (buffer.Edit, bool) {
	line := l.st.Buf.Line(p.Line)
	lead, ok := barLead(line)
	if !ok || t.kind != liveProse || strings.TrimSpace(string([]rune(line)[p.Col:])) != "" {
		return buffer.Edit{}, false
	}
	end := buffer.Pos{Line: p.Line, Col: l.st.Buf.LineLen(p.Line)}
	return buffer.Edit{Range: buffer.Range{Start: end, End: end}, Text: "\n" + lead}, true
}

func (v liveView) cut(a, b int, p buffer.Pos) []buffer.Edit {
	var gone []buffer.Range
	at := 0
	for _, r := range v.runs {
		lo, hi := max(a, at), min(b, at+r.n)
		if lo < hi {
			if r.whole {
				gone = append(gone, r.at)
			} else {
				gone = append(gone, buffer.Range{Start: r.posIn(lo - at), End: r.posIn(hi - at)})
			}
		}
		at += r.n
	}
	for _, s := range v.t.block.Src.Spans {
		if s.Kind == markdown.SpanImage || s.Kind == markdown.SpanComment || strictly(s.Range(), p) {
			continue
		}
		from, to := v.offset(s.Open.Start), v.offset(s.Close.End)
		if from < to && a <= from && to <= b {
			gone = append(gone, s.Range())
		}
	}
	slices.SortFunc(gone, func(x, y buffer.Range) int { return comparePos(x.Start, y.Start) })
	var out []buffer.Edit
	for _, r := range gone {
		if n := len(out); n > 0 && !out[n-1].Range.End.Less(r.Start) {
			if out[n-1].Range.End.Less(r.End) {
				out[n-1].Range.End = r.End
			}
			continue
		}
		out = append(out, buffer.Edit{Range: r})
	}
	return out
}

func (v liveView) wholeAt(p buffer.Pos, dir int) bool {
	for _, r := range v.runs {
		if r.whole && r.n > 0 && (dir > 0 && r.at.Start == p || dir < 0 && r.at.End == p) {
			return true
		}
	}
	return false
}

func (r liveRun) posIn(n int) buffer.Pos {
	at := r.at.Start
	for _, c := range r.text {
		if n == 0 {
			break
		}
		at = posAfter(at, c)
		n--
	}
	return at
}

func (v *EditorPane) liveDelete(u *CodeView, st *EditorState, dir int, word bool, now time.Time) {
	l := st.live
	l.ready()
	if l.selected() {
		l.begin(now)
		v.deleteChar(u, st, dir, now)
		return
	}
	row, t, p, ok := l.caret()
	if !ok {
		return
	}
	l.begin(now)
	kind := buffer.KindDeleteBack
	if dir > 0 {
		kind = buffer.KindDeleteForward
	}
	if word {
		kind = buffer.KindOther
	}
	if dir < 0 && t.inBox(st.Caret()) {
		v.deleteChar(u, st, -1, now)
		return
	}
	if t.kind.written() {
		l.deleteWritten(v, u, t, p, dir, word, now)
		return
	}
	view := t.view(st.Buf, p, true)
	if word {
		view = t.words().view(st.Buf, p, true)
	}
	n, all := view.offset(p), view.runes()
	switch {
	case (dir < 0 && n == 0 || dir > 0 && n == all) && l.deleteBlank(v, u, row, t, p, dir, kind, now):
		return
	case dir < 0 && n == 0:
		l.apply(v, u, l.joinBack(row, t, p), kind, p, buffer.Left, now)
		return
	case dir > 0 && n == all:
		l.apply(v, u, l.joinNext(row, t, p), kind, p, buffer.Left, now)
		return
	case !word && !view.wholeAt(p, dir):
		st.SetCaret(p)
		v.deleteChar(u, st, dir, now)
		return
	}
	m := n + dir
	if word {
		m = wordOffset(view.text(), n, dir)
	}
	l.apply(v, u, view.cut(min(n, m), max(n, m), p), kind, p, buffer.Left, now)
}

func (l *mdLive) deleteBlank(v *EditorPane, u *CodeView, row int, t liveText, p buffer.Pos, dir int, kind buffer.EditKind, now time.Time) bool {
	buf := l.st.Buf
	cut := func(from, to int) {
		r := buffer.Range{Start: buffer.Pos{Line: from, Col: buf.LineLen(from)}, End: buffer.Pos{Line: to, Col: buf.LineLen(to)}}
		l.apply(v, u, []buffer.Edit{{Range: r}}, kind, p, buffer.Left, now)
	}
	if !l.drawnBlank(p.Line) {
		if dir < 0 || t.kind == liveBlank || !l.drawnBlank(t.to.Line+2) {
			return false
		}
		cut(t.to.Line, t.to.Line+1)
		return true
	}
	if dir > 0 {
		if p.Line == buf.LineCount()-1 {
			return true
		}
		next := buffer.Pos{Line: p.Line + 1}
		if _, below, ok := l.next(row, t.start(), 1); ok && below.from.Line == next.Line {
			next = below.from
		}
		gone := []buffer.Edit{{Range: buffer.Range{Start: buffer.Pos{Line: p.Line}, End: buffer.Pos{Line: p.Line + 1}}}}
		l.apply(v, u, gone, kind, p, buffer.Right, now)
		l.st.SetCaret(buffer.MapPos(next, gone, buffer.Right))
		buf.SetSelectionsAfter(l.st.Sels)
		return true
	}
	switch _, above, ok := l.next(row, t.start(), -1); {
	case !ok || above.kind.written() || above.to.Line != p.Line-2:
		if p.Line > 0 {
			cut(p.Line-1, p.Line)
		}
	case p.Line+1 < buf.LineCount() && !l.drawnBlank(p.Line+1):
		cut(p.Line-1, p.Line)
		l.st.SetCaret(above.to)
		buf.SetSelectionsAfter(l.st.Sels)
	default:
		cut(above.to.Line, p.Line)
	}
	return true
}

func (l *mdLive) drawnBlank(line int) bool {
	i := sort.Search(len(l.base), func(i int) bool { return l.base[i].from > line })
	return i < len(l.base) && l.base[i].from == line+1 && l.base[i].isBlank()
}

func (l *mdLive) deleteWritten(v *EditorPane, u *CodeView, t liveText, p buffer.Pos, dir int, word bool, now time.Time) {
	if line := p.Line + dir; dir < 0 && p.Col == 0 || dir > 0 && p.Col == l.st.Buf.LineLen(p.Line) {
		if _, to, ok := l.textAt(l.pane.Md.rows, line); !ok || to.kind != t.kind {
			return
		}
	} else if dir < 0 && p == t.from {
		return
	}
	l.st.SetCaret(p)
	if word {
		v.deleteWord(u, l.st, dir, now)
	} else {
		v.deleteChar(u, l.st, dir, now)
	}
}

func (v *EditorPane) liveDeleteToEnd(u *CodeView, st *EditorState, now time.Time) {
	l := st.live
	l.ready()
	if !l.selected() {
		l.fromCaret()
	}
	l.begin(now)
	v.deleteToLineEdge(u, st, 1, now)
}

func (v *EditorPane) liveLineEdit(u *CodeView, st *EditorState, a keymap.Action, now time.Time) {
	l := st.live
	l.ready()
	if !l.selected() && a != keymap.EditorShrinkSel {
		l.fromCaret()
	}
	l.begin(now)
	switch a {
	case keymap.EditorDuplicate:
		v.duplicate(u, st, now)
	case keymap.EditorDeleteLine:
		v.deleteLines(u, st, now)
	case keymap.EditorMoveLineUp, keymap.EditorMoveStmtUp:
		v.moveLines(u, st, -1, now)
	case keymap.EditorMoveLineDown, keymap.EditorMoveStmtDown:
		v.moveLines(u, st, 1, now)
	case keymap.EditorExtendSel:
		v.extendSelection(u, st)
	case keymap.EditorShrinkSel:
		v.shrinkSelection(st)
	}
}

func (v *EditorPane) liveCut(u *CodeView, st *EditorState, now time.Time) {
	l := st.live
	l.ready()
	if !l.selected() {
		l.fromCaret()
	}
	l.begin(now)
	v.cut(u, st, now)
}

func (v *EditorPane) livePaste(u *CodeView, st *EditorState, text string, now time.Time) {
	l := st.live
	l.ready()
	if !l.selected() {
		l.fromCaret()
	}
	l.begin(now)
	v.paste(u, st, text, now)
}

var (
	liveApartRE  = regexp.MustCompile(`^[\s>]*$`)
	liveMarkerRE = regexp.MustCompile(`^[\s>]*(?:(?:[-*+]|\d{1,9}[.)])[ \t]+)*(?:\[[ xX]\][ \t]*)?(?:#{1,6}[ \t]+)?$`)
)

func (l *mdLive) joinBack(row int, t liveText, p buffer.Pos) []buffer.Edit {
	if t.item != nil && len(t.item.Marks) > 0 {
		return []buffer.Edit{{Range: t.item.Marks[len(t.item.Marks)-1].Range}}
	}
	if len(t.quote) > 0 {
		var out []buffer.Edit
		for _, m := range t.quote {
			if m.Start.Line >= t.from.Line && m.Start.Line <= t.to.Line {
				out = append(out, buffer.Edit{Range: m})
			}
		}
		return out
	}
	_, above, ok := l.next(row, t.start(), -1)
	if !ok || above.kind.written() {
		return nil
	}
	end := above.to
	if above.kind == liveHead && t.kind != liveBlank {
		for _, m := range above.block.Src.Marks {
			switch m.Kind {
			case markdown.MarkUnderline:
				return nil
			case markdown.MarkHeadingEnd:
				end = m.Range.Start
			}
		}
	}
	return l.takeOut(buffer.Range{Start: end, End: p}, liveApartRE, above.to)
}

func (l *mdLive) joinNext(row int, t liveText, p buffer.Pos) []buffer.Edit {
	_, below, ok := l.next(row, t.start(), 1)
	if !ok || below.kind.written() {
		return nil
	}
	to := below.from
	if below.kind == liveHead && t.kind != liveBlank {
		if m := below.block.Src.Marks; len(m) > 0 && m[0].Kind == markdown.MarkHeading {
			to = m[0].Range.End
		}
	}
	return l.takeOut(buffer.Range{Start: p, End: to}, liveMarkerRE, p)
}

func (l *mdLive) takeOut(r buffer.Range, apart *regexp.Regexp, known buffer.Pos) []buffer.Edit {
	if !r.Start.Less(r.End) || !apart.MatchString(l.st.Buf.Slice(buffer.Range{Start: known, End: r.End})) {
		return nil
	}
	return []buffer.Edit{{Range: r}}
}

func (v *EditorPane) liveReturn(u *CodeView, st *EditorState, below bool, now time.Time) {
	l := st.live
	l.ready()
	if l.selected() {
		l.begin(now)
		if below {
			v.newLineBelow(u, st, now)
		} else {
			v.newline(u, st, now)
		}
		return
	}
	_, t, p, ok := l.caret()
	if !ok {
		return
	}
	l.begin(now)
	if below {
		p = t.to
	}
	st.SetCaret(p)
	if t.kind.written() {
		v.newline(u, st, now)
		return
	}
	if t.kind == liveBlank {
		l.endBlank(v, u, t, p, now)
		return
	}
	if e, ok := l.barReturn(t, p); ok {
		l.apply(v, u, []buffer.Edit{e}, buffer.KindOther, e.Range.Start, buffer.Right, now)
		return
	}
	if t.item != nil && l.nextItem(v, u, t, p, now) {
		return
	}
	at := l.splitAt(t, p)
	lead := l.lead(t)
	text := "\n" + strings.TrimRight(lead, " \t") + "\n" + lead
	if !t.from.Less(at.End) {
		l.apply(v, u, []buffer.Edit{{Range: at, Text: text}}, buffer.KindOther, t.from, buffer.Left, now)
		return
	}
	ends := v.applyEdits(u, st, []buffer.Edit{{Range: at, Text: text}}, buffer.KindOther, now)
	st.SetCaret(ends[0])
	st.Buf.SetSelectionsAfter(st.Sels)
}

func (l *mdLive) endBlank(v *EditorPane, u *CodeView, t liveText, p buffer.Pos, now time.Time) {
	buf := l.st.Buf
	if t.item != nil {
		if e, ok := mdListEnter(buf, buffer.Caret(p), true); ok && v.mdSmartLists(u, l.st) {
			l.apply(v, u, []buffer.Edit{e}, buffer.KindOther, p, buffer.Right, now)
			return
		}
		l.apply(v, u, []buffer.Edit{{Range: t.item.Marks[len(t.item.Marks)-1].Range}}, buffer.KindOther, p, buffer.Left, now)
		return
	}
	if strings.Contains(buf.Line(p.Line), ">") {
		whole := buffer.Range{Start: buffer.Pos{Line: p.Line}, End: buffer.Pos{Line: p.Line, Col: buf.LineLen(p.Line)}}
		l.apply(v, u, []buffer.Edit{{Range: whole}}, buffer.KindOther, p, buffer.Left, now)
		return
	}
	l.apply(v, u, []buffer.Edit{{Range: buffer.Range{Start: p, End: p}, Text: "\n"}}, buffer.KindOther, p, buffer.Right, now)
}

func (l *mdLive) nextItem(v *EditorPane, u *CodeView, t liveText, p buffer.Pos, now time.Time) bool {
	if !v.mdSmartLists(u, l.st) || len(t.item.Marks) == 0 {
		return false
	}
	buf := l.st.Buf
	line := t.item.Marks[0].Range.Start.Line
	end := buffer.Pos{Line: line, Col: buf.LineLen(line)}
	e, ok := mdListEnter(buf, buffer.Caret(end), true)
	if !ok || !strings.HasPrefix(e.Text, "\n") {
		return false
	}
	u.mdSmartHint()
	e.Range = l.splitAt(t, p)
	edits := []buffer.Edit{e}
	if !u.State().Settings.Editor.MarkdownNoRenumber {
		edits = append(edits, mdRenumberAfter(buf, buffer.Range{Start: end, End: buffer.Pos{Line: max(e.Range.End.Line, line)}})...)
	}
	ends := v.applyEdits(u, l.st, edits, buffer.KindOther, now)
	l.st.SetCaret(ends[0])
	buf.SetSelectionsAfter(l.st.Sels)
	return true
}

func (l *mdLive) splitAt(t liveText, p buffer.Pos) buffer.Range {
	for _, tile := range t.tiles(l.st.Buf) {
		if _, isBreak := breakHead(l.st.Buf, tile); isBreak && tile.kind == tileAtom && !p.Less(tile.at.Start) && !tile.at.End.Less(p) {
			return tile.at
		}
	}
	at := p
	if t.kind == liveHead {
		text := t.to
		for _, m := range t.block.Src.Marks {
			switch {
			case m.Kind == markdown.MarkHeading && !m.Range.End.Less(p) && p != t.to:
				at = t.from
			case m.Kind == markdown.MarkHeadingEnd:
				text = m.Range.Start
			case m.Kind == markdown.MarkUnderline:
				text = buffer.Pos{Line: m.Range.Start.Line - 1, Col: l.st.Buf.LineLen(m.Range.Start.Line - 1)}
			}
		}
		if at != t.from && !p.Less(text) {
			at = t.to
		}
	}
	return buffer.Range{Start: at, End: at}
}

func (l *mdLive) lead(t liveText) string {
	line := []rune(l.st.Buf.Line(t.from.Line))[:t.from.Col]
	for i, r := range line {
		if r != '>' && r != '\t' {
			line[i] = ' '
		}
	}
	return string(line)
}

func (v *EditorPane) liveTab(u *CodeView, st *EditorState, dir int, now time.Time) {
	l := st.live
	l.ready()
	if l.selected() {
		l.begin(now)
		v.tab(u, st, dir < 0, now)
		return
	}
	_, t, p, ok := l.caret()
	if ok && t.kind == liveOpen {
		l.begin(now)
		st.SetCaret(p)
		v.tab(u, st, dir < 0, now)
		return
	}
	if !ok || t.item == nil || len(t.item.Marks) == 0 || !v.mdSmartLists(u, st) {
		return
	}
	line := t.item.Marks[0].Range.Start.Line
	if _, _, ok := MdItemShift(st.Buf.Line(line), dir); !ok {
		return
	}
	l.begin(now)
	was := st.Buf.LineLen(line)
	st.SetCaret(buffer.Pos{Line: line})
	v.indent(u, st, dir, now)
	if p.Line == line {
		p.Col = max(p.Col+st.Buf.LineLen(line)-was, 0)
	}
	st.SetCaret(p)
	st.Buf.SetSelectionsAfter(st.Sels)
}

func (v *EditorPane) liveStyle(u *CodeView, st *EditorState, a keymap.Action, now time.Time) {
	l := st.live
	l.ready()
	if l.selected() {
		l.begin(now)
		if a == keymap.MarkdownTask {
			v.markdownTask(u, st, now)
		} else {
			v.markdownStyle(u, st, a, now)
		}
		return
	}
	_, t, p, ok := l.caret()
	if !ok {
		return
	}
	l.begin(now)
	st.SetCaret(p)
	if a == keymap.MarkdownTask {
		if !t.kind.written() {
			v.applyKeepingCarets(u, st, MdTaskEdits(st.Buf, []buffer.Selection{buffer.Caret(t.from)}), now)
		}
		return
	}
	st.Buf.AsOneStep(func() {
		l.setApart(v, u, t, buffer.KindOther, now)
		v.markdownStyle(u, st, a, now)
	})
}

func (v *EditorPane) liveEditKey(u *CodeView, st *EditorState, e key.Event, now time.Time) bool {
	shift, cmd := e.Modifiers.Contain(key.ModShift), e.Modifiers.Contain(key.ModCommand)
	word := e.Modifiers.Contain(key.ModAlt)
	switch e.Name {
	case key.NameDeleteBackward, key.NameDeleteForward:
		dir := -1
		if e.Name == key.NameDeleteForward {
			dir = 1
		}
		if cmd && !word && dir > 0 {
			v.liveDeleteToEnd(u, st, now)
			return true
		}
		v.liveDelete(u, st, dir, word, now)
	case key.NameReturn, key.NameEnter:
		v.liveReturn(u, st, shift, now)
	case key.NameTab:
		dir := 1
		if shift {
			dir = -1
		}
		v.liveTab(u, st, dir, now)
	case "X":
		if !cmd {
			return false
		}
		v.liveCut(u, st, now)
	case "V":
		if !cmd {
			return false
		}
		st.wantPaste = true
	case "Z", "Y":
		if !cmd {
			return false
		}
		l := st.live
		l.begin(now)
		l.placed = true
		if shift || e.Name == "Y" {
			v.redo(st)
		} else {
			v.undo(st)
		}
	default:
		return false
	}
	return true
}
