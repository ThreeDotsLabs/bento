//go:build (((darwin && arm64) || (linux && (arm64 || amd64))) && cgo && !noghostty) || ghostty

package term

import (
	"fmt"
	"image/color"
	"io"
	"strings"
	"time"

	"gioui.org/io/key"
	gh "go.mitchellh.com/libghostty"
)

const Backend = "libghostty-vt"

const BackendIsFake = false

const (
	scrollbackLines = 100000
	scrollbackBytes = 80 << 20
)

func NewEmulator(cols, rows int) (Emulator, error) { return NewGhostty(cols, rows) }

type Ghostty struct {
	t                    *gh.Terminal
	rs                   *gh.RenderState
	ri                   *gh.RenderStateRowIterator
	rc                   *gh.RenderStateRowCells
	enc                  *gh.KeyEncoder
	ev                   *gh.KeyEvent
	menc                 *gh.MouseEncoder
	mev                  *gh.MouseEvent
	msize                gh.MouseEncoderSize
	motionCol, motionRow int
	cells                gh.RowReader
	pending              []byte
	cols, rows           int
	busy                 bool
	copied               *string
	dark                 bool
	rp                   repaintWatch

	gesture              *gh.SelectionGesture
	press, drag, release *gh.SelectionGestureEvent
	cellW, cellH, padL   int
	hasSelection         bool
	foreign, extending   bool

	last            Snapshot
	spare           []Cell
	spareWrap       []bool
	spareHash       []uint64
	viewDirty       bool
	scrolled, wrote bool

	below      *gh.RenderState
	belowRows  *gh.RenderStateRowIterator
	belowCells *gh.RenderStateRowCells
	spareBelow []Cell
}

func NewGhostty(cols, rows int) (*Ghostty, error) {
	g := &Ghostty{cols: cols, rows: rows}
	var err error
	g.t, err = gh.NewTerminal(
		gh.WithSize(uint16(cols), uint16(rows)),
		gh.WithMaxScrollbackLines(scrollbackLines),
		gh.WithMaxScrollbackBytes(scrollbackBytes),
		gh.WithWritePty(func(_ *gh.Terminal, data []byte) {
			g.pending = append(g.pending, data...)
		}),
		gh.WithProgressReport(func(_ *gh.Terminal, r gh.TerminalProgressReport) {
			g.busy = r.State != gh.TerminalProgressStateRemove
		}),
		gh.WithClipboardWrite(func(_ *gh.Terminal, w gh.ClipboardWrite) gh.ClipboardWriteReply {
			for _, c := range w.Contents {
				if strings.HasPrefix(c.MIME, "text/") && len(c.Data) <= maxCopied {
					text := string(c.Data)
					g.copied = &text
					return gh.ClipboardWriteReply{Result: gh.ClipboardWriteSuccess}
				}
			}
			return gh.ClipboardWriteReply{Result: gh.ClipboardWriteUnsupported}
		}),
	)
	if err != nil {
		return nil, fmt.Errorf("libghostty: new terminal: %w", err)
	}
	g.dark = true
	g.t.SetEffectColorScheme(func(*gh.Terminal) (gh.ColorScheme, bool) { return g.scheme(), true })
	if g.rs, err = gh.NewRenderState(); err != nil {
		g.Close()
		return nil, fmt.Errorf("libghostty: render state: %w", err)
	}
	if g.ri, err = gh.NewRenderStateRowIterator(); err != nil {
		g.Close()
		return nil, fmt.Errorf("libghostty: row iterator: %w", err)
	}
	if g.rc, err = gh.NewRenderStateRowCells(); err != nil {
		g.Close()
		return nil, fmt.Errorf("libghostty: cell iterator: %w", err)
	}
	if g.below, err = gh.NewRenderState(); err != nil {
		g.Close()
		return nil, fmt.Errorf("libghostty: render state below: %w", err)
	}
	if g.belowRows, err = gh.NewRenderStateRowIterator(); err != nil {
		g.Close()
		return nil, fmt.Errorf("libghostty: row iterator below: %w", err)
	}
	if g.belowCells, err = gh.NewRenderStateRowCells(); err != nil {
		g.Close()
		return nil, fmt.Errorf("libghostty: cell iterator below: %w", err)
	}
	if g.enc, err = gh.NewKeyEncoder(); err != nil {
		g.Close()
		return nil, fmt.Errorf("libghostty: key encoder: %w", err)
	}
	if g.ev, err = gh.NewKeyEvent(); err != nil {
		g.Close()
		return nil, fmt.Errorf("libghostty: key event: %w", err)
	}
	if g.menc, err = gh.NewMouseEncoder(); err != nil {
		g.Close()
		return nil, fmt.Errorf("libghostty: mouse encoder: %w", err)
	}
	if g.mev, err = gh.NewMouseEvent(); err != nil {
		g.Close()
		return nil, fmt.Errorf("libghostty: mouse event: %w", err)
	}
	if g.gesture, err = gh.NewSelectionGesture(); err != nil {
		g.Close()
		return nil, fmt.Errorf("libghostty: selection gesture: %w", err)
	}
	for _, e := range []struct {
		dst *(*gh.SelectionGestureEvent)
		typ gh.SelectionGestureEventType
	}{
		{&g.press, gh.SelectionGestureEventTypePress},
		{&g.drag, gh.SelectionGestureEventTypeDrag},
		{&g.release, gh.SelectionGestureEventTypeRelease},
	} {
		if *e.dst, err = gh.NewSelectionGestureEvent(e.typ); err != nil {
			g.Close()
			return nil, fmt.Errorf("libghostty: gesture event: %w", err)
		}
	}
	g.cellW, g.cellH = 8, 16
	return g, nil
}

