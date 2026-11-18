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
	"github.com/ThreeDotsLabs/bento/internal/ui/windowview"
)

type side struct {
	right                  bool
	top, bottom            dock
	handleLabel, lineLabel string
	strip                  stripView
	origin                 image.Point
	stripAt                image.Rectangle
	icons                  [2][]stripIcon
	handle                 sideHandle
	line                   splitLine
	shownW                 int
	folded, peek           bool
	peekTag, peekBlock     bool
}

func newSides() [2]side {
	return [2]side{
		{top: dockLeftTop, bottom: dockLeftBottom, handleLabel: "handle:left", lineLabel: "handle:left-split"},
		{right: true, top: dockRightTop, bottom: dockRightBottom, handleLabel: "handle:right", lineLabel: "handle:right-split"},
	}
}

func (s *side) storedWidth(u *UI) int {
	if !s.right {
		return u.state.Sidebar.Width
	}
	if w := u.state.RightSidebar.Width; w > 0 {
		return w
	}
	return core.DefaultRightSidebarWidth
}

func (s *side) clampWidth(w int) int {
	if s.right {
		return min(max(w, core.MinRightSidebarWidth), core.MaxRightSidebarWidth)
	}
	return min(max(w, core.MinSidebarWidth), core.MaxSidebarWidth)
}

func (s *side) setWidth(w int) core.Command {
	if s.right {
		return core.SetRightSidebarWidth{Width: w}
	}
	return core.SetSidebarWidth{Width: w}
}

func (s *side) width(u *UI) unit.Dp {
	w := s.storedWidth(u)
	if s.handle.preview {
		w = s.handle.width
	}
	return unit.Dp(s.clampWidth(w))
}

func (s *side) storedTopHeight(u *UI) int {
	if s.right {
		return u.state.RightSidebar.TopHeight
	}
	return u.state.Sidebar.SpacesHeight
}

func (s *side) setTopHeight(h int) core.Command {
	if s.right {
		return core.SetRightTopHeight{Height: h}
	}
	return core.SetSpacesHeight{Height: h}
}

func (u *UI) sideOf(id uiview.ToolWindowID) *side {
	if k := u.docks.place[id]; k == dockRightTop || k == dockRightBottom {
		return &u.sides[1]
	}
	return &u.sides[0]
}

func (s *side) shown(u *UI) bool {
	return u.inDock(s.top) != uiview.TwNone || u.inDock(s.bottom) != uiview.TwNone
}

func (u *UI) inDock(k dock) uiview.ToolWindowID {
	id := u.docks.active[k]
	if id == uiview.TwConcierge && u.fillsPane {
		return uiview.TwNone
	}
	return id
}

func (u *UI) ConciergeFillsPane() bool { return u.fillsPane }

func (u *UI) conciergeFills() bool {
	return u.startShows() && !u.OverviewOpen() && u.docks.shown(uiview.TwConcierge) && u.toolWindowAvailable(uiview.TwConcierge)
}

func (s *side) hasIcons(u *UI) bool {
	for id := uiview.TwSpaces; id < uiview.TwCount; id++ {
		k := u.docks.place[id]
		if toolWindows[id].icon != nil && (k == s.top || k == s.bottom) && u.toolWindowAvailable(id) {
			return true
		}
	}
	return false
}

func (u *UI) layoutBody(gtx layout.Context) layout.Dimensions {
	u.fillsPane = u.conciergeFills()
	left, right := &u.sides[0], &u.sides[1]
	left.origin = image.Pt(0, u.bodyTop)
	right.origin = image.Pt(gtx.Constraints.Max.X-gtx.Dp(theme.StripWidth), u.bodyTop)
	left.stripAt, right.stripAt = image.Rectangle{}, image.Rectangle{}
	for i := range u.sides {
		if s := &u.sides[i]; s.shown(u) {
			s.handle.update(u, s, gtx)
		}
	}
	u.fitColumns(gtx)
	u.mainX, u.footAsks = 0, u.footAsks[:0]
	if left.hasStrip(u) {
		u.mainX += gtx.Dp(theme.StripWidth)
	}
	if left.inRow(u) {
		u.mainX += left.shownW + gtx.Dp(theme.DragHandleHit)
	}
	var children []layout.FlexChild
	if left.hasStrip(u) {
		children = append(children, layout.Rigid(left.strip.layout(u, left)))
	}
	if left.inRow(u) {
		children = append(children, u.sideColumn(left), layout.Rigid(left.handle.layout(u, left)))
	}
	if u.OverviewOpen() {
		children = append(children, layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			u.tabsBottom = u.bodyTop + max(u.Overview.BarPx, gtx.Dp(windowview.OvBarH))
			dims := u.contain(gtx, "the Overview", u.Overview.Layout(&u.WindowView))
			u.layoutPeek(gtx)
			return dims
		}))
	} else if u.fillsPane {
		children = append(children, layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			u.tabsBottom = u.bodyTop
			kit.Fill(gtx, theme.Surface)
			return u.toolWindowBody(uiview.TwConcierge)(gtx)
		}))
	} else {
		children = append(children, layout.Flexed(1, u.layoutMain))
	}
	if right.inRow(u) {
		children = append(children, layout.Rigid(right.handle.layout(u, right)), u.sideColumn(right))
	}
	if right.hasStrip(u) {
		children = append(children, layout.Rigid(right.strip.layout(u, right)))
	}
	return layout.Flex{Axis: layout.Horizontal}.Layout(gtx, children...)
}

