package ui

import (
	"image"
	"math"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

const resizeStepDp = 16

type resizeMode struct {
	on   bool
	area uiview.FocusArea
	tab  core.ID
	win  uiview.ToolWindowID
	pane core.ID
}

type resizeAxis struct {
	can   bool
	grows key.Name
}

func (u *UI) resizeTarget() (win uiview.ToolWindowID, pane core.ID, ok bool) {
	return u.resizeTargetUnder(u.Modal())
}

func (u *UI) resizeTargetUnder(modal string) (win uiview.ToolWindowID, pane core.ID, ok bool) {
	if modal != "" || u.OverviewOpen() {
		return uiview.TwNone, "", false
	}
	if u.focusArea != uiview.AreaPane {
		id := windowOfArea(u.focusArea)
		return id, "", id != uiview.TwNone && u.docks.shown(id)
	}
	tab, has := u.state.ActiveTab()
	if !has || len(tab.Panes) < 2 || tab.Zoomed {
		return uiview.TwNone, "", false
	}
	return uiview.TwNone, tab.Active().ID, true
}

func (u *UI) startResize() {
	win, pane, ok := u.resizeTarget()
	if !ok {
		u.sink.Push(core.AddNotice{Notice: nothingToResize})
		return
	}
	u.resize = resizeMode{on: true, area: u.focusArea, tab: u.activeTabID(), win: win, pane: pane}
	u.line.byKey = true
	u.prefix.armed = false
}

var (
	nothingToResize = core.Notice{Title: "Nothing to resize — split the tab or focus a tool window."}
	noPaneBeside    = core.Notice{Title: "No adjacent pane to resize horizontally. Split side by side or focus a tool window."}
)

func (u *UI) resizeWhy(modal string, width bool) core.Notice {
	win, pane, ok := u.resizeTargetUnder(modal)
	if !ok {
		return nothingToResize
	}
	if h, _ := u.resizeAxes(resizeMode{win: win, pane: pane}); width && !h.can {
		return noPaneBeside
	}
	return core.Notice{}
}

func (u *UI) resizeToolWindow(id uiview.ToolWindowID) {
	u.takeToolWindow(id)
	u.startResize()
}

func (u *UI) resizeToolWindowWidth(id uiview.ToolWindowID, wider bool) {
	u.takeToolWindow(id)
	u.resizeWidth(wider)
}

func (u *UI) takeToolWindow(id uiview.ToolWindowID) {
	if !u.docks.shown(id) {
		u.ShowToolWindow(id)
	}
	u.focusArea = toolWindows[id].area
	u.lastToolWindow = id
}

func (u *UI) resizeWidth(wider bool) {
	win, pane, ok := u.resizeTarget()
	if !ok {
		u.sink.Push(core.AddNotice{Notice: nothingToResize})
		return
	}
	r := resizeMode{win: win, pane: pane}
	h, _ := u.resizeAxes(r)
	if !h.can {
		u.sink.Push(core.AddNotice{Notice: noPaneBeside})
		return
	}
	k := h.grows
	if !wider {
		k = oppositeArrow(k)
	}
	u.resizeStep(r, k)
}

func oppositeArrow(k key.Name) key.Name {
	switch k {
	case key.NameLeftArrow:
		return key.NameRightArrow
	case key.NameRightArrow:
		return key.NameLeftArrow
	case key.NameUpArrow:
		return key.NameDownArrow
	}
	return key.NameUpArrow
}

func (u *UI) resizeHint(id uiview.ToolWindowID) string {
	if keymap.TextOwns(u.Km().PrefixChord()) && id != uiview.TwTerminal && id != uiview.TwConcierge {
		return ""
	}
	return u.Hint(keymap.ResizeMode)
}

func (u *UI) endResize() {
	if !u.resize.on {
		return
	}
	r := u.resize
	u.resize = resizeMode{}
	if u.focusArea != r.area {
		return
	}
	switch r.area {
	case uiview.AreaPane:
		u.main.focusedTab = ""
	case uiview.AreaTerminal:
		u.terminal.focusedTab = ""
	}
}

func (u *UI) resizeFilters(gtx layout.Context) []event.Filter {
	r := &u.resize
	if !r.on {
		return nil
	}
	win, pane, ok := u.resizeTarget()
	if !ok || u.focusArea != r.area || u.activeTabID() != r.tab || win != r.win || pane != r.pane || u.AnyMenuOpen() {
		u.endResize()
		return nil
	}
	if !gtx.Source.Focused(&u.rootTag) {
		gtx.Execute(key.FocusCmd{Tag: &u.rootTag})
	}
	fs := u.resizeKeys[:0]
	for _, n := range []key.Name{key.NameLeftArrow, key.NameRightArrow, key.NameUpArrow, key.NameDownArrow, key.NameReturn, key.NameEnter, key.NameEscape} {
		fs = append(fs, key.Filter{Focus: &u.rootTag, Name: n})
	}
	u.resizeKeys = fs
	return fs
}

func (u *UI) resizeKey(e key.Event) bool {
	if !u.resize.on || e.State != key.Press || e.Modifiers != 0 {
		return false
	}
	switch e.Name {
	case key.NameEscape, key.NameReturn, key.NameEnter:
		u.endResize()
		return true
	case key.NameLeftArrow, key.NameRightArrow, key.NameUpArrow, key.NameDownArrow:
		u.resizeStep(u.resize, e.Name)
		return true
	}
	return false
}

func (u *UI) scalePx(dp int) int {
	s := u.plan.scale
	if s == 0 {
		s = 1
	}
	return int(math.Round(float64(dp) * float64(s)))
}

func (u *UI) pxToDp(px int) int {
	s := u.plan.scale
	if s == 0 {
		s = 1
	}
	return int(math.Round(float64(px) / float64(s)))
}

func (u *UI) resizeAxes(r resizeMode) (h, v resizeAxis) {
	if r.win == uiview.TwNone {
		_, hk, okH := u.paneSplit(r.pane, true)
		_, vk, okV := u.paneSplit(r.pane, false)
		h = resizeAxis{can: okH, grows: key.NameRightArrow}
		if hk == 1 {
			h.grows = key.NameLeftArrow
		}
		v = resizeAxis{can: okV, grows: key.NameDownArrow}
		if vk == 1 {
			v.grows = key.NameUpArrow
		}
		return h, v
	}
	s := u.sideOf(r.win)
	k := u.docks.place[r.win]
	if k.inRow() {
		h = resizeAxis{can: !u.plan.split.Empty(), grows: key.NameRightArrow}
		if s.right {
			h.grows = key.NameLeftArrow
		}
		return h, resizeAxis{can: !u.plan.row.Empty(), grows: key.NameUpArrow}
	}
	h = resizeAxis{can: true, grows: key.NameRightArrow}
	if s.right {
		h.grows = key.NameLeftArrow
	}
	top, bottom := u.inDock(s.top), u.inDock(s.bottom)
	v = resizeAxis{can: top != uiview.TwNone && bottom != uiview.TwNone, grows: key.NameDownArrow}
	if r.win == bottom {
		v.grows = key.NameUpArrow
	}
	return h, v
}

func (u *UI) resizeStep(r resizeMode, k key.Name) {
	horizontal := k == key.NameLeftArrow || k == key.NameRightArrow
	h, v := u.resizeAxes(r)
	if horizontal && !h.can || !horizontal && !v.can {
		return
	}
	along := resizeStepDp
	if k == key.NameLeftArrow || k == key.NameUpArrow {
		along = -resizeStepDp
	}
	if r.win == uiview.TwNone {
		u.resizePane(r.pane, horizontal, along)
		return
	}
	s := u.sideOf(r.win)
	p := &u.plan
	switch dockOf := u.docks.place[r.win]; {
	case dockOf.inRow() && horizontal:
		whole := p.row.Dx()
		if whole <= 0 {
			return
		}
		n := min(max(p.split.Min.X-p.row.Min.X+u.scalePx(along), p.splitLeast), p.splitMost)
		u.sink.Push(u.rowLines[1].command(rowShare(n, whole)))
	case dockOf.inRow():
		whole := p.size.Y
		if whole <= 0 {
			return
		}
		n := min(max(p.row.Dy()-u.scalePx(along), p.rowLeast), p.rowMost)
		u.sink.Push(u.rowLines[0].command(rowShare(n, whole)))
	case horizontal:
		if s.right {
			along = -along
		}
		u.sink.Push(s.setWidth(s.clampWidth(s.storedWidth(u) + along)))
	default:
		i := 0
		if s.right {
			i = 1
		}
		top := p.dock[s.top]
		if top.Empty() {
			return
		}
		n := min(max(top.Dy()+u.scalePx(along), p.colLeast[i]), p.colMost[i])
		u.sink.Push(s.setTopHeight(core.ClampTopHeight(u.pxToDp(n))))
	}
}

func rowShare(n, whole int) int {
	return min(max(int(math.Round(float64(n)*core.MaxBottomRowShare/float64(whole))), 1), core.MaxBottomRowShare)
}

func (u *UI) paneSplit(pane core.ID, horizontal bool) (path []int, kid int, ok bool) {
	tab, has := u.state.ActiveTab()
	if !has {
		return nil, 0, false
	}
	return core.PaneSplit(tab.LayoutOrDefault(), pane, horizontal)
}

func paneNode(n core.LayoutNode, path []int) (core.LayoutNode, bool) {
	for _, i := range path {
		if i >= len(n.Kids) {
			return core.LayoutNode{}, false
		}
		n = n.Kids[i]
	}
	return n, !n.IsLeaf()
}

func (u *UI) resizePane(pane core.ID, horizontal bool, along int) {
	tab, has := u.state.ActiveTab()
	path, _, ok := u.paneSplit(pane, horizontal)
	if !has || !ok {
		return
	}
	n, ok := paneNode(tab.LayoutOrDefault(), path)
	d := u.main.pane.divider(tab.ID, path)
	if !ok || d.availPx <= 0 {
		return
	}
	ratio := n.Ratio
	if d.preview {
		ratio = d.ratio
	}
	ratio = core.ClampSplitRatio(ratio + float64(u.scalePx(along))/float64(d.availPx))
	u.sink.Push(core.ResizeSplit{TabID: tab.ID, Path: path, Ratio: ratio})
}

func (u *UI) resizesDivider(tab core.ID, path []int, horizontal bool) bool {
	r := &u.resize
	if !r.on || r.win != uiview.TwNone || r.tab != tab {
		return false
	}
	at, _, ok := u.paneSplit(r.pane, horizontal)
	if !ok || len(at) != len(path) {
		return false
	}
	for i := range at {
		if at[i] != path[i] {
			return false
		}
	}
	return true
}

const resizeEdge = 2

func (u *UI) paneResizeEdge(gtx layout.Context, line image.Rectangle, horizontal bool) {
	w := gtx.Dp(resizeEdge)
	at := line
	id := "resize-edge:pane-row"
	if horizontal {
		at.Min.X, at.Max.X = line.Min.X-w/2, line.Min.X-w/2+w
		id = "resize-edge:pane-column"
	} else {
		at.Min.Y, at.Max.Y = line.Min.Y-w/2, line.Min.Y-w/2+w
	}
	kit.FillRectAt(gtx, at, theme.Accent)
	t := op.Offset(at.Min).Push(gtx.Ops)
	kit.LabelBox(gtx, id, func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{Size: at.Size()} })
	t.Pop()
}

