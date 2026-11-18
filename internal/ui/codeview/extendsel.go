package codeview

import (
	"path/filepath"
	"slices"
	"strings"
	"unicode"

	"github.com/ThreeDotsLabs/bento/internal/editor/buffer"
	"github.com/ThreeDotsLabs/bento/internal/editor/highlight"
)

type Ladder struct {
	Buf      *buffer.Buffer
	Spans    [][]highlight.Span
	Prose    bool
	Keywords bool

	lines     [][]rune
	lits      [][]literal
	linesDone []bool
	litsDone  []bool
	open      []bool
	inString  bool
}

type literal struct {
	start, end int
	comment    bool
}

type zone struct {
	lo, hi buffer.Pos
	lit    bool
}

func BlockKeywords(path string) bool {
	if IsMarkdownPath(path) {
		return false
	}
	switch strings.ToLower(filepath.Ext(path)) {
	case ".yaml", ".yml", ".json", ".toml", ".ini", ".csv", ".txt", "":
		return false
	}
	return true
}

func Encloses(outer, r buffer.Range) bool {
	return outer != r && !r.Start.Less(outer.Start) && !outer.End.Less(r.End)
}

func (l *Ladder) Step(s buffer.Selection) buffer.Selection {
	buf, r := l.Buf, s.Range()
	var rungs []buffer.Range
	if r.Empty() {
		rungs = append(rungs, l.word(s.Head))
	}
	z := zone{hi: buf.EndPos()}
	lit, comment, inLiteral := l.literalAround(r)
	if inLiteral && (comment && Encloses(lit, r) || lit.Start.Less(r.Start) && r.End.Less(lit.End)) {
		z = zone{lo: lit.Start, hi: lit.End, lit: true}
	}
	l.inString = z.lit && !comment
	if !l.Prose {
		rungs = append(rungs, l.names(r, z)...)
	}
	if inLiteral {
		if !comment {
			if inner, ok := l.stringContents(lit); ok {
				rungs = append(rungs, inner)
			}
		}
		rungs = append(rungs, lit)
	}
	if block, ok := l.commentBlock(r); ok {
		rungs = append(rungs, block)
	}
	open, shut, bracketed := l.enclosing(r, z)
	if bracketed && !l.Prose {
		if el, ok := l.element(r, z, open, shut); ok {
			rungs = append(rungs, el)
		}
	}
	first, last := l.statement(r.Start.Line, r.End.Line)
	rungs = append(rungs,
		buffer.Range{Start: buffer.Pos{Line: first, Col: max(lineIndent(buf, first), 0)}, End: l.lineEnd(last)},
		l.wholeLines(first, last),
	)
	group, grouped := indentGroup(buf, r)
	if grouped {
		group = l.wholeLines(l.statement(group.Start.Line, group.End.Line))
		rungs = append(rungs, group)
	}
	if bracketed && (!l.Prose || grouped && open.Line >= group.Start.Line && shut.Line <= group.End.Line) {
		rungs = append(rungs,
			buffer.Range{Start: buffer.Pos{Line: open.Line, Col: open.Col + 1}, End: shut},
			buffer.Range{Start: open, End: buffer.Pos{Line: shut.Line, Col: shut.Col + 1}},
		)
	}
	if lineIndent(buf, first) >= 0 {
		first, last = l.statement(l.block(first, last))
		rungs = append(rungs, l.wholeLines(first, last), l.wholeLines(l.leading(first), last))
	}
	if grouped {
		base := lineIndent(buf, group.Start.Line)
		for h := group.Start.Line - 1; h >= 0; h-- {
			if in := lineIndent(buf, h); in >= 0 && in < base {
				rungs = append(rungs, l.wholeLines(l.statement(l.block(h, group.End.Line))))
				break
			}
		}
	}
	if l.Prose {
		rungs = append(rungs, mdSections(buf, r)...)
	}
	if z.lit && !comment {
		inside := lit
		if inner, ok := l.stringContents(lit); ok {
			inside = inner
		}
		for i, c := range rungs {
			if c == lit || Encloses(c, lit) {
				continue
			}
			if c.Start.Less(inside.Start) {
				c.Start = inside.Start
			}
			if inside.End.Less(c.End) {
				c.End = inside.End
			}
			rungs[i] = c
		}
	}
	next := buffer.Range{Start: buffer.Pos{}, End: buf.EndPos()}
	for i := len(rungs) - 1; i >= 0; i-- {
		if c := rungs[i]; Encloses(c, r) && !Encloses(c, next) {
			next = c
		}
	}
	if !Encloses(next, r) {
		return s
	}
	return buffer.Selection{Anchor: next.Start, Head: next.End, Goal: -1}
}

