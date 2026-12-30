package ui

import (
	"image"
	"math"
	"strconv"
	"strings"
	"time"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
	"github.com/ThreeDotsLabs/bento/internal/ui/windowview"
)

const (
	minPaneCols = 10
	minPaneRows = 3
)

type paneDivider struct {
	tag              struct{}
	dragging         bool
	moved            bool
	preview          bool
	ratio            float64
	previewUntil     time.Time
	grab             float32
	firstPx, availPx int
}

func dividerKey(tab core.ID, path []int) string {
	var b strings.Builder
	b.WriteString(string(tab))
	b.WriteByte('/')
	for _, i := range path {
		b.WriteString(strconv.Itoa(i))
	}
	return b.String()
}

func (v *paneView) divider(tab core.ID, path []int) *paneDivider {
	key := dividerKey(tab, path)
	d, ok := v.dividers[key]
	if !ok {
		if v.dividers == nil {
			v.dividers = map[string]*paneDivider{}
		}
		d = &paneDivider{}
		v.dividers[key] = d
	}
	return d
}

func (v *paneView) minPane(u *UI, gtx layout.Context, n core.LayoutNode, dir core.SplitDir) int {
	if n.IsLeaf() {
		inset := 2 * gtx.Dp(theme.Pad)
		if dir == core.SplitV {
			return minPaneRows*u.Term.CellH + inset
		}
		return minPaneCols*u.Term.CellW + inset
	}
	a, b := v.minPane(u, gtx, n.Kids[0], dir), v.minPane(u, gtx, n.Kids[1], dir)
	if n.Dir == dir {
		return a + b + 1
	}
	return max(a, b)
}

func (v *paneView) layoutPanes(u *UI, a *tabArea, h areaHome, gtx layout.Context, tab core.Tab) layout.Dimensions {
	active := tab.Active()
	if v.asked == active.ID {
		v.asked = ""
	}
	size := gtx.Constraints.Max
	v.area = size
	clear(v.rects)
	v.rectsTab = tab.ID
	if len(tab.Panes) == 1 || tab.Zoomed {
		v.layoutLeaf(u, a, h, gtx, tab, active, image.Rectangle{Max: size})
		if cols, rows := u.Term.GridOf(active.ID); a == &u.main && cols > 0 && u.Sizes != nil {
			u.Sizes.TabSized(cols, rows)
		}
		return layout.Dimensions{Size: size}
	}
	u.Term.Measure(&u.WindowView, gtx)
	v.layoutNode(u, a, h, gtx, tab, tab.LayoutOrDefault(), nil, image.Rectangle{Max: size})
	v.prune(u)
	return layout.Dimensions{Size: size}
}

func (v *paneView) layoutNode(u *UI, area *tabArea, h areaHome, gtx layout.Context, tab core.Tab, n core.LayoutNode, path []int, r image.Rectangle) {
	if n.IsLeaf() {
		if pane, ok := tab.Pane(n.Pane); ok {
			v.layoutLeaf(u, area, h, gtx, tab, pane, r)
		}
		return
	}
	horizontal := n.Dir != core.SplitV
	total := r.Dy()
	if horizontal {
		total = r.Dx()
	}
	avail := max(total-1, 0)
	lo, hi := v.minPane(u, gtx, n.Kids[0], n.Dir), avail-v.minPane(u, gtx, n.Kids[1], n.Dir)
	if lo > hi {
		lo, hi = 0, avail
	}
	d := v.divider(tab.ID, path)
	d.update(u, gtx, r, horizontal, lo, hi, tab.ID, path, n.Ratio)
	ratio := n.Ratio
	if d.preview {
		ratio = d.ratio
	}
	first := min(max(int(math.Round(ratio*float64(avail))), lo), hi)
	d.firstPx, d.availPx = first, avail

	a, line, b := r, r, r
	if horizontal {
		a.Max.X = r.Min.X + first
		line.Min.X, line.Max.X = a.Max.X, a.Max.X+1
		b.Min.X = line.Max.X
	} else {
		a.Max.Y = r.Min.Y + first
		line.Min.Y, line.Max.Y = a.Max.Y, a.Max.Y+1
		b.Min.Y = line.Max.Y
	}
	v.layoutNode(u, area, h, gtx, tab, n.Kids[0], append(path[:len(path):len(path)], 0), a)
	v.layoutNode(u, area, h, gtx, tab, n.Kids[1], append(path[:len(path):len(path)], 1), b)
	kit.FillRectAt(gtx, line, theme.Border)
	if area == &u.main && u.resizesDivider(tab.ID, path, horizontal) {
		u.paneResizeEdge(gtx, line, horizontal)
	}
	d.layout(gtx, line, horizontal, "pane-divider:"+dividerKey(tab.ID, path))
}

