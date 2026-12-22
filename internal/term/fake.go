package term

import (
	"encoding/base64"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"gioui.org/io/key"
)

type Fake struct {
	cols, rows     int
	colours        Colours
	lines          []string
	cursorCol      int
	cursorLine     int
	offset         int
	title          string
	partial        string
	alt            bool
	main           fakeScreen
	cursorHidden   bool
	bracketedPaste bool
	modes          Modes
	kitty          []int
	pending        []byte
	busy           bool
	copied         *string

	sel          fakeSelection
	lastClick    time.Duration
	clickCount   int
	clickCol     int
	clickLine    int
	cellW, cellH int
}

type fakeSelection struct {
	active              bool
	anchored            bool
	startLine, startCol int
	endLine, endCol     int
}

func NewFake(cols, rows int) *Fake {
	return &Fake{cols: cols, rows: rows, lines: []string{""}, cellW: 8, cellH: 16}
}

type fakeScreen struct {
	lines                 []string
	cursorLine, cursorCol int
}

func (f *Fake) Write(p []byte) (int, error) {
	s := f.partial + string(p)
	f.partial = ""
	for i := 0; i < len(s); {
		if !utf8.FullRuneInString(s[i:]) {
			f.partial = s[i:]
			break
		}
		r, n := utf8.DecodeRuneInString(s[i:])
		i += n
		switch {
		case r == 0x1b:
			skip := f.skipEscape(s[i:])
			if skip < 0 {
				f.partial = s[i-1:]
				i = len(s)
				continue
			}
			i += skip
		case r == '\n':
			f.newline()
		case r == '\r':
			f.cursorCol = 0
		case r == '\b':
			if f.cursorCol > 0 {
				f.cursorCol--
			}
		case r == '\t':
			f.cursorCol = (f.cursorCol/8 + 1) * 8
		case r == 0x07:
		case r < 0x20:
		default:
			f.put(r)
		}
	}
	f.offset = 0
	return len(p), nil
}

func (f *Fake) skipEscape(s string) int {
	if s == "" {
		return -1
	}
	switch s[0] {
	case '[':
		for i := 1; i < len(s); i++ {
			if s[i] >= 0x40 && s[i] <= 0x7e {
				f.csi(s[1 : i+1])
				return i + 1
			}
		}
		return -1
	case ']':
		if end := strings.IndexAny(s, "\x07"); end >= 0 {
			if strings.HasPrefix(s[1:], "0;") || strings.HasPrefix(s[1:], "2;") {
				f.title = s[3:end]
			}
			f.progress(s[1:end])
			f.copy(s[1:end])
			return end + 1
		}
		if end := strings.Index(s, "\x1b\\"); end >= 0 {
			f.progress(s[1:end])
			f.copy(s[1:end])
			return end + 2
		}
		return -1
	case '(', ')', '#', '%':
		if len(s) < 2 {
			return -1
		}
		return 2
	default:
		return 1
	}
}

func (f *Fake) progress(body string) {
	if state, ok := strings.CutPrefix(body, "9;4;"); ok {
		f.busy = !strings.HasPrefix(state, "0")
	}
}

func (f *Fake) Busy() bool { return f.busy }

func (f *Fake) Title() string { return f.title }

func (f *Fake) copy(body string) {
	rest, ok := strings.CutPrefix(body, "52;")
	if !ok {
		return
	}
	_, data, ok := strings.Cut(rest, ";")
	if !ok || data == "?" {
		return
	}
	if b, err := base64.StdEncoding.DecodeString(data); err == nil {
		text := string(b)
		f.copied = &text
	}
}

func (f *Fake) TakeCopied() (string, bool) {
	if f.copied == nil {
		return "", false
	}
	text := *f.copied
	f.copied = nil
	return text, true
}