func (l *Ladder) word(p buffer.Pos) buffer.Range {
	w := l.Buf.WordAt(p)
	if l.Prose || w.Empty() {
		return w
	}
	operator := func(ch rune) bool {
		return !IsWordRune(ch) && !unicode.IsSpace(ch) && !strings.ContainsRune("()[]{},;\"'`", ch)
	}
	rs := l.runes(p.Line)
	if first := rs[w.Start.Col]; IsWordRune(first) || unicode.IsSpace(first) {
		return w
	}
	op := buffer.Range{Start: p, End: p}
	for op.Start.Col > 0 && operator(rs[op.Start.Col-1]) {
		op.Start.Col--
	}
	for op.End.Col < len(rs) && operator(rs[op.End.Col]) {
		op.End.Col++
	}
	return op
}

func (l *Ladder) runes(line int) []rune {
	if l.lines == nil {
		n := l.Buf.LineCount()
		l.lines, l.linesDone = make([][]rune, n), make([]bool, n)
		l.lits, l.litsDone = make([][]literal, n), make([]bool, n)
	}
	if !l.linesDone[line] {
		l.lines[line], l.linesDone[line] = []rune(l.Buf.Line(line)), true
	}
	return l.lines[line]
}

func (l *Ladder) at(p buffer.Pos) rune {
	if rs := l.runes(p.Line); p.Col < len(rs) {
		return rs[p.Col]
	}
	return '\n'
}

func (l *Ladder) next(p buffer.Pos) (buffer.Pos, bool) {
	if p.Col < len(l.runes(p.Line)) {
		return buffer.Pos{Line: p.Line, Col: p.Col + 1}, true
	}
	if p.Line+1 < l.Buf.LineCount() {
		return buffer.Pos{Line: p.Line + 1}, true
	}
	return p, false
}

func (l *Ladder) prev(p buffer.Pos) (buffer.Pos, bool) {
	if p.Col > 0 {
		return buffer.Pos{Line: p.Line, Col: p.Col - 1}, true
	}
	if p.Line > 0 {
		return buffer.Pos{Line: p.Line - 1, Col: len(l.runes(p.Line - 1))}, true
	}
	return p, false
}

func (l *Ladder) literals(line int) []literal {
	if line >= len(l.Spans) {
		return nil
	}
	rs := l.runes(line)
	if l.litsDone[line] {
		return l.lits[line]
	}
	var out []literal
	for _, sp := range l.Spans[line] {
		comment := sp.Kind == highlight.Comment
		if !comment && sp.Kind != highlight.String && sp.Kind != highlight.Escape {
			continue
		}
		start, end := sp.Start, min(sp.End, len(rs))
		if start >= end {
			continue
		}
		if n := len(out); n > 0 && out[n-1].end == start && out[n-1].comment == comment {
			out[n-1].end = end
			continue
		}
		out = append(out, literal{start: start, end: end, comment: comment})
	}
	out = l.joinInterpolated(rs, out)
	l.lits[line], l.litsDone[line] = out, true
	return out
}