func (g *Ghostty) SetMetrics(cellW, cellH, padLeft int) {
	if cellW > 0 && cellH > 0 {
		g.cellW, g.cellH, g.padL = cellW, cellH, padLeft
		_ = g.t.Resize(uint16(g.cols), uint16(g.rows), uint32(cellW), uint32(cellH))
		g.viewDirty = true
	}
}

func (g *Ghostty) Mouse(ev MouseEvent) {
	g.viewDirty = true
	ref, err := g.t.GridRef(gh.Point{Tag: gh.PointTagViewport, X: uint16(max(ev.Col, 0)), Y: uint32(max(ev.Row, 0))})
	if err != nil {
		return
	}
	if g.extendForeign(ev, ref) {
		return
	}
	var e *gh.SelectionGestureEvent
	switch {
	case ev.Kind == MousePress && ev.Extend && g.pressedBefore():
		e = g.drag
	case ev.Kind == MousePress:
		e = g.press
	case ev.Kind == MouseDrag:
		e = g.drag
	default:
		e = g.release
	}
	_ = e.SetRef(ref)
	_ = e.SetPosition(gh.SurfacePosition{X: ev.X, Y: ev.Y})
	_ = e.SetTimeNS(uint64(ev.Time.Nanoseconds()))
	_ = e.SetRectangle(ev.Rectangle)
	_ = e.SetRepeatDistance(float64(g.cellW))
	_ = e.SetRepeatIntervalNS(uint64(500 * time.Millisecond))
	_ = e.SetGeometry(gh.SelectionGestureGeometry{
		Columns:      uint32(g.cols),
		CellWidth:    uint32(g.cellW),
		PaddingLeft:  uint32(g.padL),
		ScreenHeight: uint32(g.rows * g.cellH),
	})
	sel, err := g.gesture.Event(g.t, e)
	if err != nil {
		return
	}
	switch {
	case sel != nil:
		_ = g.t.SetSelection(sel)
		g.hasSelection, g.foreign = true, false
	case e == g.press:
		_ = g.t.SetSelection(nil)
		g.hasSelection, g.foreign = false, false
	}
}

func (g *Ghostty) pressedBefore() bool {
	n, err := g.gesture.ClickCount(g.t)
	return err == nil && n > 0
}

func (g *Ghostty) extendForeign(ev MouseEvent, ref *gh.GridRef) bool {
	switch ev.Kind {
	case MousePress:
		g.extending = ev.Extend && g.foreign && g.hasSelection
	case MouseRelease:
		was := g.extending
		g.extending = false
		return was
	}
	if !g.extending {
		return false
	}
	if sel, err := g.t.Selection(); err == nil && sel != nil {
		sel.End = *ref
		_ = g.t.SetSelection(sel)
	}
	return true
}