func (f *Fake) csi(body string) {
	if body == "" {
		return
	}
	final := body[len(body)-1]
	if strings.HasPrefix(body, "?") {
		f.privateMode(body[1:len(body)-1], final == 'h')
		return
	}
	if final == 'u' && (body[0] == '>' || body[0] == '<') {
		f.kittyFlags(body[0] == '>', csiParams(body[1 : len(body)-1])[0])
		return
	}
	params := csiParams(body[:len(body)-1])
	n := max(params[0], 1)
	switch final {
	case 'A':
		f.cursorLine = max(f.cursorLine-n, f.screenTop())
	case 'B':
		f.moveToLine(f.cursorLine + n)
	case 'C':
		f.cursorCol = min(f.cursorCol+n, f.cols-1)
	case 'D':
		f.cursorCol = max(f.cursorCol-n, 0)
	case 'G':
		f.cursorCol = min(n-1, f.cols-1)
	case 'H', 'f':
		col := 1
		if len(params) > 1 {
			col = max(params[1], 1)
		}
		f.moveToLine(f.screenTop() + min(n-1, f.rows-1))
		f.cursorCol = min(col-1, f.cols-1)
	case 'K':
		f.eraseInLine(params[0])
	case 'J':
		f.eraseInDisplay(params[0])
	}
}

func (f *Fake) newline() {
	if f.alt && f.cursorLine == len(f.lines)-1 {
		copy(f.lines, f.lines[1:])
		f.lines[len(f.lines)-1] = ""
		return
	}
	f.moveToLine(f.cursorLine + 1)
}

func (f *Fake) eraseInDisplay(mode int) {
	top := f.screenTop()
	switch mode {
	case 0:
		f.eraseInLine(0)
		for li := f.cursorLine + 1; li < len(f.lines); li++ {
			f.lines[li] = ""
		}
	case 1:
		f.eraseInLine(1)
		for li := top; li < f.cursorLine; li++ {
			f.lines[li] = ""
		}
	case 2:
		for li := top; li < len(f.lines); li++ {
			f.lines[li] = ""
		}
	case 3:
		if f.alt {
			return
		}
		f.lines = f.lines[top:]
		f.cursorLine -= top
		f.offset = 0
	}
}

func (f *Fake) setAltScreen(on bool) {
	if on == f.alt {
		return
	}
	f.alt = on
	if on {
		f.main = fakeScreen{lines: f.lines, cursorLine: f.cursorLine, cursorCol: f.cursorCol}
		f.lines = make([]string, f.rows)
		f.cursorLine, f.cursorCol = 0, 0
		return
	}
	f.lines, f.cursorLine, f.cursorCol = f.main.lines, f.main.cursorLine, f.main.cursorCol
	f.main = fakeScreen{}
}

func csiParams(s string) []int {
	out := make([]int, 0, 2)
	for _, part := range strings.Split(s, ";") {
		v, _ := strconv.Atoi(part)
		out = append(out, v)
	}
	return out
}

func (f *Fake) screenTop() int { return max(len(f.lines)-f.rows, 0) }

func (f *Fake) moveToLine(li int) {
	for li >= len(f.lines) {
		f.lines = append(f.lines, "")
	}
	f.cursorLine = li
}

func (f *Fake) eraseInLine(mode int) {
	line := []rune(f.lines[f.cursorLine])
	switch mode {
	case 0:
		if f.cursorCol < len(line) {
			line = line[:f.cursorCol]
		}
	case 1:
		for i := 0; i <= f.cursorCol && i < len(line); i++ {
			line[i] = ' '
		}
	case 2:
		line = nil
	}
	f.lines[f.cursorLine] = string(line)
}

func (f *Fake) privateMode(nums string, on bool) {
	for _, num := range strings.Split(nums, ";") {
		switch num {
		case "2004":
			f.bracketedPaste = on
		case "47", "1047", "1049":
			f.modes.AltScreen = on
			f.setAltScreen(on)
		case "25":
			f.cursorHidden = !on
		case "9", "1000", "1002", "1003":
			f.modes.MouseReport = on
		case "1006":
			f.modes.MouseSGR = on
		}
	}
}

func (f *Fake) Modes() Modes {
	m := f.modes
	m.BracketedPaste = f.bracketedPaste
	return m
}

func (f *Fake) kittyFlags(push bool, n int) {
	if push {
		f.kitty = append(f.kitty, n)
		return
	}
	f.kitty = f.kitty[:max(len(f.kitty)-max(n, 1), 0)]
}

func (f *Fake) Text(vt bool) string {
	out := make([]string, len(f.lines))
	for i, l := range f.lines {
		out[i] = strings.TrimRight(l, " ")
	}
	return strings.Join(out, "\n")
}

