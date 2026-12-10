package term

import (
	"image/color"
	"math/bits"
	"time"

	"gioui.org/io/key"
)

type Cell struct {
	Text         string
	Continuation bool
	Selected     bool
	FG, BG       color.NRGBA
	Bold         bool
	Faint        bool
	Italic       bool
	Underline    bool
	Inverse      bool
}

type Colours struct {
	FG, BG color.NRGBA
	ANSI   [16]color.NRGBA
	Dark   bool
}

type Snapshot struct {
	Cols, Rows      int
	Cells           []Cell
	CursorCol       int
	CursorRow       int
	CursorVisible   bool
	ScrollbackLines int
	ScrollOffset    int
	Title           string
	Wrapped         []bool
	RowHash         []uint64
	Below           []Cell
	BelowHash       uint64
}

func HashRow(cells []Cell) uint64 {
	const prime = 0x9E3779B97F4A7C15
	h := uint64(len(cells))
	for i := range cells {
		c := &cells[i]
		var text uint64
		for j := 0; j < len(c.Text); j++ {
			text = text<<8 | uint64(c.Text[j])
			if j&7 == 7 {
				h = bits.RotateLeft64(h^text, 27) * prime
				text = 0
			}
		}
		flags := uint64(len(c.Text)) << 8
		for bit, on := range [...]bool{c.Continuation, c.Selected, c.Bold, c.Italic, c.Underline, c.Inverse} {
			if on {
				flags |= 1 << bit
			}
		}
		colours := uint64(c.FG.R)<<56 | uint64(c.FG.G)<<48 | uint64(c.FG.B)<<40 | uint64(c.FG.A)<<32 |
			uint64(c.BG.R)<<24 | uint64(c.BG.G)<<16 | uint64(c.BG.B)<<8 | uint64(c.BG.A)
		h = bits.RotateLeft64(h^text, 27) * prime
		h = bits.RotateLeft64(h^flags, 27) * prime
		h = bits.RotateLeft64(h^colours, 27) * prime
	}
	return h
}

func (s Snapshot) At(col, row int) Cell {
	if col < 0 || row < 0 || col >= s.Cols || row >= s.Rows {
		return Cell{}
	}
	return s.Cells[row*s.Cols+col]
}

func (s Snapshot) Line(row int) string {
	if row < 0 || row >= s.Rows {
		return ""
	}
	return rowText(s.Cells[row*s.Cols : (row+1)*s.Cols])
}

func (s Snapshot) BelowLine() string { return rowText(s.Below) }

func rowText(cells []Cell) string {
	out := make([]byte, 0, len(cells))
	end := 0
	for _, c := range cells {
		if c.Continuation {
			continue
		}
		t := c.Text
		if t == "" {
			t = " "
		}
		out = append(out, t...)
		if c.Text != "" {
			end = len(out)
		}
	}
	return string(out[:end])
}

type Emulator interface {
	Write(p []byte) (int, error)
	Resize(cols, rows int)
	Snapshot() Snapshot
	Scroll(delta int)
	ScrollToBottom()
	SetColours(c Colours)
	Responses() []byte
	SetMetrics(cellW, cellH, padLeft int)
	Mouse(ev MouseEvent)
	EncodeMouse(ev MouseReport) []byte
	LinkAt(col, row int) string
	ClearScreen() bool
	Reset()
	SelectAll()
	ClearSelection()
	SelectionText() (string, bool)
	Paste(text string) error
	EncodeKey(ev key.Event, text string) []byte
	Modes() Modes
	Text(vt bool) string
	History() string
	ScrollToRow(row int)
	SelectRange(startRow, startCol, endRow, endCol int)
	Scrollback() (lines, cols int)
	Busy() bool
	Title() string
	TakeCopied() (string, bool)
	Close() error
}

type Modes struct {
	AltScreen      bool
	MouseReport    bool
	MouseSGR       bool
	BracketedPaste bool
}

func WheelBytes(m Modes, encode func(key.Event) []byte, col, row, lines int) (out []byte, scroll bool) {
	if lines == 0 {
		return nil, false
	}
	n := lines
	if n < 0 {
		n = -n
	}
	switch {
	case m.MouseReport:
		button := 64
		if lines > 0 {
			button = 65
		}
		for range n {
			if m.MouseSGR {
				out = append(out, []byte("\x1b[<"+itoa(button)+";"+itoa(col+1)+";"+itoa(row+1)+"M")...)
			} else {
				out = append(out, 0x1b, '[', 'M', byte(32+button), byte(32+min(col+1, 223)), byte(32+min(row+1, 223)))
			}
		}
		return out, false
	case m.AltScreen:
		name := key.NameUpArrow
		if lines > 0 {
			name = key.NameDownArrow
		}
		for range n {
			out = append(out, encode(key.Event{Name: name, State: key.Press})...)
		}
		return out, false
	}
	return nil, WheelScrolls(m)
}

func WheelScrolls(m Modes) bool { return !m.MouseReport && !m.AltScreen }

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	return string(b)
}

type MouseKind int

const (
	MousePress MouseKind = iota
	MouseDrag
	MouseRelease
)

type MouseEvent struct {
	Kind      MouseKind
	Col       int
	Row       int
	X, Y      float64
	Time      time.Duration
	Rectangle bool
	Extend    bool
}

type MouseButton int

const (
	MouseNone MouseButton = iota
	MouseLeft
	MouseMiddle
	MouseRight
)

type MouseReport struct {
	Kind             MouseKind
	Button           MouseButton
	X, Y             float64
	AnyPressed       bool
	Shift, Ctrl, Alt bool
}