func (g *Ghostty) EncodeMouse(ev MouseReport) []byte {
	g.menc.SetOptFromTerminal(g.t)
	if size := (gh.MouseEncoderSize{
		ScreenWidth:  uint32(g.cols * g.cellW),
		ScreenHeight: uint32(g.rows * g.cellH),
		CellWidth:    uint32(g.cellW),
		CellHeight:   uint32(g.cellH),
	}); size != g.msize {
		g.msize = size
		g.menc.SetOptSize(size)
	}
	g.menc.SetOptAnyButtonPressed(ev.AnyPressed)
	col, row := int(max(ev.X, 0))/max(g.cellW, 1)+1, int(max(ev.Y, 0))/max(g.cellH, 1)+1
	switch ev.Kind {
	case MousePress:
		g.mev.SetAction(gh.MouseActionPress)
		g.motionCol, g.motionRow = 0, 0
	case MouseRelease:
		g.mev.SetAction(gh.MouseActionRelease)
		g.motionCol, g.motionRow = 0, 0
	default:
		if col == g.motionCol && row == g.motionRow {
			return nil
		}
		g.mev.SetAction(gh.MouseActionMotion)
	}
	switch ev.Button {
	case MouseLeft:
		g.mev.SetButton(gh.MouseButtonLeft)
	case MouseMiddle:
		g.mev.SetButton(gh.MouseButtonMiddle)
	case MouseRight:
		g.mev.SetButton(gh.MouseButtonRight)
	default:
		g.mev.ClearButton()
	}
	var mods gh.Mods
	if ev.Shift {
		mods |= gh.ModShift
	}
	if ev.Ctrl {
		mods |= gh.ModCtrl
	}
	if ev.Alt {
		mods |= gh.ModAlt
	}
	g.mev.SetMods(mods)
	g.mev.SetPosition(gh.MousePosition{X: float32(max(ev.X, 0)), Y: float32(max(ev.Y, 0))})
	out, err := g.menc.Encode(g.mev)
	if err != nil || len(out) == 0 {
		return nil
	}
	if ev.Kind == MouseDrag {
		g.motionCol, g.motionRow = col, row
	}
	return append([]byte(nil), out...)
}

func (g *Ghostty) ClearScreen() bool {
	if g.Modes().AltScreen {
		return false
	}
	g.ClearSelection()
	y, err := g.t.CursorY()
	if err != nil {
		return false
	}
	x, err := g.t.CursorX()
	if err != nil {
		return false
	}
	seq := "\x1b[3J"
	if y > 0 && !g.drawnBelow(int(y)) {
		seq += "\x1b[H\x1b[" + itoa(int(y)) + "M\x1b[1;" + itoa(int(x)+1) + "H"
	}
	_, _ = g.t.Write([]byte(seq))
	g.t.ScrollViewportBottom()
	g.viewDirty = true
	return true
}

func (g *Ghostty) Reset() {
	g.ClearSelection()
	g.stopRepaint()
	g.t.Reset()
	g.motionCol, g.motionRow = 0, 0
	g.viewDirty = true
}

func (g *Ghostty) LinkAt(col, row int) string {
	ref, err := g.t.GridRef(gh.Point{Tag: gh.PointTagViewport, X: uint16(max(col, 0)), Y: uint32(max(row, 0))})
	if err != nil {
		return ""
	}
	uri, err := ref.HyperlinkURI()
	if err != nil {
		return ""
	}
	return uri
}

func (g *Ghostty) Modes() Modes {
	var m Modes
	for _, mode := range []gh.Mode{gh.ModeAltScreen, gh.ModeAltScreenSave, gh.ModeAltScreenLegacy} {
		if on, err := g.t.Mode(mode); err == nil && on {
			m.AltScreen = true
		}
	}
	for _, mode := range []gh.Mode{gh.ModeX10Mouse, gh.ModeNormalMouse, gh.ModeButtonMouse, gh.ModeAnyMouse} {
		if on, err := g.t.Mode(mode); err == nil && on {
			m.MouseReport = true
		}
	}
	if on, err := g.t.Mode(gh.ModeSGRMouse); err == nil && on {
		m.MouseSGR = true
	}
	if on, err := g.t.Mode(gh.ModeBracketedPaste); err == nil && on {
		m.BracketedPaste = true
	}
	return m
}

func (g *Ghostty) Text(vt bool) string {
	format := gh.FormatterFormatPlain
	if vt {
		format = gh.FormatterFormatVT
	}
	return g.formatAll(format, false)
}

