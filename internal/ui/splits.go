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
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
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

func (v *paneView) dragging() bool {
	for _, d := range v.dividers {
		if d.dragging {
			return true
		}
	}
	return false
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
			return minPaneRows*u.term.cellH + inset
		}
		return minPaneCols*u.term.cellW + inset
	}
	a, b := v.minPane(u, gtx, n.Kids[0], dir), v.minPane(u, gtx, n.Kids[1], dir)
	if n.Dir == dir {
		return a + b + 1
	}
	return max(a, b)
}

func (v *paneView) layoutPanes(u *UI, gtx layout.Context, tab core.Tab) layout.Dimensions {
	active := tab.Active()
	if v.asked == active.ID {
		v.asked = ""
	}
	size := gtx.Constraints.Max
	v.area = size
	clear(v.rects)
	v.rectsTab = tab.ID
	if len(tab.Panes) == 1 || tab.Zoomed {
		v.layoutLeaf(u, gtx, tab, active, image.Rectangle{Max: size})
		return layout.Dimensions{Size: size}
	}
	u.term.measure(u, gtx)
	v.layoutNode(u, gtx, tab, tab.LayoutOrDefault(), nil, image.Rectangle{Max: size})
	v.prune(u)
	return layout.Dimensions{Size: size}
}

func (v *paneView) layoutNode(u *UI, gtx layout.Context, tab core.Tab, n core.LayoutNode, path []int, r image.Rectangle) {
	if n.IsLeaf() {
		if pane, ok := tab.Pane(n.Pane); ok {
			v.layoutLeaf(u, gtx, tab, pane, r)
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
	v.layoutNode(u, gtx, tab, n.Kids[0], append(path[:len(path):len(path)], 0), a)
	v.layoutNode(u, gtx, tab, n.Kids[1], append(path[:len(path):len(path)], 1), b)
	fillRectAt(gtx, line, theme.Border)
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
			if u.modal() != "" {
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
			d.ratio = min(max(float64(px)/float64(d.availPx), core.MinSplitRatio), core.MaxSplitRatio)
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
	labelled(label, func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{} })(gtx)
}

func (v *paneView) layoutLeaf(u *UI, gtx layout.Context, tab core.Tab, pane core.Pane, r image.Rectangle) {
	if v.rects == nil {
		v.rects = map[core.ID]image.Rectangle{}
	}
	v.rects[pane.ID] = r
	if r.Min.Y == 0 && r.Max.X == v.area.X {
		u.cornerPane = pane.ID
	}
	defer op.Offset(r.Min).Push(gtx.Ops).Pop()
	gtx.Constraints = layout.Exact(r.Size())
	ag, hasAgent := u.state.AgentForPane(pane.ID)
	bars, n := u.slotBars(gtx.Now, pane, ag, hasAgent)
	u.promptSee(pane.ID, promptPane)
	slotH := 0
	layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if n == 0 {
				return layout.Dimensions{}
			}
			dims := u.layoutSlot(gtx, pane, ag, bars, n)
			slotH = dims.Size.Y
			if pane.ID == u.cornerPane {
				u.termTop += dims.Size.Y
			}
			return dims
		}),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return u.term.layout(u, gtx, pane, u.shells(pane.ID))
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.term.rerunBar(u, gtx, pane, u.shells(pane.ID))
		}),
	)
	u.sendBackOverTerminal(gtx, pane.ID, r.Size(), slotH)
	if c := u.popup.info; u.infoShownFor(pane.ID) {
		u.layoutInfo(gtx, c, r.Size(), slotH)
	}
	if len(tab.Panes) > 1 && pane.ID == tab.Active().ID {
		v.marked, v.markedFaint = pane.ID, u.focusArea != areaPane
		ink := theme.Accent
		if v.markedFaint {
			ink = theme.TextFaint
		}
		fillRectAt(gtx, image.Rect(0, 0, r.Dx(), gtx.Dp(2)), ink)
	}
}

func (v *paneView) prune(u *UI) {
	if len(v.dividers) < 32 {
		return
	}
	for key, d := range v.dividers {
		tab, _, _ := strings.Cut(key, "/")
		if _, _, ok := u.tabByID(core.ID(tab)); !ok && !d.dragging {
			delete(v.dividers, key)
		}
	}
}

func (u *UI) tabByID(id core.ID) (core.Worktree, core.Tab, bool) {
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

func (u *UI) paneTookFocus(id core.ID) {
	tab, ok := u.state.ActiveTab()
	if !ok || len(tab.Panes) < 2 {
		return
	}
	if _, in := tab.Pane(id); !in {
		return
	}
	if tab.Active().ID == id {
		u.pane.asked = ""
		return
	}
	if u.pane.asked == id {
		return
	}
	u.pane.asked = id
	u.sink.Push(core.FocusPane{PaneID: id})
}

func (u *UI) paneMenu(pane core.Pane) []menuItem {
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
	closeHint := u.hint(keymap.ClosePane)
	if closeHint == "" {
		closeHint = u.hint(keymap.CloseTab)
	}
	return []menuItem{
		separator(),
		{id: "pane-split", label: "Split", sub: []menuItem{
			{id: "pane-split-right", label: "Split Right", hint: u.hint(keymap.SplitRight), action: split(core.SplitH, core.PaneShell)},
			{id: "pane-split-down", label: "Split Down", hint: u.hint(keymap.SplitDown), action: split(core.SplitV, core.PaneShell)},
			{id: "pane-split-right-agent", label: "Split Right with Agent", action: split(core.SplitH, core.PaneAgent)},
			{id: "pane-split-down-agent", label: "Split Down with Agent", action: split(core.SplitV, core.PaneAgent)},
		}},
		{id: "pane-zoom", label: zoom, hint: u.hint(keymap.ZoomPane), disabled: len(tab.Panes) < 2, action: func() {
			u.sink.Push(core.FocusPane{PaneID: pane.ID})
			u.sink.Push(core.ToggleZoom{TabID: tab.ID})
		}},
		{id: "pane-close", label: "Close Pane", hint: closeHint, action: func() { u.sink.Push(u.closePaneCmd(pane.ID)) }},
	}
}

func (u *UI) splitPane(id core.ID, dir core.SplitDir, kind core.PaneKind) {
	u.focusArea = areaPane
	u.sink.Push(core.SplitPane{PaneID: id, Dir: dir, Kind: kind})
}

func (u *UI) closePaneCmd(id core.ID) core.Command {
	tab, ok := u.state.TabOfPane(id)
	if !ok {
		tab, _ = u.state.ActiveTab()
	}
	if len(tab.Panes) > 1 {
		return core.ClosePane{PaneID: id}
	}
	return core.CloseTab{ID: tab.ID}
}

func (u *UI) focusPaneNow(gtx layout.Context, id core.ID) {
	u.focusArea = areaPane
	u.pane.asked = id
	u.sink.Push(core.FocusPane{PaneID: id})
	gtx.Execute(key.FocusCmd{Tag: &u.term.state(id).tag})
}

func (u *UI) paneNeighbour(tab core.Tab, dir core.Direction) (core.ID, bool) {
	if len(tab.Panes) < 2 {
		return "", false
	}
	v := &u.pane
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