func (d *paneDivider) update(u *UI, gtx layout.Context, r image.Rectangle, horizontal bool, lo, hi int, tab core.ID, path []int, stored float64) {
	if d.preview && !d.dragging && (math.Abs(stored-d.ratio) < 1e-9 || !gtx.Now.Before(d.previewUntil)) {
		d.preview = false
	}
	along := func(p image.Point) float32 {
		if horizontal {
			return float32(p.X)
		}
		return float32(p.Y)
	}
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &d.tag, Kinds: pointer.Press | pointer.Drag | pointer.Release | pointer.Cancel})
		if !ok {
			break
		}
		e, ok := ev.(pointer.Event)
		if !ok {
			continue
		}
		pos := e.Position.Y
		if horizontal {
			pos = e.Position.X
		}
		switch e.Kind {
		case pointer.Press:
			if u.Modal() != "" {
				continue
			}
			d.dragging, d.moved = true, false
			d.grab = pos - (along(r.Min) + float32(d.firstPx))
		case pointer.Drag:
			if !d.dragging || d.availPx <= 0 {
				continue
			}
			px := int(math.Round(float64(pos - d.grab - along(r.Min))))
			px = min(max(px, lo), hi)
			d.ratio = core.ClampSplitRatio(float64(px) / float64(d.availPx))
			d.preview, d.moved = true, true
		case pointer.Release, pointer.Cancel:
			if d.dragging && d.moved && d.preview {
				u.sink.Push(core.ResizeSplit{TabID: tab, Path: append([]int(nil), path...), Ratio: d.ratio})
				d.previewUntil = gtx.Now.Add(500 * time.Millisecond)
			}
			d.dragging = false
		}
	}
}

func (d *paneDivider) layout(gtx layout.Context, line image.Rectangle, horizontal bool, label string) {
	hit := gtx.Dp(theme.DragHandleHit)
	r := line
	if horizontal {
		r.Min.X, r.Max.X = line.Min.X-hit/2, line.Min.X-hit/2+hit
	} else {
		r.Min.Y, r.Max.Y = line.Min.Y-hit/2, line.Min.Y-hit/2+hit
	}
	defer clip.Rect(r).Push(gtx.Ops).Pop()
	event.Op(gtx.Ops, &d.tag)
	if horizontal {
		pointer.CursorColResize.Add(gtx.Ops)
	} else {
		pointer.CursorRowResize.Add(gtx.Ops)
	}
	kit.Labelled(label, func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{} })(gtx)
}

