package ui

import (
	"image"
	"strconv"
	"time"

	"gioui.org/font"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type menuItem struct {
	id         string
	label      string
	hint       string
	disabled   bool
	danger     bool
	action     func()
	sub        []menuItem
	ticked     bool
	tickSlot   bool
	icon       string
	iconSlot   bool
	face       font.Font
	dot        bool
	status     core.Status
	dotNone    bool
	number     string
	numberSlot bool
	line       string
}

const iconDir = "/"

func separator() menuItem { return menuItem{} }

func numberRows(items []menuItem) []menuItem {
	n := 0
	for i := range items {
		if items[i].label == "" || items[i].disabled || items[i].sub != nil {
			continue
		}
		n++
		if n > 9 {
			break
		}
		items[i].number = strconv.Itoa(n)
	}
	return items
}

type menu struct {
	area        contextArea
	clicks      []widget.Clickable
	items       []menuItem
	sel         int
	activate    bool
	wasActive   bool
	lastHover   int
	numbered    bool
	moved       bool
	moveTag     int
	width       unit.Dp
	leftward    bool
	open        int
	subSel      int
	subActivate bool
	subClicks   []widget.Clickable
	parents     []parentRow
	left        bool
	arr         arrival
	hoverAt     time.Time
	hoverSet    bool
	first       bool
	keyed       bool
	back        event.Tag
	view        menuView
	subView     menuView
	origin      image.Point
	hangOff     image.Point
	top         int
	win         image.Point
	margin      int
}

type menuView struct {
	maxH   int
	scroll int
	ends   []int
	reveal bool
}

func (v *menuView) reset() {
	v.scroll, v.reveal = 0, false
}

const menuMargin unit.Dp = 4

const submenuAim = 300 * time.Millisecond

type parentRow struct{ hovered bool }

func (m *menu) openByKey(gtx layout.Context, u *UI, back event.Tag) {
	m.area.Open()
	m.keyed, m.back = true, back
	gtx.Execute(key.FocusCmd{Tag: &u.rootTag})
}

func (m *menu) layout(u *UI, gtx layout.Context, trigger layout.Widget, items []menuItem) layout.Dimensions {
	return m.layoutLazy(u, gtx, trigger, func() []menuItem { return items })
}

const menuMarksUpTo unit.Dp = 44

func (m *menu) layoutLazy(u *UI, gtx layout.Context, trigger layout.Widget, build func() []menuItem) layout.Dimensions {
	u.menus = append(u.menus, m)
	if active := m.area.Active(); active != m.wasActive {
		m.wasActive = active
		if m.numbered {
			if active {
				gtx.Execute(key.FocusCmd{Tag: &u.rootTag})
			} else {
				u.refocus = true
			}
		}
		m.sel, m.activate, m.lastHover, m.moved = -1, false, -1, false
		m.open, m.subSel, m.subActivate = -1, -1, false
		m.hoverSet = false
		m.arr.reset()
		m.view.reset()
		m.subView.reset()
		m.top = -1
		if active && (m.first || m.keyed) {
			m.sel = 0
		}
		if !active && m.keyed {
			m.keyed = false
			gtx.Execute(key.FocusCmd{Tag: m.back})
		}
		for i := range m.parents {
			m.parents[i].hovered = false
		}
	}
	var items []menuItem
	if m.area.Active() {
		items = m.rows(gtx, u, build)
	} else {
		m.items = nil
	}
	if m.open >= len(items) || (m.open >= 0 && items[m.open].sub == nil) {
		m.open, m.subSel = -1, -1
	}
	if m.area.Active() {
		m.update(u, gtx, items)
	}
	m.activate, m.subActivate = false, false
	return layout.Stack{}.Layout(gtx,
		layout.Stacked(func(gtx layout.Context) layout.Dimensions {
			if !m.area.Active() {
				return trigger(gtx)
			}
			if !m.area.AbsolutePosition {
				dims := trigger(gtx)
				if dims.Size.Y <= gtx.Dp(menuMarksUpTo) {
					labelledBox("menu-about", func(gtx layout.Context) layout.Dimensions {
						u.strokes.rrect(gtx, image.Rectangle{Max: dims.Size}, gtx.Dp(theme.Radius), 1, theme.Accent)
						return layout.Dimensions{Size: dims.Size}
					})(gtx)
				}
				return dims
			}
			rec := op.Record(gtx.Ops)
			dims := trigger(gtx)
			call := rec.Stop()
			fillRoundRect(gtx, dims.Size, theme.Selected, gtx.Dp(theme.Radius))
			call.Add(gtx.Ops)
			return dims
		}),
		layout.Expanded(func(gtx layout.Context) layout.Dimensions {
			return m.area.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				if items == nil {
					items = m.rows(gtx, u, build)
				}
				trigger := gtx.Constraints.Min
				row := trigger.Y <= gtx.Dp(menuMarksUpTo)
				m.room(u, gtx, trigger, items, row)
				rec := op.Record(gtx.Ops)
				dims := u.menuSurface(gtx, m.width, items, m.clicks, m.sel, m.parents, m.open, &m.view)
				rows := rec.Stop()
				off, origin := m.hang(trigger, dims.Size, row)
				m.hangOff = off
				defer op.Offset(off).Push(gtx.Ops).Pop()
				p, scale := u.progress(gtx, &m.arr)
				defer arrive(gtx, origin, p, scale)()
				stack := clip.Rect{Max: dims.Size}.Push(gtx.Ops)
				event.Op(gtx.Ops, &m.moveTag)
				stack.Pop()
				labelledBox("menu-view", func(layout.Context) layout.Dimensions { return dims })(gtx)
				rows.Add(gtx.Ops)
				if m.open >= 0 {
					m.layoutSub(u, gtx, items, dims)
				}
				return dims
			})
		}),
	)
}