func (l *Ladder) joinInterpolated(rs []rune, lits []literal) []literal {
	out := lits[:0]
	for i := 0; i < len(lits); i++ {
		lit := lits[i]
		quote, lead, ok := stringQuote(rs[lit.start:lit.end])
		if !lit.comment && ok && !(lit.end-lit.start >= lead+len(quote) && slices.Equal(rs[lit.end-len(quote):lit.end], quote)) {
			for j := i + 1; j < len(lits) && !lits[j].comment; j++ {
				if piece := rs[lits[j].start:lits[j].end]; len(piece) >= len(quote) && slices.Equal(piece[len(piece)-len(quote):], quote) {
					lit.end, i = lits[j].end, j
					break
				}
			}
		}
		out = append(out, lit)
	}
	return out
}

func stringQuote(text []rune) (quote []rune, lead int, ok bool) {
	i := 0
	for i < 3 && i < len(text) && unicode.IsLetter(text[i]) {
		i++
	}
	if i >= len(text) || !strings.ContainsRune("\"'`", text[i]) {
		return nil, 0, false
	}
	n := 1
	if i+2 < len(text) && text[i+1] == text[i] && text[i+2] == text[i] {
		n = 3
	}
	return text[i : i+n], i + n, true
}

func (l *Ladder) inComment(p buffer.Pos) bool {
	for _, lit := range l.literals(p.Line) {
		if lit.comment && lit.start <= p.Col && p.Col < lit.end {
			return true
		}
	}
	return false
}

func (l *Ladder) inLiteral(p buffer.Pos) bool {
	for _, lit := range l.literals(p.Line) {
		if lit.start <= p.Col && p.Col < lit.end {
			return true
		}
	}
	return false
}

func (l *Ladder) literalAround(r buffer.Range) (buffer.Range, bool, bool) {
	for _, lit := range l.literals(r.Start.Line) {
		if lit.start > r.Start.Col || r.Start.Col > lit.end {
			continue
		}
		out := buffer.Range{Start: buffer.Pos{Line: r.Start.Line, Col: lit.start}, End: buffer.Pos{Line: r.Start.Line, Col: lit.end}}
		for out.Start.Col == 0 && out.Start.Line > 0 {
			line := out.Start.Line - 1
			above := l.literals(line)
			joins := len(above) > 0 && above[len(above)-1].comment == lit.comment && above[len(above)-1].end == len(l.runes(line))
			switch {
			case joins && (lit.comment || l.openAfter(line)):
				out.Start = buffer.Pos{Line: line, Col: above[len(above)-1].start}
			case !lit.comment && l.openAfter(line) && len(l.runes(line)) == 0:
				out.Start = buffer.Pos{Line: line}
			default:
				line = -1
			}
			if line < 0 {
				break
			}
		}
		for out.End.Col == len(l.runes(out.End.Line)) && out.End.Line+1 < l.Buf.LineCount() {
			line := out.End.Line + 1
			below := l.literals(line)
			joins := len(below) > 0 && below[0].comment == lit.comment && below[0].start == 0
			switch {
			case joins && (lit.comment || l.openAfter(out.End.Line)):
				out.End = buffer.Pos{Line: line, Col: below[0].end}
			case !lit.comment && l.openAfter(out.End.Line) && len(l.runes(line)) == 0:
				out.End = buffer.Pos{Line: line}
			default:
				line = -1
			}
			if line < 0 {
				break
			}
		}
		if out == r || Encloses(out, r) {
			return out, lit.comment, true
		}
	}
	return buffer.Range{}, false, false
}

func (l *Ladder) openAfter(line int) bool {
	if l.Spans == nil {
		return false
	}
	if l.open == nil {
		l.open = make([]bool, l.Buf.LineCount())
		var quote []rune
		for i := range l.open {
			rs := l.runes(i)
			ends := func(lit literal) bool {
				return lit.end-lit.start >= len(quote) && slices.Equal(rs[lit.end-len(quote):lit.end], quote)
			}
			for _, lit := range l.literals(i) {
				if lit.comment {
					continue
				}
				if quote != nil {
					if lit.start == 0 && lit.end == len(rs) && !ends(lit) {
						break
					}
					quote = nil
					continue
				}
				q, lead, ok := stringQuote(rs[lit.start:lit.end])
				if ok && lit.end == len(rs) {
					quote = q
					if lit.end-lit.start >= lead+len(q) && ends(lit) {
						quote = nil
					}
				}
			}
			l.open[i] = quote != nil
		}
	}
	return line >= 0 && line < len(l.open) && l.open[line]
}