func (v *paneView) layoutLeaf(u *UI, a *tabArea, h areaHome, gtx layout.Context, tab core.Tab, pane core.Pane, r image.Rectangle) {
	if v.rects == nil {
		v.rects = map[core.ID]image.Rectangle{}
	}
	v.rects[pane.ID] = r
	if a == &u.main && r.Min.Y == 0 && r.Max.X == v.area.X {
		u.cornerPane = pane.ID
	}
	defer op.Offset(r.Min).Push(gtx.Ops).Pop()
	gtx.Constraints = layout.Exact(r.Size())
	ag, hasAgent := u.state.AgentForPane(pane.ID)
	bars, n := u.SlotBars(gtx.Now, pane, ag, hasAgent)
	u.PromptSee(pane.ID, uiview.PromptPane)
	asks := u.WalkAsks(gtx, pane, ag, hasAgent, bars, uiview.PromptPane)
	slotH, footH := 0, 0
	u.turnBarKeysRead(gtx, pane, ag, hasAgent)
	u.Term.State(pane.ID).Slot.PaneH = r.Dy()
	layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			agentsTab := hasAgent && pane.Kind == core.PaneAgent
			if n == 0 && !agentsTab && (len(asks.Items) == 0 || !asks.Folded) {
				return layout.Dimensions{}
			}
			dims := u.LayoutSlot(gtx, pane, ag, bars, n)
			barUp := u.Term.State(pane.ID).Slot.Front == uiview.SlotTurnBar
			u.topBar = u.topBar || barUp && a == &u.main && r.Min.Y == 0
			slotH = dims.Size.Y
			if pane.ID == u.cornerPane {
				u.TermTop += dims.Size.Y
				if barUp {
					u.PingsTop = u.TermTop
				}
			}
			return dims
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			dims := u.layoutTurnBarLine(gtx, pane, ag, hasAgent, r.Size())
			if pane.ID == u.cornerPane {
				u.TermTop += dims.Size.Y
				if dims.Size.Y > 0 {
					u.PingsTop = u.TermTop
				}
			}
			return dims
		}),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return u.Term.Layout(&u.WindowView, gtx, pane, u.shells(pane.ID))
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			dims := u.Term.RerunBar(&u.WindowView, gtx, pane, u.shells(pane.ID))
			footH = dims.Size.Y
			return dims
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			dims := u.Term.PastBentoBar(&u.WindowView, gtx, pane)
			footH += dims.Size.Y
			return dims
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			dims := u.Term.MayBeDoneBar(&u.WindowView, gtx, pane)
			footH += dims.Size.Y
			return dims
		}),
	)
	if t := u.shells(pane.ID); t != nil {
		footH += windowview.ExitBarHeight(gtx, t)
	}
	u.LayoutAsk(gtx, pane, image.Pt(r.Dx(), max(r.Dy()-footH, slotH)), slotH, uiview.PromptPane)
	if at, ok := u.AskDrawnAt(pane.ID, uiview.PromptPane); ok {
		u.askCards = append(u.askCards, at.Add(r.Min).Add(a.paneAt))
	} else if hasAgent && u.state.AsksOnItsScreen(&ag) {
		u.paneWaits = true
	}
	if at, ok := u.AskAtFoot(pane.ID, uiview.PromptPane); ok {
		u.footAsks = append(u.footAsks, at.Add(r.Min).Add(a.paneAt))
	}
	u.SendBackOverTerminal(gtx, pane.ID, r.Size(), slotH)
	if c := u.popup.info; u.InfoShownFor(pane.ID) {
		u.layoutInfo(gtx, c, r.Size(), slotH)
	}
	if c := u.popup.fwd; u.ForwardsShownFor(pane.ID) {
		u.layoutForwards(gtx, c, r.Size(), slotH)
	}
	if len(tab.Panes) > 1 && pane.ID == tab.Active().ID {
		v.marked, v.markedFaint = pane.ID, !u.hasKeyboard(h.area)
		ink := regionInk()
		if v.markedFaint {
			ink = theme.TextFaint
		}
		kit.FillRectAt(gtx, image.Rect(0, 0, r.Dx(), gtx.Dp(2)), ink)
	}
}

func (v *paneView) prune(u *UI) {
	if len(v.dividers) < 32 {
		return
	}
	for key, d := range v.dividers {
		tab, _, _ := strings.Cut(key, "/")
		if _, _, ok := u.state.TabHomeOf(core.ID(tab)); !ok && !d.dragging {
			delete(v.dividers, key)
		}
	}
}

func (u *UI) TabByID(id core.ID) (core.Worktree, core.Tab, bool) {
	for _, sp := range u.state.Spaces {
		for _, wt := range sp.Worktrees {
			for _, t := range wt.Tabs {
				if t.ID == id {
					return wt, t, true
				}
			}
		}
	}
	return core.Worktree{}, core.Tab{}, false
}

func (u *UI) PaneTookFocus(id core.ID) {
	a := u.areaOfPane(id)
	h, ok := a.home(u)
	if !ok {
		return
	}
	tab, ok := h.activeTab()
	if !ok || len(tab.Panes) < 2 {
		return
	}
	if _, in := tab.Pane(id); !in {
		return
	}
	if tab.Active().ID == id {
		a.pane.asked = ""
		return
	}
	if a.pane.asked == id {
		return
	}
	a.pane.asked = id
	u.sink.Push(core.FocusPane{PaneID: id})
}

