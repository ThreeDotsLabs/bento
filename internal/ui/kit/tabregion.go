package kit

import (
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/widget"
)

func (u *Kit) TabRegion(gtx layout.Context, id string, w layout.Widget) layout.Dimensions {
	start, end := u.regionMarks(id)
	tabMark(gtx, start)
	u.inRegion++
	dims := w(gtx)
	u.inRegion--
	tabMark(gtx, end)
	return dims
}

func (u *Kit) regionMarks(id string) (start, end event.Tag) {
	return u.markPair(&u.regionMarkTags, "tab-region:", id)
}

func (u *Kit) markPair(pairs *map[string][2]event.Tag, kind, id string) (start, end event.Tag) {
	if p, ok := (*pairs)[id]; ok {
		return p[0], p[1]
	}
	if *pairs == nil {
		*pairs = map[string][2]event.Tag{}
	}
	if u.marks == nil {
		u.marks = map[event.Tag]bool{}
	}
	p := [2]event.Tag{u.Tag(kind + id + ":start"), u.Tag(kind + id + ":end")}
	u.marks[p[0]], u.marks[p[1]] = true, true
	(*pairs)[id] = p
	return p[0], p[1]
}

func (u *Kit) noteRow(tag event.Tag) {
	if u.inRegion > 0 {
		u.rows = append(u.rows, tag)
	}
	if u.inList > 0 {
		u.listRows = append(u.listRows, tag)
	}
}

func (u *Kit) RegionStops(id string, order []event.Tag, dst []event.Tag) (stops []event.Tag, ok bool) {
	return u.regionStops(id, order, dst, true)
}

func (u *Kit) regionStops(id string, order []event.Tag, dst []event.Tag, rows bool) (stops []event.Tag, ok bool) {
	start, end := u.regionMarks(id)
	from, to := -1, -1
	for i, t := range order {
		switch t {
		case start:
			from = i
		case end:
			to = i
		}
	}
	if from < 0 || to < from {
		return dst, false
	}
	skip := func(t event.Tag) bool {
		if u.isMark(t) || u.notChosenSet[t] {
			return true
		}
		if rows {
			for _, r := range u.drawnRows {
				if r == t {
					return true
				}
			}
		}
		for _, r := range u.drawnPassed {
			if r == t {
				return true
			}
		}
		return false
	}
	for _, t := range order[from+1 : to] {
		if !skip(t) {
			dst = append(dst, t)
		}
	}
	return dst, true
}

func (u *Kit) TabPart(gtx layout.Context, id string, w layout.Widget) layout.Dimensions {
	start, end := u.regionMarks(id)
	tabMark(gtx, start)
	u.inPart++
	dims := w(gtx)
	u.inPart--
	tabMark(gtx, end)
	return dims
}

func (u *Kit) PassOver(tag event.Tag) {
	if u.inPart > 0 {
		u.passed = append(u.passed, tag)
	}
}

type RegionWalk struct{ order, stops []event.Tag }

func (u *Kit) WalkRegion(gtx layout.Context, walk *RegionWalk, id string, home event.Tag) bool {
	walk.order = gtx.Source.FocusOrder(walk.order[:0])
	stops, ok := u.RegionStops(id, walk.order, walk.stops[:0])
	walk.stops = stops
	return u.walkRing(gtx, stops, ok, home)
}

func (u *Kit) WalkPart(gtx layout.Context, walk *RegionWalk, id string, home event.Tag) bool {
	walk.order = gtx.Source.FocusOrder(walk.order[:0])
	stops, ok := u.regionStops(id, walk.order, walk.stops[:0], false)
	walk.stops = stops
	return u.walkRing(gtx, stops, ok, home)
}

func (u *Kit) PartStops(id string, order []event.Tag) []event.Tag {
	stops, _ := u.regionStops(id, order, nil, false)
	return stops
}

func (u *Kit) walkRing(gtx layout.Context, stops []event.Tag, ok bool, home event.Tag) bool {
	if !ok || len(stops) == 0 {
		return false
	}
	at := -1
	if gtx.Source.Focused(home) {
		at = 0
	} else {
		for i, t := range stops {
			if gtx.Source.Focused(t) {
				at = i + 1
			}
		}
	}
	if at < 0 {
		return false
	}
	ring := func(i int) event.Tag {
		if i == 0 {
			return home
		}
		return stops[i-1]
	}
	cur := ring(at)
	var buf [2]event.Filter
	filters := append(buf[:0], key.Filter{Focus: cur, Name: key.NameTab, Optional: key.ModShift})
	if _, field := cur.(*widget.Editor); at > 0 && !field {
		filters = append(filters, key.Filter{Focus: cur, Name: key.NameEscape})
	}
	for {
		ev, ok := gtx.Event(filters...)
		if !ok {
			break
		}
		e, ok := ev.(key.Event)
		if !ok || e.State != key.Press {
			continue
		}
		n := len(stops) + 1
		switch {
		case e.Name == key.NameEscape:
			at = 0
		case e.Modifiers.Contain(key.ModShift):
			at = (at - 1 + n) % n
		default:
			at = (at + 1) % n
		}
		gtx.Execute(key.FocusCmd{Tag: ring(at)})
	}
	return at > 0
}

func (u *Kit) isMark(t event.Tag) bool { return u.marks[t] }

func (u *Kit) passRegionMark(gtx layout.Context, was event.Tag) bool {
	var on event.Tag
	for t := range u.marks {
		if gtx.Source.Focused(t) {
			on = t
			break
		}
	}
	if on == nil {
		return false
	}
	u.tabOrder = gtx.Source.FocusOrder(u.tabOrder[:0])
	at := -1
	for i, t := range u.tabOrder {
		if t == on {
			at = i
		}
	}
	if at < 0 {
		return false
	}
	n, step := len(u.tabOrder), 1
	if was != nil && indexOfTag(u.tabOrder, was) == (at+1)%n {
		step = -1
	}
	for k := 1; k < n; k++ {
		t := u.tabOrder[((at+step*k)%n+n)%n]
		if !u.marks[t] {
			if step < 0 {
				t = u.intoWindowList(u.tabOrder, t)
			}
			gtx.Execute(key.FocusCmd{Tag: t})
			return true
		}
	}
	return false
}

func (u *Kit) KeyboardNowhere(gtx layout.Context) bool {
	u.nowhereBuf = gtx.Source.FocusOrder(u.nowhereBuf[:0])
	return focusedOf(gtx, u.nowhereBuf) == nil
}

func (w *RegionWalk) Stops() []event.Tag { return w.stops }
