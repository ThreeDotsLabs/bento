package vim

type objRes struct {
	start, end Pos
	inclusive  bool
	linewise   bool
	ok         bool
	head       Pos
	keepAnchor bool
}

type objectFn func(m *motionCtx, d *doc, from Pos, v *visSel) objRes

func objWord(big, include bool) objectFn {
	return func(m *motionCtx, d *doc, from Pos, v *visSel) objRes {
		c := &cur{d: d, p: from, big: big}
		count := m.count
		inclusive := true
		includeWhite := false
		extending := v != nil && v.anchor != v.head
		start := from
		if extending {
			start = v.anchor
		} else {
			c.backInLine()
			start = c.p
			if (c.cls() == 0) == include {
				if !c.endWord(1, true, true) {
					return objRes{}
				}
			} else {
				c.fwdWord(1, true)
				if c.p.Col == 0 {
					c.decl()
				} else {
					c.oneLeft()
				}
				includeWhite = include
			}
			count--
		}
		for ; count > 0; count-- {
			inclusive = true
			if extending && c.p.Less(v.anchor) {
				if c.decl() == -1 {
					return objRes{}
				}
				if include != (c.cls() != 0) {
					if !c.bckWord(1, true) {
						return objRes{}
					}
				} else {
					if !c.bckendWord(1, true) {
						return objRes{}
					}
					c.incl()
				}
				continue
			}
			if c.incl() == -1 {
				return objRes{}
			}
			if include != (c.cls() == 0) {
				if !c.fwdWord(1, true) && count > 1 {
					return objRes{}
				}
				if !c.oneLeft() {
					inclusive = false
				}
			} else if !c.endWord(1, true, true) {
				return objRes{}
			}
		}
		if includeWhite && (c.cls() != 0 || (c.p.Col == 0 && !inclusive)) {
			end := c.p
			c.p = start
			if c.oneLeft() {
				c.backInLine()
				if c.cls() == 0 && c.p.Col > 0 {
					start = c.p
				}
			}
			c.p = end
		}
		return objRes{start: start, end: c.p, inclusive: inclusive, ok: true, head: c.p, keepAnchor: extending}
	}
}

func inIndentAt(d *doc, p Pos) bool {
	l := d.line(p.Line)
	n := 0
	for n < len(l) && (l[n] == ' ' || l[n] == '\t') {
		n++
	}
	return n >= p.Col+1
}

func objBlock(open, close rune, include bool) objectFn {
	return func(m *motionCtx, d *doc, from Pos, v *visSel) objRes {
		c := &cur{d: d, p: from}
		oldStart, oldEnd := from, from
		extending := v != nil && v.anchor != v.head
		switch {
		case !extending:
			if open == '{' {
				for inIndentAt(d, c.p) {
					if c.inc() != 0 {
						break
					}
				}
			}
			if d.char(c.p) == open {
				c.p.Col++
			}
		case v.anchor.Less(v.head):
			oldStart = v.anchor
			c.p = v.anchor
		default:
			oldEnd = v.anchor
		}
		var startPos Pos
		for i := 0; i < m.count; i++ {
			p, ok := findUnmatched(d, c.p, open, close, false)
			if !ok {
				return objRes{}
			}
			c.p, startPos = p, p
		}
		endPos, ok := findUnmatched(d, c.p, open, close, true)
		if !ok {
			return objRes{}
		}
		c.p = endPos
		start := &cur{d: d, p: startPos}
		sol := false
		for !include {
			start.incl()
			sol = c.p.Col == 0
			c.decl()
			for inIndentAt(d, c.p) {
				sol = true
				if c.decl() != 0 {
					break
				}
			}
			if extending && !start.p.Less(oldStart) && !oldEnd.Less(c.p) && start.p != c.p {
				c.p = oldStart
				c.decl()
				p, ok := findUnmatched(d, c.p, open, close, false)
				if !ok {
					return objRes{}
				}
				start.p, c.p = p, p
				ep, ok := findUnmatched(d, c.p, open, close, true)
				if !ok {
					return objRes{}
				}
				c.p = ep
				continue
			}
			break
		}
		r := objRes{start: start.p, ok: true, head: c.p}
		if sol && d.char(c.p) != 0 {
			r.head.Col++
		}
		switch {
		case sol:
			c.incl()
			r.end = c.p
		case !c.p.Less(start.p):
			r.end, r.inclusive = c.p, true
		default:
			r.end = start.p
		}
		return r
	}
}

func isWhite(r rune) bool { return r == ' ' || r == '\t' }

