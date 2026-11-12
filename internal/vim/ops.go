package vim

import (
	"sort"
	"strings"
	"unicode"

	"github.com/ThreeDotsLabs/bento/internal/editor/buffer"
)

type opKind int

const (
	opNone opKind = iota
	opDelete
	opChange
	opYank
	opShiftRight
	opShiftLeft
	opLower
	opUpper
	opToggle
)

const shiftSpaces = 4

type span struct {
	start, end Pos
	lines      bool
	l1, l2     int
	block      bool
	startPos   Pos
	none       bool
}

func (s span) lineRange() (int, int) {
	if s.lines {
		return s.l1, s.l2
	}
	l2 := s.end.Line
	if s.end.Col == 0 && l2 > s.start.Line {
		l2--
	}
	return s.start.Line, l2
}

func toSpan(d *doc, op opKind, a, b Pos, inclusive, linewise bool) span {
	s, e := orderPos(a, b)
	if linewise {
		return span{lines: true, l1: s.Line, l2: e.Line, startPos: s}
	}
	if !inclusive && e.Col == 0 && e.Line > s.Line {
		e.Line--
		if d.inIndent(s) {
			return span{lines: true, l1: s.Line, l2: e.Line, startPos: s}
		}
		e.Col = d.length(e.Line)
		if e.Col > 0 {
			e.Col--
			inclusive = true
		}
	}
	if inclusive {
		e.Col = minInt(e.Col+1, d.length(e.Line))
	} else {
		e.Col = minInt(e.Col, d.length(e.Line))
	}
	if op == opDelete && s.Line != e.Line && d.inIndent(s) && restBlank(d, e) {
		return span{lines: true, l1: s.Line, l2: e.Line, startPos: s}
	}
	return span{start: s, end: e}
}

func restBlank(d *doc, p Pos) bool {
	for _, r := range d.line(p.Line)[minInt(p.Col, d.length(p.Line)):] {
		if !isWhite(r) {
			return false
		}
	}
	return true
}

type fixKind int

const (
	fixNormal fixKind = iota
	fixInsert
	fixFirstNonBlank
)

type curSpec struct {
	at   Pos
	adv  string
	fix  fixKind
	goal int
}

type caretOut struct {
	edits    []buffer.Edit
	cur      curSpec
	text     string
	hasText  bool
	linewise bool
	indent   bool
}

func keep(p Pos) caretOut { return caretOut{cur: curSpec{at: p, goal: -1}} }

func (e *Engine) runMotion(fn motionFn, arg rune) {
	m := e.motionCtx(arg)
	switch {
	case e.op != nil:
		op := e.op.op
		e.operate(func(d *doc, s buffer.Selection) span {
			r := fn(m, d, s.Head, s.Goal)
			if !r.ok {
				return span{none: true}
			}
			return toSpan(d, op, s.Head, r.pos, r.inclusive, r.linewise)
		})
	case isVisual(e.mode):
		e.visualMove(fn, m)
		e.complete(false)
	default:
		d := e.doc()
		sels := e.carets(d)
		for i, s := range sels {
			if r := fn(m, d, s.Head, s.Goal); r.ok {
				p := d.clampNormal(r.pos)
				sels[i] = buffer.Selection{Anchor: p, Head: p, Goal: r.goal}
			}
		}
		e.setCarets(sels)
		e.complete(false)
	}
}

func (e *Engine) runObject(obj objectFn) {
	m := e.motionCtx(0)
	if isVisual(e.mode) {
		e.visualObject(obj, m)
		e.complete(false)
		return
	}
	op := e.op.op
	e.operate(func(d *doc, s buffer.Selection) span {
		r := obj(m, d, s.Head, nil)
		if !r.ok {
			return span{none: true}
		}
		return toSpan(d, op, r.start, r.end, r.inclusive, r.linewise)
	})
}

func (e *Engine) runLine() {
	count := e.count()
	e.operate(func(d *doc, s buffer.Selection) span {
		l1 := s.Head.Line
		if count > 1 && l1 >= d.last() {
			return span{none: true}
		}
		return span{lines: true, l1: l1, l2: minInt(l1+count-1, d.last()), startPos: s.Head}
	})
}

func (e *Engine) operate(get func(d *doc, s buffer.Selection) span) {
	d := e.doc()
	sels := e.carets(d)
	spans := make([]span, len(sels))
	froms := make([]Pos, len(sels))
	for i, s := range sels {
		spans[i], froms[i] = get(d, s), s.Head
	}
	e.applyOp(d, e.op.op, spans, froms, 1)
}