func (g *Ghostty) History() string { return g.formatAll(gh.FormatterFormatVT, true) }

func (g *Ghostty) formatAll(format gh.FormatterFormat, unwrap bool) string {
	sel, err := g.t.SelectAll()
	if err != nil || sel == nil {
		return ""
	}
	text, err := g.t.SelectionFormatString(gh.WithSelection(sel), gh.WithSelectionFormat(format), gh.WithSelectionUnwrap(unwrap), gh.WithSelectionTrim(true))
	if err != nil {
		return ""
	}
	return text
}

func (g *Ghostty) ScrollToRow(row int) {
	g.t.ScrollViewportRow(uint(max(row, 0)))
	g.scrolled = true
}

func (g *Ghostty) SelectRange(startRow, startCol, endRow, endCol int) {
	g.viewDirty = true
	s, err := g.t.GridRef(gh.Point{Tag: gh.PointTagScreen, X: uint16(max(startCol, 0)), Y: uint32(max(startRow, 0))})
	if err != nil {
		return
	}
	e, err := g.t.GridRef(gh.Point{Tag: gh.PointTagScreen, X: uint16(max(endCol, 0)), Y: uint32(max(endRow, 0))})
	if err != nil {
		return
	}
	if g.t.SetSelection(&gh.Selection{Start: *s, End: *e}) == nil {
		g.hasSelection, g.foreign = true, true
	}
}

func (g *Ghostty) SelectAll() {
	g.viewDirty = true
	sel, err := g.t.SelectAll()
	if err != nil || sel == nil {
		return
	}
	_ = g.t.SetSelection(sel)
	g.hasSelection, g.foreign = true, true
}

func (g *Ghostty) ClearSelection() {
	g.viewDirty = true
	_ = g.t.SetSelection(nil)
	g.hasSelection, g.foreign, g.extending = false, false, false
	g.gesture.Reset(g.t)
}

func (g *Ghostty) SelectionText() (string, bool) {
	sel, err := g.t.Selection()
	if err != nil || sel == nil {
		return "", false
	}
	text, err := g.t.SelectionFormatString(gh.WithSelection(sel), gh.WithSelectionTrim(true))
	if err != nil {
		return "", false
	}
	return text, true
}

func (g *Ghostty) Paste(text string) error {
	_, err := g.t.Paste(gh.Paste{
		Location: gh.ClipboardLocationStandard,
		Source:   gh.PasteSourceClipboard,
		MIMEs:    []string{"text/plain"},
		Reader: func(mime string, w io.Writer) error {
			_, err := io.WriteString(w, text)
			return err
		},
		AllowUnsafe: true,
	})
	return err
}

func (g *Ghostty) Write(p []byte) (int, error) {
	g.wrote = true
	if g.rp.armed && !g.rp.on {
		g.watchRepaint(p)
	}
	n, err := g.t.Write(p)
	if g.rp.on && !g.syncing() {
		g.endRepaint()
	}
	return n, err
}

func (g *Ghostty) Busy() bool { return g.busy }

func (g *Ghostty) Title() string {
	title, err := g.t.Title()
	if err != nil {
		return ""
	}
	return title
}

func (g *Ghostty) Responses() []byte {
	out := g.pending
	g.pending = nil
	return out
}

func (g *Ghostty) Scrollback() (lines, cols int) {
	sb, err := g.t.Scrollbar()
	if err != nil {
		return 0, g.cols
	}
	return max(int(sb.Total)-int(sb.Len), 0), g.cols
}

func (g *Ghostty) Resize(cols, rows int) {
	g.viewDirty = true
	if cols <= 0 || rows <= 0 || (cols == g.cols && rows == g.rows) {
		return
	}
	g.cols, g.rows = cols, rows
	_ = g.t.Resize(uint16(cols), uint16(rows), 8, 16)
	g.armRepaint(rows)
}

var asciiText = func() (t [128]string) {
	for i := range t {
		t[i] = string(rune(i))
	}
	return t
}()

