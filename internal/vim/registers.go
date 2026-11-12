package vim

import "strings"

type register struct {
	parts    []string
	linewise bool
	block    bool
}

func (r *register) text() string {
	if r.linewise {
		return strings.Join(r.parts, "")
	}
	return strings.Join(r.parts, "\n")
}

func (r *register) part(i, n int) string {
	if len(r.parts) == n {
		return r.parts[i]
	}
	return r.text()
}

func regFrom(outs []caretOut, spans []span) *register {
	r := &register{}
	for i, o := range outs {
		if !o.hasText {
			continue
		}
		r.parts = append(r.parts, o.text)
		r.linewise = r.linewise || o.linewise
		r.block = r.block || spans[i].block
	}
	return r
}

func (e *Engine) writeReg(name rune, r *register, yank bool) {
	if len(r.parts) == 0 {
		return
	}
	switch name {
	case '_':
		return
	case '+', '*':
		e.setClip(r)
		return
	case '0':
		e.yank0 = r
	}
	e.unnamed = r
	if yank {
		e.yank0 = r
	}
	if e.o.SystemClipboard || yank {
		e.setClip(r)
	}
}

func (e *Engine) setClip(r *register) {
	e.t.SetClipboard(r.text())
	e.lastClip = r
}

func (e *Engine) readReg(name rune) *register {
	switch name {
	case '_':
		return nil
	case '0':
		return e.yank0
	case '+', '*':
		return e.fromClip()
	}
	if e.o.SystemClipboard {
		return e.fromClip()
	}
	return e.unnamed
}

func (e *Engine) fromClip() *register {
	s := e.t.Clipboard()
	if s == "" {
		return nil
	}
	if e.lastClip != nil && e.lastClip.text() == s {
		return e.lastClip
	}
	return &register{parts: []string{s}, linewise: strings.HasSuffix(s, "\n")}
}