func (l *Ladder) stringContents(lit buffer.Range) (buffer.Range, bool) {
	quote, lead, ok := stringQuote(l.runes(lit.Start.Line)[lit.Start.Col:])
	if !ok {
		return buffer.Range{}, false
	}
	inner := buffer.Range{
		Start: buffer.Pos{Line: lit.Start.Line, Col: lit.Start.Col + lead},
		End:   buffer.Pos{Line: lit.End.Line, Col: lit.End.Col - len(quote)},
	}
	if inner.End.Less(inner.Start) || !slices.Equal(l.runes(lit.End.Line)[inner.End.Col:lit.End.Col], quote) {
		return buffer.Range{}, false
	}
	return inner, true
}

func (l *Ladder) commentBlock(r buffer.Range) (buffer.Range, bool) {
	if l.Spans == nil {
		return buffer.Range{}, false
	}
	only := l.commentOnly
	for line := r.Start.Line; line <= r.End.Line; line++ {
		if !only(line) {
			return buffer.Range{}, false
		}
	}
	start, end := r.Start.Line, r.End.Line
	for start > 0 && only(start-1) {
		start--
	}
	for end+1 < l.Buf.LineCount() && only(end+1) {
		end++
	}
	return buffer.Range{Start: buffer.Pos{Line: start, Col: lineIndent(l.Buf, start)}, End: buffer.Pos{Line: end, Col: len(l.runes(end))}}, true
}

func (l *Ladder) names(r buffer.Range, z zone) []buffer.Range {
	part := func(ch rune) bool { return IsWordRune(ch) || ch == '.' }
	before, after := l.runes(r.Start.Line), l.runes(r.End.Line)
	left, right, pure := true, true, true
	if !r.Empty() {
		end, _ := l.prev(r.End)
		first, last := l.at(r.Start), l.at(end)
		left = part(first) || strings.ContainsRune("([{", first)
		right = part(last) || strings.ContainsRune(")]", last) && l.at(r.End) == '.'
		pure = r.Start.Line == r.End.Line && !slices.ContainsFunc(before[r.Start.Col:r.End.Col], func(ch rune) bool { return !part(ch) })
		if !left || !right && !part(last) && !strings.ContainsRune(")]}", last) {
			return nil
		}
	}
	name := r
	for left && name.Start.Col > 0 && part(before[name.Start.Col-1]) {
		name.Start.Col--
	}
	for right && name.End.Col < len(after) && part(after[name.End.Col]) {
		name.End.Col++
	}
	for r.End.Less(name.End) && after[name.End.Col-1] == '.' {
		name.End.Col--
	}
	chain, typed := name, false
	for left && chain.Start.Col > 0 {
		head := l.runes(chain.Start.Line)
		col := chain.Start.Col
		for col > 0 && head[col-1] == '*' {
			col--
		}
		shut := buffer.Pos{Line: chain.Start.Line, Col: col - 1}
		dotted := l.at(chain.Start) == '.'
		if col == 0 || !strings.ContainsRune(")]", head[col-1]) && !(dotted && head[col-1] == '}') || !l.counts(z, shut) {
			break
		}
		if !dotted {
			if !r.Empty() && chain.Start == r.Start && strings.ContainsRune("([", l.at(r.Start)) {
				break
			}
			typed = true
		}
		open, ok := l.opening(shut, z)
		if !ok {
			break
		}
		chain.Start = open
		head = l.runes(open.Line)
		for chain.Start.Col > 0 && part(head[chain.Start.Col-1]) {
			chain.Start.Col--
		}
	}
	hangs := !name.Empty() && l.at(name.Start) == '.'
	if chain.Start.Col == lineIndent(l.Buf, chain.Start.Line) && chain.Start.Line > 0 {
		if l.at(chain.Start) == '.' || l.wraps(chain.Start.Line-1, chain.Start.Line, chain.Start.Line-1) && strings.HasSuffix(strings.TrimSpace(l.Buf.Line(chain.Start.Line-1)), ".") {
			return nil
		}
	}
	for _, c := range []*buffer.Range{&name, &chain} {
		for c.Start.Less(r.Start) && l.at(c.Start) == '.' {
			c.Start.Col++
		}
	}
	var out []buffer.Range
	end, _ := l.prev(chain.End)
	word := chain.End
	for word.Col > 0 && IsWordRune(after[word.Col-1]) {
		word.Col--
	}
	opens := typeWords[string(after[word.Col:chain.End.Col])]
	if next := l.at(chain.End); !typed || l.at(end) == '}' || !opens && !IsWordRune(next) && !strings.ContainsRune("([*.", next) {
		out = append(out, chain)
	}
	if pure && !hangs {
		out = append(out, name)
	}
	if base := chain; !base.Empty() && IsWordRune(l.at(base.Start)) || typed {
		from, _ := l.next(base.End)
		if ch := l.at(base.End); (ch == '(' || ch == '[' && l.at(from) != ']' && !typed) && l.counts(z, base.End) {
			if shut, ok := l.matching(base.End, from, z); ok {
				out = append(out, buffer.Range{Start: base.Start, End: buffer.Pos{Line: shut.Line, Col: shut.Col + 1}})
			}
		}
	}
	return out
}