func (e *Engine) applyOp(d *doc, op opKind, spans []span, froms []Pos, times int) {
	if op == opDelete || op == opChange {
		uniteLines(spans)
	}
	outs := make([]caretOut, len(spans))
	any := false
	for i, sp := range spans {
		if sp.none {
			outs[i] = keep(froms[i])
			continue
		}
		any = true
		outs[i] = opOut(d, op, sp, times)
	}
	if !any {
		e.clearPending()
		return
	}
	if op == opDelete || op == opChange || op == opYank {
		e.writeReg(e.reg, regFrom(outs, spans), op == opYank)
	}
	e.commit(outs)
	if op == opChange {
		e.mode = Insert
		for _, o := range outs {
			e.ins.autoIndent = e.ins.autoIndent || o.indent
		}
	}
	e.complete(op != opYank)
}

func uniteLines(spans []span) {
	idx := make([]int, 0, len(spans))
	for i, sp := range spans {
		if sp.lines && !sp.none {
			idx = append(idx, i)
		}
	}
	sort.Slice(idx, func(a, b int) bool { return spans[idx[a]].l1 < spans[idx[b]].l1 })
	for k := 1; k < len(idx); k++ {
		cur, prev := &spans[idx[k]], &spans[idx[k-1]]
		if cur.l1 > prev.l2+1 {
			continue
		}
		cur.l1 = prev.l1
		cur.l2 = maxInt(cur.l2, prev.l2)
		cur.startPos = prev.startPos
		prev.none = true
	}
}

func opOut(d *doc, op opKind, sp span, times int) caretOut {
	switch op {
	case opDelete:
		return deleteOut(d, sp)
	case opChange:
		return changeOut(d, sp)
	case opYank:
		return yankOut(d, sp)
	case opShiftRight, opShiftLeft:
		return shiftOut(d, sp, op == opShiftRight, times)
	default:
		return caseOut(d, sp, op)
	}
}

func deleteOut(d *doc, sp span) caretOut {
	if !sp.lines {
		return caretOut{
			edits:   []buffer.Edit{{Range: buffer.Range{Start: sp.start, End: sp.end}}},
			cur:     curSpec{at: sp.start, goal: -1},
			text:    d.slice(sp.start, sp.end),
			hasText: true,
		}
	}
	at := Pos{Line: sp.l1}
	var r buffer.Range
	switch {
	case sp.l2 < d.last():
		r = buffer.Range{Start: Pos{Line: sp.l1}, End: Pos{Line: sp.l2 + 1}}
	case sp.l1 > 0:
		r = buffer.Range{Start: Pos{Line: sp.l1 - 1, Col: d.length(sp.l1 - 1)}, End: Pos{Line: sp.l2, Col: d.length(sp.l2)}}
		at = Pos{Line: sp.l1 - 1}
	default:
		r = buffer.Range{End: Pos{Line: sp.l2, Col: d.length(sp.l2)}}
	}
	return caretOut{
		edits:    []buffer.Edit{{Range: r}},
		cur:      curSpec{at: at, fix: fixFirstNonBlank, goal: -1},
		text:     d.linesText(sp.l1, sp.l2),
		hasText:  true,
		linewise: true,
	}
}

func changeOut(d *doc, sp span) caretOut {
	if !sp.lines {
		o := deleteOut(d, sp)
		o.cur.fix = fixInsert
		return o
	}
	ind := d.indent(sp.l1)
	r := buffer.Range{Start: Pos{Line: sp.l1}, End: Pos{Line: sp.l2, Col: d.length(sp.l2)}}
	return caretOut{
		edits:    []buffer.Edit{{Range: r, Text: ind}},
		cur:      curSpec{at: Pos{Line: sp.l1}, adv: ind, fix: fixInsert, goal: -1},
		text:     d.linesText(sp.l1, sp.l2),
		hasText:  true,
		linewise: true,
		indent:   ind != "",
	}
}

func yankOut(d *doc, sp span) caretOut {
	if !sp.lines {
		return caretOut{cur: curSpec{at: sp.start, goal: -1}, text: d.slice(sp.start, sp.end), hasText: true}
	}
	at := sp.startPos
	return caretOut{cur: curSpec{at: at, goal: -1}, text: d.linesText(sp.l1, sp.l2), hasText: true, linewise: true}
}

