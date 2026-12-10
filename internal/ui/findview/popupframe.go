package findview

import (
	"image"
	"math"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

const popupTop unit.Dp = 90

const popupMargin unit.Dp = 8

var (
	popupWidest unit.Dp = 980
	popupLeast          = [2]unit.Dp{560, 380}
)

const dragSlop unit.Dp = 5

const (
	leastRows  = 3
	leastLines = 3
)

type edge int

const (
	edgeTop edge = iota
	edgeBottom
	edgeLeft
	edgeRight
	edgeTopLeft
	edgeTopRight
	edgeBottomLeft
	edgeBottomRight
	edgeCount
)

var edgeNames = [edgeCount]string{"top", "bottom", "left", "right", "top-left", "top-right", "bottom-left", "bottom-right"}

var edgeCursors = [edgeCount]pointer.Cursor{
	pointer.CursorNorthSouthResize, pointer.CursorNorthSouthResize, pointer.CursorEastWestResize, pointer.CursorEastWestResize,
	pointer.CursorNorthWestResize, pointer.CursorNorthEastResize, pointer.CursorSouthWestResize, pointer.CursorSouthEastResize,
}

func (e edge) moves() (left, top, right, bottom bool) {
	switch e {
	case edgeTop:
		return false, true, false, false
	case edgeBottom:
		return false, false, false, true
	case edgeLeft:
		return true, false, false, false
	case edgeRight:
		return false, false, true, false
	case edgeTopLeft:
		return true, true, false, false
	case edgeTopRight:
		return false, true, true, false
	case edgeBottomLeft:
		return true, false, false, true
	}
	return false, false, true, true
}

type popupKept struct {
	placed     bool
	x, y, w, h float32
	split      float32
}

type popupFrame struct {
	popupKept
	drawn                  image.Rectangle
	room                   image.Point
	lineY, listH, listMost int
	drag                   popupDrag
	head, line             byte
	edges                  [edgeCount]byte
}

type dragKind int

const (
	dragNone dragKind = iota
	dragMove
	dragEdge
	dragLine
)

type popupDrag struct {
	kind       dragKind
	edge       edge
	from       f32.Point
	was        popupKept
	shown      image.Rectangle
	listH      int
	live, deaf bool
}

func scaleOf(gtx layout.Context) float32 {
	if gtx.Metric.PxPerDp <= 0 {
		return 1
	}
	return gtx.Metric.PxPerDp
}

func (p *popupFrame) place(gtx layout.Context, room image.Point, natural int) image.Rectangle {
	m := gtx.Dp(popupMargin)
	most := image.Pt(max(room.X-2*m, 1), max(room.Y-2*m, 1))
	least := image.Pt(min(gtx.Dp(popupLeast[0]), most.X), min(gtx.Dp(popupLeast[1]), most.Y))
	if !p.placed {
		w := min(gtx.Dp(popupWidest), room.X-2*m)
		h := min(natural, room.Y-gtx.Dp(popupTop)-m)
		h = max(h, min(least.Y, most.Y))
		r := image.Rectangle{Min: image.Pt((room.X-w)/2, gtx.Dp(popupTop)), Max: image.Pt((room.X+w)/2, gtx.Dp(popupTop)+h)}
		return pushIn(r, room, m)
	}
	s := scaleOf(gtx)
	w := min(max(int(math.Round(float64(p.w*s))), least.X), most.X)
	h := min(max(int(math.Round(float64(p.h*s))), least.Y), most.Y)
	x, y := int(math.Round(float64(p.x*s))), int(math.Round(float64(p.y*s)))
	return pushIn(image.Rect(x, y, x+w, y+h), room, m)
}

func pushIn(r image.Rectangle, room image.Point, m int) image.Rectangle {
	dx := max(m-r.Min.X, 0) + min(room.X-m-r.Max.X, 0)
	dy := max(m-r.Min.Y, 0) + min(room.Y-m-r.Max.Y, 0)
	if r.Min.X+dx < m {
		dx = m - r.Min.X
	}
	if r.Min.Y+dy < m {
		dy = m - r.Min.Y
	}
	return r.Add(image.Pt(dx, dy))
}

func (p *popupFrame) keep(s float32, r image.Rectangle) {
	p.placed = true
	p.x, p.y = float32(r.Min.X)/s, float32(r.Min.Y)/s
	p.w, p.h = float32(r.Dx())/s, float32(r.Dy())/s
}

func (u *FindView) frameInput(gtx layout.Context) {
	p := &u.Find.frame
	u.handleEvents(gtx, &p.head, dragMove, 0)
	for e := range edgeCount {
		u.handleEvents(gtx, &p.edges[e], dragEdge, e)
	}
	u.handleEvents(gtx, &p.line, dragLine, 0)
}

func (u *FindView) handleEvents(gtx layout.Context, tag event.Tag, kind dragKind, which edge) {
	p := &u.Find.frame
	s := scaleOf(gtx)
	origin := f32.Pt(float32(p.drawn.Min.X), float32(p.drawn.Min.Y))
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: tag, Kinds: pointer.Press | pointer.Drag | pointer.Release | pointer.Cancel})
		if !ok {
			return
		}
		e, ok := ev.(pointer.Event)
		if !ok {
			continue
		}
		at := e.Position.Add(origin)
		d := &p.drag
		switch e.Kind {
		case pointer.Press:
			if e.Buttons != pointer.ButtonPrimary {
				continue
			}
			*d = popupDrag{kind: kind, edge: which, from: at, was: p.popupKept, shown: p.drawn, listH: p.listH}
		case pointer.Drag:
			if d.kind != kind || d.edge != which || d.deaf {
				continue
			}
			delta := at.Sub(d.from)
			if !d.live && math.Hypot(float64(delta.X), float64(delta.Y)) < float64(gtx.Dp(dragSlop)) {
				continue
			}
			d.live = true
			switch kind {
			case dragMove:
				if !p.placed {
					p.keep(s, d.shown)
				}
				p.x, p.y = float32(d.shown.Min.X)/s+delta.X/s, float32(d.shown.Min.Y)/s+delta.Y/s
			case dragEdge:
				p.resize(gtx, d, delta)
			case dragLine:
				p.split = max((float32(d.listH)+delta.Y)/s, 1)
			}
		default:
			if d.kind != kind || d.edge != which {
				continue
			}
			switch {
			case d.live && !d.deaf && kind == dragMove:
				r := p.place(gtx, p.room, d.shown.Dy())
				p.x, p.y = float32(r.Min.X)/s, float32(r.Min.Y)/s
			case d.live && !d.deaf && kind == dragEdge:
				p.keep(s, p.place(gtx, p.room, d.shown.Dy()))
			case d.live && !d.deaf && kind == dragLine:
				p.split = float32(p.listH) / s
			case !d.live && e.Kind == pointer.Release && kind == dragMove && u.ClickCount(gtx, popupID+":head") >= 2:
				if p.placed {
					p.x = (float32(p.room.X)/s - p.w) / 2
					p.y = float32(popupTop)
				}
			case !d.live && e.Kind == pointer.Release && kind == dragLine && u.ClickCount(gtx, popupID+":line") >= 2:
				p.split = 0
			}
			*d = popupDrag{}
		}
	}
}