var typeWords = map[string]bool{"struct": true, "interface": true, "func": true, "map": true, "chan": true}

func (l *Ladder) opening(shut buffer.Pos, z zone) (buffer.Pos, bool) {
	closer := l.at(shut)
	want := map[rune]rune{')': '(', ']': '[', '}': '{'}[closer]
	depth := 0
	for p, more := l.prev(shut); more && !p.Less(z.lo); p, more = l.prev(p) {
		if !l.counts(z, p) {
			continue
		}
		switch l.at(p) {
		case closer:
			depth++
		case want:
			if depth == 0 {
				return p, true
			}
			depth--
		}
	}
	return shut, false
}

func (l *Ladder) element(r buffer.Range, z zone, open, shut buffer.Pos) (buffer.Range, bool) {
	start, _ := l.next(open)
	el := buffer.Range{Start: start, End: shut}
	commas, depth, found := 0, 0, false
	before, broken := rune(0), false
	lines, commaEnded := 0, false
	for p := start; p.Less(shut); p, _ = l.next(p) {
		ch, counted := l.at(p), l.counts(z, p)
		if ch == '\n' && counted {
			broken = broken || depth == 0 && before != 0 && before != ','
			commaEnded = commaEnded || depth == 0 && before == ','
			lines++
			continue
		}
		if unicode.IsSpace(ch) || !z.lit && l.inComment(p) {
			continue
		}
		if broken && !(counted && ch == ',') {
			return buffer.Range{}, false
		}
		before, broken = ch, false
		if !counted {
			continue
		}
		switch ch {
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			depth--
		case ';':
			if depth == 0 {
				return buffer.Range{}, false
			}
		case ',':
			if depth != 0 {
				continue
			}
			commas++
			if found {
				continue
			}
			if !p.Less(r.End) {
				el.End, found = p, true
			} else {
				el.Start, _ = l.next(p)
			}
		}
	}
	if commas == 0 || l.at(open) == '{' && lines > 0 && !commaEnded {
		return buffer.Range{}, false
	}
	blank := func(p buffer.Pos) bool { return unicode.IsSpace(l.at(p)) || !z.lit && l.inComment(p) }
	for el.Start.Less(el.End) && blank(el.Start) {
		el.Start, _ = l.next(el.Start)
	}
	for el.Start.Less(el.End) {
		before, _ := l.prev(el.End)
		if !blank(before) {
			break
		}
		el.End = before
	}
	return el, !el.Empty()
}

func (l *Ladder) counts(z zone, p buffer.Pos) bool {
	return z.lit || !l.inLiteral(p)
}