func (g *Ghostty) Snapshot() Snapshot {
	if err := g.rs.Update(g.t); err != nil {
		return g.last
	}
	scrolled, wrote := g.scrolled, g.wrote
	g.scrolled, g.wrote = false, false
	dirty, err := g.rs.Dirty()
	if err != nil {
		dirty = gh.RenderStateDirtyFull
	}
	n := g.cols * g.rows
	full := dirty == gh.RenderStateDirtyFull || g.viewDirty || scrolled || len(g.last.Cells) != n
	shiftable := scrolled && !wrote && !g.viewDirty && len(g.last.Cells) == n &&
		len(g.last.Wrapped) == g.rows && len(g.last.RowHash) == g.rows
	if dirty == gh.RenderStateDirtyFalse && !full {
		g.readCursor(&g.last)
		if g.last.ScrollOffset > 0 {
			g.readScrollbar(&g.last)
			if g.last.ScrollOffset <= g.rows {
				g.readBelow(&g.last)
			}
		}
		return g.last
	}
	snap := g.last
	snap.Cols, snap.Rows = g.cols, g.rows
	if title, err := g.t.Title(); err == nil {
		snap.Title = title
	}
	g.readCursor(&snap)
	if full || snap.ScrollOffset > 0 {
		g.readScrollbar(&snap)
	}
	shift, shifting := 0, false
	if shiftable && snap.ScrollbackLines == g.last.ScrollbackLines {
		shift = g.last.ScrollOffset - snap.ScrollOffset
		shifting = shift > -g.rows && shift < g.rows
	}
	kept := func(row int) bool {
		if !shifting {
			return false
		}
		if shift >= 0 {
			return row < g.rows-shift
		}
		return row >= -shift
	}
	if cap(g.spare) < n {
		g.spare = make([]Cell, n)
	}
	cells := g.spare[:n]
	switch {
	case shifting:
		shiftRows(cells, g.last.Cells, shift, g.cols)
	case full:
		clear(cells)
	default:
		copy(cells, g.last.Cells)
	}
	snap.Cells = cells
	if cap(g.spareWrap) < g.rows {
		g.spareWrap = make([]bool, g.rows)
	}
	wrapped := g.spareWrap[:g.rows]
	switch {
	case shifting:
		shiftRows(wrapped, g.last.Wrapped, shift, 1)
	case full || len(g.last.Wrapped) != g.rows:
		clear(wrapped)
	default:
		copy(wrapped, g.last.Wrapped)
	}
	snap.Wrapped = wrapped
	if cap(g.spareHash) < g.rows {
		g.spareHash = make([]uint64, g.rows)
	}
	hashes := g.spareHash[:g.rows]
	allHashes := (full && !shifting) || len(g.last.RowHash) != g.rows
	switch {
	case shifting:
		shiftRows(hashes, g.last.RowHash, shift, 1)
	case !allHashes:
		copy(hashes, g.last.RowHash)
	}
	snap.RowHash = hashes
	if err := g.rs.RowIterator(g.ri); err != nil {
		return g.last
	}
	row := 0
	for g.ri.Next() && row < g.rows {
		if kept(row) {
			_ = g.ri.SetDirty(false)
			row++
			continue
		}
		if !full {
			if rowDirty, err := g.ri.Dirty(); err == nil && !rowDirty {
				row++
				continue
			}
		}
		if err := g.ri.Cells(g.rc); err != nil {
			break
		}
		wrapped[row] = false
		if raw, err := g.ri.Raw(); err == nil {
			if w, err := raw.Wrap(); err == nil {
				wrapped[row] = w
			}
		}
		base := row * g.cols
		for i := range g.cols {
			cells[base+i] = Cell{}
		}
		g.readRow(g.rc, cells[base:base+g.cols])
		if !allHashes {
			hashes[row] = HashRow(cells[base : base+g.cols])
		}
		_ = g.ri.SetDirty(false)
		row++
	}
	if allHashes {
		for r := range g.rows {
			hashes[r] = HashRow(cells[r*g.cols : (r+1)*g.cols])
		}
	}
	_ = g.rs.SetDirty(gh.RenderStateDirtyFalse)
	if snap.ScrollOffset > 0 {
		g.readBelow(&snap)
	} else {
		snap.Below, snap.BelowHash = nil, 0
	}
	g.spare, g.spareWrap, g.spareHash = g.last.Cells, g.last.Wrapped, g.last.RowHash
	g.last = snap
	g.viewDirty = false
	return snap
}