func (p *popupFrame) resize(gtx layout.Context, d *popupDrag, delta f32.Point) {
	s := scaleOf(gtx)
	m := gtx.Dp(popupMargin)
	room := p.room
	least := image.Pt(min(gtx.Dp(popupLeast[0]), room.X-2*m), min(gtx.Dp(popupLeast[1]), room.Y-2*m))
	r := d.shown
	left, top, right, bottom := d.edge.moves()
	dx, dy := int(math.Round(float64(delta.X))), int(math.Round(float64(delta.Y)))
	if left {
		r.Min.X = min(max(d.shown.Min.X+dx, m), r.Max.X-least.X)
	}
	if right {
		r.Max.X = max(min(d.shown.Max.X+dx, room.X-m), r.Min.X+least.X)
	}
	if top {
		r.Min.Y = min(max(d.shown.Min.Y+dy, m), r.Max.Y-least.Y)
	}
	if bottom {
		r.Max.Y = max(min(d.shown.Max.Y+dy, room.Y-m), r.Min.Y+least.Y)
	}
	p.keep(s, r)
}

func (u *FindView) CancelFindDrag() bool {
	p := &u.Find.frame
	d := &p.drag
	if d.kind == dragNone || !d.live || d.deaf {
		return false
	}
	if d.kind != dragLine {
		p.popupKept = d.was
	}
	d.deaf = true
	return true
}

