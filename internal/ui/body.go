package ui

import (
	"image"
	"math"
	"time"

	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/unit"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

const rowMainLeast unit.Dp = 150

const rowDockLeast unit.Dp = 320

const halfShare = core.MaxBottomRowShare / 2

type bodyPlan struct {
	size                  image.Point
	scale                 float32
	strip                 [2]image.Rectangle
	w                     [2]int
	folded                [2]bool
	col, handle           [2]image.Rectangle
	main                  image.Rectangle
	dock                  [dockCount]image.Rectangle
	row, rowLine, split   image.Rectangle
	rowLeast, rowMost     int
	splitLeast, splitMost int
	colLeast, colMost     [2]int
}

func (u *UI) drawnIn(d *docks, k dock) uiview.ToolWindowID {
	id := d.active[k]
	if id == uiview.TwConcierge && u.fillsPane {
		return uiview.TwNone
	}
	return id
}

func (u *UI) hasIconsIn(d *docks, s *side) bool {
	for id := uiview.TwSpaces; id < uiview.TwCount; id++ {
		k := d.place[id]
		if toolWindows[id].icon != nil && (k == s.top || k == s.bottom || k == s.foot) && u.toolWindowAvailable(id) {
			return true
		}
	}
	return false
}

func (u *UI) planBody(gtx layout.Context, d *docks, dragging bool) bodyPlan {
	size := gtx.Constraints.Max
	p := bodyPlan{size: size, scale: gtx.Metric.PxPerDp}
	sw, hw := gtx.Dp(theme.StripWidth), gtx.Dp(theme.DragHandleHit)
	var on [2]bool
	x0, x1 := 0, size.X
	for i := range u.sides {
		s := &u.sides[i]
		on[i] = u.drawnIn(d, s.top) != uiview.TwNone || u.drawnIn(d, s.bottom) != uiview.TwNone
		if u.look.Strips || !(u.hasIconsIn(d, s) || dragging) {
			continue
		}
		if s.right {
			p.strip[i] = image.Rect(size.X-sw, 0, size.X, size.Y)
			x1 = size.X - sw
		} else {
			p.strip[i] = image.Rect(0, 0, sw, size.Y)
			x0 = sw
		}
	}
	p.w, p.folded = u.fitWidths(gtx, x1-x0, on)

	upper := size.Y
	bl, br := u.drawnIn(d, dockBottomLeft), u.drawnIn(d, dockBottomRight)
	if bl != uiview.TwNone || br != uiview.TwNone {
		upper = size.Y - u.rowHeight(gtx, &p, bl, br) - 1
		p.rowLine = image.Rect(x0, upper, x1, upper+1)
		p.row = image.Rect(x0, upper+1, x1, size.Y)
		switch {
		case bl != uiview.TwNone && br != uiview.TwNone:
			x := u.rowSplit(gtx, &p)
			p.dock[dockBottomLeft] = image.Rect(p.row.Min.X, p.row.Min.Y, x, p.row.Max.Y)
			p.split = image.Rect(x, p.row.Min.Y, x+1, p.row.Max.Y)
			p.dock[dockBottomRight] = image.Rect(x+1, p.row.Min.Y, p.row.Max.X, p.row.Max.Y)
		case bl != uiview.TwNone:
			p.dock[dockBottomLeft] = p.row
		default:
			p.dock[dockBottomRight] = p.row
		}
	}

	mx0, mx1 := x0, x1
	for i := range u.sides {
		if !on[i] || p.folded[i] {
			continue
		}
		s, w := &u.sides[i], p.w[i]
		if s.right {
			p.col[i] = image.Rect(x1-w, 0, x1, upper)
			p.handle[i] = image.Rect(x1-w-hw, 0, x1-w, upper)
			mx1 = x1 - w - hw
		} else {
			p.col[i] = image.Rect(x0, 0, x0+w, upper)
			p.handle[i] = image.Rect(x0+w, 0, x0+w+hw, upper)
			mx0 = x0 + w + hw
		}
		u.planColumn(gtx, d, i, p.col[i], &p)
	}
	p.main = image.Rect(mx0, 0, max(mx1, mx0), upper)
	return p
}

func (u *UI) planColumn(gtx layout.Context, d *docks, i int, col image.Rectangle, p *bodyPlan) {
	s := &u.sides[i]
	top, bottom := u.drawnIn(d, s.top), u.drawnIn(d, s.bottom)
	switch {
	case top != uiview.TwNone && bottom != uiview.TwNone:
		cgtx := gtx
		cgtx.Constraints = layout.Exact(col.Size())
		var h int
		h, p.colLeast[i], p.colMost[i] = u.columnTop(cgtx, s, top, bottom, !p.row.Empty())
		p.dock[s.top] = image.Rect(col.Min.X, col.Min.Y, col.Max.X, col.Min.Y+h)
		p.dock[s.bottom] = image.Rect(col.Min.X, col.Min.Y+h+1, col.Max.X, col.Max.Y)
	case top != uiview.TwNone:
		p.dock[s.top] = col
	case bottom != uiview.TwNone:
		p.dock[s.bottom] = col
	}
}

func (u *UI) columnTop(gtx layout.Context, s *side, top, bottom uiview.ToolWindowID, row bool) (h, least, most int) {
	height := gtx.Constraints.Max.Y
	least = gtx.Dp(theme.ToolHeaderHeight + theme.RowHeight)
	tight := height < gtx.Dp(u.toolWindowMinHeight(top))+gtx.Dp(u.toolWindowMinHeight(bottom))+1
	if tight {
		most = max(height-1-least, least)
	} else {
		most = max(height-gtx.Dp(u.toolWindowMinHeight(bottom)), least)
	}
	switch dp := s.line.heightDp(u, s); {
	case dp > 0:
		h = gtx.Dp(unit.Dp(dp))
	case tight:
		h = height / 2
	default:
		h = u.toolWindowHeight(top, gtx, bottom, row)
	}
	return min(max(h, least), most), least, most
}

func (u *UI) rowHeight(gtx layout.Context, p *bodyPlan, ids ...uiview.ToolWindowID) int {
	least := 0
	for _, id := range ids {
		if id != uiview.TwNone {
			least = max(least, gtx.Dp(u.toolWindowMinHeight(id)))
		}
	}
	most := max(p.size.Y-gtx.Dp(rowMainLeast)-1, least)
	p.rowLeast, p.rowMost = least, most
	share := u.rowLines[0].shareNow(u.state.BottomRow.Height)
	h := int(math.Round(float64(p.size.Y) * float64(share) / core.MaxBottomRowShare))
	return min(max(h, least), most)
}

func (u *UI) rowSplit(gtx layout.Context, p *bodyPlan) int {
	w := p.row.Dx()
	least := gtx.Dp(rowDockLeast)
	most := w - least - 1
	if most < least {
		least, most = w/2, w/2
	}
	p.splitLeast, p.splitMost = least, most
	share := u.rowLines[1].shareNow(u.state.BottomRow.Split)
	x := int(math.Round(float64(w) * float64(share) / core.MaxBottomRowShare))
	return p.row.Min.X + min(max(x, least), most)
}

func (u *UI) fitWidths(gtx layout.Context, wide int, on [2]bool) (w [2]int, folded [2]bool) {
	for i := range u.sides {
		w[i] = gtx.Dp(u.sides[i].width(u))
	}
	if !u.OverviewOpen() {
		return w, folded
	}
	room := wide - gtx.Dp(ovBoardLeast)
	handle := gtx.Dp(theme.DragHandleHit)
	want := w
	least := [2]int{gtx.Dp(core.MinSidebarWidth), gtx.Dp(core.MinRightSidebarWidth)}
	over := func() int {
		n := -room
		for i := range w {
			if on[i] {
				n += w[i] + handle
			}
		}
		return n
	}
	for _, i := range [2]int{1, 0} {
		if n := over(); n > 0 && on[i] {
			w[i] = max(least[i], w[i]-n)
		}
	}
	for _, i := range [2]int{1, 0} {
		if over() <= 0 {
			break
		}
		if !on[i] {
			continue
		}
		on[i], folded[i] = false, true
		if o := 1 - i; on[o] {
			w[o] = min(want[o], max(least[o], room-handle))
		}
	}
	return w, folded
}

type rowLine struct {
	tag       struct{}
	vertical  bool
	label     string
	dragging  bool
	moved     bool
	preview   bool
	share     int
	start     float32
	startPx   int
	clicked   bool
	lastPress time.Duration
}

func newRowLines() [2]rowLine {
	return [2]rowLine{{vertical: true, label: "handle:bottom-row"}, {label: "handle:bottom-split"}}
}

func (l *rowLine) shareNow(stored int) int {
	s := stored
	if l.preview {
		s = l.share
	}
	if s <= 0 {
		return halfShare
	}
	return s
}

func (l *rowLine) command(share int) core.Command {
	if l.vertical {
		return core.SetBottomRowHeight{Share: share}
	}
	return core.SetBottomRowSplit{Share: share}
}

func (l *rowLine) update(u *UI, gtx layout.Context, stored, px, whole, least, most int) {
	if l.preview && !l.dragging && stored == l.share {
		l.preview = false
	}
	before := l.shareNow(stored)
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &l.tag, Kinds: pointer.Press | pointer.Drag | pointer.Release | pointer.Cancel})
		if !ok {
			break
		}
		e, ok := ev.(pointer.Event)
		if !ok {
			continue
		}
		at := e.Position.X
		if l.vertical {
			at = e.Position.Y
		}
		switch e.Kind {
		case pointer.Press:
			if l.clicked && !l.moved && e.Time-l.lastPress < doubleClickGap {
				l.clicked, l.dragging, l.preview = false, false, false
				u.sink.Push(l.command(0))
				continue
			}
			l.clicked, l.lastPress = true, e.Time
			l.dragging, l.moved = true, false
			l.start, l.startPx = at, px
		case pointer.Drag:
			if !l.dragging || whole <= 0 {
				continue
			}
			delta := int(math.Round(float64(at - l.start)))
			if l.vertical {
				delta = -delta
			}
			n := min(max(l.startPx+delta, least), most)
			l.share = min(max(int(math.Round(float64(n)*core.MaxBottomRowShare/float64(whole))), 1), core.MaxBottomRowShare)
			l.preview, l.moved = true, true
		case pointer.Release, pointer.Cancel:
			l.dragging = false
		}
	}
	if l.preview && l.share != before {
		u.sink.Push(l.command(l.share))
	}
}

