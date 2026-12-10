package kit

import (
	"slices"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"
)

type pageEdge struct {
	start, end      event.Tag
	n, first, count int
	seek, wait      int
	shown           [2]int
	seen            map[event.Tag]bool
}

func (u *Kit) PageList(gtx layout.Context, l *widget.List, n int, row layout.ListElement) layout.Dimensions {
	return u.pageEdged(gtx, &l.List, n, func() layout.Dimensions { return u.MaterialList(gtx, l, n, row) })
}

func (u *Kit) OverlayPageList(gtx layout.Context, l *widget.List, n int, row layout.ListElement) layout.Dimensions {
	return u.pageEdged(gtx, &l.List, n, func() layout.Dimensions { return u.OverlayList(gtx, l, n, row) })
}

func (u *Kit) pageEdged(gtx layout.Context, l *layout.List, n int, draw func() layout.Dimensions) layout.Dimensions {
	e := u.pageEdges[l]
	if e == nil {
		if u.pageEdges == nil {
			u.pageEdges = map[*layout.List]*pageEdge{}
		}
		if u.marks == nil {
			u.marks = map[event.Tag]bool{}
		}
		e = &pageEdge{start: new(int), end: new(int), seen: map[event.Tag]bool{}}
		u.marks[e.start], u.marks[e.end] = true, true
		u.pageEdges[l] = e
	}
	tabMark(gtx, e.start)
	dims := draw()
	tabMark(gtx, e.end)
	e.n, e.first, e.count = n, l.Position.First, l.Position.Count
	return dims
}

func (u *Kit) keepPageEdges(gtx layout.Context, scopes []string, was event.Tag) bool {
	on := false
	for _, e := range u.pageEdges {
		if gtx.Source.Focused(e.start) || gtx.Source.Focused(e.end) {
			on = true
		} else {
			e.seek = 0
		}
	}
	if !on {
		return false
	}
	u.edgeRested = true
	u.tabOrder = gtx.Source.FocusOrder(u.tabOrder[:0])
	var stops []event.Tag
	if len(scopes) > 0 {
		stops, _, _ = u.TabStops(scopes, u.tabOrder)
	}
	return u.stepPageEdges(gtx, u.tabOrder, stops, was)
}

func (u *Kit) edgeAfter(order, stops []event.Tag, from event.Tag, back bool) event.Tag {
	if len(u.pageEdges) == 0 {
		return nil
	}
	at := -1
	for i, t := range order {
		if t == from {
			at = i
		}
	}
	if at < 0 {
		return nil
	}
	step := 1
	if back {
		step = -1
	}
	n := len(order)
	for k := 1; k < n; k++ {
		t := order[((at+step*k)%n+n)%n]
		for _, e := range u.pageEdges {
			if t == e.end && !back || t == e.start && back {
				return t
			}
		}
		if u.marks[t] {
			return nil
		}
		for _, s := range stops {
			if s == t {
				return nil
			}
		}
	}
	return nil
}

func (u *Kit) stepPageEdges(gtx layout.Context, order, stops []event.Tag, was event.Tag) bool {
	for l, e := range u.pageEdges {
		atEnd, atStart := gtx.Source.Focused(e.end), gtx.Source.Focused(e.start)
		if !atEnd && !atStart {
			e.seek = 0
			continue
		}
		back := atStart
		mark := e.end
		if atStart {
			mark = e.start
		}
		if e.seek == 0 && was != nil && !u.marks[was] {
			travelBack := u.orderBefore(order, mark, was)
			if travelBack != back && len(u.drawn(e, order)) > 0 {
				return u.enterPast(gtx, order, stops, mark, was, travelBack)
			}
			back = travelBack
		}
		if e.seek != 0 {
			back = e.seek < 0
		}
		if e.seek == 0 {
			e.seek = 1
			if back {
				e.seek = -1
			}
			clear(e.seen)
			e.wait = 0
			e.shown = [2]int{-1, -1}
			u.noteDrawn(e, order)
			if !u.scrollBeyond(gtx, l, e) {
				e.seek = 0
				return u.passOnFrom(gtx, order, stops, e, back)
			}
			return true
		}
		if e.wait > 0 {
			e.wait--
			gtx.Execute(op.InvalidateCmd{})
			return true
		}
		if to := u.newStop(e, order); to != nil {
			e.seek = 0
			gtx.Execute(key.FocusCmd{Tag: to})
			u.lastFocus = to
			return true
		}
		u.noteDrawn(e, order)
		if e.shown == [2]int{e.first, e.count} || !u.scrollBeyond(gtx, l, e) {
			e.seek = 0
			return u.passOnFrom(gtx, order, stops, e, back)
		}
		return true
	}
	return false
}

func (u *Kit) drawn(e *pageEdge, order []event.Tag) []event.Tag {
	from, to := -1, -1
	for i, t := range order {
		switch t {
		case e.start:
			from = i
		case e.end:
			to = i
		}
	}
	if from < 0 || to < from {
		return nil
	}
	var in []event.Tag
	for _, t := range order[from+1 : to] {
		if !u.marks[t] && !u.notChosenSet[t] {
			in = append(in, t)
		}
	}
	return in
}