func (u *FindView) headHandle(gtx layout.Context, size image.Point) {
	p := &u.Find.frame
	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
	event.Op(gtx.Ops, &p.head)
	semantic.LabelOp(popupID + ":head").Add(gtx.Ops)
}

func (u *FindView) edgeHandles(gtx layout.Context, size image.Point) {
	p := &u.Find.frame
	t := gtx.Dp(theme.DragHandleHit)
	c := t * 2
	rects := [edgeCount]image.Rectangle{
		edgeTop:         image.Rect(c, -t/2, size.X-c, t/2),
		edgeBottom:      image.Rect(c, size.Y-t/2, size.X-c, size.Y+t/2),
		edgeLeft:        image.Rect(-t/2, c, t/2, size.Y-c),
		edgeRight:       image.Rect(size.X-t/2, c, size.X+t/2, size.Y-c),
		edgeTopLeft:     image.Rect(-t/2, -t/2, c, c),
		edgeTopRight:    image.Rect(size.X-c, -t/2, size.X+t/2, c),
		edgeBottomLeft:  image.Rect(-t/2, size.Y-c, c, size.Y+t/2),
		edgeBottomRight: image.Rect(size.X-c, size.Y-c, size.X+t/2, size.Y+t/2),
	}
	for e := range edgeCount {
		st := clip.Rect(rects[e]).Push(gtx.Ops)
		edgeCursors[e].Add(gtx.Ops)
		event.Op(gtx.Ops, &p.edges[e])
		semantic.LabelOp(popupID + ":edge:" + edgeNames[e]).Add(gtx.Ops)
		st.Pop()
	}
}

func (u *FindView) lineHandle(gtx layout.Context, width, y int) {
	p := &u.Find.frame
	if p.drag.kind == dragLine && p.drag.live && !p.drag.deaf {
		kit.FillRectAt(gtx, image.Rect(0, y, width, y+max(gtx.Dp(1), 1)), theme.Accent)
	}
	t := gtx.Dp(theme.DragHandleHit)
	st := clip.Rect(image.Rect(0, y-t/2, width, y+t/2+1)).Push(gtx.Ops)
	pointer.CursorNorthSouthResize.Add(gtx.Ops)
	event.Op(gtx.Ops, &p.line)
	semantic.LabelOp(popupID + ":line").Add(gtx.Ops)
	st.Pop()
}

func (u *FindView) listHeight(gtx layout.Context, middle int) int {
	p := &u.Find.frame
	row := gtx.Dp(theme.MenuRowHeight)
	want := row * findListRows
	if p.split > 0 {
		want = gtx.Dp(unit.Dp(p.split))
	}
	least := row * leastRows
	most := middle - 1 - (gtx.Dp(previewHeadHeight) + gtx.Dp(previewLineHeight)*leastLines + gtx.Dp(4))
	return max(min(want, most), least)
}

func (u *FindView) popupAt(gtx layout.Context, rect image.Rectangle, content layout.Widget) {
	macro := op.Record(gtx.Ops)
	size := gtx.Constraints.Max
	stack := clip.Rect{Max: size}.Push(gtx.Ops)
	u.Area(popupID+":scrim", func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{Size: size} })(gtx)
	at := op.Offset(rect.Min).Push(gtx.Ops)
	g := gtx
	g.Constraints = layout.Exact(rect.Size())
	u.Surface(g, gtx.Dp(theme.Radius), u.Area("popup:"+popupID, content))
	u.edgeHandles(g, rect.Size())
	at.Pop()
	stack.Pop()
	kit.Defer(gtx, macro.Stop())
}
