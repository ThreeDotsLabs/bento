package kit

import (
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/widget"
)

func (u *Kit) TabList(gtx layout.Context, id string, w layout.Widget) layout.Dimensions {
	return u.tabList(gtx, id, false, w)
}

func (u *Kit) TabListLast(gtx layout.Context, id string, w layout.Widget) layout.Dimensions {
	return u.tabList(gtx, id, true, w)
}

func (u *Kit) tabList(gtx layout.Context, id string, last bool, w layout.Widget) layout.Dimensions {
	start, end := u.listMarks(id, last)
	u.listArrows(gtx, u.listRowsOf[id])
	tabMark(gtx, start)
	from := len(u.listRows)
	u.inList++
	dims := w(gtx)
	u.inList--
	tabMark(gtx, end)
	u.listRowsOf[id] = append(u.listRowsOf[id][:0], u.listRows[from:]...)
	return dims
}

func (u *Kit) listMarks(id string, last bool) (start, end event.Tag) {
	start, end = u.markPair(&u.listMarkTags, "tab-list:", id)
	if u.lists == nil {
		u.lists = map[event.Tag]tabListInfo{}
		u.listRowsOf = map[string][]event.Tag{}
	}
	if _, ok := u.lists[start]; !ok {
		u.lists[start] = tabListInfo{end: end, last: last}
	}
	return start, end
}

type tabListInfo struct {
	end  event.Tag
	last bool
}

func (u *Kit) NoteChosenRow(tag event.Tag) {
	if u.inList > 0 {
		u.listChosen = append(u.listChosen, tag)
	}
	if u.inRegion > 0 {
		u.regionChosen = append(u.regionChosen, tag)
	}
}

func (u *Kit) listArrows(gtx layout.Context, rows []event.Tag) {
	at := -1
	for i, r := range rows {
		if gtx.Focused(r) {
			at = i
			break
		}
	}
	if at < 0 {
		return
	}
	cur := rows[at]
	for {
		ev, ok := gtx.Event(
			key.Filter{Focus: cur, Name: key.NameUpArrow},
			key.Filter{Focus: cur, Name: key.NameDownArrow},
		)
		if !ok {
			break
		}
		e, ok := ev.(key.Event)
		if !ok || e.State != key.Press {
			continue
		}
		to := at + 1
		if e.Name == key.NameUpArrow {
			to = at - 1
		}
		if to < 0 || to >= len(rows) {
			continue
		}
		u.focusLater = rows[to]
		if c, ok := rows[to].(*widget.Clickable); ok {
			u.clickLater = c
		}
	}
}

func (u *Kit) TabListStop(id string) (event.Tag, bool) {
	rows := u.listRowsOf[id]
	for _, r := range rows {
		if u.isListChosen(r) {
			return r, true
		}
	}
	if len(rows) == 0 {
		return nil, false
	}
	return rows[0], true
}

func (u *Kit) isListRow(t event.Tag) bool {
	for _, r := range u.drawnListRows {
		if r == t {
			return true
		}
	}
	return false
}

func (u *Kit) isListChosen(t event.Tag) bool {
	for _, r := range u.drawnListChosen {
		if r == t {
			return true
		}
	}
	return false
}

func (u *Kit) tabRedirect(stops, order []event.Tag, was, now event.Tag) (to event.Tag, back, ok bool) {
	at, gw, gn := -1, -1, -1
	for i, t := range stops {
		if t == was {
			at = i
		}
	}
	for i, t := range order {
		switch t {
		case was:
			gw = i
		case now:
			gn = i
		}
	}
	if at < 0 || gw < 0 || gn < 0 || len(stops) == 0 {
		return nil, false, false
	}
	n := len(order)
	dir := 0
	switch gn {
	case (gw + 1) % n:
		dir = 1
	case (gw - 1 + n) % n:
		dir = -1
	default:
		return nil, false, false
	}
	nowStop := false
	for _, t := range stops {
		if t == now {
			nowStop = true
		}
	}
	if nowStop && !u.inLastList(was) && !u.inLastList(now) {
		return nil, false, false
	}
	to = stops[(at+dir+len(stops))%len(stops)]
	return to, dir < 0, to != now
}

func (u *Kit) inLastList(t event.Tag) bool {
	for _, s := range u.lastListStops {
		if s == t {
			return true
		}
	}
	return false
}