func objQuote(q rune, include bool) objectFn {
	return func(m *motionCtx, d *doc, from Pos, _ *visSel) objRes {
		line := d.line(from.Line)
		colStart := from.Col
		var colEnd int
		if colStart < len(line) && line[colStart] == q {
			first := colStart
			colStart = 0
			for {
				colStart = findNextQuote(line, colStart, q, false)
				if colStart < 0 || colStart > first {
					return objRes{}
				}
				colEnd = findNextQuote(line, colStart+1, q, true)
				if colEnd < 0 {
					return objRes{}
				}
				if colStart <= first && first <= colEnd {
					break
				}
				colStart = colEnd + 1
			}
		} else {
			colStart = findPrevQuote(line, minInt(colStart, len(line)), q)
			if colStart >= len(line) || line[colStart] != q {
				colStart = findNextQuote(line, colStart, q, false)
				if colStart < 0 {
					return objRes{}
				}
			}
			colEnd = findNextQuote(line, colStart+1, q, true)
			if colEnd < 0 {
				return objRes{}
			}
		}
		if include {
			if colEnd+1 < len(line) && isWhite(line[colEnd+1]) {
				for colEnd+1 < len(line) && isWhite(line[colEnd+1]) {
					colEnd++
				}
			} else {
				for colStart > 0 && isWhite(line[colStart-1]) {
					colStart--
				}
			}
		}
		if !include && m.count < 2 {
			colStart++
		}
		r := objRes{start: Pos{Line: from.Line, Col: colStart}, ok: true}
		end := &cur{d: d, p: Pos{Line: from.Line, Col: colEnd}}
		if include || m.count > 1 {
			if end.inc() == 2 {
				r.inclusive = true
			}
		}
		r.end = end.p
		end.dec()
		r.head = end.p
		return r
	}
}

func findNextQuote(line []rune, col int, q rune, escape bool) int {
	for ; col < len(line); col++ {
		switch {
		case escape && line[col] == '\\':
			col++
		case line[col] == q:
			return col
		}
	}
	return -1
}

func findPrevQuote(line []rune, col int, q rune) int {
	for col > 0 {
		col--
		n := 0
		for col-n > 0 && line[col-n-1] == '\\' {
			n++
		}
		if n&1 == 1 {
			col -= n
		} else if line[col] == q {
			break
		}
	}
	return col
}

func objParagraph(include bool) objectFn {
	return func(m *motionCtx, d *doc, from Pos, v *visSel) objRes {
		if v != nil && v.anchor.Line != v.head.Line {
			return extendParagraph(m, d, v, include)
		}
		last := d.last()
		startL := from.Line
		whiteInFront := d.blank(startL)
		for startL > 0 {
			if whiteInFront != d.blank(startL-1) {
				break
			}
			startL--
		}
		endL := startL
		for endL <= last && d.blank(endL) {
			endL++
		}
		endL--
		i := m.count
		if !include && whiteInFront {
			i--
		}
		for i > 0 {
			i--
			if endL == last {
				return objRes{}
			}
			doWhite := false
			if !include {
				doWhite = d.blank(endL + 1)
			}
			if include || !doWhite {
				endL++
				for endL < last && !d.blank(endL+1) {
					endL++
				}
			}
			if i == 0 && whiteInFront && include {
				break
			}
			if include || doWhite {
				for endL < last && d.blank(endL+1) {
					endL++
				}
			}
		}
		if !whiteInFront && !d.blank(endL) && include {
			for startL > 0 && d.blank(startL-1) {
				startL--
			}
		}
		end := Pos{Line: endL}
		return objRes{start: Pos{Line: startL}, end: end, linewise: true, ok: true, head: end}
	}
}

func extendParagraph(m *motionCtx, d *doc, v *visSel, include bool) objRes {
	dir := 1
	edge := d.last()
	if v.head.Line < v.anchor.Line {
		dir, edge = -1, 0
	}
	line := v.head.Line
	for i := m.count; i > 0; i-- {
		if line == edge {
			return objRes{}
		}
		prevWhite := -1
		for t := 0; t < 2; t++ {
			line += dir
			white := 0
			if d.blank(line) {
				white = 1
			}
			if prevWhite == white {
				line -= dir
				break
			}
			for line != edge && d.blank(line+dir) == (white == 1) {
				line += dir
			}
			if !include || line == edge {
				break
			}
			prevWhite = white
		}
	}
	p := Pos{Line: line}
	return objRes{start: v.anchor, end: p, linewise: true, ok: true, head: p, keepAnchor: true}
}
