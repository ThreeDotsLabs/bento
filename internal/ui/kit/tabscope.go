package kit

import (
	"slices"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
)

func (u *Kit) TabScoped(gtx layout.Context, id string, w layout.Widget) layout.Dimensions {
	start, end := u.tabMarks(id)
	tabMark(gtx, start)
	dims := w(gtx)
	tabMark(gtx, end)
	u.scopes = append(u.scopes, id)
	return dims
}

func (u *Kit) tabMarks(id string) (start, end event.Tag) {
	return u.markPair(&u.scopeMarkTags, "tab-scope:", id)
}

func tabMark(gtx layout.Context, tag event.Tag) {
	for {
		if _, ok := gtx.Event(key.FocusFilter{Target: tag}); !ok {
			break
		}
	}
	defer clip.Rect{}.Push(gtx.Ops).Pop()
	event.Op(gtx.Ops, tag)
}

func (u *Kit) NextTabFrame() []string {
	scopes := u.scopes
	u.DrawnScopes, u.scopes = scopes, u.DrawnScopes[:0]
	u.drawnRows, u.rows = u.rows, u.drawnRows[:0]
	u.drawnPassed, u.passed = u.passed, u.drawnPassed[:0]
	u.drawnListRows, u.listRows = u.listRows, u.drawnListRows[:0]
	u.drawnListChosen, u.listChosen = u.listChosen, u.drawnListChosen[:0]
	u.DrawnNotChosen, u.notChosen = u.notChosen, u.DrawnNotChosen[:0]
	u.drawnTabTyped, u.tabTyped = u.tabTyped, u.drawnTabTyped[:0]
	u.drawnFollow, u.follow = u.follow, tabFollow{}
	u.drawnToolRegions, u.toolRegions = u.toolRegions, u.drawnToolRegions[:0]
	u.drawnRegionChosen, u.regionChosen = u.regionChosen, u.drawnRegionChosen[:0]
	u.drawnGrouped, u.grouped = u.grouped, u.drawnGrouped[:0]
	u.drawnGreyedMembers, u.greyedMembers = u.greyedMembers, u.drawnGreyedMembers[:0]
	u.ringInDrawn, u.ringIn = u.ringIn, RingGroup{}
	if u.notChosenSet == nil {
		u.notChosenSet = map[event.Tag]bool{}
	}
	clear(u.notChosenSet)
	for _, t := range u.DrawnNotChosen {
		u.notChosenSet[t] = true
	}
	return scopes
}

func (u *Kit) FocusPressed(gtx layout.Context, tag event.Tag) {
	gtx.Execute(key.FocusCmd{Tag: tag})
	u.lastFocus = tag
}

func (u *Kit) KeepTab(gtx layout.Context) {
	scopes := u.NextTabFrame()
	if c := u.clickLater; c != nil {
		u.clickLater = nil
		c.Click()
	}
	was := u.lastFocus
	u.lastFocus = nil
	comes := u.comesLater
	u.comesLater = nil
	if u.focusWeak && len(scopes) > 0 {
		u.focusLater = nil
	}
	u.focusWeak = false
	if to := u.focusLater; to != nil {
		u.focusLater = nil
		if from := u.tabFrom; from != nil && len(scopes) > 0 {
			u.tabOrder = gtx.Source.FocusOrder(u.tabOrder[:0])
			if stops, _, ok := u.TabStops(scopes, u.tabOrder); ok {
				if next, ok := neighbour(stops, from, u.tabBack); ok {
					to = next
					if m := u.edgeAfter(u.tabOrder, stops, from, u.tabBack); m != nil {
						to = m
					} else if m := u.bareListAfter(u.tabOrder, stops, from, u.tabBack); m != nil {
						to = m
					}
				}
			}
		}
		if u.isEdge(to) && u.tabFrom != nil && u.entersList(to, u.tabBack) {
			u.tabOrder = gtx.Source.FocusOrder(u.tabOrder[:0])
			if e := u.edgeOf(to); e != nil && len(u.drawn(e, u.tabOrder)) == 0 {
				from := u.tabFrom
				u.tabFrom = nil
				gtx.Execute(key.FocusCmd{Tag: to})
				gtx.Execute(op.InvalidateCmd{})
				u.lastFocus = from
				return
			}
			stops, _, _ := u.TabStops(scopes, u.tabOrder)
			if in := u.pastEdge(u.tabOrder, stops, to, u.tabFrom, u.tabBack); in != nil {
				to = in
			}
		}
		u.tabFrom = nil
		gtx.Execute(key.FocusCmd{Tag: to})
		u.lastFocus = to
		return
	}
	u.tabFrom = nil
	if u.giveKeyboard(gtx, comes, len(scopes) > 0) {
		return
	}
	if u.keepPageEdges(gtx, scopes, was) {
		return
	}
	if len(scopes) == 0 {
		if !u.passFollow(gtx, was) && !u.passRegionMark(gtx, was) && !u.passTabTyped(gtx, was) {
			u.keepWindowStops(gtx, was)
		}
		return
	}
	u.tabOrder = gtx.Source.FocusOrder(u.tabOrder[:0])
	stops, top, ok := u.TabStops(scopes, u.tabOrder)
	if !ok || len(stops) == 0 {
		return
	}
	now := focusedOf(gtx, u.tabOrder)
	u.lastFocus = now
	if was != nil && now != nil && now != was {
		if to, back, ok := u.tabRedirect(stops, u.tabOrder, was, now); ok {
			if m := u.edgeAfter(u.tabOrder, stops, was, back); m != nil {
				to = m
			}
			gtx.Execute(key.FocusCmd{Tag: to})
			u.lastFocus = to
			return
		}
	}
	if now != nil && u.marks[now] && !u.isScopeMark(scopes, now) {
		u.passOnMark(gtx, u.tabOrder, stops, now, u.orderBefore(u.tabOrder, now, was))
		return
	}
	topStart, _ := u.tabMarks(top)
	for _, id := range scopes {
		start, end := u.tabMarks(id)
		switch {
		case gtx.Source.Focused(start) && start == topStart:
			gtx.Execute(key.FocusCmd{Tag: stops[len(stops)-1]})
			u.lastFocus = stops[len(stops)-1]
			return
		case gtx.Source.Focused(start), gtx.Source.Focused(end):
			gtx.Execute(key.FocusCmd{Tag: stops[0]})
			u.lastFocus = stops[0]
			return
		}
	}
	for _, t := range stops {
		if gtx.Source.Focused(t) {
			return
		}
	}
	for {
		ev, ok := gtx.Event(key.Filter{Name: key.NameTab, Optional: key.ModShift})
		if !ok {
			break
		}
		if e, ok := ev.(key.Event); ok && e.State == key.Press {
			to := stops[0]
			if e.Modifiers.Contain(key.ModShift) {
				to = stops[len(stops)-1]
			}
			gtx.Execute(key.FocusCmd{Tag: to})
			u.lastFocus = to
		}
	}
}

