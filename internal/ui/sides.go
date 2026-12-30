package ui

import (
	"image"
	"math"
	"time"

	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
	"github.com/ThreeDotsLabs/bento/internal/ui/windowview"
)

type side struct {
	right                  bool
	top, bottom            dock
	foot                   dock
	handleLabel, lineLabel string
	strip                  stripView
	origin                 image.Point
	stripAt                image.Rectangle
	icons                  [3][]stripIcon
	slots                  [3]image.Rectangle
	lineY                  int
	handle                 sideHandle
	line                   splitLine
	shownW                 int
	folded, peek           bool
	peekTag, peekBlock     bool
	colAt                  image.Rectangle
	splitY                 int
	topWin, botWin         uiview.ToolWindowID
}

func newSides() [2]side {
	return [2]side{
		{top: dockLeftTop, bottom: dockLeftBottom, foot: dockBottomLeft, handleLabel: "handle:left", lineLabel: "handle:left-split"},
		{right: true, top: dockRightTop, bottom: dockRightBottom, foot: dockBottomRight, handleLabel: "handle:right", lineLabel: "handle:right-split"},
	}
}

func (s *side) storedWidth(u *UI) int {
	return u.state.ColumnWidth(s.right)
}

func (s *side) clampWidth(w int) int {
	return core.ClampSidebarWidth(s.right, w)
}

func (s *side) setWidth(w int) core.Command {
	return core.SetColumnWidth(s.right, w)
}

func (s *side) width(u *UI) unit.Dp {
	w := s.storedWidth(u)
	if s.handle.preview {
		w = s.handle.width
	}
	return unit.Dp(s.clampWidth(w))
}

func (s *side) storedTopHeight(u *UI) int {
	return u.state.ColumnTopHeight(s.right)
}

func (s *side) setTopHeight(h int) core.Command {
	return core.SetColumnTopHeight(s.right, h)
}

func (u *UI) sideOf(id uiview.ToolWindowID) *side {
	if k := u.docks.place[id]; k == dockRightTop || k == dockRightBottom || k == dockBottomRight {
		return &u.sides[1]
	}
	return &u.sides[0]
}

func (u *UI) inRowDock(id uiview.ToolWindowID) bool { return u.docks.place[id].inRow() }

func (s *side) shown(u *UI) bool {
	return u.inDock(s.top) != uiview.TwNone || u.inDock(s.bottom) != uiview.TwNone
}

func (u *UI) inDock(k dock) uiview.ToolWindowID { return u.drawnIn(&u.docks, k) }

func (u *UI) ConciergeFillsPane() bool { return u.fillsPane }

func (u *UI) conciergeFills() bool {
	return u.startShows() && !u.OverviewOpen() && u.docks.shown(uiview.TwConcierge) && u.toolWindowAvailable(uiview.TwConcierge)
}

func (s *side) hasIcons(u *UI) bool { return u.hasIconsIn(&u.docks, s) }

func (u *UI) layoutBody(gtx layout.Context) layout.Dimensions {
	u.fillsPane = u.conciergeFills()
	left, right := &u.sides[0], &u.sides[1]
	size := gtx.Constraints.Max
	left.origin = image.Pt(0, u.bodyTop)
	right.origin = image.Pt(size.X-gtx.Dp(theme.StripWidth), u.bodyTop)
	left.stripAt, right.stripAt = image.Rectangle{}, image.Rectangle{}
	for i := range u.sides {
		if s := &u.sides[i]; s.shown(u) {
			s.handle.update(u, s, gtx)
		}
	}
	u.updateRowLines(gtx)
	for i := range u.sides {
		if s := &u.sides[i]; s.shown(u) {
			s.line.update(u, s, gtx, u.plan.colLeast[i], max(u.plan.colMost[i], u.plan.colLeast[i]))
		}
	}
	p := u.planBody(gtx, &u.docks, u.drag.active)
	u.plan = p
	u.fitColumns(p)
	u.placeColumns(p)
	u.mainX, u.footAsks, u.askCards = p.main.Min.X, u.footAsks[:0], u.askCards[:0]
	u.rightOfMain = size.X - p.main.Max.X
	u.rowTop = 0
	if !p.row.Empty() {
		u.rowTop = u.bodyTop + p.rowLine.Min.Y
	}
	at := func(r image.Rectangle, w layout.Widget) {
		if r.Empty() {
			return
		}
		t := op.Offset(r.Min).Push(gtx.Ops)
		cgtx := gtx
		cgtx.Constraints = layout.Exact(r.Size())
		w(cgtx)
		t.Pop()
	}
	at(p.strip[0], left.strip.layout(u, left))
	if !p.col[0].Empty() {
		at(p.col[0], func(gtx layout.Context) layout.Dimensions { return u.layoutSide(gtx, left) })
		at(p.handle[0], left.handle.layout(u, left))
	}
	switch {
	case u.OverviewOpen():
		at(p.main, func(gtx layout.Context) layout.Dimensions {
			u.tabsBottom = u.bodyTop + max(u.Overview.BarPx, gtx.Dp(windowview.OvBarH))
			dims := u.contain(gtx, "the Overview", u.Overview.Layout(&u.WindowView))
			u.layoutPeek(gtx)
			return dims
		})
	case u.fillsPane:
		at(p.main, func(gtx layout.Context) layout.Dimensions {
			u.tabsBottom = u.bodyTop
			kit.Fill(gtx, theme.Surface)
			return u.toolWindowBody(uiview.TwConcierge)(gtx)
		})
	default:
		at(p.main, u.layoutMain)
	}
	if !p.col[1].Empty() {
		at(p.handle[1], right.handle.layout(u, right))
		at(p.col[1], func(gtx layout.Context) layout.Dimensions { return u.layoutSide(gtx, right) })
	}
	if !p.col[0].Empty() {
		left.handle.layoutHit(gtx, left, p.handle[0])
	}
	if !p.col[1].Empty() {
		right.handle.layoutHit(gtx, right, p.handle[1])
	}
	at(p.strip[1], right.strip.layout(u, right))
	if !p.row.Empty() {
		kit.FillRectAt(gtx, p.rowLine, theme.Border)
		kit.FillRectAt(gtx, p.split, theme.Border)
		for _, k := range [2]dock{dockBottomLeft, dockBottomRight} {
			id := u.inDock(k)
			at(p.dock[k], func(gtx layout.Context) layout.Dimensions {
				kit.Fill(gtx, theme.Surface)
				return u.toolWindowBody(id)(gtx)
			})
		}
		u.rowLines[0].layout(gtx, p.rowLine)
		u.rowLines[1].layout(gtx, p.split)
	}
	return layout.Dimensions{Size: size}
}

