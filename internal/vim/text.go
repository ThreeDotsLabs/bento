package vim

import (
	"strings"
	"unicode"

	"github.com/ThreeDotsLabs/bento/internal/editor/buffer"
)

type Pos = buffer.Pos

const maxGoal = 1 << 30

type doc struct {
	t     Target
	n     int
	lines map[int][]rune
}

func newDoc(t Target) *doc {
	n := t.LineCount()
	if n < 1 {
		n = 1
	}
	return &doc{t: t, n: n, lines: map[int][]rune{}}
}

func (d *doc) last() int { return d.n - 1 }

func (d *doc) line(i int) []rune {
	if i < 0 || i >= d.n {
		return nil
	}
	if l, ok := d.lines[i]; ok {
		return l
	}
	l := []rune(d.t.Line(i))
	d.lines[i] = l
	return l
}

func (d *doc) length(i int) int { return len(d.line(i)) }

func (d *doc) char(p Pos) rune {
	l := d.line(p.Line)
	if p.Col < 0 || p.Col >= len(l) {
		return 0
	}
	return l[p.Col]
}

func (d *doc) slice(a, b Pos) string {
	if !a.Less(b) {
		return ""
	}
	if a.Line == b.Line {
		l := d.line(a.Line)
		return string(l[clampInt(a.Col, 0, len(l)):clampInt(b.Col, 0, len(l))])
	}
	var sb strings.Builder
	l := d.line(a.Line)
	sb.WriteString(string(l[clampInt(a.Col, 0, len(l)):]))
	for i := a.Line + 1; i < b.Line; i++ {
		sb.WriteByte('\n')
		sb.WriteString(string(d.line(i)))
	}
	sb.WriteByte('\n')
	l = d.line(b.Line)
	sb.WriteString(string(l[:clampInt(b.Col, 0, len(l))]))
	return sb.String()
}

func (d *doc) linesText(l1, l2 int) string {
	var sb strings.Builder
	for i := l1; i <= l2; i++ {
		sb.WriteString(string(d.line(i)))
		sb.WriteByte('\n')
	}
	return sb.String()
}

func (d *doc) firstNonBlank(line int) int {
	l := d.line(line)
	for i, r := range l {
		if r != ' ' && r != '\t' {
			return i
		}
	}
	if len(l) == 0 {
		return 0
	}
	return len(l) - 1
}

func (d *doc) indent(line int) string {
	l := d.line(line)
	i := 0
	for i < len(l) && (l[i] == ' ' || l[i] == '\t') {
		i++
	}
	return string(l[:i])
}

func (d *doc) blank(line int) bool {
	for _, r := range d.line(line) {
		if r != ' ' && r != '\t' {
			return false
		}
	}
	return true
}

func (d *doc) inIndent(p Pos) bool {
	l := d.line(p.Line)
	n := 0
	for n < len(l) && (l[n] == ' ' || l[n] == '\t') {
		n++
	}
	return n >= p.Col
}

func (d *doc) clampNormal(p Pos) Pos {
	p.Line = clampInt(p.Line, 0, d.last())
	p.Col = clampInt(p.Col, 0, maxInt(d.length(p.Line)-1, 0))
	return p
}

func (d *doc) clampInsert(p Pos) Pos {
	p.Line = clampInt(p.Line, 0, d.last())
	p.Col = clampInt(p.Col, 0, d.length(p.Line))
	return p
}

func (d *doc) next(p Pos) Pos {
	if p.Col < d.length(p.Line) {
		return Pos{Line: p.Line, Col: p.Col + 1}
	}
	if p.Line < d.last() {
		return Pos{Line: p.Line + 1}
	}
	return p
}

func (d *doc) prev(p Pos) Pos {
	if p.Col > 0 {
		return Pos{Line: p.Line, Col: minInt(p.Col-1, d.length(p.Line))}
	}
	if p.Line > 0 {
		return Pos{Line: p.Line - 1, Col: d.length(p.Line - 1)}
	}
	return p
}

func isWordChar(r rune) bool {
	if r < 0x80 {
		return r == '_' || r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z'
	}
	if r >= 192 && r <= 255 && r != 0xd7 && r != 0xf7 {
		return true
	}
	return unicode.IsLetter(r) || unicode.IsDigit(r)
}

func charClass(r rune, big bool) int {
	if r == 0 || r == ' ' || r == '\t' || r == 0xa0 || (r >= 0x80 && unicode.IsSpace(r)) {
		return 0
	}
	if big {
		return 1
	}
	if isWordChar(r) {
		return 2
	}
	return 1
}