func (m *menu) hang(trigger, size image.Point, row bool) (off, origin image.Point) {
	hint := m.area.PositionHint
	up := hint == layout.SW || hint == layout.SE || hint == layout.S
	if hint == layout.NE || hint == layout.SE || hint == layout.E {
		origin.X = size.X
	}
	if up {
		origin.Y = size.Y
	}
	if !m.area.AbsolutePosition && !row {
		return image.Point{}, origin
	}
	if up {
		return image.Pt(0, -trigger.Y), origin
	}
	return image.Pt(0, trigger.Y), origin
}

func (m *menu) room(u *UI, gtx layout.Context, trigger image.Point, items []menuItem, row bool) {
	m.win, m.margin = u.winSize, gtx.Dp(menuMargin)
	m.area.Keep = m
	if m.area.pressNew {
		m.area.pressNew = false
		m.origin = u.lastPress.Sub(m.area.pressAt.Round())
	}
	m.view.maxH = 0
	if m.win.Y <= 0 {
		return
	}
	least := gtx.Dp(theme.MenuRowHeight)
	m.view.maxH = max(m.win.Y-2*m.margin, least)
	if !m.area.byPress || !(m.area.AbsolutePosition || row) {
		return
	}
	h := menuRowsHeight(gtx, items)
	above := m.origin.Y - m.margin
	below := m.win.Y - m.margin - (m.origin.Y + trigger.Y)
	up := h > below && above > below
	left := m.area.PositionHint == layout.NE || m.area.PositionHint == layout.SE || m.area.PositionHint == layout.E
	switch {
	case up && left:
		m.area.PositionHint = layout.SE
	case up:
		m.area.PositionHint = layout.SW
	case left:
		m.area.PositionHint = layout.NE
	default:
		m.area.PositionHint = layout.NW
	}
	room := below
	if up {
		room = above
	}
	m.view.maxH = max(room, least)
}

func (m *menu) keep(pos, size image.Point) image.Point {
	if !m.area.byPress || m.win.X <= 0 || m.win.Y <= 0 {
		m.top = -1
		return pos
	}
	at := m.origin.Add(pos).Add(m.hangOff)
	var shift image.Point
	if over := at.Y + size.Y - (m.win.Y - m.margin); over > 0 {
		shift.Y = -over
	}
	if at.Y+shift.Y < m.margin {
		shift.Y = m.margin - at.Y
	}
	if over := at.X + size.X - (m.win.X - m.margin); over > 0 {
		shift.X = -over
	}
	if at.X+shift.X < m.margin {
		shift.X = m.margin - at.X
	}
	m.top = at.Y + shift.Y
	return pos.Add(shift)
}