func (u *UI) placeColumns(p bodyPlan) {
	for i := range u.sides {
		s := &u.sides[i]
		s.colAt, s.splitY, s.topWin, s.botWin = image.Rectangle{}, 0, uiview.TwNone, uiview.TwNone
		if !p.col[i].Empty() {
			s.colAt = p.col[i].Add(image.Pt(0, u.bodyTop))
		}
	}
}

func (s *side) hasStrip(u *UI) bool { return !u.look.Strips && (s.hasIcons(u) || u.drag.active) }

func (s *side) inRow(u *UI) bool { return s.shown(u) && !s.folded }

const ovBoardLeast unit.Dp = 600

func (u *UI) fitColumns(p bodyPlan) {
	for i := range u.sides {
		s := &u.sides[i]
		s.shownW, s.folded = p.w[i], p.folded[i]
		if !s.folded || !u.OverviewOpen() {
			s.peek = false
		}
	}
}

func (u *UI) columnOf(id uiview.ToolWindowID) *side {
	if !u.docks.shown(id) {
		return nil
	}
	s := u.sideOf(id)
	if s.folded && !s.peek && !u.inRowDock(id) {
		return nil
	}
	return s
}

func (u *UI) overviewPanel() *side {
	if !u.OverviewOpen() {
		return nil
	}
	return u.columnOf(uiview.TwAgents)
}

func (u *UI) layoutSide(gtx layout.Context, s *side) layout.Dimensions {
	kit.Fill(gtx, theme.Surface)
	top, bottom := u.inDock(s.top), u.inDock(s.bottom)
	s.topWin, s.botWin = top, bottom
	switch {
	case bottom == uiview.TwNone:
		return u.toolWindowBody(top)(gtx)
	case top == uiview.TwNone:
		return u.toolWindowBody(bottom)(gtx)
	}
	var topH int
	if r := u.plan.dock[s.top]; !r.Empty() && !u.plan.dock[s.bottom].Empty() {
		topH = r.Dy()
	} else {
		row := !u.plan.row.Empty()
		_, minH, maxH := u.columnTop(gtx, s, top, bottom, row)
		s.line.update(u, s, gtx, minH, maxH)
		topH, _, _ = u.columnTop(gtx, s, top, bottom, row)
	}
	s.splitY = s.colAt.Min.Y + topH
	dims := layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints = layout.Exact(image.Pt(gtx.Constraints.Max.X, topH))
			return u.toolWindowBody(top)(gtx)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(1))
			kit.FillRect(gtx, size, theme.Border)
			return layout.Dimensions{Size: size}
		}),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return u.toolWindowBody(bottom)(gtx)
		}),
	)
	s.line.layout(gtx, s, topH)
	return dims
}

type sideHandle struct {
	tag        struct{}
	dragging   bool
	preview    bool
	width      int
	startWidth int
	startX     float32
	anchor     int
}