func (f *Fake) History() string { return f.Text(true) }

func (f *Fake) ScrollToRow(row int) {
	maxOffset := max(len(f.lines)-f.rows, 0)
	f.offset = min(max(maxOffset-row, 0), maxOffset)
}

func (f *Fake) SelectRange(startRow, startCol, endRow, endCol int) {
	f.sel = fakeSelection{active: true, startLine: startRow, startCol: startCol, endLine: endRow, endCol: endCol}
}

func (f *Fake) put(r rune) {
	if f.cursorCol >= f.cols {
		f.cursorCol = 0
		f.newline()
	}
	line := []rune(f.lines[f.cursorLine])
	for len(line) <= f.cursorCol {
		line = append(line, ' ')
	}
	line[f.cursorCol] = r
	f.lines[f.cursorLine] = string(line)
	f.cursorCol++
}

func (f *Fake) Resize(cols, rows int) { f.cols, f.rows = cols, rows }

func (f *Fake) Scrollback() (lines, cols int) {
	return max(len(f.lines)-f.rows, 0), f.cols
}

func (f *Fake) top() int {
	return max(len(f.lines)-f.rows, 0) - f.offset
}

func (f *Fake) Snapshot() Snapshot {
	snap := Snapshot{Cols: f.cols, Rows: f.rows, Cells: make([]Cell, f.cols*f.rows), CursorVisible: !f.cursorHidden, Title: f.title}
	top := f.top()
	snap.ScrollbackLines = max(len(f.lines)-f.rows, 0)
	snap.ScrollOffset = f.offset
	for row := range f.rows {
		f.line(snap.Cells[row*f.cols:(row+1)*f.cols], top+row)
	}
	if f.offset > 0 {
		snap.Below = make([]Cell, f.cols)
		f.line(snap.Below, top+f.rows)
		snap.BelowHash = HashRow(snap.Below)
	}
	snap.CursorCol = min(f.cursorCol, f.cols-1)
	snap.CursorRow = f.cursorLine - top
	if snap.CursorRow < 0 || snap.CursorRow >= f.rows {
		snap.CursorVisible = false
	}
	return snap
}

func (f *Fake) line(cells []Cell, li int) {
	if li < 0 || li >= len(f.lines) {
		return
	}
	col := 0
	for _, r := range f.lines[li] {
		if col >= f.cols {
			break
		}
		if r != ' ' {
			cells[col].Text = string(r)
		}
		col++
	}
	for col := range f.cols {
		if f.sel.contains(li, col) {
			cells[col].Selected = true
		}
	}
}

func (f *Fake) Scroll(delta int) {
	maxOffset := max(len(f.lines)-f.rows, 0)
	f.offset = min(max(f.offset-delta, 0), maxOffset)
}

func (f *Fake) ScrollToBottom() { f.offset = 0 }

func (f *Fake) EncodeKey(ev key.Event, text string) []byte {
	if len(f.kitty) > 0 && f.kitty[len(f.kitty)-1]&1 != 0 {
		if b := kittyEncode(ev); b != nil {
			return b
		}
	}
	return LegacyEncode(ev, text)
}

func kittyEncode(ev key.Event) []byte {
	if ev.State != key.Press || len(ev.Name) != 1 {
		return nil
	}
	mods := 0
	if ev.Modifiers.Contain(key.ModShift) {
		mods |= 1
	}
	if ev.Modifiers.Contain(key.ModAlt) {
		mods |= 2
	}
	if ev.Modifiers.Contain(key.ModCtrl) {
		mods |= 4
	}
	if ev.Modifiers.Contain(key.ModSuper) || ev.Modifiers.Contain(key.ModCommand) {
		mods |= 8
	}
	if mods == 0 {
		return nil
	}
	cp := strings.ToLower(string(ev.Name))[0]
	return []byte("\x1b[" + itoa(int(cp)) + ";" + itoa(mods+1) + "u")
}

func (f *Fake) Responses() []byte {
	out := f.pending
	f.pending = nil
	return out
}

func (f *Fake) SetMetrics(cellW, cellH, padLeft int) {
	if cellW > 0 && cellH > 0 {
		f.cellW, f.cellH = cellW, cellH
	}
}