func (u *UI) layoutBodyResizing(gtx layout.Context) layout.Dimensions {
	dims := u.layoutBody(gtx)
	r := &u.resize
	if !r.on || r.win == uiview.TwNone {
		return dims
	}
	w := gtx.Dp(resizeEdge)
	p := &u.plan
	h, v := u.resizeAxes(*r)
	s := u.sideOf(r.win)
	label := func(id string, at image.Rectangle) {
		kit.FillRectAt(gtx, at, theme.Accent)
		t := op.Offset(at.Min).Push(gtx.Ops)
		kit.LabelBox(gtx, id, func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{Size: at.Size()} })
		t.Pop()
	}
	if u.docks.place[r.win].inRow() {
		if v.can {
			label("resize-edge:row", image.Rect(p.row.Min.X, p.row.Min.Y-w/2, p.row.Max.X, p.row.Min.Y-w/2+w))
		}
		if h.can {
			label("resize-edge:row-split", image.Rect(p.split.Min.X-w/2, p.row.Min.Y, p.split.Min.X-w/2+w, p.row.Max.Y))
		}
		return dims
	}
	col := p.dock[s.top].Union(p.dock[s.bottom])
	if col.Empty() {
		return dims
	}
	x := col.Max.X
	if s.right {
		x = col.Min.X
	}
	label("resize-edge:column", image.Rect(x-w/2, col.Min.Y, x-w/2+w, col.Max.Y))
	if v.can {
		y := p.dock[s.top].Max.Y
		label("resize-edge:split", image.Rect(col.Min.X, y-w/2, col.Max.X, y-w/2+w))
	}
	return dims
}