func (h *sideHandle) update(u *UI, s *side, gtx layout.Context) {
	if h.preview && !h.dragging && s.storedWidth(u) == h.width {
		h.preview = false
	}
	before := int(s.width(u))
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &h.tag, Kinds: pointer.Press | pointer.Drag | pointer.Release | pointer.Cancel})
		if !ok {
			break
		}
		e, ok := ev.(pointer.Event)
		if !ok {
			continue
		}
		x := e.Position.X + float32(h.anchor)
		switch e.Kind {
		case pointer.Press:
			h.dragging = true
			h.startX = x
			h.startWidth = before
			if scale := gtx.Metric.PxPerDp; s.shownW > 0 && scale > 0 {
				h.startWidth = s.clampWidth(int(math.Round(float64(float32(s.shownW) / scale))))
			}
		case pointer.Drag:
			if h.dragging {
				scale := gtx.Metric.PxPerDp
				if scale == 0 {
					scale = 1
				}
				delta := int(math.Round(float64((x - h.startX) / scale)))
				if s.right {
					delta = -delta
				}
				h.width = s.clampWidth(h.startWidth + delta)
				h.preview = true
			}
		case pointer.Release, pointer.Cancel:
			h.dragging = false
		}
	}
	if h.preview && h.width != before {
		u.sink.Push(s.setWidth(h.width))
	}
}

func (h *sideHandle) layout(u *UI, s *side) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		size := image.Pt(gtx.Dp(1), gtx.Constraints.Max.Y)
		gtx.Constraints = layout.Exact(size)
		kit.FillRect(gtx, size, theme.Surface)
		return layout.Dimensions{Size: size}
	}
}

func (h *sideHandle) layoutHit(gtx layout.Context, s *side, r image.Rectangle) {
	if r.Empty() {
		return
	}
	hit := gtx.Dp(theme.DragHandleHit)
	area := image.Rect(r.Min.X-hit/2, r.Min.Y, r.Min.X-hit/2+hit, r.Max.Y)
	h.anchor = s.shownW
	if s.right {
		h.anchor = -(r.Dx() + h.anchor)
	}
	defer op.Offset(area.Min).Push(gtx.Ops).Pop()
	defer clip.Rect{Max: area.Size()}.Push(gtx.Ops).Pop()
	event.Op(gtx.Ops, &h.tag)
	pointer.CursorColResize.Add(gtx.Ops)
	kit.Labelled(s.handleLabel, func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{Size: area.Size()} })(gtx)
}

type splitLine struct {
	tag       struct{}
	dragging  bool
	moved     bool
	preview   bool
	height    int
	startY    float32
	startPx   int
	shownPx   int
	clicked   bool
	lastPress time.Duration
}

const doubleClickGap = 400 * time.Millisecond

func (l *splitLine) heightDp(u *UI, s *side) int {
	if l.preview {
		return l.height
	}
	return s.storedTopHeight(u)
}

func (l *splitLine) update(u *UI, s *side, gtx layout.Context, minPx, maxPx int) {
	if l.preview && !l.dragging && s.storedTopHeight(u) == l.height {
		l.preview = false
	}
	before := l.heightDp(u, s)
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &l.tag, Kinds: pointer.Press | pointer.Drag | pointer.Release | pointer.Cancel})
		if !ok {
			break
		}
		e, ok := ev.(pointer.Event)
		if !ok {
			continue
		}
		switch e.Kind {
		case pointer.Press:
			if l.clicked && !l.moved && e.Time-l.lastPress < doubleClickGap {
				l.clicked, l.dragging, l.preview = false, false, false
				u.sink.Push(s.setTopHeight(0))
				continue
			}
			l.clicked, l.lastPress = true, e.Time
			l.dragging, l.moved = true, false
			l.startY, l.startPx = e.Position.Y, l.shownPx
		case pointer.Drag:
			if l.dragging {
				px := l.startPx + int(math.Round(float64(e.Position.Y-l.startY)))
				px = min(max(px, minPx), maxPx)
				scale := gtx.Metric.PxPerDp
				if scale == 0 {
					scale = 1
				}
				l.height = int(math.Round(float64(px) / float64(scale)))
				l.preview, l.moved = true, true
			}
		case pointer.Release, pointer.Cancel:
			l.dragging = false
		}
	}
	if l.preview && l.height != before {
		u.sink.Push(s.setTopHeight(l.height))
	}
}

func (l *splitLine) layout(gtx layout.Context, s *side, y int) {
	l.shownPx = y
	hit := gtx.Dp(theme.DragHandleHit)
	r := image.Rect(0, y-hit/2, gtx.Constraints.Max.X, y-hit/2+hit)
	defer clip.Rect(r).Push(gtx.Ops).Pop()
	event.Op(gtx.Ops, &l.tag)
	pointer.CursorRowResize.Add(gtx.Ops)
	kit.Labelled(s.lineLabel, func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{} })(gtx)
}
