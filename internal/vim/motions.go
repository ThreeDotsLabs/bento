package vim

import "strings"

type motionCtx struct {
	e        *Engine
	count    int
	hasCount bool
	arg      rune
	op       opKind
	visual   bool
}

type mres struct {
	pos       Pos
	inclusive bool
	linewise  bool
	ok        bool
	goal      int
}

type motionFn func(m *motionCtx, d *doc, from Pos, goal int) mres

func at(p Pos) mres { return mres{pos: p, ok: true, goal: -1} }

func (e *Engine) motionCtx(arg rune) *motionCtx {
	m := &motionCtx{e: e, count: e.count(), hasCount: e.rawCount() > 0, arg: arg, visual: isVisual(e.mode)}
	if e.op != nil {
		m.op = e.op.op
	}
	return m
}

func mLeft(m *motionCtx, d *doc, from Pos, _ int) mres {
	if from.Col == 0 {
		return mres{}
	}
	return at(Pos{Line: from.Line, Col: maxInt(minInt(from.Col, d.length(from.Line))-m.count, 0)})
}

func mRight(m *motionCtx, d *doc, from Pos, _ int) mres {
	n := d.length(from.Line)
	limit := maxInt(n-1, 0)
	if m.op != opNone {
		limit = n
	}
	if from.Col >= limit {
		if m.op == opChange && n == 0 {
			return at(from)
		}
		return mres{}
	}
	return at(Pos{Line: from.Line, Col: minInt(from.Col+m.count, limit)})
}

func mDown(m *motionCtx, d *doc, from Pos, goal int) mres {
	if from.Line >= d.last() {
		return mres{}
	}
	return vertical(d, from, minInt(from.Line+m.count, d.last()), goal)
}

func mUp(m *motionCtx, d *doc, from Pos, goal int) mres {
	if from.Line == 0 {
		return mres{}
	}
	return vertical(d, from, maxInt(from.Line-m.count, 0), goal)
}

func mRows(dir int) motionFn {
	return func(m *motionCtx, d *doc, from Pos, goal int) mres {
		if rt, ok := m.e.t.(RowTarget); ok {
			p, g := from, goal
			wraps := true
			for range m.count {
				if p, g, wraps = rt.RowStep(p, dir, g); !wraps {
					break
				}
			}
			if wraps {
				if p == from {
					return mres{}
				}
				return mres{pos: p, ok: true, goal: g}
			}
		}
		var r mres
		if dir > 0 {
			r = mDown(m, d, from, goal)
		} else {
			r = mUp(m, d, from, goal)
		}
		r.linewise = false
		return r
	}
}

func vertical(d *doc, from Pos, line, goal int) mres {
	if goal < 0 {
		goal = from.Col
	}
	return mres{pos: Pos{Line: line, Col: minInt(goal, d.length(line))}, linewise: true, ok: true, goal: goal}
}

func mLineStart(_ *motionCtx, _ *doc, from Pos, _ int) mres { return at(Pos{Line: from.Line}) }

func mFirstNonBlank(_ *motionCtx, d *doc, from Pos, _ int) mres {
	return at(Pos{Line: from.Line, Col: d.firstNonBlank(from.Line)})
}

func countDown(m *motionCtx, d *doc, from Pos) (int, bool) {
	if m.count > 1 && from.Line >= d.last() {
		return 0, false
	}
	return minInt(from.Line+m.count-1, d.last()), true
}

func mLineEnd(m *motionCtx, d *doc, from Pos, _ int) mres {
	line, ok := countDown(m, d, from)
	if !ok {
		return mres{}
	}
	n := d.length(line)
	col := maxInt(n-1, 0)
	if m.visual {
		col = n
	}
	return mres{pos: Pos{Line: line, Col: col}, inclusive: true, ok: true, goal: maxGoal}
}

func mLastNonBlank(m *motionCtx, d *doc, from Pos, _ int) mres {
	line, ok := countDown(m, d, from)
	if !ok {
		return mres{}
	}
	l := d.line(line)
	col := len(l) - 1
	for col > 0 && (l[col] == ' ' || l[col] == '\t') {
		col--
	}
	r := at(Pos{Line: line, Col: maxInt(col, 0)})
	r.inclusive = true
	return r
}

func lineMotion(d *doc, line int) mres {
	line = clampInt(line, 0, d.last())
	return mres{pos: Pos{Line: line, Col: d.firstNonBlank(line)}, linewise: true, ok: true, goal: -1}
}

func mFirstLine(m *motionCtx, d *doc, _ Pos, _ int) mres {
	if m.hasCount {
		return lineMotion(d, m.count-1)
	}
	return lineMotion(d, 0)
}

func mLastLine(m *motionCtx, d *doc, _ Pos, _ int) mres {
	if m.hasCount {
		return lineMotion(d, m.count-1)
	}
	return lineMotion(d, d.last())
}