func (u *Kit) noteDrawn(e *pageEdge, order []event.Tag) {
	for _, t := range u.drawn(e, order) {
		e.seen[t] = true
	}
}

func (u *Kit) newStop(e *pageEdge, order []event.Tag) event.Tag {
	var found event.Tag
	for _, t := range u.drawn(e, order) {
		if e.seen[t] {
			continue
		}
		found = t
		if e.seek > 0 {
			break
		}
	}
	return found
}

func (u *Kit) scrollBeyond(gtx layout.Context, l *layout.List, e *pageEdge) bool {
	p := &l.Position
	switch {
	case e.seek > 0 && e.first+e.count < e.n:
		*p = layout.Position{BeforeEnd: true, First: e.first + e.count}
	case e.seek < 0 && e.first > 0:
		*p = layout.Position{BeforeEnd: true, First: e.first - 1}
	default:
		return false
	}
	e.shown = [2]int{e.first, e.count}
	e.wait = 1
	gtx.Execute(op.InvalidateCmd{})
	return true
}

func (u *Kit) passOnFrom(gtx layout.Context, order, stops []event.Tag, e *pageEdge, back bool) bool {
	mark := e.end
	if back {
		mark = e.start
	}
	return u.passOnMark(gtx, order, stops, mark, back)
}

func (u *Kit) passOnMark(gtx layout.Context, order, stops []event.Tag, mark event.Tag, back bool) bool {
	at := -1
	for i, t := range order {
		if t == mark {
			at = i
		}
	}
	if at < 0 {
		return true
	}
	ok := func(t event.Tag) bool { return !u.marks[t] && !u.notChosenSet[t] }
	if stops != nil {
		ok = func(t event.Tag) bool {
			for _, s := range stops {
				if s == t {
					return true
				}
			}
			return false
		}
	}
	step := 1
	if back {
		step = -1
	}
	n := len(order)
	for k := 1; k < n; k++ {
		if t := order[((at+step*k)%n+n)%n]; ok(t) {
			gtx.Execute(key.FocusCmd{Tag: t})
			u.lastFocus = t
			return true
		}
	}
	return true
}

func (u *Kit) isScopeMark(scopes []string, t event.Tag) bool {
	for _, id := range scopes {
		start, end := u.tabMarks(id)
		if t == start || t == end {
			return true
		}
	}
	return false
}

func (u *Kit) orderBefore(order []event.Tag, at, from event.Tag) bool {
	ia, ifrom := -1, -1
	for i, t := range order {
		switch t {
		case at:
			ia = i
		case from:
			ifrom = i
		}
	}
	return ia >= 0 && ifrom > ia
}

func (u *Kit) bareListAfter(order, stops []event.Tag, from event.Tag, back bool) event.Tag {
	at := slices.Index(order, from)
	if at < 0 {
		return nil
	}
	step := 1
	if back {
		step = -1
	}
	n := len(order)
	for k := 1; k < n; k++ {
		t := order[((at+step*k)%n+n)%n]
		if slices.Contains(stops, t) {
			return nil
		}
		if e := u.edgeOf(t); e != nil && u.entersList(t, back) {
			if len(u.drawn(e, order)) > 0 {
				return nil
			}
			return t
		}
	}
	return nil
}

func (u *Kit) edgeOf(t event.Tag) *pageEdge {
	for _, e := range u.pageEdges {
		if t == e.start || t == e.end {
			return e
		}
	}
	return nil
}

func (u *Kit) isEdge(t event.Tag) bool {
	for _, e := range u.pageEdges {
		if t == e.start || t == e.end {
			return true
		}
	}
	return false
}

func (u *Kit) enterPast(gtx layout.Context, order, stops []event.Tag, mark, was event.Tag, back bool) bool {
	if to := u.pastEdge(order, stops, mark, was, back); to != nil {
		gtx.Execute(key.FocusCmd{Tag: to})
		u.lastFocus = to
	}
	return true
}

func (u *Kit) entersList(mark event.Tag, back bool) bool {
	for _, e := range u.pageEdges {
		if mark == e.start && !back || mark == e.end && back {
			return true
		}
	}
	return false
}

func (u *Kit) pastEdge(order, stops []event.Tag, mark, was event.Tag, back bool) event.Tag {
	plain := make([]event.Tag, 0, len(order))
	for _, t := range order {
		if !u.isEdge(t) {
			plain = append(plain, t)
		}
	}
	at := -1
	for i, t := range order {
		if t == mark {
			at = i
		}
	}
	if at < 0 || len(plain) == 0 {
		return nil
	}
	step := 1
	if back {
		step = -1
	}
	n := len(order)
	var to event.Tag
	for k := 1; k < n && to == nil; k++ {
		if t := order[((at+step*k)%n+n)%n]; !u.isEdge(t) {
			to = t
		}
	}
	if to != nil && stops != nil {
		if r, _, ok := u.tabRedirect(stops, plain, was, to); ok {
			to = r
		}
	}
	return to
}

func (u *Kit) PageEdgeRested(clear bool) bool {
	r := u.edgeRested
	if clear {
		u.edgeRested = false
	}
	return r
}
