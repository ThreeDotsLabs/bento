package vim

import (
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/editor/buffer"
)

func cmdOpMotion(opKeys, motionKeys string) func(*cmdCtx) {
	return func(c *cmdCtx) {
		c.e.op = rowByKeys(inNormal, opKeys)
		c.e.runMotion(rowByKeys(inOpPending, motionKeys).motion, 0)
	}
}

func cmdOpLine(opKeys string) func(*cmdCtx) {
	return func(c *cmdCtx) {
		c.e.op = rowByKeys(inNormal, opKeys)
		c.e.runLine()
	}
}

var cmdSubst = cmdOpMotion("c", "l")

func insertAt(p Pos, text string) []buffer.Edit {
	return []buffer.Edit{{Range: buffer.Range{Start: p, End: p}, Text: text}}
}

func cmdReplace(c *cmdCtx) {
	e := c.e
	d := e.doc()
	var outs []caretOut
	changed := false
	for _, s := range e.carets(d) {
		p := s.Head
		if p.Col+c.count > d.length(p.Line) {
			outs = append(outs, keep(p))
			continue
		}
		end := Pos{Line: p.Line, Col: p.Col + c.count}
		outs = append(outs, caretOut{
			edits: []buffer.Edit{{Range: buffer.Range{Start: p, End: end}, Text: strings.Repeat(string(c.arg), c.count)}},
			cur:   curSpec{at: p, adv: strings.Repeat(string(c.arg), c.count-1), goal: -1},
		})
		changed = true
	}
	e.commit(outs)
	e.complete(changed)
}

func cmdPut(before bool) func(*cmdCtx) {
	return func(c *cmdCtx) {
		e := c.e
		reg := e.readReg(e.reg)
		if reg == nil {
			e.t.Notify("E353: Nothing in register")
			e.clearPending()
			return
		}
		d := e.doc()
		sels := e.carets(d)
		outs := make([]caretOut, len(sels))
		for i, s := range sels {
			if reg.block && len(sels) == 1 {
				outs[i] = blockPutOut(d, s.Head, reg.parts, before, c.count)
				continue
			}
			outs[i] = putOut(d, s.Head, reg.part(i, len(sels)), reg.linewise, before, c.count)
		}
		e.commit(outs)
		e.complete(true)
	}
}

func putOut(d *doc, p Pos, text string, linewise, before bool, count int) caretOut {
	if linewise {
		if !strings.HasSuffix(text, "\n") {
			text += "\n"
		}
		text = strings.Repeat(text, count)
		at := Pos{Line: p.Line}
		switch {
		case before:
		case p.Line < d.last():
			at = Pos{Line: p.Line + 1}
		default:
			at = Pos{Line: p.Line, Col: d.length(p.Line)}
			return caretOut{edits: insertAt(at, "\n"+strings.TrimSuffix(text, "\n")), cur: curSpec{at: at, adv: "\n", fix: fixFirstNonBlank, goal: -1}}
		}
		return caretOut{edits: insertAt(at, text), cur: curSpec{at: at, fix: fixFirstNonBlank, goal: -1}}
	}
	text = strings.Repeat(text, count)
	at := p
	if !before && d.length(p.Line) > 0 {
		at.Col++
	}
	cur := curSpec{at: at, goal: -1}
	if !strings.Contains(text, "\n") {
		rs := []rune(text)
		cur.adv = string(rs[:maxInt(len(rs)-1, 0)])
	}
	return caretOut{edits: insertAt(at, text), cur: cur}
}

func blockPutOut(d *doc, p Pos, parts []string, before bool, count int) caretOut {
	col := p.Col
	if !before && d.length(p.Line) > 0 {
		col++
	}
	width := 0
	for _, part := range parts {
		width = maxInt(width, len([]rune(part)))
	}
	pad := func(s string) string { return s + strings.Repeat(" ", width-len([]rune(s))) }
	var edits []buffer.Edit
	var extra []string
	for i, part := range parts {
		l := p.Line + i
		if l > d.last() {
			extra = append(extra, strings.Repeat(" ", col)+strings.Repeat(pad(part), count-1)+part)
			continue
		}
		n := d.length(l)
		ins := strings.Repeat(pad(part), count)
		if col >= n {
			ins = strings.Repeat(" ", col-n) + strings.Repeat(pad(part), count-1) + part
		}
		edits = append(edits, insertAt(Pos{Line: l, Col: minInt(col, n)}, ins)...)
	}
	if len(extra) > 0 {
		end := Pos{Line: d.last(), Col: d.length(d.last())}
		edits = append(edits, insertAt(end, "\n"+strings.Join(extra, "\n"))...)
	}
	return caretOut{edits: edits, cur: curSpec{at: Pos{Line: p.Line, Col: minInt(col, d.length(p.Line))}, goal: -1}}
}

