package menus

import (
	"image"
	"image/color"
	"strconv"
	"strings"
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
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

func hintInk(it MenuItem) color.NRGBA {
	if it.HintActs {
		return theme.StatusColor(core.Working)
	}
	return theme.TextDim
}

func parentHint(hint string) string {
	if hint == "" {
		return "›"
	}
	return hint + "  ›"
}

type HintRun struct {
	Text   string
	Strong bool
	Gap    unit.Dp
}

type MenuItem struct {
	Id         string
	Label      string
	Hint       string
	HintRuns   []HintRun
	HintActs   bool
	Disabled   bool
	Danger     bool
	Action     func()
	Of         keymap.Action
	Sub        []MenuItem
	Ticked     bool
	TickSlot   bool
	Radio      bool
	Icon       string
	iconSlot   bool
	Face       font.Font
	Dot        bool
	Status     core.Status
	DotNone    bool
	Number     string
	numberSlot bool
	Line       string
	Caution    bool
	Stays      bool
}

const IconDir = "/"

func Separator() MenuItem { return MenuItem{} }

func Find(items []MenuItem, id string) (MenuItem, bool) {
	for _, it := range items {
		if it.Id == id && id != "" {
			return it, true
		}
		if found, ok := Find(it.Sub, id); ok {
			return found, true
		}
	}
	return MenuItem{}, false
}

func NumberRows(items []MenuItem) []MenuItem {
	n := 0
	for i := range items {
		if items[i].Label == "" || items[i].Disabled || items[i].Sub != nil {
			continue
		}
		n++
		if n > 9 {
			break
		}
		items[i].Number = strconv.Itoa(n)
	}
	return items
}

type Menu struct {
	Area        contextArea
	clicks      []widget.Clickable
	items       []MenuItem
	sel         int
	activate    bool
	wasActive   bool
	lastHover   int
	Numbered    bool
	moved       bool
	moveTag     int
	Width       unit.Dp
	Leftward    bool
	Lift        int
	open        int
	subSel      int
	subActivate bool
	subClicks   []widget.Clickable
	parents     []parentRow
	left        bool
	arr         Arrival
	hoverAt     time.Time
	hoverSet    bool
	First       bool
	FilterHint  string
	filter      widget.Editor
	filterWas   string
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

type parentRow struct{ hovered bool }

func (m *Menu) OpenByKey(gtx layout.Context, u *Menus, back event.Tag) {
	m.Area.Open()
	m.keyed, m.back = true, back
	gtx.Execute(key.FocusCmd{Tag: u.RootFocusTag()})
}

func (m *Menu) Layout(u *Menus, gtx layout.Context, trigger layout.Widget, items []MenuItem) layout.Dimensions {
	return m.LayoutLazy(u, gtx, trigger, func() []MenuItem { return items })
}

const menuMarksUpTo unit.Dp = 44

func (m *Menu) LayoutLazy(u *Menus, gtx layout.Context, trigger layout.Widget, build func() []MenuItem) layout.Dimensions {
	u.NoteMenu(m)
	if active := m.Area.Active(); active != m.wasActive {
		m.wasActive = active
		if m.Numbered {
			if active {
				gtx.Execute(key.FocusCmd{Tag: u.RootFocusTag()})
			} else {
				u.SetRefocus()
			}
		}
		m.sel, m.activate, m.lastHover, m.moved = -1, false, -1, false
		m.open, m.subSel, m.subActivate = -1, -1, false
		m.hoverSet = false
		m.arr.Reset()
		m.view.reset()
		m.subView.reset()
		m.top = -1
		if active && (m.First || m.keyed) {
			m.sel = 0
		}
		if m.FilterHint != "" {
			m.filter.SingleLine = true
			m.filter.SetText("")
			m.filterWas = ""
			if active {
				gtx.Execute(key.FocusCmd{Tag: &m.filter})
			} else if !m.keyed {
				u.SetRefocus()
			}
		}
		if !active && m.keyed {
			m.keyed = false
			gtx.Execute(key.FocusCmd{Tag: m.back})
		}
		for i := range m.parents {
			m.parents[i].hovered = false
		}
	}
	var items []MenuItem
	if m.Area.Active() {
		items = m.rows(gtx, u, build)
	} else {
		m.items = nil
	}
	if m.open >= len(items) || (m.open >= 0 && items[m.open].Sub == nil) {
		m.open, m.subSel = -1, -1
	}
	if m.Area.Active() {
		m.update(u, gtx, items)
	}
	m.activate, m.subActivate = false, false
	return layout.Stack{}.Layout(gtx,
		layout.Stacked(func(gtx layout.Context) layout.Dimensions {
			if !m.Area.Active() {
				return trigger(gtx)
			}
			if !m.Area.AbsolutePosition {
				dims := trigger(gtx)
				if dims.Size.Y <= gtx.Dp(menuMarksUpTo) {
					kit.LabelledBox("menu-about", func(gtx layout.Context) layout.Dimensions {
						u.Strokes.Rrect(gtx, image.Rectangle{Max: dims.Size}, gtx.Dp(theme.Radius), 1, theme.Accent)
						return layout.Dimensions{Size: dims.Size}
					})(gtx)
				}
				return dims
			}
			rec := op.Record(gtx.Ops)
			dims := trigger(gtx)
			call := rec.Stop()
			kit.FillRoundRect(gtx, dims.Size, theme.Selected, gtx.Dp(theme.Radius))
			call.Add(gtx.Ops)
			return dims
		}),
		layout.Expanded(func(gtx layout.Context) layout.Dimensions {
			return m.Area.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				if items == nil {
					items = m.rows(gtx, u, build)
				}
				trigger := gtx.Constraints.Min
				row := trigger.Y <= gtx.Dp(menuMarksUpTo)
				m.room(u, gtx, trigger, items, row)
				rec := op.Record(gtx.Ops)
				dims := u.menuSurface(gtx, m.Width, items, m.clicks, m.sel, m.parents, m.open, &m.view, m.field())
				rows := rec.Stop()
				off, origin := m.Hang(trigger, dims.Size, row)
				m.hangOff = off
				defer op.Offset(off).Push(gtx.Ops).Pop()
				p, scale := u.Progress(gtx, &m.arr)
				defer arrive(gtx, origin, p, scale)()
				stack := clip.Rect{Max: dims.Size}.Push(gtx.Ops)
				event.Op(gtx.Ops, &m.moveTag)
				stack.Pop()
				kit.LabelledBox("menu-view", func(layout.Context) layout.Dimensions { return dims })(gtx)
				rows.Add(gtx.Ops)
				if m.open >= 0 {
					m.layoutSub(u, gtx, items, dims)
				}
				return dims
			})
		}),
	)
}