func (m *menu) rows(gtx layout.Context, u *UI, build func() []menuItem) []menuItem {
	items := build()
	m.items = items
	for len(m.clicks) < len(items) {
		m.clicks = append(m.clicks, widget.Clickable{})
	}
	for len(m.parents) < len(items) {
		m.parents = append(m.parents, parentRow{})
	}
	m.area.PositionHint = u.menuPlacement(gtx, items, m.width)
	if m.leftward {
		switch m.area.PositionHint {
		case layout.NW:
			m.area.PositionHint = layout.NE
		case layout.SW:
			m.area.PositionHint = layout.SE
		}
	}
	m.left = m.area.PositionHint == layout.NE || m.area.PositionHint == layout.SE
	for i := range items {
		if items[i].sub != nil {
			m.parentEvents(gtx, i)
			if u.winSize.X > 0 && u.lastPress.X+2*gtx.Dp(theme.MenuWidth) > u.winSize.X {
				m.left = true
			}
		}
	}
	return items
}

func (m *menu) update(u *UI, gtx layout.Context, items []menuItem) {
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &m.moveTag, Kinds: pointer.Move})
		if !ok {
			break
		}
		if e, ok := ev.(pointer.Event); ok && e.Kind == pointer.Move {
			m.moved = true
		}
	}
	hover := -1
	for i := range items {
		if items[i].label != "" && !items[i].disabled && (m.clicks[i].Hovered() || m.parents[i].hovered) {
			hover = i
		}
	}
	if hover != m.lastHover {
		m.lastHover, m.hoverAt, m.hoverSet = hover, gtx.Now, false
	}
	if hover >= 0 && m.moved && !m.hoverSet {
		due := m.hoverAt
		if m.open >= 0 && hover != m.open {
			due = due.Add(submenuAim)
		}
		if gtx.Now.Before(due) {
			u.wakeAt(due)
		} else {
			m.hoverSet = true
			m.sel = hover
			m.openSub(items, hover, false)
		}
	}
	for i := range items {
		it := items[i]
		if it.label == "" || it.disabled {
			continue
		}
		if it.sub != nil {
			if m.activate && i == m.sel {
				m.openSub(items, i, true)
			}
			continue
		}
		if m.clicks[i].Clicked(gtx) || (m.activate && i == m.sel) {
			m.run(it)
		}
	}
	if m.open < 0 {
		return
	}
	sub := items[m.open].sub
	for len(m.subClicks) < len(sub) {
		m.subClicks = append(m.subClicks, widget.Clickable{})
	}
	for j, it := range sub {
		if it.label == "" || it.disabled {
			continue
		}
		if m.subClicks[j].Hovered() && m.subSel != j {
			m.subSel = j
		}
		if m.subClicks[j].Clicked(gtx) || (m.subActivate && j == m.subSel) {
			m.run(it)
		}
	}
}

func (m *menu) parentEvents(gtx layout.Context, i int) {
	p := &m.parents[i]
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: p, Kinds: pointer.Press | pointer.Enter | pointer.Leave | pointer.Move | pointer.Cancel})
		if !ok {
			break
		}
		e, ok := ev.(pointer.Event)
		if !ok {
			continue
		}
		switch e.Kind {
		case pointer.Enter, pointer.Move:
			p.hovered, m.moved = true, true
		case pointer.Leave, pointer.Cancel:
			p.hovered = false
		case pointer.Press:
			gtx.Execute(pointer.GrabCmd{Tag: p, ID: e.PointerID})
			m.sel, m.open = i, i
		}
	}
}

func (m *menu) openSub(items []menuItem, i int, keyboard bool) {
	if items[i].sub == nil {
		m.open, m.subSel = -1, -1
		return
	}
	if m.open != i {
		m.open, m.subSel = i, -1
		m.subView.reset()
	}
	if keyboard {
		m.subSel = -1
		m.moveIn(items[i].sub, &m.subSel, +1)
		m.subView.reveal = true
	}
}

func (m *menu) run(it menuItem) {
	if it.action != nil {
		it.action()
	}
	m.area.Dismiss()
}