func cmdJoin(c *cmdCtx) {
	e := c.e
	d := e.doc()
	var outs []caretOut
	changed := false
	for _, s := range e.carets(d) {
		l := s.Head.Line
		if l >= d.last() {
			outs = append(outs, keep(s.Head))
			continue
		}
		l2 := minInt(l+maxInt(c.count, 2)-1, d.last())
		outs = append(outs, joinOut(d, l, l2))
		changed = true
	}
	e.commit(outs)
	e.complete(changed)
}

func joinOut(d *doc, l1, l2 int) caretOut {
	var edits []buffer.Edit
	var at Pos
	sum := d.length(l1)
	endc := lastRune(d.line(l1))
	for l := l1; l < l2; l++ {
		next := d.line(l + 1)
		ws := 0
		for ws < len(next) && isWhite(next[ws]) {
			ws++
		}
		rest := next[ws:]
		sep := ""
		if len(rest) > 0 && rest[0] != ')' && sum != 0 && endc != '\t' && endc != ' ' {
			sep = " "
		}
		at = Pos{Line: l, Col: d.length(l)}
		edits = append(edits, buffer.Edit{Range: buffer.Range{Start: at, End: Pos{Line: l + 1, Col: ws}}, Text: sep})
		sum += len(sep) + len(rest)
		endc = lastRune(rest)
	}
	return caretOut{edits: edits, cur: curSpec{at: at, goal: -1}}
}

func lastRune(l []rune) rune {
	if len(l) == 0 {
		return 0
	}
	return l[len(l)-1]
}

func cmdTilde(c *cmdCtx) {
	e := c.e
	d := e.doc()
	var outs []caretOut
	changed := false
	for _, s := range e.carets(d) {
		p := s.Head
		n := d.length(p.Line)
		if n == 0 {
			outs = append(outs, keep(p))
			continue
		}
		end := Pos{Line: p.Line, Col: minInt(p.Col+c.count, n)}
		text := d.slice(p, end)
		o := caretOut{cur: curSpec{at: end, goal: -1}}
		if t := changeCase(text, opToggle); t != text {
			o.edits = []buffer.Edit{{Range: buffer.Range{Start: p, End: end}, Text: t}}
		}
		outs = append(outs, o)
		changed = true
	}
	e.commit(outs)
	e.complete(changed)
}

func cmdUndo(c *cmdCtx) { c.e.undoRedo(c.count, false) }
func cmdRedo(c *cmdCtx) { c.e.undoRedo(c.count, true) }

func (e *Engine) undoRedo(count int, redo bool) {
	e.t.BreakUndo()
	done := false
	for i := 0; i < count; i++ {
		ok := false
		if redo {
			ok = e.t.Redo()
		} else {
			ok = e.t.Undo()
		}
		if !ok {
			break
		}
		done = true
	}
	switch {
	case !done && redo:
		e.t.Notify("Already at newest change")
	case !done:
		e.t.Notify("Already at oldest change")
	}
	e.setCarets(e.carets(e.doc()))
	e.complete(false)
}

func cmdInsert(kind rune) func(*cmdCtx) {
	return func(c *cmdCtx) {
		e := c.e
		d := e.doc()
		sels := e.carets(d)
		for i, s := range sels {
			p := s.Head
			switch kind {
			case 'a':
				if d.length(p.Line) > 0 {
					p.Col++
				}
			case 'I':
				p.Col = len(d.indent(p.Line))
			case 'A':
				p.Col = d.length(p.Line)
			}
			sels[i] = buffer.Selection{Anchor: p, Head: p, Goal: -1}
		}
		e.startInsert(sels)
	}
}

func (e *Engine) startInsert(sels []buffer.Selection) {
	e.beginChange()
	e.setCarets(sels)
	e.mode = Insert
	e.complete(true)
}

func cmdOpen(above bool) func(*cmdCtx) {
	return func(c *cmdCtx) {
		e := c.e
		d := e.doc()
		var outs []caretOut
		for _, s := range e.carets(d) {
			l := s.Head.Line
			ind := d.indent(l)
			e.ins.autoIndent = e.ins.autoIndent || ind != ""
			if above {
				at := Pos{Line: l}
				outs = append(outs, caretOut{edits: insertAt(at, ind+"\n"), cur: curSpec{at: at, adv: ind, fix: fixInsert, goal: -1}})
				continue
			}
			at := Pos{Line: l, Col: d.length(l)}
			outs = append(outs, caretOut{edits: insertAt(at, "\n"+ind), cur: curSpec{at: at, adv: "\n" + ind, fix: fixInsert, goal: -1}})
		}
		e.commit(outs)
		e.mode = Insert
		e.complete(true)
	}
}