func mParagraph(forward bool) motionFn {
	return func(m *motionCtx, d *doc, from Pos, _ int) mres {
		dir := -1
		if forward {
			dir = 1
		}
		curr := from.Line
		for count := m.count; count > 0; {
			count--
			didSkip := false
			for first := true; ; first = false {
				if d.length(curr) != 0 {
					didSkip = true
				}
				if !first && didSkip && d.length(curr) == 0 {
					break
				}
				curr += dir
				if curr < 0 || curr > d.last() {
					if count > 0 {
						return mres{}
					}
					curr -= dir
					break
				}
			}
		}
		r := at(Pos{Line: curr})
		if forward && curr == d.last() {
			if n := d.length(curr); n != 0 {
				r.pos.Col = n - 1
				r.inclusive = true
			}
		}
		return r
	}
}

func mMatch(m *motionCtx, d *doc, from Pos, _ int) mres {
	if m.hasCount {
		if m.count > 100 {
			return mres{}
		}
		return lineMotion(d, (m.count*d.n+99)/100-1)
	}
	l := d.line(from.Line)
	for c := from.Col; c < len(l); c++ {
		i := strings.IndexRune("(){}[]", l[c])
		if i < 0 {
			continue
		}
		open, close := rune("(){}[]"[i&^1]), rune("(){}[]"[i|1])
		p, ok := findUnmatched(d, Pos{Line: from.Line, Col: c}, open, close, i&1 == 0)
		if !ok {
			return mres{}
		}
		r := at(p)
		r.inclusive = true
		return r
	}
	return mres{}
}

func findUnmatched(d *doc, p Pos, open, close rune, forward bool) (Pos, bool) {
	c := &cur{d: d, p: p}
	depth := 0
	for {
		var r int
		if forward {
			r = c.inc()
		} else {
			r = c.dec()
		}
		if r == -1 {
			return Pos{}, false
		}
		ch := d.char(c.p)
		want, other := close, open
		if !forward {
			want, other = open, close
		}
		switch ch {
		case other:
			depth++
		case want:
			if depth == 0 {
				return c.p, true
			}
			depth--
		}
	}
}

type findState struct {
	r       rune
	forward bool
	till    bool
	set     bool
}

func mFind(forward, till bool) motionFn {
	return func(m *motionCtx, d *doc, from Pos, _ int) mres {
		m.e.find = findState{r: m.arg, forward: forward, till: till, set: true}
		return searchChar(d, from, m.arg, forward, till, m.count, false)
	}
}

func mRepeatFind(reverse bool) motionFn {
	return func(m *motionCtx, d *doc, from Pos, _ int) mres {
		f := m.e.find
		if !f.set {
			return mres{}
		}
		return searchChar(d, from, f.r, f.forward != reverse, f.till, m.count, true)
	}
}

func searchChar(d *doc, from Pos, c rune, forward, till bool, count int, repeat bool) mres {
	l := d.line(from.Line)
	col := minInt(from.Col, len(l))
	stop := !(repeat && count == 1 && till)
	for ; count > 0; count-- {
		for {
			if forward {
				col++
				if col >= len(l) {
					return mres{}
				}
			} else {
				if col == 0 {
					return mres{}
				}
				col--
			}
			if l[col] == c && stop {
				break
			}
			stop = true
		}
	}
	if till {
		if forward {
			col--
		} else {
			col++
		}
	}
	r := at(Pos{Line: from.Line, Col: col})
	r.inclusive = forward
	return r
}

func mScreen(which byte) motionFn {
	return func(m *motionCtx, d *doc, _ Pos, _ int) mres {
		top, h := m.e.t.Viewport()
		top = clampInt(top, 0, d.last())
		if h < 1 {
			h = 1
		}
		bottom := minInt(top+h-1, d.last())
		var line int
		switch which {
		case 'H':
			line = minInt(top+m.count-1, bottom)
		case 'L':
			line = maxInt(bottom-(m.count-1), top)
		default:
			line = top + (bottom-top)/2
		}
		return lineMotion(d, line)
	}
}

func mWord(big bool) motionFn {
	return func(m *motionCtx, d *doc, from Pos, _ int) mres {
		c := &cur{d: d, p: from, big: big}
		if m.op == opChange && c.cls() != 0 {
			c.endWord(m.count, true, false)
			r := at(c.p)
			r.inclusive = true
			return r
		}
		c.fwdWord(m.count, m.op != opNone)
		return adjustEnd(m, d, from, c.p, false)
	}
}

func adjustEnd(m *motionCtx, d *doc, from, p Pos, inclusive bool) mres {
	if from.Less(p) && p.Col > 0 && d.char(p) == 0 && !m.visual {
		p.Col--
		inclusive = true
	}
	r := at(p)
	r.inclusive = inclusive
	return r
}

func mBack(big bool) motionFn {
	return func(m *motionCtx, d *doc, from Pos, _ int) mres {
		c := &cur{d: d, p: from, big: big}
		if !c.bckWord(m.count, false) && c.p == from {
			return mres{}
		}
		return at(c.p)
	}
}

func mEnd(big bool) motionFn {
	return func(m *motionCtx, d *doc, from Pos, _ int) mres {
		c := &cur{d: d, p: from, big: big}
		c.endWord(m.count, false, false)
		return adjustEnd(m, d, from, c.p, true)
	}
}

func mBackEnd(big bool) motionFn {
	return func(m *motionCtx, d *doc, from Pos, _ int) mres {
		c := &cur{d: d, p: from, big: big}
		if !c.bckendWord(m.count, false) && c.p == from {
			return mres{}
		}
		r := at(c.p)
		r.inclusive = true
		return r
	}
}
