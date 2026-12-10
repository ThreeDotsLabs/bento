package remenvserver

import (
	"slices"
	"strconv"
)

type termModes struct {
	on    [len(replayModes)]bool
	kitty [kittyDepth]uint16
	depth int

	state  modeState
	prefix byte
	params [4]int
	n      int
	bad    bool
}

type modeState uint8

const (
	modeGround modeState = iota
	modeEsc
	modeCSI
)

const kittyDepth = 8

var replayModes = [...]int{1049, 1047, 47, 1, 1000, 1002, 1003, 1005, 1006, 1015, 1004, 2004, 25}

const cursorShown = len(replayModes) - 1

var bracketedPasteAt = slices.Index(replayModes[:], 2004)

func (m *termModes) bracketedPaste() bool { return m.on[bracketedPasteAt] }

func newTermModes() *termModes {
	m := &termModes{}
	m.on[cursorShown] = true
	return m
}

func (m *termModes) scan(p []byte) {
	for _, b := range p {
		m.step(b)
	}
}

func (m *termModes) step(b byte) {
	switch m.state {
	case modeGround:
		if b == 0x1b {
			m.state = modeEsc
		}
	case modeEsc:
		if b == '[' {
			m.state, m.prefix, m.n, m.bad = modeCSI, 0, 0, false
			m.params = [4]int{}
			return
		}
		m.state = modeGround
		if b == 0x1b {
			m.state = modeEsc
		}
	case modeCSI:
		switch {
		case b >= '0' && b <= '9':
			if m.n == 0 {
				m.n = 1
			}
			if m.n <= len(m.params) {
				m.params[m.n-1] = min(m.params[m.n-1]*10+int(b-'0'), 1<<16)
			}
		case b == ';':
			if m.n == 0 {
				m.n = 1
			}
			m.n++
		case (b == '?' || b == '>' || b == '<' || b == '=') && m.prefix == 0 && m.n == 0:
			m.prefix = b
		case b >= 0x40 && b <= 0x7e:
			m.state = modeGround
			if !m.bad {
				m.final(b)
			}
		case b == 0x1b:
			m.state = modeEsc
		case b < 0x20:
		default:
			m.bad = true
		}
	}
}

func (m *termModes) final(b byte) {
	n := min(m.n, len(m.params))
	switch {
	case m.prefix == '?' && (b == 'h' || b == 'l'):
		for _, p := range m.params[:n] {
			for i, mode := range replayModes {
				if mode == p {
					m.on[i] = b == 'h'
				}
			}
		}
	case m.prefix == '>' && b == 'u':
		if m.depth == kittyDepth {
			copy(m.kitty[:], m.kitty[1:])
			m.depth--
		}
		m.kitty[m.depth] = uint16(m.params[0])
		m.depth++
	case m.prefix == '<' && b == 'u':
		pop := max(m.params[0], 1)
		m.depth = max(m.depth-pop, 0)
	case m.prefix == '=' && b == 'u':
		if m.depth == 0 {
			return
		}
		flags, top := uint16(m.params[0]), &m.kitty[m.depth-1]
		switch m.params[1] {
		case 0, 1:
			*top = flags
		case 2:
			*top |= flags
		case 3:
			*top &^= flags
		}
	}
}

func (m *termModes) replay() []byte {
	var out []byte
	for i, mode := range replayModes {
		if m.on[i] == (i == cursorShown) {
			continue
		}
		out = append(out, "\x1b[?"...)
		out = strconv.AppendInt(out, int64(mode), 10)
		if m.on[i] {
			out = append(out, 'h')
		} else {
			out = append(out, 'l')
		}
	}
	for _, flags := range m.kitty[:m.depth] {
		out = append(out, "\x1b[>"...)
		out = strconv.AppendInt(out, int64(flags), 10)
		out = append(out, 'u')
	}
	return out
}