func (m *Menu) Hang(trigger, size image.Point, row bool) (off, origin image.Point) {
	hint := m.Area.PositionHint
	up := hint == layout.SW || hint == layout.SE || hint == layout.S
	if hint == layout.NE || hint == layout.SE || hint == layout.E {
		origin.X = size.X
	}
	if up {
		origin.Y = size.Y
	}
	if !m.Area.AbsolutePosition && !row {
		if up {
			return image.Pt(0, -m.Lift), origin
		}
		return image.Point{}, origin
	}
	if up {
		return image.Pt(0, -trigger.Y-m.Lift), origin
	}
	return image.Pt(0, trigger.Y), origin
}

func (m *Menu) room(u *Menus, gtx layout.Context, trigger image.Point, items []MenuItem, row bool) {
	m.win, m.margin = u.WinSize, gtx.Dp(menuMargin)
	m.Area.Keep = m
	if m.Area.pressNew {
		m.Area.pressNew = false
		m.origin = u.LastPress().Sub(m.Area.pressAt.Round())
	}
	m.view.maxH = 0
	if m.win.Y <= 0 {
		return
	}
	least := gtx.Dp(theme.MenuRowHeight)
	m.view.maxH = max(m.win.Y-2*m.margin, least)
	if !m.Area.byPress || !(m.Area.AbsolutePosition || row) {
		return
	}
	h := menuRowsHeight(gtx, items)
	if m.FilterHint != "" {
		h += gtx.Dp(menuFieldHeight)
	}
	above := m.origin.Y - m.margin - m.Lift
	below := m.win.Y - m.margin - (m.origin.Y + trigger.Y)
	up := h > below && above > below
	left := m.Area.PositionHint == layout.NE || m.Area.PositionHint == layout.SE || m.Area.PositionHint == layout.E
	switch {
	case up && left:
		m.Area.PositionHint = layout.SE
	case up:
		m.Area.PositionHint = layout.SW
	case left:
		m.Area.PositionHint = layout.NE
	default:
		m.Area.PositionHint = layout.NW
	}
	room := below
	if up {
		room = above
	}
	m.view.maxH = max(room, least)
}