func shiftRows[T any](dst, src []T, shift, width int) {
	if shift >= 0 {
		copy(dst, src[shift*width:])
	} else {
		copy(dst[-shift*width:], src)
	}
}

func (g *Ghostty) readScrollbar(snap *Snapshot) {
	if sb, err := g.t.Scrollbar(); err == nil {
		snap.ScrollbackLines = int(sb.Total) - int(sb.Len)
		snap.ScrollOffset = max(snap.ScrollbackLines-int(sb.Offset), 0)
	}
}

func (g *Ghostty) readBelow(snap *Snapshot) {
	if cap(g.spareBelow) < g.cols {
		g.spareBelow = make([]Cell, g.cols)
	}
	cells := g.spareBelow[:g.cols]
	clear(cells)
	g.t.ScrollViewportDelta(1)
	err := g.below.Update(g.t)
	g.t.ScrollViewportDelta(-1)
	if err == nil {
		err = g.below.RowIterator(g.belowRows)
	}
	if err != nil {
		return
	}
	for range g.rows {
		if !g.belowRows.Next() {
			return
		}
	}
	if err := g.belowRows.Cells(g.belowCells); err != nil {
		return
	}
	g.readRow(g.belowCells, cells)
	g.spareBelow = snap.Below
	snap.Below, snap.BelowHash = cells, HashRow(cells)
}

func (g *Ghostty) readCursor(snap *Snapshot) {
	snap.CursorVisible = false
	if cur, err := g.rs.Cursor(); err == nil && cur != nil {
		snap.CursorVisible = cur.Visible && cur.ViewportHasValue
		snap.CursorCol, snap.CursorRow = int(cur.ViewportX), int(cur.ViewportY)
	}
}

func (g *Ghostty) readRow(rc *gh.RenderStateRowCells, cells []Cell) {
	g.cells.Read(rc, len(cells), g.hasSelection)
	for i, c := range g.cells.Cells {
		fillCell(c, &cells[i])
	}
}

func fillCell(c gh.RowCell, cell *Cell) {
	switch {
	case len(c.Text) == 0:
		cell.Continuation = c.SpacerTail
	case len(c.Text) == 1 && c.Text[0] < 0x80:
		cell.Text = asciiText[c.Text[0]]
	default:
		cell.Text = string(c.Text)
	}
	cell.Selected = c.Selected
	if !c.StyleOK {
		return
	}
	if c.Style.HasForeground {
		cell.FG = rgb(c.Style.Foreground)
	}
	if c.Style.HasBackground {
		cell.BG = rgb(c.Style.Background)
	}
	if c.Style.HasStyling {
		cell.Bold = c.Style.Bold
		cell.Faint = c.Style.Faint
		cell.Italic = c.Style.Italic
		cell.Underline = c.Style.Underline
		cell.Inverse = c.Style.Inverse
	}
}

func rgb(c gh.ColorRGB) color.NRGBA { return color.NRGBA{R: c.R, G: c.G, B: c.B, A: 0xff} }

func ghRGB(c color.NRGBA) *gh.ColorRGB { return &gh.ColorRGB{R: c.R, G: c.G, B: c.B} }

func (g *Ghostty) scheme() gh.ColorScheme {
	if g.dark {
		return gh.ColorSchemeDark
	}
	return gh.ColorSchemeLight
}

func (g *Ghostty) SetColours(c Colours) {
	_ = g.t.SetColorForeground(ghRGB(c.FG))
	_ = g.t.SetColorBackground(ghRGB(c.BG))
	if c.ANSI == ([16]color.NRGBA{}) {
		_ = g.t.SetColorPalette(nil)
	} else {
		p := gh.DefaultPalette()
		for i, a := range c.ANSI {
			p[i] = *ghRGB(a)
		}
		_ = g.t.SetColorPalette(&p)
	}
	was := g.dark
	g.dark = c.Dark
	if was != g.dark {
		if on, err := g.t.Mode(gh.ModeColorSchemeReport); err == nil && on {
			if report, err := gh.ColorSchemeReportEncode(g.scheme()); err == nil {
				g.pending = append(g.pending, report...)
			}
		}
	}
	g.viewDirty = true
}

func (g *Ghostty) Scroll(delta int) {
	g.t.ScrollViewportDelta(delta)
	g.scrolled = true
}

func (g *Ghostty) ScrollToBottom() {
	g.t.ScrollViewportBottom()
	g.scrolled = true
}