func (m *menu) layoutSub(u *UI, gtx layout.Context, items []menuItem, parent layout.Dimensions) {
	sub := items[m.open].sub
	for len(m.subClicks) < len(sub) {
		m.subClicks = append(m.subClicks, widget.Clickable{})
	}
	x := parent.Size.X - gtx.Dp(2)
	if m.left {
		x = -gtx.Dp(theme.MenuWidth) + gtx.Dp(2)
	}
	y := m.view.rowTop(gtx, items, m.open) - m.view.scroll
	m.subView.maxH = 0
	if m.win.Y > 0 {
		m.subView.maxH = max(m.win.Y-2*m.margin, gtx.Dp(theme.MenuRowHeight))
	}
	if m.top >= 0 && m.win.Y > 0 {
		h := min(menuRowsHeight(gtx, sub), m.subView.maxH)
		if over := m.top + y + h - (m.win.Y - m.margin); over > 0 {
			y -= over
		}
		if m.top+y < m.margin {
			y = m.margin - m.top
		}
	}
	defer op.Offset(image.Pt(x, y)).Push(gtx.Ops).Pop()
	rec := op.Record(gtx.Ops)
	dims := u.menuSurface(gtx, m.width, sub, m.subClicks, m.subSel, nil, -1, &m.subView)
	call := rec.Stop()
	area := clip.Rect{Max: dims.Size}.Push(gtx.Ops)
	event.Op(gtx.Ops, &m.moveTag)
	area.Pop()
	call.Add(gtx.Ops)
}

func menuRowsHeight(gtx layout.Context, items []menuItem) int {
	h := 0
	for _, it := range items {
		switch {
		case it.label == "":
			h += 2*gtx.Dp(theme.PadSmall) + 1
		case it.line != "" && it.disabled:
			h += gtx.Dp(theme.MenuRowHeight) + 4*gtx.Sp(theme.TextSizeSmall)*6/5
		case it.line != "":
			h += gtx.Dp(theme.MenuRowHeight) + 3*gtx.Sp(theme.TextSizeSmall)*6/5
		default:
			h += gtx.Dp(theme.MenuRowHeight)
		}
	}
	return h
}

func (v *menuView) rowTop(gtx layout.Context, items []menuItem, i int) int {
	switch {
	case i <= 0:
		return 0
	case i <= len(v.ends):
		return v.ends[i-1]
	}
	return menuRowsHeight(gtx, items[:i])
}

func (u *UI) menuPlacement(gtx layout.Context, items []menuItem, width unit.Dp) layout.Direction {
	if width == 0 {
		width = theme.MenuWidth
	}
	h := menuRowsHeight(gtx, items)
	up := u.winSize.Y > 0 && u.lastPress.Y+h > u.winSize.Y
	left := u.winSize.X > 0 && u.lastPress.X+gtx.Dp(width) > u.winSize.X
	switch {
	case up && left:
		return layout.SE
	case up:
		return layout.SW
	case left:
		return layout.NE
	}
	return layout.NW
}

func (m *menu) move(delta int) {
	if m.subSel >= 0 && m.open >= 0 && m.open < len(m.items) {
		m.moveIn(m.items[m.open].sub, &m.subSel, delta)
		m.subView.reveal = true
		return
	}
	m.moveIn(m.items, &m.sel, delta)
	m.view.reveal = true
}

func (m *menu) moveIn(items []menuItem, sel *int, delta int) {
	n := len(items)
	if n == 0 {
		return
	}
	i := *sel
	for range n {
		if i < 0 && delta < 0 {
			i = n
		}
		i = ((i+delta)%n + n) % n
		if it := items[i]; it.label != "" && !it.disabled {
			*sel = i
			return
		}
	}
}

func (m *menu) enter() bool {
	if m.subSel >= 0 || m.sel < 0 || m.sel >= len(m.items) || m.items[m.sel].sub == nil {
		return false
	}
	m.openSub(m.items, m.sel, true)
	return true
}

func (m *menu) leave() {
	m.open, m.subSel = -1, -1
}

func (m *menu) pick(number string) bool {
	if m.open >= 0 && m.open < len(m.items) {
		for j, it := range m.items[m.open].sub {
			if it.number == number && !it.disabled {
				m.subSel, m.subActivate = j, true
				return true
			}
		}
	}
	for i, it := range m.items {
		if it.number == number && !it.disabled {
			m.open, m.subSel = -1, -1
			m.sel, m.activate = i, true
			return true
		}
	}
	return false
}