func (m *Menu) keep(pos, size image.Point) image.Point {
	if !m.Area.byPress || m.win.X <= 0 || m.win.Y <= 0 {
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

func (m *Menu) rows(gtx layout.Context, u *Menus, build func() []MenuItem) []MenuItem {
	items := build()
	m.items = items
	if m.sel >= 0 && m.sel < len(items) && (items[m.sel].Label == "" || items[m.sel].Disabled) {
		m.moveIn(items, &m.sel, +1)
	}
	if text := m.FilterText(); m.FilterHint != "" && text != m.filterWas {
		m.filterWas, m.sel = text, -1
		if text != "" {
			m.moveIn(items, &m.sel, +1)
		}
		m.view.reset()
	}
	for len(m.clicks) < len(items) {
		m.clicks = append(m.clicks, widget.Clickable{})
	}
	for len(m.parents) < len(items) {
		m.parents = append(m.parents, parentRow{})
	}
	m.Area.PositionHint = u.menuPlacement(gtx, items, m.Width)
	if m.Leftward {
		switch m.Area.PositionHint {
		case layout.NW:
			m.Area.PositionHint = layout.NE
		case layout.SW:
			m.Area.PositionHint = layout.SE
		}
	}
	m.left = m.Area.PositionHint == layout.NE || m.Area.PositionHint == layout.SE
	for i := range items {
		if items[i].Sub != nil {
			m.parentEvents(gtx, i)
			if u.WinSize.X > 0 && u.LastPress().X+2*gtx.Dp(theme.MenuWidth) > u.WinSize.X {
				m.left = true
			}
		}
	}
	return items
}

func (m *Menu) update(u *Menus, gtx layout.Context, items []MenuItem) {
	m.filterKeys(gtx)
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
		if items[i].Label != "" && !items[i].Disabled && (m.clicks[i].Hovered() || m.parents[i].hovered) {
			hover = i
		}
	}
	if hover != m.lastHover {
		m.lastHover, m.hoverAt, m.hoverSet = hover, gtx.Now, false
	}
	if hover >= 0 && m.moved && !m.hoverSet {
		due := m.hoverAt
		if m.open >= 0 && hover != m.open {
			due = due.Add(kit.SubmenuAim)
		}
		if gtx.Now.Before(due) {
			u.WakeAt(due)
		} else {
			m.hoverSet = true
			m.sel = hover
			m.openSub(items, hover, false)
		}
	}
	for i := range items {
		it := items[i]
		if it.Label == "" || it.Disabled {
			continue
		}
		if it.Sub != nil {
			if m.activate && i == m.sel {
				m.openSub(items, i, true)
			}
			continue
		}
		if m.clicks[i].Clicked(gtx) || (m.activate && i == m.sel) {
			m.run(u, it)
		}
	}
	if m.open < 0 {
		return
	}
	sub := items[m.open].Sub
	for len(m.subClicks) < len(sub) {
		m.subClicks = append(m.subClicks, widget.Clickable{})
	}
	for j, it := range sub {
		if it.Label == "" || it.Disabled {
			continue
		}
		if m.subClicks[j].Hovered() && m.subSel != j {
			m.subSel = j
		}
		if m.subClicks[j].Clicked(gtx) || (m.subActivate && j == m.subSel) {
			m.run(u, it)
		}
	}
}

func (m *Menu) parentEvents(gtx layout.Context, i int) {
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

func (m *Menu) openSub(items []MenuItem, i int, keyboard bool) {
	if items[i].Sub == nil {
		m.open, m.subSel = -1, -1
		return
	}
	if m.open != i {
		m.open, m.subSel = i, -1
		m.subView.reset()
	}
	if keyboard {
		m.subSel = -1
		m.moveIn(items[i].Sub, &m.subSel, +1)
		m.subView.reveal = true
	}
}

func (m *Menu) run(u *Menus, it MenuItem) {
	if it.Action != nil {
		it.Action()
	}
	if it.Of != "" {
		u.ChoseAction(it.Of)
	}
	if it.Stays {
		m.Area.holdRelease = true
		return
	}
	m.Area.Dismiss()
}

type menuField struct {
	ed   *widget.Editor
	hint string
}

const menuFieldHeight unit.Dp = 36

func (m *Menu) field() *menuField {
	if m.FilterHint == "" {
		return nil
	}
	return &menuField{ed: &m.filter, hint: m.FilterHint}
}

func (m *Menu) FilterText() string { return strings.TrimSpace(m.filter.Text()) }

func (m *Menu) ClearFilter() bool {
	if !m.Area.Active() || m.FilterHint == "" || m.filter.Len() == 0 {
		return false
	}
	m.filter.SetText("")
	return true
}

func (m *Menu) filterKeys(gtx layout.Context) {
	if m.FilterHint == "" {
		return
	}
	for {
		ev, ok := gtx.Event(
			key.Filter{Focus: &m.filter, Name: key.NameUpArrow},
			key.Filter{Focus: &m.filter, Name: key.NameDownArrow},
			key.Filter{Focus: &m.filter, Name: key.NameReturn},
		)
		if !ok {
			break
		}
		e, ok := ev.(key.Event)
		if !ok || e.State != key.Press {
			continue
		}
		switch e.Name {
		case key.NameUpArrow:
			m.Move(-1)
		case key.NameDownArrow:
			m.Move(+1)
		case key.NameReturn:
			m.Confirm()
		}
	}
}

func (m *Menu) layoutSub(u *Menus, gtx layout.Context, items []MenuItem, parent layout.Dimensions) {
	sub := items[m.open].Sub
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
	dims := u.menuSurface(gtx, m.Width, sub, m.subClicks, m.subSel, nil, -1, &m.subView, nil)
	call := rec.Stop()
	area := clip.Rect{Max: dims.Size}.Push(gtx.Ops)
	event.Op(gtx.Ops, &m.moveTag)
	area.Pop()
	call.Add(gtx.Ops)
}

func menuRowsHeight(gtx layout.Context, items []MenuItem) int {
	h := 0
	for _, it := range items {
		switch {
		case it.Label == "":
			h += 2*gtx.Dp(theme.PadSmall) + 1
		case it.Line != "" && it.Disabled:
			h += gtx.Dp(theme.MenuRowHeight) + 4*gtx.Sp(theme.TextSizeSmall)*6/5
		case it.Line != "":
			h += gtx.Dp(theme.MenuRowHeight) + 3*gtx.Sp(theme.TextSizeSmall)*6/5
		default:
			h += gtx.Dp(theme.MenuRowHeight)
		}
	}
	return h
}

func (v *menuView) rowTop(gtx layout.Context, items []MenuItem, i int) int {
	switch {
	case i <= 0:
		return 0
	case i <= len(v.ends):
		return v.ends[i-1]
	}
	return menuRowsHeight(gtx, items[:i])
}

func (u *Menus) menuPlacement(gtx layout.Context, items []MenuItem, width unit.Dp) layout.Direction {
	if width == 0 {
		width = theme.MenuWidth
	}
	h := menuRowsHeight(gtx, items)
	up := u.WinSize.Y > 0 && u.LastPress().Y+h > u.WinSize.Y
	left := u.WinSize.X > 0 && u.LastPress().X+gtx.Dp(width) > u.WinSize.X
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

func (m *Menu) LitID() string {
	if !m.Area.Active() {
		return ""
	}
	i := m.sel
	if i < 0 {
		i = m.lastHover
	}
	if i < 0 || i >= len(m.items) {
		return ""
	}
	return m.items[i].Id
}

func (m *Menu) Move(delta int) {
	if m.subSel >= 0 && m.open >= 0 && m.open < len(m.items) {
		m.moveIn(m.items[m.open].Sub, &m.subSel, delta)
		m.subView.reveal = true
		return
	}
	m.moveIn(m.items, &m.sel, delta)
	m.view.reveal = true
}

func (m *Menu) moveIn(items []MenuItem, sel *int, delta int) {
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
		if it := items[i]; it.Label != "" && !it.Disabled {
			*sel = i
			return
		}
	}
}

func (m *Menu) Enter() bool {
	if m.subSel >= 0 || m.sel < 0 || m.sel >= len(m.items) || m.items[m.sel].Sub == nil {
		return false
	}
	m.openSub(m.items, m.sel, true)
	return true
}

func (m *Menu) Leave() {
	m.open, m.subSel = -1, -1
}

func (m *Menu) Pick(number string) bool {
	if m.open >= 0 && m.open < len(m.items) {
		for j, it := range m.items[m.open].Sub {
			if it.Number == number && !it.Disabled {
				m.subSel, m.subActivate = j, true
				return true
			}
		}
	}
	for i, it := range m.items {
		if it.Number == number && !it.Disabled {
			m.open, m.subSel = -1, -1
			m.sel, m.activate = i, true
			return true
		}
	}
	return false
}

func (m *Menu) Confirm() {
	switch {
	case m.subSel >= 0:
		m.subActivate = true
	case m.Enter():
	case m.sel >= 0:
		m.activate = true
	}
}

func (u *Menus) menuSurface(gtx layout.Context, w unit.Dp, items []MenuItem, clicks []widget.Clickable, sel int, parents []parentRow, open int, view *menuView, field *menuField) layout.Dimensions {
	if w == 0 {
		w = theme.MenuWidth
	}
	width := gtx.Dp(w)
	anyTick, anyIcon, anyNumber := false, false, false
	for _, it := range items {
		anyTick = anyTick || it.Ticked || it.Radio
		anyIcon = anyIcon || it.Icon != "" || it.Dot
		anyNumber = anyNumber || it.Number != ""
	}
	if anyTick {
		width = max(width, u.markedMenuWidth(gtx, items, anyIcon, anyNumber))
	}
	gtx.Constraints.Min.X, gtx.Constraints.Max.X = width, width
	gtx.Constraints.Min.Y = 0
	gtx.Constraints.Max.Y = max(gtx.Constraints.Max.Y, gtx.Dp(600), u.WinSize.Y)
	rec := op.Record(gtx.Ops)
	children := make([]layout.FlexChild, 0, len(items))
	view.ends = view.ends[:0]
	end := 0
	for i := range items {
		it := items[i]
		it.TickSlot, it.iconSlot, it.numberSlot = anyTick, anyIcon, anyNumber
		c := &clicks[i]
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			var dims layout.Dimensions
			switch {
			case it.Label == "":
				dims = layout.Inset{Top: theme.PadSmall, Bottom: theme.PadSmall}.Layout(gtx, kit.Hline(theme.BorderLight))
			case it.Sub != nil:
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
	fieldH := 0
	var fieldOps op.CallOp
	if field != nil {
		rec := op.Record(gtx.Ops)
		fieldH = u.MenuFilterField(gtx, field.ed, field.hint).Size.Y
		fieldOps = rec.Stop()
	}
	size := image.Pt(dims.Size.X, dims.Size.Y+fieldH)
	if view.maxH > 0 && size.Y > view.maxH {
		size.Y = view.maxH
	}
	view.follow(gtx, sel, size.Y-fieldH, dims.Size.Y)
	rr := clip.RRect{Rect: image.Rectangle{Max: size}, SE: gtx.Dp(6), SW: gtx.Dp(6), NE: gtx.Dp(6), NW: gtx.Dp(6)}
	kit.FillRoundRect(gtx, size, theme.Popup, gtx.Dp(6))
	bounds := rr.Push(gtx.Ops)
	fieldOps.Add(gtx.Ops)
	below := op.Offset(image.Pt(0, fieldH)).Push(gtx.Ops)
	under := clip.Rect{Max: image.Pt(size.X, size.Y-fieldH)}.Push(gtx.Ops)
	event.Op(gtx.Ops, view)
	shift := op.Offset(image.Pt(0, -view.scroll)).Push(gtx.Ops)
	rows.Add(gtx.Ops)
	shift.Pop()
	under.Pop()
	below.Pop()
	bounds.Pop()
	u.Strokes.Rrect(gtx, rr.Rect, gtx.Dp(6), 1, theme.BorderLight)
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

func (u *Menus) menuRow(gtx layout.Context, c *widget.Clickable, it MenuItem, selected bool) layout.Dimensions {
	row := u.menuRowContent(it, !it.Disabled && (c.Hovered() || selected))
	if it.Disabled {
		return u.Area("menu:"+it.Id, row)(gtx)
	}
	return c.Layout(gtx, kit.Labelled("menu:"+it.Id, row))
}

func (u *Menus) menuParentRow(gtx layout.Context, p *parentRow, it MenuItem, selected bool) layout.Dimensions {
	it.Hint = parentHint(it.Hint)
	row := u.menuRowContent(it, !it.Disabled && (p.hovered || selected))
	if it.Disabled {
		return u.Area("menu:"+it.Id, row)(gtx)
	}
	m := op.Record(gtx.Ops)
	dims := kit.Labelled("menu:"+it.Id, row)(gtx)
	call := m.Stop()
	defer clip.Rect{Max: dims.Size}.Push(gtx.Ops).Pop()
	event.Op(gtx.Ops, p)
	call.Add(gtx.Ops)
	return dims
}

func (u *Menus) menuRowContent(it MenuItem, highlighted bool) layout.Widget {
	colour := theme.Text
	switch {
	case it.Disabled:
		colour = theme.TextFaint
	case it.Danger:
		colour = theme.Danger
	}
	if it.Line != "" {
		return u.menuRowWithLine(it, colour, highlighted)
	}
	return func(gtx layout.Context) layout.Dimensions {
		size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(theme.MenuRowHeight))
		gtx.Constraints = layout.Exact(size)
		if highlighted {
			kit.FillRect(gtx, size, theme.Selected)
		}
		face := theme.FontUI
		if it.Face.Typeface != "" {
			face = it.Face
		}
		label := u.Label(face, theme.TextSize, colour, it.Label)
		label.MaxLines = 1
		return layout.Inset{Top: theme.PadSmall, Bottom: theme.PadSmall, Left: theme.Pad + theme.PadSmall, Right: theme.Pad + theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if !it.numberSlot {
						return layout.Dimensions{}
					}
					gtx.Constraints.Min.X = gtx.Dp(18)
					if it.Number == "" {
						return layout.Dimensions{Size: image.Pt(gtx.Constraints.Min.X, 0)}
					}
					return kit.LabelledBox("number:menu:"+it.Id, u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, it.Number).Layout)(gtx)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if !it.TickSlot {
						return layout.Dimensions{}
					}
					return u.menuMark(gtx, it)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if !it.iconSlot {
						return layout.Dimensions{}
					}
					return layout.Inset{Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						if it.Dot {
							slot := gtx.Dp(theme.IconInline)
							gtx.Constraints = layout.Exact(image.Pt(slot, slot))
							name := it.Status.String()
							if it.DotNone {
								name = "none"
							}
							return layout.Center.Layout(gtx, kit.LabelledBox("menu-dot:"+it.Id+":"+name, u.DotWidget(it.Status, it.DotNone)))
						}
						switch it.Icon {
						case "":
							return layout.Dimensions{Size: image.Pt(gtx.Dp(theme.IconInline), 0)}
						case IconDir:
							return kit.SmallIconColour(gtx, u.Icons().Folder, theme.IconInline, theme.TextDim)
						}
						return u.FileIcon("menu:"+it.Id, it.Icon, theme.IconInline)(gtx)
					})
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if !it.Caution {
						return layout.Dimensions{}
					}
					return layout.Inset{Right: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return u.Caution(gtx, "menu:"+it.Id, kit.CautionSizeSmall)
					})
				}),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					LabelledBoxAt(gtx, image.Rectangle{}, "menu-label:"+it.Id)
					if it.TickSlot && u.TextWidth(gtx, face, theme.TextSize, it.Label) > gtx.Constraints.Max.X {
						LabelledBoxAt(gtx, image.Rectangle{}, "menu-cut:"+it.Id)
					}
					return label.Layout(gtx)
				}),
				kit.Hspace(theme.PadSmall),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if len(it.HintRuns) > 0 {
						return u.hintRuns(gtx, it)
					}
					if it.Hint != "" {
						gtx.Constraints.Max.X -= min(u.TextWidth(gtx, face, theme.TextSize, it.Label), gtx.Constraints.Max.X/2)
					}
					if it.Hint != "" && u.TextWidth(gtx, theme.FontUI, theme.TextSizeSmall, it.Hint) > gtx.Constraints.Max.X {
						LabelledBoxAt(gtx, image.Rectangle{}, "menu-cut:"+it.Id+":hint")
					}
					hint := u.Label(theme.FontUI, theme.TextSizeSmall, hintInk(it), it.Hint)
					hint.MaxLines = 1
					return hint.Layout(gtx)
				}),
			)
		})
	}
}