func (g *Ghostty) EncodeKey(ev key.Event, text string) []byte {
	if ev.State != key.Press {
		return nil
	}
	k, cp := mapKey(ev.Name)
	if k == gh.KeyUnidentified && text == "" {
		return nil
	}
	g.ev.SetAction(gh.KeyActionPress)
	g.ev.SetKey(k)
	g.ev.SetMods(mapMods(ev.Modifiers))
	g.ev.SetConsumedMods(0)
	g.ev.SetUnshiftedCodepoint(cp)
	g.ev.SetUTF8(text)
	g.enc.SetOptFromTerminal(g.t)
	out, err := g.enc.Encode(g.ev)
	if err != nil || len(out) == 0 {
		return nil
	}
	return append([]byte(nil), out...)
}

func mapMods(m key.Modifiers) gh.Mods {
	var out gh.Mods
	if m.Contain(key.ModShift) {
		out |= gh.ModShift
	}
	if m.Contain(key.ModCtrl) {
		out |= gh.ModCtrl
	}
	if m.Contain(key.ModAlt) {
		out |= gh.ModAlt
	}
	if m.Contain(key.ModSuper) || m.Contain(key.ModCommand) {
		out |= gh.ModSuper
	}
	return out
}

func mapKey(name key.Name) (gh.Key, rune) {
	switch name {
	case key.NameReturn, key.NameEnter:
		return gh.KeyEnter, '\r'
	case key.NameDeleteBackward:
		return gh.KeyBackspace, 0
	case key.NameDeleteForward:
		return gh.KeyDelete, 0
	case key.NameTab:
		return gh.KeyTab, '\t'
	case key.NameEscape:
		return gh.KeyEscape, 0x1b
	case key.NameSpace:
		return gh.KeySpace, ' '
	case key.NameUpArrow:
		return gh.KeyArrowUp, 0
	case key.NameDownArrow:
		return gh.KeyArrowDown, 0
	case key.NameLeftArrow:
		return gh.KeyArrowLeft, 0
	case key.NameRightArrow:
		return gh.KeyArrowRight, 0
	case key.NameHome:
		return gh.KeyHome, 0
	case key.NameEnd:
		return gh.KeyEnd, 0
	case key.NamePageUp:
		return gh.KeyPageUp, 0
	case key.NamePageDown:
		return gh.KeyPageDown, 0
	}
	if len(name) == 1 {
		c := strings.ToLower(string(name))[0]
		switch {
		case c >= 'a' && c <= 'z':
			return gh.KeyA + gh.Key(c-'a'), rune(c)
		case c >= '0' && c <= '9':
			return gh.KeyDigit0 + gh.Key(c-'0'), rune(c)
		}
	}
	return gh.KeyUnidentified, 0
}

func (g *Ghostty) Close() error {
	g.stopRepaint()
	for _, e := range []**gh.SelectionGestureEvent{&g.press, &g.drag, &g.release} {
		if *e != nil {
			(*e).Close()
			*e = nil
		}
	}
	if g.gesture != nil {
		g.gesture.Close(g.t)
		g.gesture = nil
	}
	if g.ev != nil {
		g.ev.Close()
		g.ev = nil
	}
	if g.mev != nil {
		g.mev.Close()
		g.mev = nil
	}
	if g.menc != nil {
		g.menc.Close()
		g.menc = nil
	}
	if g.enc != nil {
		g.enc.Close()
		g.enc = nil
	}
	if g.belowCells != nil {
		g.belowCells.Close()
		g.belowCells = nil
	}
	if g.belowRows != nil {
		g.belowRows.Close()
		g.belowRows = nil
	}
	if g.below != nil {
		g.below.Close()
		g.below = nil
	}
	if g.rc != nil {
		g.rc.Close()
		g.rc = nil
	}
	if g.ri != nil {
		g.ri.Close()
		g.ri = nil
	}
	if g.rs != nil {
		g.rs.Close()
		g.rs = nil
	}
	if g.t != nil {
		g.t.Close()
		g.t = nil
	}
	return nil
}

const maxCopied = 8 << 20

func (g *Ghostty) TakeCopied() (string, bool) {
	if g.copied == nil {
		return "", false
	}
	text := *g.copied
	g.copied = nil
	return text, true
}