type cur struct {
	d   *doc
	p   Pos
	big bool
}

func (c *cur) cls() int { return charClass(c.d.char(c.p), c.big) }

func (c *cur) inc() int {
	n := c.d.length(c.p.Line)
	if c.p.Col < n {
		c.p.Col++
		if c.p.Col < n {
			return 0
		}
		return 2
	}
	if c.p.Line < c.d.last() {
		c.p = Pos{Line: c.p.Line + 1}
		return 1
	}
	return -1
}

func (c *cur) dec() int {
	if c.p.Col > 0 {
		c.p.Col = minInt(c.p.Col-1, c.d.length(c.p.Line))
		return 0
	}
	if c.p.Line > 0 {
		c.p.Line--
		c.p.Col = c.d.length(c.p.Line)
		return 1
	}
	return -1
}

func (c *cur) incl() int {
	r := c.inc()
	if r >= 1 && c.p.Col > 0 {
		r = c.inc()
	}
	return r
}

func (c *cur) decl() int {
	r := c.dec()
	if r == 1 && c.p.Col > 0 {
		r = c.dec()
	}
	return r
}

func (c *cur) lineEmpty() bool { return c.d.length(c.p.Line) == 0 }

func (c *cur) skipChars(cclass int, forward bool) bool {
	for c.cls() == cclass {
		var r int
		if forward {
			r = c.inc()
		} else {
			r = c.dec()
		}
		if r == -1 {
			return true
		}
	}
	return false
}

func (c *cur) fwdWord(count int, eol bool) bool {
	for count > 0 {
		count--
		sclass := c.cls()
		lastLine := c.p.Line == c.d.last()
		i := c.inc()
		if i == -1 || (i >= 1 && lastLine) {
			return false
		}
		if i >= 1 && eol && count == 0 {
			return true
		}
		if sclass != 0 {
			for c.cls() == sclass {
				i = c.inc()
				if i == -1 || (i >= 1 && eol && count == 0) {
					return true
				}
			}
		}
		for c.cls() == 0 {
			if c.p.Col == 0 && c.lineEmpty() {
				break
			}
			i = c.inc()
			if i == -1 || (i >= 1 && eol && count == 0) {
				return true
			}
		}
	}
	return true
}

func (c *cur) bckWord(count int, stop bool) bool {
	for count > 0 {
		count--
		sclass := c.cls()
		if c.dec() == -1 {
			return false
		}
		finished := false
		if !stop || sclass == c.cls() || sclass == 0 {
			for c.cls() == 0 {
				if c.p.Col == 0 && c.lineEmpty() {
					finished = true
					break
				}
				if c.dec() == -1 {
					return true
				}
			}
			if !finished && c.skipChars(c.cls(), false) {
				return true
			}
		}
		if !finished {
			c.inc()
		}
		stop = false
	}
	return true
}

func (c *cur) endWord(count int, stop, empty bool) bool {
	for count > 0 {
		count--
		sclass := c.cls()
		if c.inc() == -1 {
			return false
		}
		finished := false
		if c.cls() == sclass && sclass != 0 {
			if c.skipChars(sclass, true) {
				return false
			}
		} else if !stop || sclass == 0 {
			for c.cls() == 0 {
				if c.p.Col == 0 && c.lineEmpty() && empty {
					finished = true
					break
				}
				if c.inc() == -1 {
					return false
				}
			}
			if !finished && c.skipChars(c.cls(), true) {
				return false
			}
		}
		if !finished {
			c.dec()
		}
		stop = false
	}
	return true
}

func (c *cur) bckendWord(count int, eol bool) bool {
	for count > 0 {
		count--
		sclass := c.cls()
		i := c.dec()
		if i == -1 {
			return false
		}
		if eol && i == 1 {
			return true
		}
		if sclass != 0 {
			for c.cls() == sclass {
				if i = c.dec(); i == -1 || (eol && i == 1) {
					return true
				}
			}
		}
		for c.cls() == 0 {
			if c.p.Col == 0 && c.lineEmpty() {
				break
			}
			if i = c.dec(); i == -1 || (eol && i == 1) {
				return true
			}
		}
	}
	return true
}

func (c *cur) backInLine() {
	sclass := c.cls()
	for c.p.Col > 0 {
		c.dec()
		if c.cls() != sclass {
			c.inc()
			return
		}
	}
}

func (c *cur) oneLeft() bool {
	if c.p.Col == 0 {
		return false
	}
	c.p.Col--
	return true
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func orderPos(a, b Pos) (Pos, Pos) {
	if b.Less(a) {
		return b, a
	}
	return a, b
}
