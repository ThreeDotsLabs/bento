package codeview

import (
	"image"
	"math"
	"strings"
	"time"

	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"

	"github.com/ThreeDotsLabs/bento/internal/editor/buffer"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type liveWide struct {
	x, room, wide, cell int
	ver                 uint64
	last                int
	cells               int
	step                time.Time
	rest                float32
}

func (w *liveWide) over() int {
	if w.wide <= w.room {
		return 0
	}
	return w.wide + 2*w.cell - w.room
}

func (w *liveWide) by(dx int) {
	w.x = min(max(w.x+dx, 0), w.over())
}

func (w *liveWide) show(at int) {
	switch {
	case at < w.x:
		w.by(at - 4*w.cell - w.x)
	case at+1 > w.x+w.room:
		w.by(at + 4*w.cell - w.room - w.x)
	default:
		w.by(0)
	}
}

func (l *mdLive) openAt(line int) (liveExtra, bool) {
	for _, e := range l.many {
		if e.blank == 0 && e.from <= line && line <= e.to {
			return e, true
		}
	}
	s := l.shown
	return s, s.to > 0 && s.from <= line && line <= s.to
}

func (l *mdLive) openLines(line int) (from, to int) {
	if e, ok := l.openAt(line); ok {
		return e.from, e.to
	}
	return line, line
}

func (l *mdLive) wideOf(t liveText) *liveWide {
	from, _ := l.openLines(t.from.Line + 1)
	w, ok := l.wides[from]
	if !ok {
		if l.wides == nil {
			l.wides = map[int]*liveWide{}
		}
		w = &liveWide{}
		l.wides[from] = w
	}
	return w
}

func (l *mdLive) dropWides() {
	for from := range l.wides {
		if e, ok := l.openAt(from); !ok || e.from != from {
			delete(l.wides, from)
		}
	}
}

func widestLine(lines []string) int {
	best := 0
	for _, line := range lines {
		n := len(line) + 3*strings.Count(line, "\t")
		if n <= best {
			continue
		}
		if !uiview.AsciiOnly(line) {
			n = uiview.Cells(mdExpandTabs(line))
		}
		best = max(best, n)
	}
	return best
}

func (w *liveWide) fit(l *mdLive, t liveText, room, cell int) {
	from, to := l.openLines(t.from.Line + 1)
	w.room, w.cell = room, cell
	if w.ver != l.ver || w.last != to || w.cells == 0 {
		w.ver, w.last = l.ver, to
		if t.to.Line > t.from.Line {
			w.cells = widestLine(strings.Split(l.st.Buf.Slice(buffer.Range{Start: t.from, End: t.to}), "\n"))
		} else {
			w.cells = widestLine(l.lines[min(from-1, len(l.lines)):min(to, len(l.lines))])
		}
	}
	w.wide = w.cells * cell
	w.by(0)
}

func (u *CodeView) liveWideLines(gtx layout.Context, l *mdLive, w *liveWide, at image.Point, width int, draw layout.Widget) (layout.Dimensions, op.CallOp) {
	for over := w.over(); over > 0 && !l.measuring; over = w.over() {
		ev, ok := gtx.Event(pointer.Filter{Target: w, Kinds: pointer.Scroll, ScrollX: pointer.ScrollRange{Min: -w.x, Max: over - w.x}})
		if !ok {
			break
		}
		if e, ok := ev.(pointer.Event); ok && e.Kind == pointer.Scroll {
			w.by(int(e.Scroll.X))
		}
	}
	base := u.proseOrigin()
	at.X -= w.x
	lines := op.Record(gtx.Ops)
	off := op.Offset(at).Push(gtx.Ops)
	u.setProseOrigin(base.Add(at))
	gtx.Constraints = layout.Constraints{Max: image.Pt(math.MaxInt32, gtx.Constraints.Max.Y)}
	d := draw(gtx)
	off.Pop()
	call := lines.Stop()

	m := op.Record(gtx.Ops)
	edge := max(gtx.Dp(1), 1)
	area := clip.Rect(image.Rect(edge, 0, width-edge, at.Y+d.Size.Y)).Push(gtx.Ops)
	kit.SemanticArea(gtx, "md-open")
	if w.over() > 0 {
		event.Op(gtx.Ops, w)
	}
	call.Add(gtx.Ops)
	area.Pop()
	return d, m.Stop()
}

func (l *mdLive) dragWide(u *CodeView, gtx layout.Context) {
	if !l.drag.on || !l.drag.moved {
		return
	}
	row, t, _, ok := l.caret()
	if !ok || t.kind != liveOpen {
		return
	}
	w := l.wideOf(t)
	g, laid := l.geoms[t.from.Line]
	if !laid || w.over() == 0 || row >= len(l.pane.Md.lefts) {
		return
	}
	left := l.pane.Md.lefts[row] + g.left()
	out := min(l.drag.at.X-left, 0) + max(l.drag.at.X-left-w.room, 0)
	if out == 0 {
		w.step, w.rest = time.Time{}, 0
		return
	}
	dt := dragScrollFrame
	if !w.step.IsZero() {
		dt = min(gtx.Now.Sub(w.step), dragScrollMax)
	}
	w.step = gtx.Now
	w.rest += dragSpeed(out, w.cell) * float32(dt.Seconds())
	dx, was := int(w.rest), w.x
	w.rest -= float32(dx)
	if w.by(dx); w.x == was && dx != 0 {
		return
	}
	l.drag.turns = 0
	u.WakeAt(gtx.Now.Add(dragScrollFrame))
}
