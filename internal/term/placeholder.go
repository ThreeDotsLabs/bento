package term

import "strings"

func (s *Session) Size() (cols, rows int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.cols, s.rows
}

func (s *Session) Screen() Screen {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.emu.ScrollToBottom()
	above, _ := s.emu.Scrollback()
	text := strings.ReplaceAll(s.emu.Text(true), "\r\n", "\n")
	lines := strings.Split(text, "\n")
	if above < len(lines) {
		lines = lines[above:]
	} else {
		lines = nil
	}
	if len(lines) > s.rows && s.rows > 0 {
		lines = lines[len(lines)-s.rows:]
	}
	return Screen{Cols: s.cols, Rows: s.rows, VT: []byte("\x1b[0m" + strings.Join(lines, "\r\n"))}
}

type visibleScan struct{ state scanState }

type scanState uint8

const (
	scanGround scanState = iota
	scanEsc
	scanCSI
	scanString
	scanStringEsc
	scanEscInter
)

func (v *visibleScan) visible(b []byte) bool {
	for _, c := range b {
		switch v.state {
		case scanGround:
			switch {
			case c == 0x1b:
				v.state = scanEsc
			case c > 0x20 && c != 0x7f:
				return true
			}
		case scanEsc:
			switch {
			case c == '[':
				v.state = scanCSI
			case c == ']' || c == 'P' || c == 'X' || c == '^' || c == '_':
				v.state = scanString
			case c >= 0x20 && c <= 0x2f:
				v.state = scanEscInter
			default:
				v.state = scanGround
			}
		case scanCSI:
			if c >= 0x40 && c <= 0x7e {
				v.state = scanGround
			}
		case scanString:
			switch c {
			case 0x07:
				v.state = scanGround
			case 0x1b:
				v.state = scanStringEsc
			}
		case scanStringEsc:
			if c == '\\' {
				v.state = scanGround
			} else {
				v.state = scanString
			}
		case scanEscInter:
			if c >= 0x30 && c <= 0x7e {
				v.state = scanGround
			}
		}
	}
	return false
}
