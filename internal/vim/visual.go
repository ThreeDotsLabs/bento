package vim

import (
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/editor/buffer"
)

type visSel struct {
	anchor, head Pos
	goal         int
}

type lastVisual struct {
	mode Mode
	vis  []visSel
}

func cmdVisual(m Mode) func(*cmdCtx) {
	return func(c *cmdCtx) {
		e := c.e
		d := e.doc()
		switch {
		case e.mode == m:
			e.exitVisual()
		case isVisual(e.mode):
			e.mode = m
			if m == VisualBlock {
				e.vis = e.vis[:1]
			}
			e.pushVisual(d)
		default:
			sels := e.carets(d)
			if m == VisualBlock {
				sels = sels[:1]
			}
			e.vis = nil
			for _, s := range sels {
				e.vis = append(e.vis, visSel{anchor: s.Head, head: s.Head, goal: s.Goal})
			}
			e.mode = m
			e.pushVisual(d)
		}
		e.complete(false)
	}
}

func cmdReselect(c *cmdCtx) {
	e := c.e
	if e.lastVis == nil {
		e.complete(false)
		return
	}
	d := e.doc()
	e.mode = e.lastVis.mode
	e.vis = nil
	for _, v := range e.lastVis.vis {
		e.vis = append(e.vis, visSel{anchor: clampVisual(d, v.anchor, v.goal), head: clampVisual(d, v.head, v.goal), goal: v.goal})
	}
	e.pushVisual(d)
	e.complete(false)
}

func cmdSwapEnds(c *cmdCtx) {
	e := c.e
	for i := range e.vis {
		v := &e.vis[i]
		v.anchor, v.head = v.head, v.anchor
		v.goal = -1
	}
	e.pushVisual(e.doc())
	e.complete(false)
}

func clampVisual(d *doc, p Pos, goal int) Pos {
	p.Line = clampInt(p.Line, 0, d.last())
	n := d.length(p.Line)
	if goal >= maxGoal {
		p.Col = n
	} else {
		p.Col = clampInt(p.Col, 0, maxInt(n-1, 0))
	}
	return p
}

func (e *Engine) pushVisual(d *doc) {
	var sels []buffer.Selection
	switch e.mode {
	case Visual:
		for _, v := range e.vis {
			if v.head.Less(v.anchor) {
				sels = append(sels, buffer.Selection{Anchor: d.next(v.anchor), Head: v.head, Goal: v.goal})
			} else {
				sels = append(sels, buffer.Selection{Anchor: v.anchor, Head: d.next(v.head), Goal: v.goal})
			}
		}
	case VisualLine:
		for _, v := range e.vis {
			a, h := v.anchor.Line, v.head.Line
			if h >= a {
				sels = append(sels, buffer.Selection{Anchor: Pos{Line: a}, Head: Pos{Line: h, Col: d.length(h)}, Goal: v.goal})
			} else {
				sels = append(sels, buffer.Selection{Anchor: Pos{Line: a, Col: d.length(a)}, Head: Pos{Line: h}, Goal: v.goal})
			}
		}
	case VisualBlock:
		v := e.vis[0]
		for _, sp := range e.blockSpans(d, true) {
			if v.head.Col < v.anchor.Col && v.goal < maxGoal {
				sels = append(sels, buffer.Selection{Anchor: sp.end, Head: sp.start, Goal: v.goal})
			} else {
				sels = append(sels, buffer.Selection{Anchor: sp.start, Head: sp.end, Goal: v.goal})
			}
		}
	}
	e.visPushed = sels
	e.t.SetSelections(sels)
}

func (e *Engine) syncVisual() {
	if !isVisual(e.mode) {
		return
	}
	cur := e.t.Selections()
	if sameSelections(cur, e.visPushed) {
		return
	}
	e.deriveVisual(cur)
	e.mode = Visual
	e.visPushed = cur
}

func sameSelections(a, b []buffer.Selection) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].Anchor != b[i].Anchor || a[i].Head != b[i].Head {
			return false
		}
	}
	return true
}

func (e *Engine) deriveVisual(sels []buffer.Selection) {
	d := e.doc()
	e.vis = nil
	for _, s := range sels {
		a, h := s.Anchor, s.Head
		switch {
		case a == h:
		case a.Less(h):
			h = d.prev(h)
		default:
			a = d.prev(a)
		}
		e.vis = append(e.vis, visSel{anchor: a, head: h, goal: s.Goal})
	}
	if len(e.vis) == 0 {
		e.vis = []visSel{{goal: -1}}
	}
}

func (e *Engine) exitVisual() {
	e.saveVisual()
	d := e.doc()
	var out []buffer.Selection
	for _, v := range e.vis {
		p := d.clampNormal(v.head)
		out = append(out, buffer.Selection{Anchor: p, Head: p, Goal: v.goal})
	}
	e.mode = Normal
	e.vis, e.visPushed = nil, nil
	e.setCarets(out)
}

func (e *Engine) saveVisual() {
	if isVisual(e.mode) && len(e.vis) > 0 {
		e.lastVis = &lastVisual{mode: e.mode, vis: append([]visSel(nil), e.vis...)}
	}
}