const markedMenuWidthMost unit.Dp = 420

func (u *Menus) markedMenuWidth(gtx layout.Context, items []MenuItem, icon, number bool) int {
	fixed := gtx.Dp(2*(theme.Pad+theme.PadSmall) + theme.IconInline + 6 + theme.PadSmall)
	if icon {
		fixed += gtx.Dp(theme.IconInline + theme.Pad)
	}
	if number {
		fixed += gtx.Dp(18)
	}
	most := 0
	for _, it := range items {
		if it.Label == "" || it.Line != "" {
			continue
		}
		face := theme.FontUI
		if it.Face.Typeface != "" {
			face = it.Face
		}
		w := u.TextWidth(gtx, face, theme.TextSize, it.Label)
		hint := it.Hint
		if it.Sub != nil {
			hint = parentHint(it.Hint)
		}
		switch {
		case len(it.HintRuns) > 0:
			w += u.hintRunsWidth(gtx, it.HintRuns)
		case hint != "":
			w += u.TextWidth(gtx, theme.FontUI, theme.TextSizeSmall, hint)
		}
		most = max(most, w)
	}
	return min(fixed+most, gtx.Dp(markedMenuWidthMost))
}

func hintRunFace(r HintRun) font.Font {
	if r.Strong {
		return theme.FontUIMedium
	}
	return theme.FontUI
}