func (f *Fake) Mouse(ev MouseEvent) {
	line := f.top() + ev.Row
	col := ev.Col
	switch ev.Kind {
	case MousePress:
		if ev.Extend && (f.sel.active || f.sel.anchored) {
			f.sel.active = true
			f.sel.endLine, f.sel.endCol = line, col
			return
		}
		if ev.Time-f.lastClick < 500*time.Millisecond && ev.Col == f.clickCol && line == f.clickLine {
			f.clickCount++
		} else {
			f.clickCount = 1
		}
		f.lastClick, f.clickCol, f.clickLine = ev.Time, col, line
		switch f.clickCount {
		case 1:
			f.sel = fakeSelection{anchored: true, startLine: line, startCol: col, endLine: line, endCol: col}
		case 2:
			s, e := f.wordBounds(line, col)
			f.sel = fakeSelection{active: true, startLine: line, startCol: s, endLine: line, endCol: e}
		default:
			f.sel = fakeSelection{active: true, startLine: line, startCol: 0, endLine: line, endCol: f.cols - 1}
		}
	case MouseDrag:
		f.sel.active = true
		f.sel.endLine, f.sel.endCol = line, col
	case MouseRelease:
	}
}

func (f *Fake) EncodeMouse(ev MouseReport) []byte {
	if !f.modes.MouseReport || (ev.Kind == MouseDrag && !ev.AnyPressed) {
		return nil
	}
	col, row := int(ev.X)/max(f.cellW, 1)+1, int(ev.Y)/max(f.cellH, 1)+1
	button := 0
	switch ev.Button {
	case MouseMiddle:
		button = 1
	case MouseRight:
		button = 2
	}
	if ev.Kind == MouseDrag {
		button += 32
	}
	if f.modes.MouseSGR {
		final := "M"
		if ev.Kind == MouseRelease {
			final = "m"
		}
		return []byte("\x1b[<" + itoa(button) + ";" + itoa(col) + ";" + itoa(row) + final)
	}
	if ev.Kind == MouseRelease {
		button = 3
	}
	return []byte{0x1b, '[', 'M', byte(32 + button), byte(32 + min(col, 223)), byte(32 + min(row, 223))}
}

func (f *Fake) ClearScreen() bool {
	if f.alt {
		return false
	}
	drop := f.cursorLine
	for _, l := range f.lines[f.cursorLine+1:] {
		if strings.TrimSpace(l) != "" {
			drop = max(len(f.lines)-f.rows, 0)
			drop = min(drop, f.cursorLine)
			break
		}
	}
	f.lines = f.lines[drop:]
	f.cursorLine -= drop
	f.offset = 0
	f.sel = fakeSelection{}
	return true
}

func (f *Fake) Reset() {
	f.lines = []string{""}
	f.cursorLine, f.cursorCol, f.offset = 0, 0, 0
	f.title = ""
	f.alt, f.main = false, fakeScreen{}
	f.cursorHidden, f.bracketedPaste = false, false
	f.modes = Modes{}
	f.kitty = nil
	f.sel = fakeSelection{}
	f.clickCount = 0
}

func (f *Fake) LinkAt(col, row int) string { return "" }

func (f *Fake) wordBounds(line, col int) (int, int) {
	if line < 0 || line >= len(f.lines) {
		return col, col
	}
	rs := []rune(f.lines[line])
	isWord := func(i int) bool { return i >= 0 && i < len(rs) && rs[i] != ' ' }
	if !isWord(col) {
		return col, col
	}
	s, e := col, col
	for isWord(s - 1) {
		s--
	}
	for isWord(e + 1) {
		e++
	}
	return s, e
}

func (f *Fake) SelectAll() {
	if len(f.lines) == 0 {
		return
	}
	f.sel = fakeSelection{active: true, startLine: 0, startCol: 0, endLine: len(f.lines) - 1, endCol: f.cols - 1}
}

func (f *Fake) ClearSelection() { f.sel = fakeSelection{} }

func (f *Fake) SetColours(c Colours) { f.colours = c }

func (f *Fake) Colours() Colours { return f.colours }