func (u *UI) resizeLine() (lineHead, []lineEntry) {
	r := &u.resize
	name := "Resize Pane"
	if r.win != uiview.TwNone {
		name = "Resize " + toolWindows[r.win].title
	}
	h, v := u.resizeAxes(*r)
	words := func(a resizeAxis, first key.Name, less, more string) string {
		if a.grows == first {
			return more + ", " + less
		}
		return less + ", " + more
	}
	step := func(u *UI, _ layout.Context, k key.Name) { u.resizeStep(u.resize, k) }
	end := func(u *UI, _ layout.Context, _ key.Name) { u.endResize() }
	return lineHead{words: name, chip: true, id: "status:resize"}, []lineEntry{
		{id: "resize:width", keys: []key.Name{key.NameLeftArrow, key.NameRightArrow}, word: words(h, key.NameLeftArrow, "Narrower", "Wider"), name: "Narrower or Wider", lit: func(*UI) bool { return h.can }, press: step},
		{id: "resize:height", keys: []key.Name{key.NameUpArrow, key.NameDownArrow}, word: words(v, key.NameUpArrow, "Shorter", "Taller"), name: "Shorter or Taller", lit: func(*UI) bool { return v.can }, press: step},
		{id: "resize:return", keys: []key.Name{key.NameReturn}, word: "Done", name: "Done", press: end},
		{id: "resize:esc", keys: []key.Name{key.NameEscape}, word: "Done", name: "Done", press: end},
	}
}