func (u *Menus) hintRunsWidth(gtx layout.Context, runs []HintRun) int {
	w := 0
	for _, r := range runs {
		w += gtx.Dp(r.Gap) + u.TextWidth(gtx, hintRunFace(r), theme.TextSizeSmall, r.Text)
	}
	return w
}

func (u *Menus) hintRuns(gtx layout.Context, it MenuItem) layout.Dimensions {
	children := make([]layout.FlexChild, 0, 2*len(it.HintRuns))
	for _, r := range it.HintRuns {
		ink := theme.TextDim
		if r.Strong {
			ink = theme.Text
		}
		if r.Gap > 0 {
			children = append(children, kit.Hspace(r.Gap))
		}
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			l := u.Label(hintRunFace(r), theme.TextSizeSmall, ink, r.Text)
			l.MaxLines = 1
			return l.Layout(gtx)
		}))
	}
	var text strings.Builder
	for _, r := range it.HintRuns {
		text.WriteString(r.Text)
	}
	return kit.LabelledBox("menu-hint:"+it.Id+":"+text.String(), func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min = image.Point{}
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx, children...)
	})(gtx)
}

func (u *Menus) menuMark(gtx layout.Context, it MenuItem) layout.Dimensions {
	w := gtx.Dp(theme.IconInline + 6)
	kind, state := "tick", "off"
	if it.Radio {
		kind = "radio"
	}
	if it.Ticked {
		state = "on"
	}
	dims := kit.LabelledBox("menu-mark:"+it.Id+":"+kind+"-"+state, func(gtx layout.Context) layout.Dimensions {
		switch {
		case it.Radio:
			return u.RadioDot(gtx, it.Ticked)
		case it.Ticked:
			return kit.SmallIconColour(gtx, u.Icons().Tick, theme.IconInline, theme.Accent)
		}
		return layout.Dimensions{}
	})(gtx)
	return layout.Dimensions{Size: image.Pt(w, dims.Size.Y)}
}