func (m *menu) confirm() {
	switch {
	case m.subSel >= 0:
		m.subActivate = true
	case m.enter():
	case m.sel >= 0:
		m.activate = true
	}
}

func (u *UI) menuSurface(gtx layout.Context, w unit.Dp, items []menuItem, clicks []widget.Clickable, sel int, parents []parentRow, open int, view *menuView) layout.Dimensions {
	if w == 0 {
		w = theme.MenuWidth
	}
	width := gtx.Dp(w)
	anyTick, anyIcon, anyNumber := false, false, false
	for _, it := range items {
		anyTick = anyTick || it.ticked
		anyIcon = anyIcon || it.icon != "" || it.dot
		anyNumber = anyNumber || it.number != ""
	}
	gtx.Constraints.Min.X, gtx.Constraints.Max.X = width, width
	gtx.Constraints.Min.Y = 0
	gtx.Constraints.Max.Y = max(gtx.Constraints.Max.Y, gtx.Dp(600), u.winSize.Y)
	rec := op.Record(gtx.Ops)
	children := make([]layout.FlexChild, 0, len(items))
	view.ends = view.ends[:0]
	end := 0
	for i := range items {
		it := items[i]
		it.tickSlot, it.iconSlot, it.numberSlot = anyTick, anyIcon, anyNumber
		c := &clicks[i]
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			var dims layout.Dimensions
			switch {
			case it.label == "":
				dims = layout.Inset{Top: theme.PadSmall, Bottom: theme.PadSmall}.Layout(gtx, hline(theme.BorderLight))
			case it.sub != nil:
				dims = u.menuParentRow(gtx, &parents[i], it, i == sel || i == open)
			default:
				dims = u.menuRow(gtx, c, it, i == sel)
			}
			end += dims.Size.Y
			view.ends = append(view.ends, end)
			return dims
		}))
	}
	dims := layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	rows := rec.Stop()
	size := dims.Size
	if view.maxH > 0 && size.Y > view.maxH {
		size.Y = view.maxH
	}
	view.follow(gtx, sel, size.Y, dims.Size.Y)
	rr := clip.RRect{Rect: image.Rectangle{Max: size}, SE: gtx.Dp(6), SW: gtx.Dp(6), NE: gtx.Dp(6), NW: gtx.Dp(6)}
	fillRoundRect(gtx, size, theme.Popup, gtx.Dp(6))
	bounds := rr.Push(gtx.Ops)
	event.Op(gtx.Ops, view)
	shift := op.Offset(image.Pt(0, -view.scroll)).Push(gtx.Ops)
	rows.Add(gtx.Ops)
	shift.Pop()
	bounds.Pop()
	u.strokes.rrect(gtx, rr.Rect, gtx.Dp(6), 1, theme.BorderLight)
	return layout.Dimensions{Size: size}
}

func (v *menuView) follow(gtx layout.Context, sel, shown, full int) {
	most := max(full-shown, 0)
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: v, Kinds: pointer.Scroll, ScrollY: pointer.ScrollRange{Min: -v.scroll, Max: most - v.scroll}})
		if !ok {
			break
		}
		if e, ok := ev.(pointer.Event); ok && e.Kind == pointer.Scroll {
			v.scroll += int(e.Scroll.Y)
		}
	}
	if v.reveal && sel >= 0 && sel < len(v.ends) {
		top, bottom := 0, v.ends[sel]
		if sel > 0 {
			top = v.ends[sel-1]
		}
		if top < v.scroll {
			v.scroll = top
		}
		if bottom > v.scroll+shown {
			v.scroll = bottom - shown
		}
	}
	v.reveal = false
	v.scroll = min(max(v.scroll, 0), most)
}

func (u *UI) menuRow(gtx layout.Context, c *widget.Clickable, it menuItem, selected bool) layout.Dimensions {
	row := u.menuRowContent(it, !it.disabled && (c.Hovered() || selected))
	if it.disabled {
		return u.area("menu:"+it.id, row)(gtx)
	}
	return c.Layout(gtx, labelled("menu:"+it.id, row))
}

