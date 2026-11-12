package vim

import (
	"strconv"

	"github.com/ThreeDotsLabs/bento/internal/editor/buffer"
)

type change struct {
	reg    rune
	count  int
	keys   []Key
	insert []insertOp
}

type insertOp struct {
	text      string
	backspace bool
}

type insertSession struct {
	autoIndent bool
	block      *Pos
}

func (e *Engine) NoteInsert(text string) {
	if e.mode == Insert && e.rec != nil && !e.replaying {
		e.insOps = append(e.insOps, insertOp{text: text})
	}
}

func (e *Engine) NoteBackspace() {
	if e.mode == Insert && e.rec != nil && !e.replaying {
		e.insOps = append(e.insOps, insertOp{backspace: true})
	}
}

func (e *Engine) leaveInsert() {
	d := e.doc()
	sels := e.t.Selections()
	stripped := map[int]bool{}
	if e.ins.autoIndent {
		var strip []buffer.Edit
		for _, s := range sels {
			l := s.Head.Line
			if n := d.length(l); !stripped[l] && n > 0 && d.blank(l) && s.Head.Col == n {
				strip = append(strip, buffer.Edit{Range: buffer.Range{Start: Pos{Line: l}, End: Pos{Line: l, Col: n}}})
				stripped[l] = true
			}
		}
		if len(strip) > 0 {
			e.t.Edit(mergeEdits(strip))
			d = e.doc()
		}
	}
	var out []buffer.Selection
	if e.ins.block != nil {
		p := d.clampNormal(*e.ins.block)
		out = []buffer.Selection{buffer.Caret(p)}
	} else {
		for _, s := range sels {
			p := s.Head
			switch {
			case stripped[p.Line]:
				p.Col = 0
			case p.Col > 0:
				p.Col--
			}
			p = d.clampNormal(p)
			out = append(out, buffer.Caret(p))
		}
	}
	e.setCarets(out)
	e.t.BreakUndo()
	e.mode = Normal
	if e.rec != nil {
		e.rec.insert = e.insOps
		e.last = e.rec
	}
	e.rec, e.insOps, e.ins = nil, nil, insertSession{}
	e.clearPending()
}

func cmdRepeat(c *cmdCtx) {
	e := c.e
	ch := e.last
	e.clearPending()
	if ch == nil || e.replaying {
		return
	}
	if c.hasCount {
		ch.count = c.count
	}
	e.replaying = true
	defer func() { e.replaying = false }()
	if ch.reg != 0 {
		e.HandleKey(Key{Rune: '"'})
		e.HandleKey(Key{Rune: ch.reg})
	}
	if ch.count > 0 {
		for _, r := range strconv.Itoa(ch.count) {
			e.HandleKey(Key{Rune: r})
		}
	}
	for _, k := range ch.keys {
		e.HandleKey(k)
	}
	if e.mode == Insert {
		for _, op := range ch.insert {
			e.replayInsert(op)
		}
		e.leaveInsert()
	}
}

func (e *Engine) replayInsert(op insertOp) {
	d := e.doc()
	var all []buffer.Edit
	var outs []caretOut
	for _, s := range e.t.Selections() {
		p := d.clampInsert(s.Head)
		o := caretOut{cur: curSpec{at: p, fix: fixInsert, goal: -1}}
		switch {
		case !op.backspace:
			o.edits = insertAt(p, op.text)
			o.cur.adv = op.text
		case p.Col > 0:
			start := Pos{Line: p.Line, Col: p.Col - 1}
			o.edits = []buffer.Edit{{Range: buffer.Range{Start: start, End: p}}}
			o.cur.at = start
		case p.Line > 0:
			start := Pos{Line: p.Line - 1, Col: d.length(p.Line - 1)}
			o.edits = []buffer.Edit{{Range: buffer.Range{Start: start, End: p}}}
			o.cur.at = start
		}
		all = append(all, o.edits...)
		outs = append(outs, o)
	}
	e.place(mergeEdits(all), outs)
}