func (s *side) hasStrip(u *UI) bool { return !u.look.Strips && (s.hasIcons(u) || u.drag.active) }

func (s *side) inRow(u *UI) bool { return s.shown(u) && !s.folded }

func (u *UI) sideColumn(s *side) layout.FlexChild {
	return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints = layout.Exact(image.Pt(s.shownW, gtx.Constraints.Max.Y))
		return u.layoutSide(gtx, s)
	})
}

const ovBoardLeast unit.Dp = 600

func (u *UI) fitColumns(gtx layout.Context) {
	for i := range u.sides {
		s := &u.sides[i]
		s.shownW, s.folded = gtx.Dp(s.width(u)), false
	}
	if !u.OverviewOpen() {
		u.sides[0].peek, u.sides[1].peek = false, false
		return
	}
	room := gtx.Constraints.Max.X - gtx.Dp(ovBoardLeast)
	for i := range u.sides {
		if u.sides[i].hasStrip(u) {
			room -= gtx.Dp(theme.StripWidth)
		}
	}
	handle := gtx.Dp(theme.DragHandleHit)
	on := [2]bool{u.sides[0].shown(u), u.sides[1].shown(u)}
	want := [2]int{u.sides[0].shownW, u.sides[1].shownW}
	least := [2]int{gtx.Dp(core.MinSidebarWidth), gtx.Dp(core.MinRightSidebarWidth)}
	w := want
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
		on[i], u.sides[i].folded = false, true
		if o := 1 - i; on[o] {
			w[o] = min(want[o], max(least[o], room-handle))
		}
	}
	for i := range u.sides {
		s := &u.sides[i]
		s.shownW = w[i]
		if !s.folded {
			s.peek = false
		}
	}
}

func (u *UI) columnOf(id uiview.ToolWindowID) *side {
	if !u.docks.shown(id) {
		return nil
	}
	s := u.sideOf(id)
	if s.folded && !s.peek {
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
	switch {
	case bottom == uiview.TwNone:
		return u.toolWindowBody(top)(gtx)
	case top == uiview.TwNone:
		return u.toolWindowBody(bottom)(gtx)
	}
	minH := gtx.Dp(theme.ToolHeaderHeight + theme.RowHeight)
	maxH := max(gtx.Constraints.Max.Y-gtx.Dp(u.toolWindowMinHeight(bottom)), minH)
	s.line.update(u, s, gtx, minH, maxH)
	var topH int
	if dp := s.line.heightDp(u, s); dp > 0 {
		topH = gtx.Dp(unit.Dp(dp))
	} else {
		topH = u.toolWindowHeight(top, gtx)
	}
	topH = min(max(topH, minH), maxH)
	dims := layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints = layout.Exact(image.Pt(gtx.Constraints.Max.X, topH))
			return u.toolWindowBody(top)(gtx)
		}),
		layout.Rigid(kit.Hline(theme.Border)),
		layout.Flexed(1, u.toolWindowBody(bottom)),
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
		size := image.Pt(gtx.Dp(theme.DragHandleHit), gtx.Constraints.Max.Y)
		gtx.Constraints = layout.Exact(size)
		h.anchor = s.shownW
		if s.right {
			h.anchor = -(size.X + h.anchor)
		}

		defer clipRect(gtx, size).Pop()
		event.Op(gtx.Ops, &h.tag)
		pointer.CursorColResize.Add(gtx.Ops)
		kit.Labelled(s.handleLabel, func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{Size: size} })(gtx)
		line := image.Rect(size.X/2, 0, size.X/2+1, size.Y)
		kit.FillRectAt(gtx, line, theme.Border)
		return layout.Dimensions{Size: size}
	}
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
