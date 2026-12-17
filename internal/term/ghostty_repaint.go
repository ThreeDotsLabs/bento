//go:build (((darwin && arm64) || (linux && (arm64 || amd64))) && cgo && !noghostty) || ghostty

package term

import (
	"strconv"
	"strings"
	"unicode"

	gh "go.mitchellh.com/libghostty"
)

type repaintWatch struct {
	armed bool
	rows  int
	head  []byte
	on    bool
	end   *gh.TrackedGridRef
}

const maxRepaintHead = 8 << 10

func (g *Ghostty) armRepaint(rows int) {
	if !g.rp.armed || rows < g.rp.rows {
		g.rp.rows = rows
	}
	g.rp.armed = true
}

func (g *Ghostty) watchRepaint(p []byte) {
	if g.Modes().AltScreen {
		g.disarmRepaint()
		return
	}
	head := append(g.rp.head, p...)
	switch scanRepaint(head, g.rp.rows) {
	case repaintNone:
		if len(head) > maxRepaintHead {
			g.disarmRepaint()
			return
		}
		g.rp.head = head
		return
	case repaintOther:
		g.disarmRepaint()
		return
	}
	g.disarmRepaint()
	g.rp.on = true
	h, err := g.t.ScrollbackRows()
	if err != nil || h == 0 {
		return
	}
	g.rp.end, err = g.t.TrackGridRef(gh.Point{Tag: gh.PointTagHistory, Y: uint32(h - 1)})
	if err != nil {
		g.rp.end = nil
	}
}

func (g *Ghostty) disarmRepaint() {
	g.rp.armed, g.rp.head = false, nil
}

func (g *Ghostty) syncing() bool {
	on, err := g.t.Mode(gh.ModeSyncOutput)
	return err == nil && on
}

func (g *Ghostty) endRepaint() {
	g.rp.on = false
	end := g.rp.end
	g.rp.end = nil
	if end == nil {
		return
	}
	defer end.Close()
	if g.Modes().AltScreen {
		return
	}
	pt, err := end.Point(gh.PointTagScreen)
	if err != nil {
		return
	}
	h0 := int(pt.Y) + 1
	u, err := g.t.ScrollbackRows()
	if err != nil {
		return
	}
	hn := int(u)
	if h0 > hn {
		return
	}
	drawn := hn - h0 + g.rows
	look := min(h0, 3*drawn+100)
	row, keep, ok := duplicateTail(g.rowTexts(h0-look, look), g.rowTexts(h0, drawn), minDuplicate)
	if !ok {
		return
	}
	from := h0 - look + row
	col := 0
	if keep > 0 {
		if col = g.colOfLetter(from, keep); col <= 0 {
			return
		}
	}
	g.dropHistory(from, col, h0, hn)
}

func (g *Ghostty) rowTexts(y, n int) []string {
	if n <= 0 {
		return nil
	}
	if text, ok := g.rangeText(y, y+n-1); ok {
		if lines := strings.Split(text, "\n"); len(lines) == n {
			return lines
		}
	}
	out := make([]string, 0, n)
	for i := y; i < y+n; i++ {
		text, _ := g.rangeText(i, i)
		out = append(out, text)
	}
	return out
}

func (g *Ghostty) rangeText(y0, y1 int) (string, bool) {
	s, err := g.t.GridRef(gh.Point{Tag: gh.PointTagScreen, X: 0, Y: uint32(y0)})
	if err != nil {
		return "", false
	}
	e, err := g.t.GridRef(gh.Point{Tag: gh.PointTagScreen, X: uint16(g.cols - 1), Y: uint32(y1)})
	if err != nil {
		return "", false
	}
	text, err := g.t.SelectionFormatString(gh.WithSelection(&gh.Selection{Start: *s, End: *e}),
		gh.WithSelectionFormat(gh.FormatterFormatPlain), gh.WithSelectionUnwrap(false), gh.WithSelectionTrim(true))
	if err != nil {
		return "", false
	}
	return strings.TrimSuffix(strings.ReplaceAll(text, "\r\n", "\n"), "\n"), true
}

func (g *Ghostty) colOfLetter(y, n int) int {
	seen := 0
	for x := 0; x < g.cols; x++ {
		ref, err := g.t.GridRef(gh.Point{Tag: gh.PointTagScreen, X: uint16(x), Y: uint32(y)})
		if err != nil {
			return -1
		}
		cps, err := ref.Graphemes()
		if err != nil {
			return -1
		}
		for i, cp := range cps {
			if unicode.IsSpace(rune(cp)) {
				continue
			}
			if seen == n {
				if i > 0 {
					return -1
				}
				return x
			}
			seen++
		}
	}
	return -1
}

func (g *Ghostty) dropHistory(from, col, h0, hn int) {
	start := from
	if col > 0 {
		start = from + 1
	}
	n := h0 - start
	if n <= 0 && col == 0 {
		return
	}
	if st, err := g.t.CursorStyle(); err != nil || st.BgColor().Tag != gh.StyleColorNone {
		return
	}
	for _, m := range []gh.Mode{gh.ModeOrigin, gh.ModeLeftRightMargin} {
		if on, err := g.t.Mode(m); err != nil || on {
			return
		}
	}
	cx, errX := g.t.CursorX()
	cy, errY := g.t.CursorY()
	if errX != nil || errY != nil {
		return
	}
	bottom, _ := g.t.ViewportActive()
	pending := g.pending
	pull := hn - from
	tall := g.rows + pull
	cup := func(row, col int) string { return "\x1b[" + strconv.Itoa(row) + ";" + strconv.Itoa(col) + "H" }

	_, _ = g.t.Write([]byte(cup(g.rows, 1)))
	_ = g.t.Resize(uint16(g.cols), uint16(tall), uint32(g.cellW), uint32(g.cellH))
	if h, err := g.t.ScrollbackRows(); err == nil && int(h) == from {
		var seq strings.Builder
		if col > 0 {
			seq.WriteString(cup(1, col+1) + "\x1b[K")
		}
		if n > 0 {
			seq.WriteString(cup(start-from+1, 1) + "\x1b[" + strconv.Itoa(n) + "M")
		}
		seq.WriteString(cup(tall-max(n, 0), 1))
		_, _ = g.t.Write([]byte(seq.String()))
	} else {
		_, _ = g.t.Write([]byte(cup(tall, 1)))
	}
	_ = g.t.Resize(uint16(g.cols), uint16(g.rows), uint32(g.cellW), uint32(g.cellH))
	_, _ = g.t.Write([]byte(cup(int(cy)+1, int(cx)+1)))
	g.pending = pending
	if bottom {
		g.t.ScrollViewportBottom()
	}
	g.viewDirty = true
}

func (g *Ghostty) stopRepaint() {
	g.disarmRepaint()
	g.rp.on = false
	if g.rp.end != nil {
		g.rp.end.Close()
		g.rp.end = nil
	}
}

func (g *Ghostty) drawnBelow(y int) bool {
	if y+1 >= g.rows {
		return false
	}
	h, err := g.t.ScrollbackRows()
	if err != nil {
		return false
	}
	for _, row := range g.rowTexts(int(h)+y+1, g.rows-y-1) {
		if strings.TrimSpace(row) != "" {
			return true
		}
	}
	return false
}