func (u *Menus) menuRowWithLine(it MenuItem, ink kit.Colour, highlighted bool) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min = image.Pt(gtx.Constraints.Max.X, gtx.Dp(theme.MenuRowHeight))
		return layout.Background{}.Layout(gtx,
			func(gtx layout.Context) layout.Dimensions {
				if highlighted {
					kit.FillRect(gtx, gtx.Constraints.Min, theme.Selected)
				}
				return layout.Dimensions{Size: gtx.Constraints.Min}
			},
			func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: theme.PadSmall + 2, Bottom: theme.PadSmall + 2, Left: theme.Pad + theme.PadSmall, Right: theme.Pad + theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					label := u.Label(theme.FontUI, theme.TextSize, ink, it.Label)
					label.MaxLines = 2
					line := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, it.Line)
					line.MaxLines = 3
					if it.Disabled || it.Caution {
						line.MaxLines = 0
					}
					words := func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								LabelledBoxAt(gtx, image.Rectangle{}, "menu-label:"+it.Id)
								return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
									layout.Rigid(func(gtx layout.Context) layout.Dimensions {
										if !it.Caution {
											return layout.Dimensions{}
										}
										return layout.Inset{Right: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
											return u.Caution(gtx, "menu:"+it.Id, kit.CautionSizeSmall)
										})
									}),
									layout.Flexed(1, label.Layout),
									kit.Hspace(theme.PadSmall),
									layout.Rigid(func(gtx layout.Context) layout.Dimensions {
										if len(it.HintRuns) > 0 {
											return u.hintRuns(gtx, it)
										}
										return u.Label(theme.FontUI, theme.TextSizeSmall, hintInk(it), it.Hint).Layout(gtx)
									}),
								)
							}),
							kit.Vspace(2),
							layout.Rigid(u.Area("menu-line:"+it.Id, line.Layout)),
						)
					}
					if !it.TickSlot {
						return words(gtx)
					}
					return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return layout.Inset{Top: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return u.menuMark(gtx, it) })
						}),
						layout.Flexed(1, words),
					)
				})
			},
		)
	}
}