func (u *UI) PaneMenu(pane core.Pane) []menus.MenuItem {
	tab, ok := u.state.TabOfPane(pane.ID)
	if !ok || !core.Splittable(pane.Kind) {
		return nil
	}
	split := func(dir core.SplitDir, kind core.PaneKind) func() {
		return func() { u.splitPane(pane.ID, dir, kind) }
	}
	zoom := "Zoom Pane"
	if tab.Zoomed {
		zoom = "Unzoom Pane"
	}
	closeHint := u.Hint(keymap.ClosePane)
	if closeHint == "" {
		closeHint = u.Hint(keymap.CloseTab)
	}
	splits := []menus.MenuItem{
		{Id: "pane-split-auto", Label: "Split Pane", Hint: u.Hint(keymap.SplitPane), Of: keymap.SplitPane, Action: func() { u.SplitAlong(pane.ID) }},
		menus.Separator(),
		{Id: "pane-split-right", Label: "Split Right", Hint: u.Hint(keymap.SplitRight), Of: keymap.SplitRight, Action: split(core.SplitH, core.PaneShell)},
		{Id: "pane-split-down", Label: "Split Down", Hint: u.Hint(keymap.SplitDown), Of: keymap.SplitDown, Action: split(core.SplitV, core.PaneShell)},
	}
	if !u.state.InTerminalWindow(pane.ID) {
		splits = append(splits,
			menus.MenuItem{Id: "pane-split-right-agent", Label: "Split Right with Agent", Action: split(core.SplitH, core.PaneAgent)},
			menus.MenuItem{Id: "pane-split-down-agent", Label: "Split Down with Agent", Action: split(core.SplitV, core.PaneAgent)},
		)
	}
	alone := ""
	if len(tab.Panes) < 2 {
		alone = "No other pane"
	}
	return []menus.MenuItem{
		menus.Separator(),
		{Id: "pane-split", Label: "Split", Sub: splits},
		{Id: "pane-zoom", Label: zoom, Hint: u.Hint(keymap.ZoomPane), Of: keymap.ZoomPane, Disabled: len(tab.Panes) < 2, Line: alone, Action: func() {
			u.sink.Push(core.FocusPane{PaneID: pane.ID})
			u.sink.Push(core.ToggleZoom{TabID: tab.ID})
		}},
		{Id: "pane-close", Label: "Close Pane", Hint: closeHint, Of: keymap.ClosePane, Local: true, Action: func() { u.sink.Push(u.ClosePaneCmd(pane.ID)) }},
	}
}

func (u *UI) SplitAlong(id core.ID) {
	tab, ok := u.state.TabOfPane(id)
	if !ok {
		return
	}
	if p, ok := tab.Pane(id); !ok || !core.Splittable(p.Kind) {
		return
	}
	a := &u.areaOfPane(id).pane
	area := core.Rect{W: float64(a.area.X), H: float64(a.area.Y)}
	u.splitPane(id, tab.SplitDirIn(area, id), core.PaneShell)
}

func (u *UI) splitPane(id core.ID, dir core.SplitDir, kind core.PaneKind) {
	u.focusArea = uiview.AreaPane
	if u.areaOfPane(id).window {
		u.focusArea = uiview.AreaTerminal
	}
	u.sink.Push(core.SplitPane{PaneID: id, Dir: dir, Kind: kind})
}

func (u *UI) ClosePaneCmd(id core.ID) core.Command {
	tab, ok := u.state.TabOfPane(id)
	if !ok || len(tab.Panes) > 1 {
		return core.ClosePane{PaneID: id}
	}
	return core.CloseTab{ID: tab.ID}
}

func (u *UI) focusPaneNow(gtx layout.Context, id core.ID) {
	a := u.areaOfPane(id)
	u.focusArea = uiview.AreaPane
	if a.window {
		u.focusArea = uiview.AreaTerminal
	}
	a.pane.asked = id
	u.sink.Push(core.FocusPane{PaneID: id})
	gtx.Execute(key.FocusCmd{Tag: &u.Term.State(id).Tag})
}

func (u *UI) paneNeighbour(tab core.Tab, dir core.Direction) (core.ID, bool) {
	return u.paneNeighbourIn(&u.main, tab, dir)
}

func (u *UI) paneNeighbourIn(a *tabArea, tab core.Tab, dir core.Direction) (core.ID, bool) {
	if len(tab.Panes) < 2 {
		return "", false
	}
	v := &a.pane
	tree := tab.LayoutOrDefault()
	rects := map[core.ID]core.Rect{}
	if !tab.Zoomed && v.rectsTab == tab.ID && len(v.rects) == len(tab.Panes) {
		for id, r := range v.rects {
			rects[id] = core.Rect{X: float64(r.Min.X), Y: float64(r.Min.Y), W: float64(r.Dx()), H: float64(r.Dy())}
		}
	} else {
		rects = tree.Rects(core.Rect{W: float64(max(v.area.X, 1)), H: float64(max(v.area.Y, 1))})
	}
	return core.Neighbour(tree, rects, tab.Active().ID, dir, tab.LastPaneID)
}