func (e *Engine) visualMove(fn motionFn, m *motionCtx) {
	d := e.doc()
	for i := range e.vis {
		v := &e.vis[i]
		if r := fn(m, d, v.head, v.goal); r.ok {
			v.head = clampVisual(d, r.pos, r.goal)
			v.goal = r.goal
		}
	}
	e.pushVisual(d)
}

func (e *Engine) visualObject(obj objectFn, m *motionCtx) {
	if e.mode == VisualBlock {
		return
	}
	d := e.doc()
	for i := range e.vis {
		v := &e.vis[i]
		r := obj(m, d, v.head, v)
		if !r.ok {
			continue
		}
		switch {
		case r.linewise:
			e.mode = VisualLine
		case e.mode == VisualLine:
			e.mode = Visual
		}
		if !r.keepAnchor {
			v.anchor = r.start
		}
		v.head, v.goal = r.head, -1
	}
	e.pushVisual(d)
}

func (e *Engine) blockCorners() (top, bot, c1, c2 int, dollar bool) {
	v := e.vis[0]
	top, bot = v.anchor.Line, v.head.Line
	if bot < top {
		top, bot = bot, top
	}
	c1, c2 = v.anchor.Col, v.head.Col
	if c2 < c1 {
		c1, c2 = c2, c1
	}
	return top, bot, c1, c2, v.goal >= maxGoal
}

func (e *Engine) blockSpans(d *doc, show bool) []span {
	top, bot, c1, c2, dollar := e.blockCorners()
	var out []span
	for l := top; l <= bot; l++ {
		n := d.length(l)
		if n <= c1 && !(show && l == e.vis[0].head.Line) {
			continue
		}
		end := minInt(c2+1, n)
		if dollar {
			end = n
		}
		s := minInt(c1, n)
		out = append(out, span{start: Pos{Line: l, Col: s}, end: Pos{Line: l, Col: maxInt(end, s)}, block: true})
	}
	return out
}

func (e *Engine) visualSpans(d *doc) []span {
	var out []span
	switch e.mode {
	case VisualBlock:
		return e.blockSpans(d, false)
	case VisualLine:
		for _, v := range e.vis {
			l1, l2 := v.anchor.Line, v.head.Line
			if l2 < l1 {
				l1, l2 = l2, l1
			}
			start := Pos{Line: l1}
			if v.head.Line == l1 {
				start = v.head
			}
			out = append(out, span{lines: true, l1: l1, l2: l2, startPos: start})
		}
	default:
		for _, v := range e.vis {
			lo, hi := orderPos(v.anchor, v.head)
			hi.Col = minInt(hi.Col, d.length(hi.Line))
			out = append(out, span{start: lo, end: d.next(hi)})
		}
	}
	return out
}

func (e *Engine) visualOperator(op opKind, count int) {
	d := e.doc()
	spans := e.visualSpans(d)
	froms := make([]Pos, len(spans))
	for i, sp := range spans {
		froms[i] = sp.start
	}
	mode := e.mode
	var corner Pos
	if mode == VisualBlock {
		top, _, c1, _, _ := e.blockCorners()
		corner = Pos{Line: top, Col: c1}
	}
	rec := e.visualRecord(op, d, spans)
	prev := e.last
	e.saveVisual()
	e.mode = Normal
	e.vis, e.visPushed = nil, nil
	times := 1
	if op == opShiftRight || op == opShiftLeft {
		times = count
	}
	if len(spans) == 0 {
		e.setCarets([]buffer.Selection{buffer.Caret(d.clampNormal(corner))})
		e.clearPending()
		return
	}
	e.applyOp(d, op, spans, froms, times)
	if mode == VisualBlock {
		if e.mode == Insert {
			e.ins.block = &corner
		} else {
			e.setCarets([]buffer.Selection{buffer.Caret(e.doc().clampNormal(corner))})
		}
	}
	if e.replaying {
		return
	}
	e.last = prev
	if rec != nil {
		e.remember(rec)
	} else if e.mode == Insert {
		e.rec = nil
	}
}

func (e *Engine) visualRecord(op opKind, d *doc, spans []span) *change {
	if op == opYank || len(spans) != 1 {
		return nil
	}
	keys := opKeysOf(op)
	sp := spans[0]
	switch {
	case sp.lines || op == opShiftRight || op == opShiftLeft:
		l1, l2 := sp.lineRange()
		return &change{reg: e.reg, count: l2 - l1 + 1, keys: ParseKeys(keys + keys[len(keys)-1:])}
	case sp.block || sp.start.Line != sp.end.Line:
		return nil
	}
	return &change{reg: e.reg, count: sp.end.Col - sp.start.Col, keys: ParseKeys(keys + "l")}
}

func opKeysOf(op opKind) string {
	for i := range table {
		if table[i].Kind == KindOperator && table[i].op == op {
			return table[i].Keys
		}
	}
	return ""
}

func cmdVisualOp(op opKind, linewise bool) func(*cmdCtx) {
	return func(c *cmdCtx) {
		e := c.e
		if linewise {
			if e.mode == VisualBlock && (op == opDelete || op == opChange) {
				e.vis[0].goal = maxGoal
			} else {
				e.mode = VisualLine
			}
		}
		e.visualOperator(op, c.count)
	}
}