func shiftOut(d *doc, sp span, right bool, times int) caretOut {
	l1, l2 := sp.lineRange()
	var edits []buffer.Edit
	for l := l1; l <= l2; l++ {
		if right {
			if d.length(l) > 0 {
				edits = append(edits, buffer.Edit{Range: buffer.Range{Start: Pos{Line: l}, End: Pos{Line: l}}, Text: strings.Repeat("\t", times)})
			}
			continue
		}
		if n := outdentWidth(d.line(l), times); n > 0 {
			edits = append(edits, buffer.Edit{Range: buffer.Range{Start: Pos{Line: l}, End: Pos{Line: l, Col: n}}})
		}
	}
	return caretOut{edits: edits, cur: curSpec{at: Pos{Line: l1}, fix: fixFirstNonBlank, goal: -1}}
}

func outdentWidth(l []rune, times int) int {
	i := 0
	for u := 0; u < times && i < len(l); u++ {
		if l[i] == '\t' {
			i++
			continue
		}
		n := 0
		for i < len(l) && l[i] == ' ' && n < shiftSpaces {
			i++
			n++
		}
		if n == 0 {
			break
		}
		if n < shiftSpaces && i < len(l) && l[i] == '\t' {
			i++
		}
	}
	return i
}

func caseOut(d *doc, sp span, op opKind) caretOut {
	a, b := sp.start, sp.end
	fix := fixNormal
	if sp.lines {
		a, b = Pos{Line: sp.l1}, Pos{Line: sp.l2, Col: d.length(sp.l2)}
	}
	text := d.slice(a, b)
	out := caretOut{cur: curSpec{at: a, fix: fix, goal: -1}}
	if changed := changeCase(text, op); changed != text {
		out.edits = []buffer.Edit{{Range: buffer.Range{Start: a, End: b}, Text: changed}}
	}
	return out
}

func changeCase(s string, op opKind) string {
	return strings.Map(func(r rune) rune {
		switch {
		case op == opLower:
			return unicode.ToLower(r)
		case op == opUpper:
			return unicode.ToUpper(r)
		case unicode.IsUpper(r):
			return unicode.ToLower(r)
		default:
			return unicode.ToUpper(r)
		}
	}, s)
}

func (e *Engine) commit(outs []caretOut) {
	var all []buffer.Edit
	for _, o := range outs {
		all = append(all, o.edits...)
	}
	all = mergeEdits(all)
	if len(all) > 0 {
		e.beginChange()
	}
	e.place(all, outs)
}

func (e *Engine) place(all []buffer.Edit, outs []caretOut) {
	if len(all) > 0 {
		e.t.Edit(all)
	}
	d := e.doc()
	sels := make([]buffer.Selection, 0, len(outs))
	for _, o := range outs {
		p := advance(mapPos(o.cur.at, all), o.cur.adv)
		switch o.cur.fix {
		case fixInsert:
			p = d.clampInsert(p)
		case fixFirstNonBlank:
			p.Line = clampInt(p.Line, 0, d.last())
			p = Pos{Line: p.Line, Col: d.firstNonBlank(p.Line)}
		default:
			p = d.clampNormal(p)
		}
		sels = append(sels, buffer.Selection{Anchor: p, Head: p, Goal: o.cur.goal})
	}
	e.setCarets(sels)
}

func mergeEdits(edits []buffer.Edit) []buffer.Edit {
	if len(edits) < 2 {
		return edits
	}
	sort.SliceStable(edits, func(i, j int) bool {
		a, b := edits[i].Range, edits[j].Range
		if a.Start != b.Start {
			return a.Start.Less(b.Start)
		}
		return a.End.Less(b.End)
	})
	out := []buffer.Edit{edits[0]}
	for _, ed := range edits[1:] {
		last := &out[len(out)-1]
		if ed.Range.Start.Less(last.Range.End) || ed.Range.Start == last.Range.Start {
			if last.Range.End.Less(ed.Range.End) {
				last.Range.End = ed.Range.End
			}
			if ed.Text != last.Text {
				last.Text += ed.Text
			}
			continue
		}
		out = append(out, ed)
	}
	return out
}

func mapPos(p Pos, edits []buffer.Edit) Pos {
	for i := len(edits) - 1; i >= 0; i-- {
		s, en := edits[i].Range.Start, edits[i].Range.End
		if !s.Less(p) {
			continue
		}
		if p.Less(en) {
			p = s
			continue
		}
		textEnd := advance(s, edits[i].Text)
		if p.Line == en.Line {
			p = Pos{Line: textEnd.Line, Col: textEnd.Col + p.Col - en.Col}
		} else {
			p.Line += textEnd.Line - en.Line
		}
	}
	return p
}

func advance(p Pos, text string) Pos {
	for _, r := range text {
		if r == '\n' {
			p = Pos{Line: p.Line + 1}
		} else {
			p.Col++
		}
	}
	return p
}