func (l *Ladder) enclosing(r buffer.Range, z zone) (open, shut buffer.Pos, ok bool) {
	opener := map[rune]rune{')': '(', ']': '[', '}': '{'}
	depth := map[rune]int{}
	p := r.Start
	for {
		q, more := l.prev(p)
		if !more || q.Less(z.lo) {
			return open, shut, false
		}
		p = q
		if !l.counts(z, p) {
			continue
		}
		ch := l.at(p)
		if o, closes := opener[ch]; closes {
			depth[o]++
			continue
		}
		if ch != '(' && ch != '[' && ch != '{' {
			continue
		}
		if depth[ch] > 0 {
			depth[ch]--
			continue
		}
		shut, ok = l.matching(p, r.End, z)
		return p, shut, ok
	}
}

func (l *Ladder) matching(open, from buffer.Pos, z zone) (buffer.Pos, bool) {
	opener := l.at(open)
	want := map[rune]rune{'(': ')', '[': ']', '{': '}'}[opener]
	depth := 0
	for p, more := from, true; more && p.Less(z.hi); p, more = l.next(p) {
		if !l.counts(z, p) {
			continue
		}
		switch l.at(p) {
		case opener:
			depth++
		case want:
			if depth == 0 {
				return p, true
			}
			depth--
		}
	}
	return from, false
}

func lineIndent(buf *buffer.Buffer, line int) int {
	text := buf.Line(line)
	lead := leadingSpace(text)
	if len(lead) == len(text) {
		return -1
	}
	return len([]rune(lead))
}

func indentGroup(buf *buffer.Buffer, r buffer.Range) (buffer.Range, bool) {
	base := -1
	for l := r.Start.Line; l <= r.End.Line; l++ {
		if in := lineIndent(buf, l); in >= 0 && (base < 0 || in < base) {
			base = in
		}
	}
	if base < 0 {
		return buffer.Range{}, false
	}
	return IndentRun(buf, r, base), true
}

func IndentRun(buf *buffer.Buffer, r buffer.Range, indent int) buffer.Range {
	start, end, n := r.Start.Line, r.End.Line, buf.LineCount()
	for start > 0 && lineIndent(buf, start-1) >= indent {
		start--
	}
	for end+1 < n {
		next := end + 1
		for next < n && lineIndent(buf, next) < 0 {
			next++
		}
		if next == n {
			break
		}
		in := lineIndent(buf, next)
		if in < indent || next > end+1 && in == indent {
			break
		}
		end = next
	}
	return buffer.Range{Start: buffer.Pos{Line: start}, End: buffer.Pos{Line: end, Col: buf.LineLen(end)}}
}

func (l *Ladder) lineEnd(line int) buffer.Pos {
	return buffer.Pos{Line: line, Col: len(l.runes(line))}
}

func (l *Ladder) wholeLines(first, last int) buffer.Range {
	return buffer.Range{Start: buffer.Pos{Line: first}, End: l.lineEnd(last)}
}

func (l *Ladder) statement(first, last int) (int, int) {
	if l.Prose {
		return first, last
	}
	for range 32 {
		f, e := l.balanced(first, last)
		if l.opensAlone(f) {
			f = l.header(f)
		}
		for !l.inString && f > 0 && l.openAfter(f-1) {
			f--
		}
		for !l.inString && e+1 < l.Buf.LineCount() && l.openAfter(e) {
			e++
		}
		for f > 0 && l.wraps(f-1, f, f-1) {
			f--
		}
		for e+1 < l.Buf.LineCount() && l.wraps(e, e+1, f) {
			e++
		}
		if f == first && e == last {
			break
		}
		first, last = f, e
	}
	return first, last
}

func (l *Ladder) header(line int) int {
	indent := lineIndent(l.Buf, line)
	for range 3 {
		if line == 0 || lineIndent(l.Buf, line-1) != indent || l.endsStatement(line-1) || l.commentOnly(line-1) || l.decorates(line-1) {
			break
		}
		line--
	}
	return line
}