func cmdVisualJoin(c *cmdCtx) {
	e := c.e
	d := e.doc()
	spans := e.visualSpans(d)
	e.saveVisual()
	e.mode = Normal
	e.vis, e.visPushed = nil, nil
	var outs []caretOut
	for _, sp := range spans {
		l1, l2 := sp.lineRange()
		if l2 == l1 {
			l2++
		}
		if l2 > d.last() {
			outs = append(outs, keep(Pos{Line: l1}))
			continue
		}
		outs = append(outs, joinOut(d, l1, l2))
	}
	e.commit(outs)
	e.complete(false)
}

func cmdVisualReplace(c *cmdCtx) {
	e := c.e
	d := e.doc()
	spans := e.visualSpans(d)
	e.saveVisual()
	e.mode = Normal
	e.vis, e.visPushed = nil, nil
	var outs []caretOut
	for _, sp := range spans {
		a, b := sp.start, sp.end
		if sp.lines {
			a, b = Pos{Line: sp.l1}, Pos{Line: sp.l2, Col: d.length(sp.l2)}
		}
		rs := []rune(d.slice(a, b))
		for i, r := range rs {
			if r != '\n' {
				rs[i] = c.arg
			}
		}
		outs = append(outs, caretOut{edits: []buffer.Edit{{Range: buffer.Range{Start: a, End: b}, Text: string(rs)}}, cur: curSpec{at: a, goal: -1}})
	}
	e.commit(outs)
	e.complete(false)
}

func cmdVisualPut(swap bool) func(*cmdCtx) {
	return func(c *cmdCtx) {
		e := c.e
		reg := e.readReg(e.reg)
		if reg == nil {
			e.t.Notify("E353: Nothing in register")
			e.clearPending()
			return
		}
		d := e.doc()
		spans := e.visualSpans(d)
		e.saveVisual()
		e.mode = Normal
		e.vis, e.visPushed = nil, nil
		outs := make([]caretOut, len(spans))
		old := make([]caretOut, len(spans))
		for i, sp := range spans {
			old[i] = deleteOut(d, sp)
			outs[i] = replaceOut(d, sp, reg.part(i, len(spans)), reg.linewise)
		}
		if swap {
			e.writeReg(e.reg, regFrom(old, spans), false)
		}
		e.commit(outs)
		e.complete(false)
	}
}

func replaceOut(d *doc, sp span, text string, linewise bool) caretOut {
	trimmed := text
	if linewise {
		trimmed = text[:len(text)-1]
	}
	if sp.lines {
		r := buffer.Range{Start: Pos{Line: sp.l1}, End: Pos{Line: sp.l2, Col: d.length(sp.l2)}}
		return caretOut{edits: []buffer.Edit{{Range: r, Text: trimmed}}, cur: curSpec{at: r.Start, fix: fixFirstNonBlank, goal: -1}}
	}
	r := buffer.Range{Start: sp.start, End: sp.end}
	if linewise {
		return caretOut{edits: []buffer.Edit{{Range: r, Text: "\n" + text}}, cur: curSpec{at: r.Start, adv: "\n", fix: fixFirstNonBlank, goal: -1}}
	}
	cur := curSpec{at: r.Start, goal: -1}
	if rs := []rune(text); len(rs) > 0 && !strings.Contains(text, "\n") {
		cur.adv = string(rs[:len(rs)-1])
	}
	return caretOut{edits: []buffer.Edit{{Range: r, Text: text}}, cur: cur}
}

func cmdVisualInsert(appendMode bool) func(*cmdCtx) {
	return func(c *cmdCtx) {
		e := c.e
		d := e.doc()
		var sels []buffer.Selection
		var corner *Pos
		if e.mode == VisualBlock {
			top, bot, c1, c2, dollar := e.blockCorners()
			corner = &Pos{Line: top, Col: c1}
			for l := top; l <= bot; l++ {
				n := d.length(l)
				switch {
				case appendMode && dollar:
					sels = append(sels, buffer.Caret(Pos{Line: l, Col: n}))
				case appendMode:
					sels = append(sels, buffer.Caret(Pos{Line: l, Col: minInt(c2+1, n)}))
				case n > c1:
					sels = append(sels, buffer.Caret(Pos{Line: l, Col: c1}))
				}
			}
		} else {
			for _, sp := range e.visualSpans(d) {
				p := sp.start
				if sp.lines {
					p = Pos{Line: sp.l1}
					if appendMode {
						p = Pos{Line: sp.l2, Col: d.length(sp.l2)}
					}
				} else if appendMode {
					p = sp.end
				}
				sels = append(sels, buffer.Caret(p))
			}
		}
		e.saveVisual()
		e.vis, e.visPushed = nil, nil
		e.mode = Normal
		if len(sels) == 0 {
			e.complete(false)
			return
		}
		e.beginChange()
		e.setCarets(sels)
		e.mode = Insert
		e.ins.block = corner
		e.complete(false)
	}
}
