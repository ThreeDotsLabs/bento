package kit

import (
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
)

func (u *Kit) TabToolRegion(gtx layout.Context, id string, w layout.Widget) layout.Dimensions {
	u.toolRegions = append(u.toolRegions, id)
	return u.TabRegion(gtx, id, w)
}

func (u *Kit) ListStop(gtx layout.Context) (region string, ok bool) {
	if u.stopTag == nil || !gtx.Source.Focused(u.stopTag) {
		return "", false
	}
	return u.stopRegion, true
}

func (u *Kit) keepWindowStops(gtx layout.Context, was event.Tag) {
	stoppedOn := u.stopTag
	if u.stopTag != nil && !gtx.Source.Focused(u.stopTag) {
		u.stopTag, u.stopRegion = nil, ""
	}
	if len(u.drawnToolRegions) == 0 {
		return
	}
	if was != nil && gtx.Source.Focused(was) {
		u.lastFocus = was
		return
	}
	u.tabOrder = gtx.Source.FocusOrder(u.tabOrder[:0])
	now := focusedOf(gtx, u.tabOrder)
	u.lastFocus = now
	if was == nil || now == nil {
		return
	}
	to, region, ok := u.windowStop(u.tabOrder, was, now, stoppedOn)
	if !ok {
		return
	}
	if to != now {
		gtx.Execute(key.FocusCmd{Tag: to})
		u.lastFocus = to
	}
	if region != "" {
		u.stopTag, u.stopRegion = to, region
	}
}

type listSpan struct {
	first, last int
	stop        event.Tag
}

func (u *Kit) windowStop(order []event.Tag, was, now, stoppedOn event.Tag) (to event.Tag, region string, ok bool) {
	gw, gn := indexOfTag(order, was), indexOfTag(order, now)
	if gw < 0 || gn < 0 {
		return nil, "", false
	}
	n := len(order)
	dir := 0
	switch gn {
	case (gw + 1) % n:
		dir = 1
	case (gw - 1 + n) % n:
		dir = -1
	default:
		return nil, "", false
	}
	for _, id := range u.drawnToolRegions {
		span, found := u.listOf(id, order)
		if !found || gn < span.first || gn > span.last || !u.isMember(order[gn]) {
			continue
		}
		if now == span.stop {
			return now, id, true
		}
		if gw < span.first || gw > span.last || !u.isMember(was) {
			return span.stop, id, true
		}
		if was != stoppedOn {
			return nil, "", false
		}
		at := span.last + 1
		if dir < 0 {
			at = span.first - 1
		}
		for k := 0; k < n; k++ {
			t := order[(at+dir*k+n*2)%n]
			if !u.isMark(t) && !u.isMember(t) {
				return t, "", true
			}
		}
		return nil, "", false
	}
	return nil, "", false
}

func (u *Kit) listOf(id string, order []event.Tag) (span listSpan, found bool) {
	start, end := u.regionMarks(id)
	s, e := indexOfTag(order, start), indexOfTag(order, end)
	if s < 0 || e < s {
		return span, false
	}
	if u.rowSet == nil {
		u.rowSet = map[event.Tag]bool{}
	}
	clear(u.rowSet)
	for _, r := range u.drawnRows {
		u.rowSet[r] = true
	}
	span.first, span.last = -1, -1
	var first event.Tag
	for i := s + 1; i < e; i++ {
		t := order[i]
		if !u.isMember(t) {
			continue
		}
		if span.first < 0 {
			span.first = i
		}
		span.last = i
		if first == nil && u.rowSet[t] {
			first = t
		}
		if u.rowSet[t] && span.stop == nil {
			for _, c := range u.drawnRegionChosen {
				if c == t {
					span.stop = t
				}
			}
		}
	}
	if first == nil {
		return span, false
	}
	if span.stop == nil {
		span.stop = first
	}
	return span, true
}

func (u *Kit) isMember(t event.Tag) bool {
	return u.rowSet[t] || u.notChosenSet[t]
}

func (u *Kit) intoWindowList(order []event.Tag, to event.Tag) event.Tag {
	at := indexOfTag(order, to)
	for _, id := range u.drawnToolRegions {
		if span, found := u.listOf(id, order); found && u.isMember(to) && at >= span.first && at <= span.last {
			u.stopTag, u.stopRegion = span.stop, id
			return span.stop
		}
	}
	return to
}

func indexOfTag(order []event.Tag, t event.Tag) int {
	for i, o := range order {
		if o == t {
			return i
		}
	}
	return -1
}

func (u *Kit) StopKey(gtx layout.Context) (e key.Event, region string, ok bool) {
	tag := u.stopTag
	if tag == nil || !gtx.Source.Focused(tag) {
		return key.Event{}, "", false
	}
	for {
		ev, more := gtx.Event(
			key.Filter{Focus: tag, Name: key.NameUpArrow, Optional: key.ModShift},
			key.Filter{Focus: tag, Name: key.NameDownArrow, Optional: key.ModShift},
			key.Filter{Focus: tag, Name: key.NameLeftArrow},
			key.Filter{Focus: tag, Name: key.NameRightArrow},
		)
		if !more {
			return key.Event{}, "", false
		}
		if k, isKey := ev.(key.Event); isKey && k.State == key.Press {
			return k, u.stopRegion, true
		}
	}
}