func (l *Ladder) wraps(line, below, first int) bool {
	if !l.Keywords {
		return false
	}
	code := func(line int) string {
		rs := l.runes(line)
		if lits := l.literals(line); len(lits) > 0 && lits[len(lits)-1].comment && lits[len(lits)-1].end == len(rs) {
			rs = rs[:lits[len(lits)-1].start]
		}
		return strings.TrimSpace(string(rs))
	}
	end, start := code(line), code(below)
	if end == "" || start == "" {
		return false
	}
	for _, op := range []string{"&&", "||", "+", "-", "=", "|", "&", ".", "?", "\\"} {
		if strings.HasSuffix(end, op) && !strings.HasSuffix(end, "++") && !strings.HasSuffix(end, "--") && !strings.HasSuffix(end, "..") {
			return true
		}
	}
	if lineIndent(l.Buf, below) <= lineIndent(l.Buf, first) {
		return false
	}
	for _, op := range []string{"&&", "||", "?", "|"} {
		if strings.HasPrefix(start, op) {
			return true
		}
	}
	return strings.HasPrefix(start, ".") && !strings.HasPrefix(start, "..")
}

func (l *Ladder) balanced(first, last int) (int, int) {
	code := zone{hi: l.Buf.EndPos()}
	depth, low := 0, 0
	for p, more := (buffer.Pos{Line: first}), true; more && p.Less(l.lineEnd(last)); p, more = l.next(p) {
		if !l.counts(code, p) {
			continue
		}
		switch l.at(p) {
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			depth--
			low = min(low, depth)
		}
	}
	if need, d := -low, 0; need > 0 {
		for p, more := l.prev(buffer.Pos{Line: first}); more; p, more = l.prev(p) {
			if !l.counts(code, p) {
				continue
			}
			switch l.at(p) {
			case ')', ']', '}':
				d++
			case '(', '[', '{':
				if d > 0 {
					d--
				} else if need--; need == 0 {
					first = p.Line
				}
			}
			if need == 0 {
				break
			}
		}
	}
	if need, d := depth-low, 0; need > 0 {
		for p, more := l.lineEnd(last), true; more; p, more = l.next(p) {
			if !l.counts(code, p) {
				continue
			}
			switch l.at(p) {
			case '(', '[', '{':
				d++
			case ')', ']', '}':
				if d > 0 {
					d--
				} else if need--; need == 0 {
					last = p.Line
				}
			}
			if need == 0 {
				break
			}
		}
	}
	return first, last
}

func (l *Ladder) opensAlone(line int) bool {
	return strings.HasPrefix(strings.TrimSpace(l.Buf.Line(line)), "{")
}

func (l *Ladder) endsStatement(line int) bool {
	text := strings.TrimSpace(l.Buf.Line(line))
	return text == "" || strings.ContainsRune(";{},", rune(text[len(text)-1]))
}

func (l *Ladder) block(first, last int) (int, int) {
	buf, n := l.Buf, l.Buf.LineCount()
	base := lineIndent(buf, first)
	for l.continues(first) {
		above := first - 1
		for above >= 0 && (lineIndent(buf, above) < 0 || lineIndent(buf, above) > base) {
			above--
		}
		if above < 0 || lineIndent(buf, above) != base {
			break
		}
		first = above
	}
	for heading := first; heading <= last; heading++ {
		if l.Prose || !l.commentOnly(heading) && !l.decorates(heading) {
			break
		}
		if heading == last && last+1 < n && lineIndent(buf, last+1) == base {
			_, last = l.statement(last+1, last+1)
		}
	}
	for {
		next := last + 1
		for next < n && lineIndent(buf, next) < 0 {
			next++
		}
		if next >= n {
			break
		}
		if in := lineIndent(buf, next); in < base || in == base && !l.continues(next) && !(l.opensAlone(next) && !l.endsStatement(last)) {
			break
		}
		_, last = l.balanced(next, next)
	}
	return first, last
}

var blockWords = map[string]bool{
	"end": true, "fi": true, "done": true, "esac": true,
	"else": true, "elif": true, "elsif": true, "elseif": true,
	"except": true, "finally": true, "rescue": true, "ensure": true, "catch": true,
}