func (l *rowLine) layout(gtx layout.Context, r image.Rectangle) {
	if r.Empty() {
		return
	}
	hit := gtx.Dp(theme.DragHandleHit)
	area := image.Rect(r.Min.X-hit/2, r.Min.Y, r.Min.X-hit/2+hit, r.Max.Y)
	cursor := pointer.CursorColResize
	if l.vertical {
		area = image.Rect(r.Min.X, r.Min.Y-hit/2, r.Max.X, r.Min.Y-hit/2+hit)
		cursor = pointer.CursorRowResize
	}
	defer clip.Rect(area).Push(gtx.Ops).Pop()
	event.Op(gtx.Ops, &l.tag)
	cursor.Add(gtx.Ops)
	kit.Labelled(l.label, func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{Size: area.Size()} })(gtx)
}

func (u *UI) updateRowLines(gtx layout.Context) {
	p := &u.plan
	whole := 0
	if !p.row.Empty() {
		whole = p.size.Y
	}
	u.rowLines[0].update(u, gtx, u.state.BottomRow.Height, p.row.Dy(), whole, p.rowLeast, p.rowMost)
	whole = 0
	if !p.split.Empty() {
		whole = p.row.Dx()
	}
	u.rowLines[1].update(u, gtx, u.state.BottomRow.Split, p.split.Min.X-p.row.Min.X, whole, p.splitLeast, p.splitMost)
}

func (u *UI) rowWindowWidth(id uiview.ToolWindowID) (unit.Dp, bool) {
	k := u.docks.place[id]
	r := u.plan.dock[k]
	if !k.inRow() || r.Empty() || u.plan.scale == 0 {
		return 0, false
	}
	return unit.Dp(float32(r.Dx()) / u.plan.scale), true
}
