package kit

import (
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
)

type tabFollow struct {
	after event.Tag
	id    string
}

func (u *Kit) TabFollows(after event.Tag, id string) {
	u.follow = tabFollow{after, id}
}

func (u *Kit) passFollow(gtx layout.Context, was event.Tag) bool {
	f := u.drawnFollow
	if f.after == nil || was == nil || gtx.Source.Focused(was) {
		return false
	}
	u.tabOrder = gtx.Source.FocusOrder(u.tabOrder[:0])
	order := u.tabOrder
	now := focusedOf(gtx, order)
	from, at, n := indexOfTag(order, was), indexOfTag(order, now), len(order)
	if now == nil || from < 0 {
		return false
	}
	back := at == (from-1+n)%n
	if !back && at != (from+1)%n {
		return false
	}
	part, ok := u.regionStops(f.id, order, nil, false)
	if !ok || len(part) == 0 {
		return false
	}
	in := make(map[event.Tag]bool, len(part))
	for _, t := range part {
		in[t] = true
	}
	stop := func(t event.Tag) bool {
		return !u.isMark(t) && !u.notChosenSet[t] && indexOfTag(u.drawnTabTyped, t) < 0
	}
	drawn, walked := make([]event.Tag, 0, n), make([]event.Tag, 0, n)
	for _, t := range order {
		if !stop(t) {
			continue
		}
		drawn = append(drawn, t)
		if in[t] {
			continue
		}
		walked = append(walked, t)
		if t == f.after {
			walked = append(walked, part...)
		}
	}
	if len(walked) != len(drawn) {
		return false
	}
	to, ok := neighbour(walked, was, back)
	if next, _ := neighbour(drawn, was, back); !ok || to == next {
		return false
	}
	to = u.intoWindowList(order, to)
	gtx.Execute(key.FocusCmd{Tag: to})
	u.lastFocus = to
	return true
}