func (l *Ladder) continues(line int) bool {
	text := strings.TrimSpace(l.Buf.Line(line))
	if text == "" || l.Prose {
		return false
	}
	if strings.ContainsRune(")]}", rune(text[0])) {
		return true
	}
	word := text
	if i := strings.IndexFunc(text, func(r rune) bool { return !IsWordRune(r) }); i >= 0 {
		word = text[:i]
	}
	return l.Keywords && blockWords[word]
}

func (l *Ladder) leading(first int) int {
	if l.Prose {
		return first
	}
	base := lineIndent(l.Buf, first)
	for first > 0 {
		above := first - 1
		if in := lineIndent(l.Buf, above); in < base || !(in == base && l.decorates(above)) && !l.commentOnly(above) {
			break
		}
		first = above
	}
	return first
}

func (l *Ladder) decorates(line int) bool {
	text := strings.TrimSpace(l.Buf.Line(line))
	return strings.HasPrefix(text, "@") || strings.HasPrefix(text, "#[") || strings.HasPrefix(text, "[") && strings.HasSuffix(text, "]")
}

func (l *Ladder) commentOnly(line int) bool {
	indent := lineIndent(l.Buf, line)
	if indent < 0 {
		return false
	}
	if l.Spans == nil {
		return commentMarked(l.Buf.Line(line))
	}
	for _, lit := range l.literals(line) {
		if lit.start <= indent && lit.end == len(l.runes(line)) {
			return lit.comment || commentMarked(l.Buf.Line(line))
		}
	}
	return false
}

func commentMarked(line string) bool {
	text := strings.TrimSpace(line)
	for _, mark := range []string{"//", "/*", "*", "#", "--"} {
		if strings.HasPrefix(text, mark) {
			return true
		}
	}
	return false
}

func mdSections(buf *buffer.Buffer, r buffer.Range) []buffer.Range {
	levels := MdHeadingLevels(buf)
	var out []buffer.Range
	above := 7
	for h := r.Start.Line; h >= 0; h-- {
		level := levels[h]
		if level == 0 || level >= above {
			continue
		}
		above = level
		end := h
		for l := h + 1; l < len(levels) && (levels[l] == 0 || levels[l] > level); l++ {
			if lineIndent(buf, l) >= 0 {
				end = l
			}
		}
		if end >= r.End.Line {
			out = append(out, buffer.Range{Start: buffer.Pos{Line: h}, End: buffer.Pos{Line: end, Col: buf.LineLen(end)}})
		}
	}
	return out
}

func MdHeadingLevels(buf *buffer.Buffer) []int {
	n := buf.LineCount()
	levels := make([]int, n)
	fence := ""
	matter := n > 0 && strings.TrimRight(buf.Line(0), " \t") == "---"
	for l := range n {
		line := strings.TrimSpace(buf.Line(l))
		if matter {
			matter = l == 0 || line != "---" && line != "..."
			continue
		}
		if fence != "" {
			if strings.HasPrefix(line, fence) {
				fence = ""
			}
			continue
		}
		if strings.HasPrefix(line, "```") || strings.HasPrefix(line, "~~~") {
			fence = line[:3]
			continue
		}
		if hashes := len(line) - len(strings.TrimLeft(line, "#")); hashes >= 1 && hashes <= 6 && (len(line) == hashes || line[hashes] == ' ' || line[hashes] == '\t') {
			levels[l] = hashes
			continue
		}
		if l > 0 && levels[l-1] == 0 && mdUnderlined(strings.TrimSpace(buf.Line(l-1))) {
			switch {
			case strings.Trim(line, "=") == "" && line != "":
				levels[l-1] = 1
			case strings.Trim(line, "-") == "" && len(line) >= 2:
				levels[l-1] = 2
			}
		}
	}
	return levels
}

func mdUnderlined(text string) bool {
	if text == "" || strings.ContainsRune("-*+>|#`~=", rune(text[0])) {
		return false
	}
	return true
}