func (u *Kit) FocusedTag(gtx layout.Context) event.Tag {
	u.tabOrder = gtx.Source.FocusOrder(u.tabOrder[:0])
	return focusedOf(gtx, u.tabOrder)
}

func focusedOf(gtx layout.Context, order []event.Tag) event.Tag {
	for _, t := range order {
		if gtx.Source.Focused(t) {
			return t
		}
	}
	return nil
}

func neighbour(stops []event.Tag, from event.Tag, back bool) (event.Tag, bool) {
	for i, t := range stops {
		if t != from {
			continue
		}
		if back {
			return stops[(i-1+len(stops))%len(stops)], true
		}
		return stops[(i+1)%len(stops)], true
	}
	return nil, false
}

func (u *Kit) TabStops(scopes []string, order []event.Tag) (stops []event.Tag, top string, ok bool) {
	from, to := -1, -1
	for _, id := range scopes {
		start, end := u.tabMarks(id)
		s, e := -1, -1
		for i, t := range order {
			switch t {
			case start:
				s = i
			case end:
				e = i
			}
		}
		if s < 0 || e < s || s < from {
			continue
		}
		from, to, top = s, e, id
	}
	if from < 0 {
		return nil, "", false
	}
	stops, tail := u.stopsBuf[:0], u.tailBuf[:0]
	u.lastListStops = u.lastListStops[:0]
	var list tabListInfo
	inList, rowAt, chosen := false, -1, false
	dst := &stops
	for _, t := range order[from+1 : to] {
		if info, ok := u.lists[t]; ok && !inList {
			inList, list, rowAt, chosen = true, info, -1, false
			if info.last {
				dst = &tail
			}
			continue
		}
		if inList && t == list.end {
			if rowAt >= 0 && list.last {
				u.lastListStops = append(u.lastListStops, (*dst)[rowAt])
			}
			inList, dst = false, &stops
			continue
		}
		if u.marks[t] || u.notChosenSet[t] {
			continue
		}
		if inList && u.isListRow(t) {
			switch {
			case rowAt < 0:
				rowAt = len(*dst)
				*dst = append(*dst, t)
				chosen = u.isListChosen(t)
			case !chosen && u.isListChosen(t):
				(*dst)[rowAt], chosen = t, true
			}
			continue
		}
		*dst = append(*dst, t)
	}
	stops = append(stops, tail...)
	u.stopsBuf, u.tailBuf = stops, tail
	return stops, top, true
}

func (u *Kit) FocusInTopScope(gtx layout.Context) bool {
	if len(u.DrawnScopes) == 0 {
		return false
	}
	u.nowhereBuf = gtx.Source.FocusOrder(u.nowhereBuf[:0])
	stops, _, ok := u.TabStops(u.DrawnScopes, u.nowhereBuf)
	if !ok {
		return false
	}
	now := focusedOf(gtx, u.nowhereBuf)
	for _, t := range stops {
		if t == now {
			return true
		}
	}
	return false
}

func (u *Kit) NoTabStop(tag event.Tag) {
	u.notChosen = append(u.notChosen, tag)
}

func (u *Kit) TabTypes(tag event.Tag) {
	u.tabTyped = append(u.tabTyped, tag)
}

func (u *Kit) passTabTyped(gtx layout.Context, was event.Tag) bool {
	if len(u.drawnTabTyped) == 0 {
		return false
	}
	u.tabOrder = gtx.Source.FocusOrder(u.tabOrder[:0])
	now := focusedOf(gtx, u.tabOrder)
	u.lastFocus = now
	if was == nil || now == was || !slices.Contains(u.drawnTabTyped, now) {
		return false
	}
	at, from, n := indexOfTag(u.tabOrder, now), indexOfTag(u.tabOrder, was), len(u.tabOrder)
	switch {
	case from < 0:
		return false
	case at == (from+1)%n:
		return u.passOnMark(gtx, u.tabOrder, nil, now, false)
	case at == (from-1+n)%n:
		return u.passOnMark(gtx, u.tabOrder, nil, now, true)
	}
	return false
}
