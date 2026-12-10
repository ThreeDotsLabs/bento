package kit

import (
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
)

type IME struct {
	Preedit string
	Cursor  key.Range

	on, say, look bool
	told          key.Caret
}

func (m *IME) Takes(gtx layout.Context, focused, takes bool) {
	want := focused && takes
	switch {
	case want && !m.on:
		gtx.Execute(key.SoftKeyboardCmd{Show: true})
		m.say = true
	case !want && m.on && focused:
		gtx.Execute(key.SoftKeyboardCmd{Show: false})
	}
	if !want {
		m.Preedit, m.Cursor = "", key.Range{}
	}
	m.on = want
}

func (m *IME) Composed(e key.PreeditEvent) {
	m.Preedit, m.Cursor = e.Text, e.Cursor
	m.look = true
}

func (m *IME) Typed() {
	m.look = true
}

func (m *IME) Tell(gtx layout.Context, tag event.Tag, caret key.Caret) {
	if !m.on || !m.say && !m.look && m.Preedit == "" {
		return
	}
	say := m.say || caret != m.told
	m.say, m.look = false, false
	if !say {
		return
	}
	m.told = caret
	gtx.Execute(key.SelectionCmd{Tag: tag, Caret: caret, Preedit: true})
}