func (s fakeSelection) ordered() (l1, c1, l2, c2 int) {
	l1, c1, l2, c2 = s.startLine, s.startCol, s.endLine, s.endCol
	if l2 < l1 || (l2 == l1 && c2 < c1) {
		l1, c1, l2, c2 = l2, c2, l1, c1
	}
	return
}

func (s fakeSelection) contains(line, col int) bool {
	if !s.active {
		return false
	}
	l1, c1, l2, c2 := s.ordered()
	switch {
	case line < l1 || line > l2:
		return false
	case l1 == l2:
		return col >= c1 && col <= c2
	case line == l1:
		return col >= c1
	case line == l2:
		return col <= c2
	}
	return true
}

func (f *Fake) SelectionText() (string, bool) {
	if !f.sel.active {
		return "", false
	}
	l1, c1, l2, c2 := f.sel.ordered()
	var out []string
	for line := l1; line <= l2 && line < len(f.lines); line++ {
		rs := []rune(f.lines[line])
		from, to := 0, len(rs)
		if line == l1 {
			from = min(c1, len(rs))
		}
		if line == l2 {
			to = min(c2+1, len(rs))
		}
		if from > to {
			from = to
		}
		out = append(out, strings.TrimRight(string(rs[from:to]), " "))
	}
	return strings.Join(out, "\n"), true
}

func (f *Fake) Paste(text string) error {
	if f.bracketedPaste {
		f.pending = append(f.pending, "\x1b[200~"...)
		f.pending = append(f.pending, text...)
		f.pending = append(f.pending, "\x1b[201~"...)
		return nil
	}
	f.pending = append(f.pending, text...)
	return nil
}

func (f *Fake) Close() error { return nil }

var functionKeys = map[key.Name]string{
	key.NameF1: "\x1bOP", key.NameF2: "\x1bOQ", key.NameF3: "\x1bOR", key.NameF4: "\x1bOS",
	key.NameF5: "\x1b[15~", key.NameF6: "\x1b[17~", key.NameF7: "\x1b[18~", key.NameF8: "\x1b[19~",
	key.NameF9: "\x1b[20~", key.NameF10: "\x1b[21~", key.NameF11: "\x1b[23~", key.NameF12: "\x1b[24~",
}

func LegacyEncode(ev key.Event, text string) []byte {
	if ev.State != key.Press {
		return nil
	}
	seq := ""
	switch ev.Name {
	case key.NameReturn, key.NameEnter:
		seq = "\r"
	case key.NameDeleteBackward:
		seq = "\x7f"
	case key.NameDeleteForward:
		seq = "\x1b[3~"
	case key.NameTab:
		seq = "\t"
	case key.NameEscape:
		seq = "\x1b"
	case key.NameUpArrow:
		seq = "\x1b[A"
	case key.NameDownArrow:
		seq = "\x1b[B"
	case key.NameRightArrow:
		seq = "\x1b[C"
	case key.NameLeftArrow:
		seq = "\x1b[D"
	case key.NameHome:
		seq = "\x1b[H"
	case key.NameEnd:
		seq = "\x1b[F"
	case key.NamePageUp:
		seq = "\x1b[5~"
	case key.NamePageDown:
		seq = "\x1b[6~"
	case key.NameSpace:
		seq = " "
	default:
		if f, ok := functionKeys[ev.Name]; ok && ev.Modifiers == 0 {
			return []byte(f)
		}
		if ev.Modifiers.Contain(key.ModSuper) || ev.Modifiers.Contain(key.ModCommand) {
			return nil
		}
		if ev.Modifiers.Contain(key.ModCtrl) && len(ev.Name) == 1 {
			c := strings.ToLower(string(ev.Name))[0]
			if c >= 'a' && c <= 'z' {
				seq = string(rune(c - 'a' + 1))
			}
		} else if text != "" {
			seq = text
		} else if len(ev.Name) == 1 {
			seq = strings.ToLower(string(ev.Name))
			if ev.Modifiers.Contain(key.ModShift) {
				seq = string(ev.Name)
			}
		}
	}
	if seq == "" {
		return nil
	}
	if ev.Modifiers.Contain(key.ModAlt) {
		seq = "\x1b" + seq
	}
	return []byte(seq)
}