func (u *UI) menuParentRow(gtx layout.Context, p *parentRow, it menuItem, selected bool) layout.Dimensions {
	it.hint = "›"
	row := u.menuRowContent(it, !it.disabled && (p.hovered || selected))
	if it.disabled {
		return u.area("menu:"+it.id, row)(gtx)
	}
	m := op.Record(gtx.Ops)
	dims := labelled("menu:"+it.id, row)(gtx)
	call := m.Stop()
	defer clip.Rect{Max: dims.Size}.Push(gtx.Ops).Pop()
	event.Op(gtx.Ops, p)
	call.Add(gtx.Ops)
	return dims
}

func (u *UI) menuRowContent(it menuItem, highlighted bool) layout.Widget {
	colour := theme.Text
	switch {
	case it.disabled:
		colour = theme.TextFaint
	case it.danger:
		colour = theme.Danger
	}
	if it.line != "" {
		return u.menuRowWithLine(it, colour, highlighted)
	}
	return func(gtx layout.Context) layout.Dimensions {
		size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(theme.MenuRowHeight))
		gtx.Constraints = layout.Exact(size)
		if highlighted {
			fillRect(gtx, size, theme.Selected)
		}
		face := theme.FontUI
		if it.face.Typeface != "" {
			face = it.face
		}
		label := u.label(face, theme.TextSize, colour, it.label)
		label.MaxLines = 1
		return layout.Inset{Top: theme.PadSmall, Bottom: theme.PadSmall, Left: theme.Pad + theme.PadSmall, Right: theme.Pad + theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if !it.numberSlot {
						return layout.Dimensions{}
					}
					gtx.Constraints.Min.X = gtx.Dp(18)
					if it.number == "" {
						return layout.Dimensions{Size: image.Pt(gtx.Constraints.Min.X, 0)}
					}
					return labelledBox("number:menu:"+it.id, u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, it.number).Layout)(gtx)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if !it.tickSlot {
						return layout.Dimensions{}
					}
					gtx.Constraints.Min.X = gtx.Dp(theme.IconInline + theme.PadSmall)
					if !it.ticked {
						return layout.Dimensions{Size: image.Pt(gtx.Constraints.Min.X, 0)}
					}
					return smallIconColour(gtx, u.icons.tick, theme.IconInline, theme.Accent)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if !it.iconSlot {
						return layout.Dimensions{}
					}
					return layout.Inset{Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						if it.dot {
							slot := gtx.Dp(theme.IconInline)
							gtx.Constraints = layout.Exact(image.Pt(slot, slot))
							name := it.status.String()
							if it.dotNone {
								name = "none"
							}
							return layout.Center.Layout(gtx, labelledBox("menu-dot:"+it.id+":"+name, u.dotWidget(it.status, it.dotNone)))
						}
						switch it.icon {
						case "":
							return layout.Dimensions{Size: image.Pt(gtx.Dp(theme.IconInline), 0)}
						case iconDir:
							return smallIconColour(gtx, u.icons.folder, theme.IconInline, theme.TextDim)
						}
						return u.fileIcon("menu:"+it.id, it.icon, theme.IconInline)(gtx)
					})
				}),
				layout.Flexed(1, label.Layout),
				hspace(theme.PadSmall),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Max.X /= 2
					hint := u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, it.hint)
					hint.MaxLines = 1
					return hint.Layout(gtx)
				}),
			)
		})
	}
}

func (u *UI) menuRowWithLine(it menuItem, ink colour, highlighted bool) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min = image.Pt(gtx.Constraints.Max.X, gtx.Dp(theme.MenuRowHeight))
		return layout.Background{}.Layout(gtx,
			func(gtx layout.Context) layout.Dimensions {
				if highlighted {
					fillRect(gtx, gtx.Constraints.Min, theme.Selected)
				}
				return layout.Dimensions{Size: gtx.Constraints.Min}
			},
			func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: theme.PadSmall + 2, Bottom: theme.PadSmall + 2, Left: theme.Pad + theme.PadSmall, Right: theme.Pad + theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					label := u.label(theme.FontUI, theme.TextSize, ink, it.label)
					label.MaxLines = 2
					line := u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, it.line)
					line.MaxLines = 3
					if it.disabled {
						line.MaxLines = 0
					}
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
								layout.Flexed(1, label.Layout),
								hspace(theme.PadSmall),
								layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, it.hint).Layout),
							)
						}),
						vspace(2),
						layout.Rigid(u.area("menu-line:"+it.id, line.Layout)),
					)
				})
			},
		)
	}
}
