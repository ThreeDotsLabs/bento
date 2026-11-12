package ui

import (
	"fmt"
	"image"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

const (
	ovBoardTop    unit.Dp = 14
	ovBoardSide   unit.Dp = 20
	ovGridGap     unit.Dp = 14
	ovTileHead    unit.Dp = 47
	ovTileR       unit.Dp = 9
	ovTermRow     unit.Dp = 11
	ovTermPadX    unit.Dp = 9
	ovTermPadTop  unit.Dp = 5
	ovTermPadBot  unit.Dp = 7
	ovMinCols             = 60
	ovTileMinW    unit.Dp = 260
	ovMinRows             = 10
	ovZoomStep            = 10
	ovDoubleClick         = 400 * time.Millisecond
	ovSilent              = 5 * time.Minute
)

const OverviewTermRow = float32(ovTermRow)

type ovBoard struct {
	shown                      []ovShown
	cells                      int
	wantWorktree, wantIn       core.ID
	hidden                     []core.ID
	barAt                      time.Time
	barScroll                  int
	resting                    int
	panelHover, panelFrom      core.ID
	flash                      core.ID
	flashFrom                  time.Time
	w                          map[core.ID]*ovTileW
	places                     map[core.ID]ovPlace
	placesAt                   uint64
	placesOf                   *core.State
	zoom                       float32
	pct                        int
	rowPx                      float32
	size                       image.Point
	chromeH, termPadX          int
	minW, minH                 int
	gridR, room                image.Rectangle
	gap                        int
	gridCols                   int
	perRow                     []int
	shape                      string
	capped                     bool
	cappedR                    image.Rectangle
	rowHs, colWs               []int
	gutters                    []ovGutter
	gut                        ovGutterDrag
	gutW                       map[ovGutterKey]*ovGutterW
	scroll                     image.Point
	tag                        int
	area                       image.Point
	reserve                    int
	found                      int
	shells, shellsRunning      int
	shellsFailed               int
	reveal                     bool
	stackSel                   bool
	stackOf                    core.ID
	drag                       ovTileDrag
	pinchRest                  float64
	moves                      map[core.ID]*ovTileMove
	stepAt                     time.Time
	built                      int
	cellsWere                  int
	drawnAt                    uint64
	away                       bool
	sizeWords, sizeIn, sizeOut string
	restedAt                   map[core.ID]time.Time
	widths                     map[ovWidthKey]int
	fits                       map[ovFitKey]string
	widthsAt                   float32
	hiddenBtn                  widget.Clickable
	hiddenMenu                 menu
	hiddenText                 string
	hiddenN                    int
}

type ovGutterKey struct {
	kind string
	i    int
}

func (k ovGutterKey) edge() bool { return k.kind == "right" || k.kind == "bottom" }

func (k ovGutterKey) down() bool { return k.kind == "rows" || k.kind == "bottom" }

type ovGutter struct {
	key  ovGutterKey
	rect image.Rectangle
}

type ovGutterW struct {
	hover   bool
	pressAt time.Time
	label   string
}

type ovGutterDrag struct {
	key         ovGutterKey
	shape       string
	from        float32
	sizes, now  []int
	least, most int
	was         core.OverviewGrid
	on, let     bool
	letAt       int
}

func (b *ovBoard) gutterW(k ovGutterKey) *ovGutterW {
	if b.gutW == nil {
		b.gutW = map[ovGutterKey]*ovGutterW{}
	}
	w, ok := b.gutW[k]
	if !ok {
		w = &ovGutterW{label: "overview-gutter:" + k.kind + ":" + strconv.Itoa(k.i)}
		b.gutW[k] = w
	}
	return w
}

type ovPlace struct {
	space *core.Space
	wt    *core.Worktree
	tab   *core.Tab
	pane  *core.Pane
	agent *core.Agent
}

func (b *ovBoard) placeOf(u *UI, id core.ID) (ovPlace, bool) {
	if b.places == nil || b.placesAt != u.frameN || b.placesOf != u.state {
		if b.places == nil {
			b.places = map[core.ID]ovPlace{}
		}
		clear(b.places)
		st := u.state
		for i := range st.Spaces {
			sp := &st.Spaces[i]
			for j := range sp.Worktrees {
				wt := &sp.Worktrees[j]
				for k := range wt.Tabs {
					tab := &wt.Tabs[k]
					for l := range tab.Panes {
						b.places[tab.Panes[l].ID] = ovPlace{space: sp, wt: wt, tab: tab, pane: &tab.Panes[l]}
					}
				}
			}
		}
		for i := range st.Agents {
			if p, ok := b.places[st.Agents[i].PaneID]; ok && p.agent == nil {
				p.agent = &st.Agents[i]
				b.places[st.Agents[i].PaneID] = p
			}
		}
		b.placesAt, b.placesOf = u.frameN, u.state
	}
	p, ok := b.places[id]
	return p, ok
}

type ovWidthKey struct {
	bold bool
	size unit.Sp
	text string
	face font.Font
}

type ovFitKey struct {
	name, word     string
	face           font.Font
	size, wordSize unit.Sp
	room           int
}

func (b *ovBoard) width(u *UI, gtx layout.Context, bold bool, size unit.Sp, text string) int {
	b.measuring(gtx)
	k := ovWidthKey{bold: bold, size: size, text: text}
	w, ok := b.widths[k]
	if !ok {
		if len(b.widths) > 2000 {
			clear(b.widths)
		}
		f := theme.FontUIMedium
		if bold {
			f = theme.FontUIBold
		}
		if k.face != (font.Font{}) {
			f = k.face
		}
		w = u.textWidth(gtx, f, size, text)
		b.widths[k] = w
	}
	return w
}

func (b *ovBoard) widthIn(u *UI, gtx layout.Context, f font.Font, size unit.Sp, text string) int {
	if text == "" {
		return 0
	}
	b.measuring(gtx)
	k := ovWidthKey{size: size, text: text, face: f}
	w, ok := b.widths[k]
	if !ok {
		if len(b.widths) > 2000 {
			clear(b.widths)
		}
		w = u.textWidth(gtx, f, size, text)
		b.widths[k] = w
	}
	return w
}

func (b *ovBoard) measuring(gtx layout.Context) {
	if b.widths == nil || b.widthsAt != gtx.Metric.PxPerSp {
		b.widths, b.fits, b.widthsAt = map[ovWidthKey]int{}, map[ovFitKey]string{}, gtx.Metric.PxPerSp
	}
}

func (b *ovBoard) fitWord(u *UI, gtx layout.Context, name string, face font.Font, nameSize, wordSize unit.Sp, word string, room int) string {
	if word == "" {
		return ""
	}
	b.measuring(gtx)
	k := ovFitKey{name, word, face, nameSize, wordSize, room}
	if w, ok := b.fits[k]; ok {
		return w
	}
	if len(b.fits) > 2000 {
		clear(b.fits)
	}
	width := func(text string) int {
		if face != (font.Font{}) {
			return b.widthIn(u, gtx, face, nameSize, text)
		}
		return b.width(u, gtx, true, nameSize, text)
	}
	nameW := width(name)
	keep := nameW
	if r := []rune(name); len(r) > 10 {
		keep = width(string(r[:10]) + "…")
	}
	gap := gtx.Dp(6)
	short, _, _ := strings.Cut(word, " · ")
	fit := ""
	for _, w := range []string{word, short} {
		ww := b.width(u, gtx, false, wordSize, w) + gap
		if nameW+ww <= room || keep+ww <= room && w != word {
			fit = w
			break
		}
	}
	b.fits[k] = fit
	return fit
}

type ovTileMove struct {
	x, y, w, h ovSpring
	moving     bool
	seen       int
}

func (b *ovBoard) move(u *UI, s *ovShown, shift bool, dt time.Duration, now time.Time) {
	if b.moves == nil {
		b.moves = map[core.ID]*ovTileMove{}
	}
	m, ok := b.moves[s.it.PaneID]
	still := u.reduceMotion || stillFrames || b.away
	arrives := !ok || m.seen != b.built-1 && m.seen != b.built
	if !ok {
		m = &ovTileMove{}
		b.moves[s.it.PaneID] = m
	}
	m.seen = b.built
	r := s.rect
	at := func(r image.Rectangle) {
		m.x, m.y = ovSpring{x: float64(r.Min.X)}, ovSpring{x: float64(r.Min.Y)}
		m.w, m.h = ovSpring{x: float64(r.Dx())}, ovSpring{x: float64(r.Dy())}
	}
	switch {
	case arrives || still || !shift && !m.moving:
		at(r)
		m.moving = false
		return
	}
	x := m.x.step(float64(r.Min.X), dt, ovStepFor)
	y := m.y.step(float64(r.Min.Y), dt, ovStepFor)
	w := m.w.step(float64(r.Dx()), dt, ovStepFor)
	h := m.h.step(float64(r.Dy()), dt, ovStepFor)
	m.moving = x || y || w || h
	if m.moving {
		u.wakeAt(now)
	}
	s.rect.Min = image.Pt(int(math.Round(m.x.x)), int(math.Round(m.y.x)))
	s.rect.Max = s.rect.Min.Add(image.Pt(int(math.Round(m.w.x)), int(math.Round(m.h.x))))
}

type ovTileW struct {
	headU                          *UI
	headB                          *ovBoard
	headS                          *ovShown
	afterW                         layout.Widget
	click                          widget.Clickable
	menu                           menu
	undo                           widget.Clickable
	row                            rowState
	where, whereSp, whereWt        string
	space, spaceFor                string
	shellArgv                      string
	shellRan                       []string
	tileLabel, nowLabel, undoLabel string
	word                           ovWordLabel
}

type ovWordLabel struct{ prefix, label, of string }

func (l *ovWordLabel) labelOf(word string) string {
	if l.label == "" || l.of != word {
		l.of, l.label = word, l.prefix+word
	}
	return l.label
}

func (w *ovTileW) labelsOf(id core.ID) *ovTileW {
	if w.tileLabel == "" {
		w.tileLabel, w.nowLabel = "overview-tile:"+string(id), "overview-now:"+string(id)
		w.undoLabel = "overview-rested-undo:" + string(id)
		w.word.prefix = "overview-word:" + string(id) + ":"
	}
	return w
}

func (w *ovTileW) spaceOf(name string) string {
	if w.spaceFor != name || w.space == "" {
		w.spaceFor, w.space = name, name+" ›"
	}
	return w.space
}

type ovTileDrag struct {
	id              core.ID
	from            f32.Point
	at              f32.Point
	moving, dropped bool
}

func (d *ovTileDrag) cancel() bool {
	if d.id == "" {
		return false
	}
	*d = ovTileDrag{}
	return true
}

func (b *ovBoard) tileW(id core.ID) *ovTileW {
	if b.w == nil {
		b.w = map[core.ID]*ovTileW{}
	}
	w, ok := b.w[id]
	if !ok {
		w = &ovTileW{}
		b.w[id] = w
	}
	return w
}

func (b *ovBoard) tiles() int {
	n := 0
	for i := range b.shown {
		if !b.shown[i].gap {
			n++
		}
	}
	return n
}

func (b *ovBoard) find(id core.ID) (int, bool) {
	for i := range b.shown {
		if b.shown[i].it.PaneID == id && !b.shown[i].gap {
			return i, true
		}
	}
	return 0, false
}

func (b *ovBoard) input(u *UI, gtx layout.Context) {
	f := u.overviewFilter()
	u.treeFilterInput(gtx, f, treeFilterNav{
		step: func(d int) { b.step(u, d) },
		open: func() { b.openSelected(u, &u.overview) },
	})
	if f.active() {
		u.overview.arrival.touch(gtx.Now)
	}
	b.pinchInput(u, gtx)
	b.gutterInput(u, gtx)
	b.drag.dropped = false
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &b.tag, Kinds: pointer.Scroll | pointer.Press | pointer.Drag | pointer.Release | pointer.Cancel,
			ScrollX: pointer.ScrollRange{Min: -100000, Max: 100000}, ScrollY: pointer.ScrollRange{Min: -100000, Max: 100000}})
		if !ok {
			break
		}
		e, ok := ev.(pointer.Event)
		if !ok {
			continue
		}
		u.overview.arrival.touch(gtx.Now)
		view := e.Position.Round()
		at := e.Position.Add(f32.Pt(float32(b.scroll.X), float32(b.scroll.Y)))
		switch e.Kind {
		case pointer.Scroll:
			b.scroll = b.scroll.Add(image.Pt(int(e.Scroll.X), int(e.Scroll.Y)))
			b.clampScroll()
		case pointer.Press:
			u.focusArea = areaOverview
			b.drag = ovTileDrag{}
			if e.Buttons != pointer.ButtonPrimary || !view.In(b.gridR) {
				break
			}
			if i, ok := b.tileAt(at.Round()); ok {
				b.drag = ovTileDrag{id: b.shown[i].it.PaneID, from: at, at: at}
			}
		case pointer.Drag:
			if b.drag.id == "" {
				break
			}
			b.drag.at = at
			if d := at.Sub(b.drag.from); !b.drag.moving && max(absInt(int(d.X)), absInt(int(d.Y))) > gtx.Dp(5) {
				b.drag.moving = true
			}
			u.wakeAt(gtx.Now)
		case pointer.Release:
			if b.drag.moving {
				b.drop(u, &u.overview)
				b.drag.dropped = true
			}
			b.drag.id, b.drag.moving = "", false
		case pointer.Cancel:
			b.drag = ovTileDrag{}
		}
	}
}

func (b *ovBoard) gutterInput(u *UI, gtx layout.Context) {
	for i := range b.gutters {
		k := b.gutters[i].key
		w := b.gutterW(k)
		for {
			ev, ok := gtx.Event(pointer.Filter{Target: w, Kinds: pointer.Enter | pointer.Leave | pointer.Press | pointer.Drag | pointer.Release | pointer.Cancel})
			if !ok {
				break
			}
			e, ok := ev.(pointer.Event)
			if !ok {
				continue
			}
			along := e.Position.Y
			if !k.down() {
				along = e.Position.X
			}
			switch e.Kind {
			case pointer.Enter:
				w.hover = true
			case pointer.Leave:
				w.hover = false
			case pointer.Press:
				u.overview.arrival.touch(gtx.Now)
				if e.Buttons != pointer.ButtonPrimary {
					break
				}
				if gtx.Now.Sub(w.pressAt) < ovDoubleClick {
					w.pressAt = time.Time{}
					b.gut = ovGutterDrag{}
					b.evenGutter(u, k)
					break
				}
				w.pressAt = gtx.Now
				b.pressGutter(u, gtx, k, along)
			case pointer.Drag:
				u.overview.arrival.touch(gtx.Now)
				if !b.gut.on || b.gut.let || b.gut.key != k {
					break
				}
				g := &b.gut
				d := int(math.Round(float64(along - g.from)))
				if k.edge() {
					g.now = append(g.now[:0], min(max(g.sizes[0]+d, g.least), g.most))
					u.wakeAt(gtx.Now)
					break
				}
				pair := g.sizes[k.i] + g.sizes[k.i+1]
				a := min(max(g.sizes[k.i]+d, g.least), pair-g.least)
				g.now = append(g.now[:0], g.sizes...)
				g.now[k.i], g.now[k.i+1] = a, pair-a
				u.wakeAt(gtx.Now)
			case pointer.Release:
				if b.gut.on && !b.gut.let && b.gut.key == k {
					b.letGutter(u)
				}
			case pointer.Cancel:
				if !b.gut.let {
					b.gut = ovGutterDrag{}
				}
			}
		}
	}
}

func (b *ovBoard) gutterList(k ovGutterKey) []int {
	switch k.kind {
	case "rows":
		return b.rowHs
	case "right":
		return []int{b.cappedR.Dx()}
	case "bottom":
		return []int{b.cappedR.Dy()}
	}
	return b.colWs
}

func (b *ovBoard) pressGutter(u *UI, gtx layout.Context, k ovGutterKey, along float32) {
	list := b.gutterList(k)
	if !k.edge() && k.i+1 >= len(list) {
		return
	}
	was, ok := u.state.Overview.GridOf(b.shape)
	if !ok {
		was = core.OverviewGrid{Shape: b.shape}
	}
	least := b.minW
	if k.down() {
		least = b.minH
	}
	most := 0
	if k.edge() {
		least, most = b.edgeBounds(k)
	}
	b.gut = ovGutterDrag{key: k, shape: b.shape, from: along, sizes: slices.Clone(list), now: slices.Clone(list), least: least, most: most, was: was, on: true}
}

func (b *ovBoard) edgeBounds(k ovGutterKey) (least, most int) {
	if k.kind == "bottom" {
		n := len(b.perRow)
		return n*b.minH + (n-1)*b.gap, b.room.Dy()
	}
	return b.gridCols*b.minW + (b.gridCols-1)*b.gap, b.room.Dx()
}

func permille(part, whole int) int {
	return min(max(int(math.Round(float64(part)*1000/float64(max(whole, 1)))), 1), 1000)
}

func (b *ovBoard) letGutter(u *UI) {
	g := &b.gut
	if slices.Equal(g.now, g.sizes) {
		b.gut = ovGutterDrag{}
		return
	}
	grid := g.was
	grid.Rows, grid.Cols = slices.Clone(grid.Rows), slices.Clone(grid.Cols)
	w := weights(g.now)
	name := "Resize the Columns"
	switch g.key.kind {
	case "rows":
		grid.Rows, name = w, "Resize the Rows"
	case "right":
		grid.Width, name = permille(g.now[0], b.room.Dx()), "Resize the Tiles"
	case "bottom":
		grid.Height, name = permille(g.now[0], b.room.Dy()), "Resize the Tiles"
	default:
		grid.Cols = w
	}
	u.overview.undo.push(u, name, core.SetOverviewGrid{Grid: g.was})
	u.sink.Push(core.SetOverviewGrid{Grid: grid})
	g.let, g.letAt = true, b.built
}

func (b *ovBoard) evenGutter(u *UI, k ovGutterKey) {
	was, ok := u.state.Overview.GridOf(b.shape)
	switch {
	case !ok,
		k.kind == "right" && was.Width == 0,
		k.kind == "bottom" && was.Height == 0,
		!k.edge() && len(b.splitOf(was, k)) == 0:
		return
	}
	grid := was
	name := "Even the Columns"
	switch k.kind {
	case "rows":
		grid.Rows, name = nil, "Even the Rows"
	case "right":
		grid.Width, name = 0, "Size the Tiles Again"
	case "bottom":
		grid.Height, name = 0, "Size the Tiles Again"
	default:
		grid.Cols = nil
	}
	u.overview.undo.push(u, name, core.SetOverviewGrid{Grid: was})
	u.sink.Push(core.SetOverviewGrid{Grid: grid})
	u.state.Overview.Grids = slices.DeleteFunc(slices.Clone(u.state.Overview.Grids), func(g core.OverviewGrid) bool { return g.Shape == was.Shape })
	if grid.Rows != nil || grid.Cols != nil || grid.Width != 0 || grid.Height != 0 {
		u.state.Overview.Grids = append(u.state.Overview.Grids, grid)
	}
}

func (b *ovBoard) splitOf(g core.OverviewGrid, k ovGutterKey) []int {
	if k.kind == "rows" {
		return g.Rows
	}
	return g.Cols
}

func weights(sizes []int) []int {
	sum := 0
	for _, s := range sizes {
		sum += s
	}
	out := make([]int, len(sizes))
	for i, s := range sizes {
		out[i] = max(int(math.Round(float64(s)*1000/float64(max(sum, 1)))), 1)
	}
	return out
}

func (b *ovBoard) tileAt(p image.Point) (int, bool) {
	for i := range b.cells {
		if s := &b.shown[i]; !s.gap && p.In(s.rect) {
			return i, true
		}
	}
	return 0, false
}

func (b *ovBoard) build(u *UI, gtx layout.Context, v *overviewView, size image.Point) {
	f := u.overviewFilter()
	filtering := f.active()
	if filtering {
		v.match.sync(f.query())
	}
	b.shown, b.hidden = b.shown[:0], b.hidden[:0]
	b.found, b.shells, b.shellsRunning, b.shellsFailed = 0, 0, 0, 0
	b.built++
	b.away = b.drawnAt+1 != u.frameN
	b.drawnAt = u.frameN
	if b.away {
		b.gut = ovGutterDrag{}
	}
	if b.built%600 == 0 {
		b.prune(u)
	}
	if b.away && len(b.restedAt) > 0 {
		clear(b.restedAt)
	}
	o := &u.state.Overview
	shell := func(s *ovShown) bool {
		if s.agent != nil || s.pane == nil || s.pane.Kind != core.PaneShell {
			return false
		}
		b.shells++
		if !s.pane.Running.None() {
			b.shellsRunning++
		}
		if s.pane.Ended.Mark() {
			b.shellsFailed++
		}
		return !o.Shells
	}
	match := func(s *ovShown) bool {
		if !filtering {
			return false
		}
		marks, ok := v.match.match(s.space.Name, s.wt.DisplayName(), s.title)
		s.marks = marks
		if ok {
			b.found++
		} else {
			s.marks = agentMarks{title: []int{-1}}
		}
		return ok
	}
	cell := func(id core.ID) {
		s := ovShown{it: ovItem{PaneID: id}}
		if !u.ovResolve(&s) {
			s.gap = true
			b.shown = append(b.shown, s)
			return
		}
		if o.Space != "" && s.space.ID != o.Space || shell(&s) {
			return
		}
		if slices.Contains(o.Hidden, id) {
			b.hidden = append(b.hidden, id)
			return
		}
		s.rested = !u.state.BoardLive(s.pane)
		switch {
		case s.rested:
			b.notedRested(id, gtx.Now)
		case b.restedAt != nil:
			delete(b.restedAt, id)
		}
		b.noteShell(&s)
		match(&s)
		b.shown = append(b.shown, s)
	}
	for i := range u.state.Spaces {
		sp := &u.state.Spaces[i]
		if col := o.ColumnOf(sp.ID); col != nil && (o.Space == "" || sp.ID == o.Space) {
			for _, id := range col.Tiles {
				if !slices.Contains(o.Joined, id) {
					cell(id)
				}
			}
		}
	}
	for _, id := range o.Joined {
		cell(id)
	}
	b.cells = len(b.shown)
	b.resting = 0
	for i := range u.state.Spaces {
		sp := &u.state.Spaces[i]
		if col := o.ColumnOf(sp.ID); col != nil && (o.Space == "" || sp.ID == o.Space) {
			for _, id := range col.Panes {
				if p, ok := b.placeOf(u, id); ok && p.agent != nil && !slices.Contains(col.Tiles, id) {
					b.resting++
				}
			}
		}
	}
	b.area = image.Pt(size.X, size.Y-v.barPx-u.ovHintPx(gtx))
	b.reserve = 0
	if !u.overviewInside() && len(v.deckNow) > 0 {
		b.reserve = gtx.Dp(ovStackH + ovStackFoot + 14)
	}
	b.pickWorktree(u, v)
	b.settleSelection(u, filtering)
	b.place(u, gtx)
	if b.reveal {
		b.reveal = false
		if b.revealSelected(u.state.Overview.Selected) {
			b.place(u, gtx)
		}
	}
	b.cellsWere = b.cells
}

func (b *ovBoard) prune(u *UI) {
	for id, m := range b.moves {
		if m.seen < b.built-1 {
			delete(b.moves, id)
		}
	}
	for id, w := range b.w {
		if _, _, _, ok := u.state.Pane(id); ok || w.menu.area.Active() {
			continue
		}
		delete(b.w, id)
	}
}

func (b *ovBoard) cancelGutter() bool {
	if !b.gut.on || b.gut.let {
		return false
	}
	b.gut = ovGutterDrag{}
	return true
}

func (s *ovShown) unmatched() bool { return len(s.marks.title) == 1 && s.marks.title[0] == -1 }

func (b *ovBoard) noteShell(s *ovShown) {
	if s.agent != nil || s.pane.Running.None() {
		return
	}
	argv := s.pane.Running.Argv
	if w := b.tileW(s.it.PaneID); len(argv) > 0 && (len(w.shellRan) != len(argv) || &w.shellRan[0] != &argv[0]) {
		w.shellArgv, w.shellRan = strings.Join(argv, " "), argv
	}
}

func gridCols(n, w, h, gap, minW, minH int, read func(tw, th int) int) int {
	if n <= 1 {
		return 1
	}
	most := min(max((w+gap)/max(minW+gap, 1), 1), n)
	best, score := most, -1
	wide, wideScore := 0, -1
	for c := 1; c <= most; c++ {
		rows := (n + c - 1) / c
		tw := (w - (c-1)*gap) / c
		th := (h - (rows-1)*gap) / rows
		if th < minH {
			continue
		}
		r := read(tw, th)
		if r > score {
			best, score = c, r
		}
		if tw*3 >= th*4 && r > wideScore {
			wide, wideScore = c, r
		}
	}
	if wide > 0 {
		return wide
	}
	return best
}

const (
	ovReadCols = 120
	ovReadRows = 40
)

func gridShape(n, cols int, out []int) []int {
	out = out[:0]
	for left := n; left > 0; left -= cols {
		out = append(out, min(cols, left))
	}
	return out
}

func shapeName(perRow []int) string {
	var sb strings.Builder
	for i, n := range perRow {
		if i > 0 {
			sb.WriteByte('+')
		}
		sb.WriteString(strconv.Itoa(n))
	}
	return sb.String()
}

func share(total, n, gap int, out []int) []int {
	out = out[:0]
	if n <= 0 {
		return out
	}
	each := (total - (n-1)*gap) / n
	for i := range n {
		if i == n-1 {
			each = total - (n-1)*gap - each*(n-1)
		}
		out = append(out, each)
	}
	return out
}

func (b *ovBoard) place(u *UI, gtx layout.Context) {
	o := &u.state.Overview
	b.zoom, b.pct = 1, sizePct(o)
	if !o.Fit {
		b.zoom = float32(b.pct) / 100
	}
	tp := &u.term
	tp.measure(u, gtx)
	b.rowPx = float32(gtx.Dp(ovTermRow)) * b.zoom
	b.chromeH = gtx.Dp(ovTileHead) + gtx.Dp(ovTermPadTop) + gtx.Dp(ovTermPadBot)
	cellW := float32(tp.cellW) * b.rowPx / float32(max(tp.cellH, 1))
	b.termPadX = gtx.Dp(ovTermPadX)
	minW := max(int(math.Ceil(float64(ovMinCols*cellW)))+2*b.termPadX, gtx.Dp(ovTileMinW))
	minH := b.chromeH + int(math.Ceil(float64(ovMinRows*b.rowPx)))
	side, gap := gtx.Dp(ovBoardSide), gtx.Dp(ovGridGap)
	bottom := b.area.Y - b.reserve
	top := gtx.Dp(ovBoardTop)
	room := image.Rect(side, top, b.area.X-side, bottom-top)
	b.gridR = image.Rect(0, 0, b.area.X, bottom)
	b.room, b.gap = room, gap
	padX2 := 2 * b.termPadX
	b.minW, b.minH = minW, minH
	cell, across, down := b.sizeCell(room, gap, cellW)
	b.capped = !o.Fit && b.cells <= across*down
	if b.capped {
		b.gridCols = max(min(b.cells, across), 1)
	} else {
		b.gridCols = gridCols(b.cells, room.Dx(), room.Dy(), gap, minW, minH, func(tw, th int) int {
			cols := min(int(float32(tw-padX2)/cellW), ovReadCols)
			rows := min(int(float32(th-b.chromeH)/b.rowPx), ovReadRows)
			return cols * rows
		})
	}
	b.perRow = gridShape(b.cells, b.gridCols, b.perRow)
	if name := shapeName(b.perRow); name != b.shape {
		b.shape = name
	}
	dt := gtx.Now.Sub(b.stepAt)
	b.stepAt = gtx.Now
	if dt > ovFrameCap || dt < 0 {
		dt = ovFrameCap
	}
	rows := len(b.perRow)
	split := room
	if b.capped {
		split = b.cappedArea(u, room, cell)
	}
	b.cappedR = split
	b.splitGrid(u, split, gap, minW, minH)
	shift := !b.away && b.cells != b.cellsWere
	b.gutters = b.gutters[:0]
	y, at := room.Min.Y, 0
	for r, k := range b.perRow {
		ws := b.colWs
		x := room.Min.X
		for c := range k {
			s := &b.shown[at]
			s.row = r
			s.rect = image.Rect(x, y, x+ws[c], y+b.rowHs[r])
			if !s.gap {
				b.move(u, s, shift, dt, gtx.Now)
			}
			if c < k-1 && r == 0 {
				bottom := b.columnBottom(room.Min.Y, gap, c+1)
				b.gutters = append(b.gutters, ovGutter{key: ovGutterKey{"cols", c}, rect: image.Rect(x+ws[c], y, x+ws[c]+gap, bottom)})
			}
			x += ws[c] + gap
			at++
		}
		y += b.rowHs[r] + gap
		if r < rows-1 {
			b.gutters = append(b.gutters, ovGutter{key: ovGutterKey{"rows", r}, rect: image.Rect(split.Min.X, y-gap, split.Max.X, y)})
		}
	}
	if b.capped && b.cells > 0 {
		b.gutters = append(b.gutters,
			ovGutter{key: ovGutterKey{"right", 0}, rect: image.Rect(split.Max.X, split.Min.Y, min(split.Max.X+gap, b.gridR.Max.X), split.Max.Y)},
			ovGutter{key: ovGutterKey{"bottom", 0}, rect: image.Rect(split.Min.X, split.Max.Y, split.Max.X, min(split.Max.Y+gap, b.gridR.Max.Y))})
	}
	for k, w := range b.gutW {
		if w.hover && !slices.ContainsFunc(b.gutters, func(g ovGutter) bool { return g.key == k }) {
			w.hover = false
		}
	}
	content := max(y-gap+b.gridR.Max.Y-room.Max.Y, 0)
	b.size = image.Pt(b.area.X, max(content, b.gridR.Dy()))
	b.clampScroll()
}

func (b *ovBoard) cappedArea(u *UI, room image.Rectangle, cell image.Point) image.Rectangle {
	rows := len(b.perRow)
	w := b.gridCols*(cell.X+b.gap) - b.gap
	h := rows*(cell.Y+b.gap) - b.gap
	if g, ok := u.state.Overview.GridOf(b.shape); ok {
		if g.Width > 0 {
			w = g.Width * room.Dx() / 1000
		}
		if g.Height > 0 {
			h = g.Height * room.Dy() / 1000
		}
	}
	if d := &b.gut; d.on && d.shape == b.shape && d.key.edge() && len(d.now) == 1 {
		if d.key.kind == "right" {
			w = d.now[0]
		} else {
			h = d.now[0]
		}
	}
	least, most := b.edgeBounds(ovGutterKey{kind: "right"})
	w = min(max(w, least), most)
	least, most = b.edgeBounds(ovGutterKey{kind: "bottom"})
	h = min(max(h, least), most)
	return image.Rectangle{Min: room.Min, Max: room.Min.Add(image.Pt(w, h))}
}

func (b *ovBoard) sizeCell(room image.Rectangle, gap int, cellW float32) (cell image.Point, across, down int) {
	w := b.pct*(room.Dx()+gap)/200 - gap
	h := b.pct*(room.Dy()+gap)/200 - gap
	readW := int(math.Ceil(float64(ovReadCols*cellW))) + 2*b.termPadX
	readH := b.chromeH + int(math.Ceil(float64(ovReadRows*b.rowPx)))
	if w > readW && h > readH {
		w, h = readW, readH
	}
	w, h = max(w, b.minW), max(h, b.minH)
	if 2*b.minW+gap > room.Dx() {
		w = room.Dx()
	}
	return image.Pt(w, h), max((room.Dx()+gap)/(w+gap), 1), max((room.Dy()+gap)/(h+gap), 1)
}

func (b *ovBoard) padX() int { return b.termPadX }

func (b *ovBoard) splitGrid(u *UI, room image.Rectangle, gap, minW, minH int) {
	g, _ := u.state.Overview.GridOf(b.shape)
	rows, cols := g.Rows, g.Cols
	if d := &b.gut; d.on {
		switch {
		case d.shape != b.shape || d.let && b.built > d.letAt+1:
			b.gut = ovGutterDrag{}
		case d.key.edge():
		case d.key.kind == "rows":
			rows = d.now
		default:
			cols = d.now
		}
	}
	n := len(b.perRow)
	b.rowHs = spread(max(room.Dy(), n*minH+(n-1)*gap), n, gap, rows, minH, b.rowHs)
	b.colWs = spread(room.Dx(), b.gridCols, gap, cols, minW, b.colWs)
}

func (b *ovBoard) columnBottom(top, gap, col int) int {
	y := top
	for r, k := range b.perRow {
		if k < b.gridCols && k <= col {
			break
		}
		if r > 0 {
			y += gap
		}
		y += b.rowHs[r]
	}
	return y
}

func spread(total, n, gap int, weights []int, least int, out []int) []int {
	out = out[:0]
	if n <= 0 {
		return out
	}
	avail := total - (n-1)*gap
	for range n {
		out = append(out, least)
	}
	if avail <= n*least {
		return out
	}
	weight := func(i int) int {
		if len(weights) != n || n > 64 {
			return 1
		}
		return max(weights[i], 1)
	}
	var pinned uint64
	for {
		budget, sum, last := avail, 0, -1
		for i := range n {
			if pinned&(1<<i) != 0 {
				budget -= least
				continue
			}
			sum += weight(i)
			last = i
		}
		used, again := 0, false
		for i := range n {
			if pinned&(1<<i) != 0 {
				continue
			}
			each := budget * weight(i) / max(sum, 1)
			if i == last {
				each = budget - used
			}
			if each < least {
				pinned |= 1 << i
				again = true
				break
			}
			out[i] = each
			used += each
		}
		if !again {
			return out
		}
		for i := range n {
			if pinned&(1<<i) != 0 {
				out[i] = least
			}
		}
	}
}

func (b *ovBoard) clampScroll() {
	b.scroll.X = 0
	b.scroll.Y = min(max(b.scroll.Y, 0), max(b.size.Y-b.gridR.Dy(), 0))
}

func (b *ovBoard) settleSelection(u *UI, filtering bool) {
	if u.panelInOverview() || b.rowsCard(u) {
		return
	}
	sel := u.state.Overview.Selected
	if filtering {
		if i, ok := b.find(sel); ok && !b.shown[i].unmatched() {
			return
		}
		for i := range b.shown {
			if s := &b.shown[i]; !s.gap && !s.unmatched() {
				b.selectTile(u, s.it.PaneID)
				return
			}
		}
		return
	}
	if _, ok := b.find(sel); ok {
		return
	}
	for i := range b.shown {
		if s := &b.shown[i]; !s.gap {
			b.settleOn(u, s.it.PaneID)
			return
		}
	}
}

func (b *ovBoard) onStack(u *UI) bool {
	if b.stackSel && (u.state.Overview.Selected != b.stackOf || !u.overview.stack.shows(u, &u.overview)) {
		b.stackSel = false
	}
	return b.stackSel
}

func (b *ovBoard) selectStack(u *UI) {
	b.stackSel, b.stackOf = true, u.state.Overview.Selected
}

func (b *ovBoard) selectTile(u *UI, id core.ID) { b.selectAs(u, id, false) }

func (b *ovBoard) settleOn(u *UI, id core.ID) { b.selectAs(u, id, true) }

func (b *ovBoard) selectAs(u *UI, id core.ID, settled bool) {
	b.stackSel = false
	if u.state.Overview.Selected != id {
		u.sink.Push(core.SelectInOverview{PaneID: id, Settled: settled})
		u.state.Overview.Selected = id
	}
	b.reveal = true
}

func sizePct(o *core.Overview) int {
	if o.Zoom == 0 {
		return 100
	}
	return min(max(o.Zoom, core.MinOverviewZoom), core.MaxOverviewZoom)
}

func (b *ovBoard) zoomBy(u *UI, steps int) {
	b.setSize(u, (sizePct(&u.state.Overview)/ovZoomStep+steps)*ovZoomStep, false)
}

func (b *ovBoard) actualSize(u *UI) { b.setSize(u, 100, false) }

func (b *ovBoard) setSize(u *UI, pct int, fit bool) {
	pct = min(max(pct, core.MinOverviewZoom), core.MaxOverviewZoom)
	if pct == 100 {
		pct = 0
	}
	o := &u.state.Overview
	if o.Zoom == pct && o.Fit == fit {
		return
	}
	u.sink.Push(core.SetOverviewSize{Percent: pct, Fit: fit})
	o.Zoom, o.Fit, o.Grids = pct, fit, nil
	b.gut = ovGutterDrag{}
	b.reveal = true
}

func (b *ovBoard) pinchInput(u *UI, gtx layout.Context) {
	if u.pinch == nil {
		return
	}
	m := u.pinch()
	if m == 0 || u.overviewInside() {
		return
	}
	u.overview.arrival.touch(gtx.Now)
	b.pinchRest += float64(m)
	was := sizePct(&u.state.Overview)
	pct := int(math.Round(float64(was)*(1+b.pinchRest)/ovZoomStep)) * ovZoomStep
	if pct == was {
		return
	}
	b.pinchRest = 0
	b.setSize(u, pct, false)
}

var vimArrows = map[key.Name]key.Name{"H": key.NameLeftArrow, "J": key.NameDownArrow, "K": key.NameUpArrow, "L": key.NameRightArrow}

func (b *ovBoard) key(u *UI, v *overviewView, e key.Event) bool {
	f := u.overviewFilter()
	if u.vimOn() && e.Modifiers&^key.ModShift == 0 && !f.active() {
		if e.Name == "/" && e.Modifiers == 0 {
			f.show()
			return true
		}
		if arrow, ok := vimArrows[e.Name]; ok && e.Modifiers == 0 {
			e.Name = arrow
		}
	}
	if n := fieldDigit(e, ""); n > 0 && e.Modifiers == 0 && !f.active() {
		v.openDigit(u, n)
		return true
	}
	if e.Modifiers != 0 {
		return false
	}
	if b.onStack(u) {
		switch e.Name {
		case key.NameLeftArrow, key.NameRightArrow, key.NameUpArrow:
			b.fromStack(u)
			return true
		case key.NameDownArrow:
			return true
		}
		return false
	}
	switch e.Name {
	case key.NameLeftArrow:
		if !b.across(u, -1) && !b.panelRight(u) {
			b.toPanel(u)
		}
	case key.NameRightArrow:
		if !b.across(u, 1) && b.panelRight(u) {
			b.toPanel(u)
		}
	case key.NameUpArrow:
		b.vertical(u, -1)
	case key.NameDownArrow:
		if !b.vertical(u, 1) && u.overview.stack.shows(u, &u.overview) {
			b.selectStack(u)
		}
	default:
		return false
	}
	return true
}

func (b *ovBoard) fromStack(u *UI) {
	b.stackSel = false
	mid := b.area.X / 2
	if i, ok := b.nearestInRow(len(b.perRow)-1, mid); ok {
		b.selectTile(u, b.shown[i].it.PaneID)
	}
}

func (b *ovBoard) nearestInRow(row, x int) (int, bool) {
	best, dist := -1, 0
	for i := range b.cells {
		s := &b.shown[i]
		if s.row != row || s.gap || s.unmatched() {
			continue
		}
		if d := absInt((s.rect.Min.X+s.rect.Max.X)/2 - x); best < 0 || d < dist {
			best, dist = i, d
		}
	}
	return best, best >= 0
}

func (b *ovBoard) step(u *UI, d int) bool {
	at, ok := b.find(u.state.Overview.Selected)
	if !ok {
		at = -d
	}
	for i := at + d; i >= 0 && i < len(b.shown); i += d {
		if s := &b.shown[i]; !s.gap && !s.unmatched() {
			b.selectTile(u, s.it.PaneID)
			return true
		}
	}
	return false
}

func (b *ovBoard) vertical(u *UI, d int) bool {
	if u.overviewFilter().active() {
		return b.step(u, d)
	}
	at, ok := b.find(u.state.Overview.Selected)
	if !ok {
		return false
	}
	s := &b.shown[at]
	x := (s.rect.Min.X + s.rect.Max.X) / 2
	if i, ok := b.nearestInRow(s.row+d, x); ok {
		b.selectTile(u, b.shown[i].it.PaneID)
		return true
	}
	return d < 0
}

func (b *ovBoard) across(u *UI, d int) bool {
	at, ok := b.find(u.state.Overview.Selected)
	if !ok {
		return false
	}
	s := &b.shown[at]
	for i := at + d; i >= 0 && i < b.cells && b.shown[i].row == s.row; i += d {
		if o := &b.shown[i]; !o.gap && !o.unmatched() {
			b.selectTile(u, o.it.PaneID)
			return true
		}
	}
	return false
}

func (b *ovBoard) panelRight(u *UI) bool {
	s := u.overviewPanel()
	return s != nil && s.right
}

func (b *ovBoard) openSelected(u *UI, v *overviewView) {
	if b.onStack(u) {
		v.stack.pickUp(u, v)
		return
	}
	if id, ok := b.selectedTile(u); ok {
		u.overviewFilter().close()
		v.open(u, id)
	}
}

func (b *ovBoard) selectedTile(u *UI) (core.ID, bool) {
	id := u.state.Overview.Selected
	if id == "" || b.onStack(u) {
		return "", false
	}
	i, ok := b.find(id)
	if !ok || b.shown[i].unmatched() {
		return "", false
	}
	return id, true
}

func (v *overviewView) openDigit(u *UI, n int) {
	d, ok := u.state.Overview.PaneOfDigit(n)
	if !ok || d.Deaf(u.now) {
		return
	}
	if u.state.InFront() == d.PaneID {
		return
	}
	v.open(u, d.PaneID)
}

func (b *ovBoard) hide(u *UI, id core.ID) {
	if id == "" || id == core.CallerConcierge {
		return
	}
	show := slices.Contains(u.state.Overview.Hidden, id)
	name := "Hide"
	if show {
		name = "Show"
	}
	if s, ok := u.overview.shownOf(id); ok {
		name += " " + s.title
	} else if s := (ovShown{it: ovItem{PaneID: id}}); u.ovResolve(&s) {
		name += " " + s.title
	}
	u.overview.undo.push(u, name, core.HideInOverview{PaneIDs: []core.ID{id}, Show: !show})
	u.sink.Push(core.HideInOverview{PaneIDs: []core.ID{id}, Show: show})
}

func (b *ovBoard) hints(u *UI, v *overviewView, out []ovHint) []ovHint {
	if len(u.state.Agents) == 0 && len(b.shown) == 0 {
		return append(out,
			ovHint{keys: keyWord(u.hint(keymap.NewTab)), does: "New agent", id: "new", strong: true, run: func() { u.openOverviewNewTab() }},
			ovHint{keys: "esc", does: "Close Overview", id: "close", run: u.closeOverview})
	}
	if b.onStack(u) {
		out = append(out, ovHint{keys: "return", does: "Pick up the cards", id: "pick-up", strong: true, run: func() { v.stack.pickUp(u, v) }})
	}
	move, find := "arrows", "type"
	if u.vimOn() {
		move, find = "hjkl", "/"
	}
	out = append(out,
		ovHint{keys: move, does: "Move", id: "move"},
		ovHint{keys: "space", does: "Quick look", id: "look", run: func() { v.look.toggle(u, v, u.state.Overview.Selected) }})
	if _, ok := b.selectedTile(u); ok {
		out = append(out, ovHint{keys: "return", does: "Open", id: "open", run: func() { b.openSelected(u, v) }})
	}
	out = append(out,
		ovHint{keys: find, does: "Find", id: "find", run: func() { u.overviewFilter().show() }},
		ovHint{keys: b.sizeKeys(u), does: "Size", id: "size"})
	return append(out, ovHint{keys: "esc", does: "Close Overview", id: "close", run: u.closeOverview})
}

func (b *ovBoard) sizeKeys(u *UI) string {
	in, out := u.hint(keymap.OverviewZoomIn), u.hint(keymap.OverviewZoomOut)
	if b.sizeIn != in || b.sizeOut != out || b.sizeWords == "" {
		b.sizeIn, b.sizeOut, b.sizeWords = in, out, keyWord(in)+" "+keyWord(out)
	}
	return b.sizeWords
}

func (b *ovBoard) layout(u *UI, gtx layout.Context, v *overviewView) {
	defer func() { b.panelHover = "" }()
	size := gtx.Constraints.Max
	if v.deck.rootFocus && u.modal() == "" {
		v.deck.rootFocus = false
		gtx.Execute(key.FocusCmd{Tag: &u.rootTag})
	}
	if len(b.shown) == 0 && len(b.hidden) == 0 && b.resting == 0 {
		b.empty(u, gtx)
		return
	}
	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
	event.Op(gtx.Ops, &b.tag)
	labelledBox("overview:board", func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{Size: size} })(gtx)
	if b.cells == 0 {
		b.quiet(u, gtx)
	}
	func() {
		defer clip.Rect(b.gridR).Push(gtx.Ops).Pop()
		defer op.Offset(image.Pt(-b.scroll.X, -b.scroll.Y)).Push(gtx.Ops).Pop()
		sight := b.gridR.Add(b.scroll)
		for i := range b.cells {
			s := &b.shown[i]
			if s.it.PaneID == b.drag.id && b.drag.moving {
				continue
			}
			if !s.rect.Overlaps(sight) {
				if w := b.tileW(s.it.PaneID); !w.menu.area.Active() {
					continue
				}
			}
			b.tile(u, gtx, v, s)
		}
		for i := range b.gutters {
			b.gutter(u, gtx, &b.gutters[i])
		}
	}()
	if b.size.Y > b.gridR.Dy() {
		x := b.room.Max.X + (gtx.Dp(ovBoardSide)+gtx.Dp(ovScrollBar))/2
		if b.scroll.Y != b.barScroll {
			b.barAt, b.barScroll = gtx.Now, b.scroll.Y
		}
		scrollCues(gtx, image.Rect(b.room.Min.X, b.gridR.Min.Y, x, b.gridR.Max.Y), b.scroll.Y, b.size.Y, "overview-grid", barAlpha(u, gtx.Now, b.barAt))
	}
	if b.drag.moving {
		if i, ok := b.find(b.drag.id); ok {
			s := b.shown[i]
			d := b.drag.at.Sub(b.drag.from)
			s.rect = s.rect.Add(image.Pt(int(d.X), int(d.Y)))
			func() {
				defer op.Offset(image.Pt(-b.scroll.X, -b.scroll.Y)).Push(gtx.Ops).Pop()
				defer paint.PushOpacity(gtx.Ops, 0.92).Pop()
				b.tile(u, gtx, v, &s)
			}()
		}
	}
}

func (b *ovBoard) gutter(u *UI, gtx layout.Context, g *ovGutter) {
	w := b.gutterW(g.key)
	func() {
		defer clip.Rect(g.rect).Push(gtx.Ops).Pop()
		event.Op(gtx.Ops, w)
		if g.key.down() {
			pointer.CursorRowResize.Add(gtx.Ops)
		} else {
			pointer.CursorColResize.Add(gtx.Ops)
		}
		defer op.Offset(g.rect.Min).Push(gtx.Ops).Pop()
		gtx := gtx
		gtx.Constraints = layout.Exact(g.rect.Size())
		labelledBox(w.label, nothing)(gtx)
	}()
	held := b.gut.on && !b.gut.let && b.gut.key == g.key
	if !held && !w.hover {
		return
	}
	ink := theme.Border
	if held {
		ink = theme.Accent
	}
	long, thick := gtx.Dp(34), gtx.Dp(4)
	c := g.rect.Min.Add(g.rect.Max).Div(2)
	bar := image.Rect(c.X-long/2, c.Y-thick/2, c.X+long/2, c.Y+thick/2)
	if !g.key.down() {
		bar = image.Rect(c.X-thick/2, c.Y-long/2, c.X+thick/2, c.Y+long/2)
	}
	fillRoundRectAt(gtx, bar, ink, thick/2)
}

func (b *ovBoard) quiet(u *UI, gtx layout.Context) {
	defer op.Offset(b.gridR.Min).Push(gtx.Ops).Pop()
	gtx.Constraints = layout.Exact(b.gridR.Size())
	layout.Center.Layout(gtx, u.area("overview:quiet", u.label(theme.FontUI, theme.TextSizeTitle, theme.TextDim, "Nothing works or waits for you").Layout))
}

func (b *ovBoard) revealSelected(id core.ID) bool {
	i, ok := b.find(id)
	if !ok {
		return false
	}
	r := b.shown[i].rect
	was := b.scroll.Y
	switch {
	case r.Min.Y < b.scroll.Y+b.gridR.Min.Y:
		b.scroll.Y = r.Min.Y - b.gridR.Min.Y - ovRevealGap
	case r.Max.Y > b.scroll.Y+b.gridR.Max.Y:
		b.scroll.Y = r.Max.Y - b.gridR.Max.Y + ovRevealGap
	}
	b.clampScroll()
	return b.scroll.Y != was
}

const ovRevealGap = 8

func (b *ovBoard) empty(u *UI, gtx layout.Context) {
	layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(u.area("overview:empty", u.label(theme.FontUIBold, theme.TextSizeDisplay, theme.Text, "No agents yet").Layout)),
			vspace(10),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.keycap(gtx, u.hint(keymap.NewTab)) }),
					hspace(8),
					layout.Rigid(u.label(theme.FontUI, theme.TextSizeTitle, theme.TextDim, "starts one").Layout),
				)
			}),
		)
	})
}

func (b *ovBoard) hiddenWords() string {
	if b.hiddenN != len(b.hidden) || b.hiddenText == "" {
		b.hiddenN, b.hiddenText = len(b.hidden), fmt.Sprintf("%d hidden ▾", len(b.hidden))
	}
	return b.hiddenText
}

func (b *ovBoard) hiddenMenuOf(u *UI, gtx layout.Context) layout.Dimensions {
	b.hiddenMenu.area.Activation = pointer.ButtonPrimary
	return b.hiddenMenu.layoutLazy(u, gtx, func(gtx layout.Context) layout.Dimensions {
		return u.quietControl(gtx, &b.hiddenBtn, "overview-hidden", u.label(theme.FontUI, theme.TextSizeNote, theme.TextDim, b.hiddenWords()).Layout)
	}, func() []menuItem {
		var items []menuItem
		for _, id := range b.hidden {
			s := ovShown{it: ovItem{PaneID: id}}
			if !u.ovResolve(&s) {
				continue
			}
			items = append(items, menuItem{id: "overview-show:" + string(id), label: "Show " + s.title, action: func() { b.hide(u, id) }})
		}
		return items
	})
}

func (b *ovBoard) tile(u *UI, gtx layout.Context, v *overviewView, s *ovShown) {
	r := s.rect
	rad := gtx.Dp(ovTileR)
	if s.gap {
		u.strokes.rrect(gtx, r, rad, float32(gtx.Dp(1)), theme.BorderLight)
		return
	}
	id := s.it.PaneID
	w := b.tileW(id)
	cpu := s.agent != nil && w.row.cpu.Clicked(gtx)
	if cpu {
		u.showCPUUse(string(id))
	}
	resumed := s.agent != nil && resumable(*s.agent) && w.row.resume.Clicked(gtx)
	if resumed {
		u.sink.Push(core.ResumeInterrupted{AgentID: s.agent.ID})
	}
	for {
		cl, ok := w.click.Update(gtx)
		if !ok {
			break
		}
		u.overview.arrival.touch(gtx.Now)
		switch {
		case cl.Modifiers != 0 || b.drag.moving || b.drag.dropped:
		case cpu || resumed:
		default:
			v.open(u, id)
		}
	}
	if w.undo.Clicked(gtx) && s.agent != nil {
		u.sink.Push(core.MarkUnread{AgentID: s.agent.ID})
	}
	if _, pressed := u.pressedNow(gtx, &w.click); pressed {
		b.selectTile(u, id)
	}
	defer op.Offset(r.Min).Push(gtx.Ops).Pop()
	gtx.Constraints = layout.Exact(r.Size())
	alpha := float32(1)
	switch {
	case s.unmatched():
		alpha = 0.3
	case s.rested:
		alpha = 0.5
	}
	if alpha < 1 {
		defer paint.PushOpacity(gtx.Ops, alpha).Pop()
	}
	w.menu.layoutLazy(u, gtx, func(gtx layout.Context) layout.Dimensions {
		return w.click.Layout(gtx, labelled(w.labelsOf(id).tileLabel, func(gtx layout.Context) layout.Dimensions {
			b.fullTile(u, gtx, v, s, w)
			return layout.Dimensions{Size: r.Size()}
		}))
	}, func() []menuItem { return b.tileMenu(u, v, id) })
	b.ring(u, gtx, s, r.Size())
}

func (b *ovBoard) ring(u *UI, gtx layout.Context, s *ovShown, size image.Point) {
	rad := gtx.Dp(ovTileR)
	full := image.Rectangle{Max: size}
	switch {
	case u.state.Overview.Selected == s.it.PaneID && !u.overviewInside() && !b.onStack(u):
		ink := theme.Accent
		if u.focusArea != areaOverview {
			ink = theme.TextFaint
		}
		u.strokes.rrect(gtx, full.Inset(-gtx.Dp(3)), rad+gtx.Dp(3), float32(gtx.Dp(4)), theme.Mix(theme.Bg, ink, 0.28))
		u.strokes.rrect(gtx, full.Inset(-1), rad+1, float32(gtx.Dp(2)), ink)
		labelledBox("overview-selected:"+string(s.it.PaneID), nothing)(gtx)
	case s.it.PaneID == b.panelHover && !u.overviewInside():
		b.panelRing(u, gtx, s, size)
	case ovHeadAsks(u, s):
		u.strokes.rrect(gtx, full, rad, float32(gtx.Dp(1)), theme.Mix(theme.Border, theme.StatusColor(core.Blocked), 0.5))
	default:
		u.strokes.rrect(gtx, full, rad, float32(gtx.Dp(1)), theme.Border)
	}
	b.flashRing(u, gtx, s, size)
}

func (b *ovBoard) flashAt(u *UI, pane core.ID) {
	b.flash, b.flashFrom = pane, u.now
	u.wakeAt(u.now)
}

func (b *ovBoard) flashRing(u *UI, gtx layout.Context, s *ovShown, size image.Point) {
	if b.flash != s.it.PaneID {
		return
	}
	t := gtx.Now.Sub(b.flashFrom)
	if t >= ovFlashFor || t < 0 {
		b.flash = ""
		return
	}
	u.wakeAt(gtx.Now)
	rad := gtx.Dp(ovTileR)
	a := 1 - float32(t)/float32(ovFlashFor)
	func() {
		defer paint.PushOpacity(gtx.Ops, a).Pop()
		u.strokes.rrect(gtx, image.Rectangle{Max: size}.Inset(-1), rad+1, float32(gtx.Dp(2)), theme.Accent)
	}()
	labelledBox("overview-flash:"+string(s.it.PaneID), nothing)(gtx)
}

func nothing(layout.Context) layout.Dimensions { return layout.Dimensions{} }

func (b *ovBoard) fullTile(u *UI, gtx layout.Context, v *overviewView, s *ovShown, w *ovTileW) {
	size := gtx.Constraints.Max
	rad := gtx.Dp(ovTileR)
	headH := gtx.Dp(ovTileHead)
	sc := theme.TerminalOf(u.terminalMode())
	headFill := theme.Surface
	if ovHeadAsks(u, s) {
		headFill = theme.BlockedTint
	}
	fillRoundRectAt(gtx, image.Rectangle{Max: size}, sc.BG, rad)
	fillRoundRectAt(gtx, image.Rect(0, 0, size.X, headH), headFill, rad)
	fillRectAt(gtx, image.Rect(0, headH-rad, size.X, headH), headFill)
	fillRectAt(gtx, image.Rect(0, headH, size.X, headH+1), theme.Border)
	func() {
		gtx := gtx
		gtx.Constraints = layout.Exact(image.Pt(size.X, headH))
		if ovAgentRow(s) {
			layout.Inset{Left: 10 - theme.Pad, Right: 9 - theme.Pad, Top: 7}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return b.agentHead(u, gtx, s, w)
			})
			return
		}
		layout.Inset{Left: 10, Right: 9, Top: 7}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return b.nameRow(u, gtx, v, s, w) }),
				vspace(4),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					now, ink := b.nowLine(u, s, gtx.Now)
					return layout.Inset{Left: 14}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						l := u.label(theme.FontUI, theme.TextSizeSmall, ink, now)
						l.MaxLines = 1
						return u.area(w.labelsOf(s.it.PaneID).nowLabel, l.Layout)(gtx)
					})
				}),
			)
		})
	}()
	func() {
		defer op.Offset(image.Pt(0, headH+1)).Push(gtx.Ops).Pop()
		gtx := gtx
		gtx.Constraints = layout.Exact(image.Pt(size.X, max(size.Y-headH-1, 0)))
		b.miniature(u, gtx, s)
	}()
}

func ovAgentRow(s *ovShown) bool {
	return s.agent != nil && s.it.PaneID != core.CallerConcierge
}

func ovHeadAsks(u *UI, s *ovShown) bool {
	if ovAgentRow(s) {
		return u.state.AgentStatus(s.agent) == core.Blocked
	}
	return s.it.Turn.Kind == core.TurnAsk
}

func (b *ovBoard) agentLinesOn(u *UI, s *ovShown, st *rowState) agentLinesOf {
	space := ""
	if u.state.Overview.Space == "" && s.space != nil {
		space = s.space.Name
	}
	branch := ""
	if s.wt != nil {
		branch = agentBranch(*s.wt)
	}
	sp := s.space
	if sp == nil {
		sp = &core.Space{}
	}
	a := agentLinesOf{r: agentRow{agent: s.agent, space: sp, branch: branch, marks: s.marks}, st: st, space: space, said: freshSaid(u.state, s.agent)}
	if u.state.Settings.UsagePrefs().Shares {
		a.share = u.state.WeeklyShare(core.UsageByAgent, s.agent.ID, u.now).Percent
		a.shareCol = a.share >= core.UsageShareNotable
	}
	a.shareCol = a.shareCol || u.agentLimitAccount(s.agent) != ""
	return a
}

func (b *ovBoard) agentHead(u *UI, gtx layout.Context, s *ovShown, w *ovTileW) layout.Dimensions {
	id := s.it.PaneID
	a := b.agentLinesOn(u, s, &w.row)
	w.headU, w.headB, w.headS = u, b, s
	if w.afterW == nil {
		w.afterW = w.afterSigns
	}
	a.after = w.afterW
	lines := u.agentLinesFor(a)
	dims := layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: theme.Pad, Right: theme.Pad}.Layout(gtx, lines.title)
		}),
		vspace(4),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if lines.under != nil {
				return lines.under(gtx)
			}
			if s.agent.Status != core.Working {
				return layout.Dimensions{}
			}
			now, ink := b.nowLine(u, s, gtx.Now)
			return agentNowLine(u, gtx, w.labelsOf(id).nowLabel, now, ink)
		}),
	)
	u.agentSignsTips(gtx, lines.signs, dims.Size)
	return dims
}

func (w *ovTileW) afterSigns(gtx layout.Context) layout.Dimensions {
	u, b, s := w.headU, w.headB, w.headS
	id := s.it.PaneID
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if !s.rested {
				return layout.Dimensions{}
			}
			word := b.restedWord(u, id, gtx.Now)
			return layout.Inset{Left: 6}.Layout(gtx, labelledBox(w.labelsOf(id).word.labelOf(word), u.label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, word).Layout))
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if !s.rested || s.agent.Status != core.Idle {
				return layout.Dimensions{}
			}
			return layout.Inset{Left: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.smallButton(gtx, &w.undo, w.labelsOf(id).undoLabel, "Undo", false)
			})
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return digitBox(u, gtx, id, ovTileLook.digit) }),
	)
}

func agentNowLine(u *UI, gtx layout.Context, label, now string, ink colour) layout.Dimensions {
	return layout.Inset{Left: theme.Pad + theme.Dot + theme.Pad, Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min = image.Point{}
		l := u.label(theme.FontUI, theme.TextSizeNote, ink, now)
		l.MaxLines = 1
		return u.area(label, l.Layout)(gtx)
	})
}

type ovHeadLook struct {
	name, word    unit.Sp
	dotGap, digit unit.Dp
}

var (
	ovTileLook = ovHeadLook{name: theme.TextSize, word: theme.TextSizeSmall, dotGap: 7, digit: 16}
	ovCardLook = ovHeadLook{name: theme.TextSizeTitle, word: theme.TextSizeNote, dotGap: 10, digit: 20}
)

type ovHeadRow struct {
	s                 *ovShown
	look              ovHeadLook
	st                *rowState
	word              string
	ink               colour
	labels            *ovWordLabel
	name              string
	face              font.Font
	title             layout.Widget
	lead              layout.Widget
	where, whereLabel string
	before, after     layout.Widget
}

func (b *ovBoard) nameRow(u *UI, gtx layout.Context, v *overviewView, s *ovShown, w *ovTileW) layout.Dimensions {
	word, ink := tileWord(u, s, gtx.Now)
	word = signedWord(s, word)
	h := ovHeadRow{s: s, look: ovTileLook, st: &w.row, ink: ink}
	if s.rested {
		word, h.ink = b.restedWord(u, s.it.PaneID, gtx.Now), theme.TextDim
		if wd, c, ok := shellWord(s.pane); ok && s.agent == nil {
			word, h.ink = wd, c
		}
		if s.agent != nil && s.agent.Status == core.Idle {
			h.after = func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.smallButton(gtx, &w.undo, w.labelsOf(s.it.PaneID).undoLabel, "Undo", false)
				})
			}
		}
	}
	h.word, h.labels = word, &w.labelsOf(s.it.PaneID).word
	return b.headRow(u, gtx, h)
}

func signedWord(s *ovShown, word string) string {
	if s.agent != nil && s.it.PaneID != core.CallerConcierge {
		word, _, _ = strings.Cut(word, " · ")
	}
	return word
}

func (b *ovBoard) headRow(u *UI, gtx layout.Context, h ovHeadRow) layout.Dimensions {
	s, word := h.s, h.word
	signed := s.agent != nil && s.it.PaneID != core.CallerConcierge
	room := gtx.Constraints.Max.X - gtx.Dp(7+h.look.dotGap)
	if _, ok := u.state.Overview.DigitOf(s.it.PaneID); ok {
		room -= gtx.Dp(h.look.digit + 6)
	}
	measure := func(w layout.Widget) (op.CallOp, layout.Dimensions) {
		m := op.Record(gtx.Ops)
		mgtx := gtx
		mgtx.Constraints.Min = image.Point{}
		dims := w(mgtx)
		return m.Stop(), dims
	}
	var beforeCall, afterCall, signsCall op.CallOp
	var beforeDims, afterDims, signsDims layout.Dimensions
	if h.before != nil {
		beforeCall, beforeDims = measure(h.before)
		room -= beforeDims.Size.X
	}
	if h.after != nil {
		afterCall, afterDims = measure(h.after)
		room -= afterDims.Size.X
	}
	var signs agentSignsOf
	if signed {
		signs = agentSignsOf{st: h.st, ag: s.agent, shown: s.status()}
		signs.limitAccount = u.agentLimitAccount(s.agent)
		if u.state.Settings.UsagePrefs().Shares {
			signs.share = u.state.WeeklyShare(core.UsageByAgent, s.agent.ID, u.now).Percent
			signs.shareCol = signs.share >= core.UsageShareNotable
		}
		signs.shareCol = signs.shareCol || signs.limitAccount != ""
		signsCall, signsDims = measure(func(gtx layout.Context) layout.Dimensions { return u.agentSigns(gtx, signs) })
		room -= signsDims.Size.X
	}
	name := h.name
	if name == "" {
		name = s.title
	}
	nameW := func(text string) int {
		if h.face != (font.Font{}) {
			return b.widthIn(u, gtx, h.face, h.look.name, text)
		}
		return b.width(u, gtx, true, h.look.name, text)
	}
	word = b.fitWord(u, gtx, name, h.face, h.look.name, h.look.word, word, room)
	space := ""
	if u.state.Overview.Space == "" && s.space != nil {
		space = b.tileW(s.it.PaneID).spaceOf(s.space.Name)
		sw := b.width(u, gtx, false, h.look.name, space) + gtx.Dp(6)
		if word != "" {
			room -= b.width(u, gtx, false, h.look.word, word) + gtx.Dp(6)
		}
		if room-sw < nameW(name) {
			space = ""
		}
	}
	dims := layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if h.lead != nil {
				return h.lead(gtx)
			}
			return b.dot(u, gtx, s)
		}),
		hspace(h.look.dotGap),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if space == "" {
				return layout.Dimensions{}
			}
			return layout.Inset{Right: 6}.Layout(gtx, u.label(theme.FontUI, h.look.name, theme.TextFaint, space).Layout)
		}),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			width := gtx.Constraints.Max.X
			dims := b.nameCell(u, gtx, h, nameW(name))
			dims.Size.X = width
			return dims
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if h.before == nil {
				return layout.Dimensions{}
			}
			beforeCall.Add(gtx.Ops)
			return beforeDims
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if signed {
				signsCall.Add(gtx.Ops)
				return signsDims
			}
			return u.tileCPUMark(gtx, string(s.it.PaneID))
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if word == "" {
				return layout.Dimensions{}
			}
			return layout.Inset{Left: 6}.Layout(gtx, labelledBox(h.labels.labelOf(word), u.label(theme.FontUIMedium, h.look.word, h.ink, word).Layout))
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if h.after == nil {
				return layout.Dimensions{}
			}
			afterCall.Add(gtx.Ops)
			return afterDims
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return digitBox(u, gtx, s.it.PaneID, h.look.digit) }),
	)
	if signed {
		u.agentSignsTips(gtx, signs, dims.Size)
	}
	return dims
}

func (b *ovBoard) nameCell(u *UI, gtx layout.Context, h ovHeadRow, nameW int) layout.Dimensions {
	title := h.title
	if title == nil {
		l := u.label(theme.FontUIBold, h.look.name, theme.Text, h.s.title)
		l.MaxLines = 1
		title = func(gtx layout.Context) layout.Dimensions { return drawMarked(gtx, l, h.s.marks.title) }
	}
	gap := gtx.Dp(10)
	if h.where == "" || gtx.Constraints.Max.X-nameW-gap < gtx.Dp(40) {
		return title(gtx)
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(title),
		hspace(10),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = 0
			l := u.label(theme.FontMono, theme.TextSizeNote, theme.TextFaint, h.where)
			l.MaxLines = 1
			return u.area(h.whereLabel, l.Layout)(gtx)
		}),
	)
}

func (b *ovBoard) notedRested(id core.ID, now time.Time) {
	if b.restedAt == nil {
		b.restedAt = map[core.ID]time.Time{}
	}
	if _, ok := b.restedAt[id]; !ok {
		b.restedAt[id] = now
	}
}

func (b *ovBoard) restedWord(u *UI, id core.ID, now time.Time) string {
	at, ok := b.restedAt[id]
	if !ok {
		at = now
	}
	d := now.Sub(at)
	u.wakeAt(at.Add((d/time.Minute + 1) * time.Minute))
	if d < time.Minute {
		return "rested just now"
	}
	return "rested · " + ageLabel(d)
}

func (b *ovBoard) dot(u *UI, gtx layout.Context, s *ovShown) layout.Dimensions {
	switch {
	case s.it.PaneID == core.CallerConcierge:
		return u.dotWidget(core.Blocked, false)(gtx)
	case s.agent == nil && s.pane != nil && !s.pane.Running.None():
		return u.dot(gtx, core.Working, false)
	case s.agent == nil:
		return u.dot(gtx, core.Idle, true)
	}
	shown := u.state.AgentStatus(s.agent)
	return u.pulsedDotWidget(shown, false, u.agentPulse(s.agent.ID, shown))(gtx)
}

func digitBox(u *UI, gtx layout.Context, id core.ID, side unit.Dp) layout.Dimensions {
	d, ok := u.state.Overview.DigitOf(id)
	if !ok {
		return layout.Dimensions{}
	}
	px := gtx.Dp(side)
	return layout.Inset{Left: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		fill, ink := theme.SurfaceRaised, theme.Text
		marked := d.Marked(gtx.Now)
		if marked {
			fill, ink = theme.Accent, theme.TextOnAccent
			u.wakeAt(d.Moved.Add(core.DigitMarked))
		}
		fillRoundRectAt(gtx, image.Rectangle{Max: image.Pt(px, px)}, fill, gtx.Dp(4))
		if !marked {
			u.strokes.rrect(gtx, image.Rectangle{Max: image.Pt(px, px)}, gtx.Dp(4), 1, theme.BorderLight)
		}
		gtx.Constraints = layout.Exact(image.Pt(px, px))
		id := "digit:" + string(id) + ":" + strconv.Itoa(d.Digit)
		if marked {
			id += ":marked"
		}
		return labelledBox(id, func(gtx layout.Context) layout.Dimensions {
			return layout.Center.Layout(gtx, u.label(theme.FontUIBold, theme.TextSizeSmall, ink, strconv.Itoa(d.Digit)).Layout)
		})(gtx)
	})
}

func tileWord(u *UI, s *ovShown, now time.Time) (string, colour) {
	t := s.it.Turn
	age := func(at time.Time) string {
		if at.IsZero() {
			return ""
		}
		return " · " + ageLabel(now.Sub(at))
	}
	if s.agent == nil {
		if s.it.PaneID == core.CallerConcierge {
			return "asks", theme.StatusColor(core.Blocked)
		}
		if w, c, ok := shellWord(s.pane); ok {
			return w, c
		}
		if at, ok := s.pane.BusySince(); ok {
			return "running" + age(at), theme.TextDim
		}
		return "", theme.TextDim
	}
	switch t.Kind {
	case core.TurnAsk:
		word := t.Verdict
		switch {
		case t.Read:
			word = "to allow"
		case t.For != core.WaitNone:
			word = u.waitWordOf(s.it.PaneID, t.For)
		}
		return word + age(t.Since), theme.StatusColor(core.Blocked)
	case core.TurnResult:
		switch t.Why {
		case core.ResultCut:
			return "interrupted", theme.StatusColor(core.Interrupted)
		case core.ResultStopped:
			return "interrupted", theme.TextDim
		}
		return "finished", theme.StatusColor(core.Done)
	}
	if s.agent.Status == core.Working {
		return "working", theme.TextDim
	}
	return "idle" + age(s.agent.OrderAt()), theme.TextDim
}

func (b *ovBoard) nowLine(u *UI, s *ovShown, now time.Time) (string, colour) {
	if s.agent == nil {
		if s.it.PaneID == core.CallerConcierge {
			return "Its card waits for you", theme.TextDim
		}
		if line, ok := shellLine(s.pane); ok {
			return line, theme.TextDim
		}
		if !s.pane.Running.None() {
			return strings.Join(s.pane.Running.Argv, " "), theme.TextDim
		}
		return b.tileW(s.it.PaneID).shellArgv, theme.TextDim
	}
	ag := s.agent
	t := s.it.Turn
	switch {
	case t.Kind == core.TurnAsk && (t.For == core.WaitCard || t.For == core.WaitPR || t.For == core.WaitSignIn || t.For == core.WaitRead):
		if w, _ := u.tileCardWords(s); w != "" {
			return w, theme.Mix(theme.Text, theme.StatusColor(core.Blocked), 0.6)
		}
		fallthrough
	case t.Kind == core.TurnAsk && t.For != core.WaitNone:
		w := u.state.WaitingFor(ag)
		if w.Detail != "" {
			return w.Detail, theme.Mix(theme.Text, theme.StatusColor(core.Blocked), 0.6)
		}
		return ovStatusWords(s, now), theme.Mix(theme.Text, theme.StatusColor(core.Blocked), 0.6)
	case t.Kind == core.TurnAsk && t.Read:
		return u.mcpWords(s.it.PaneID), theme.Mix(theme.Text, theme.StatusColor(core.Blocked), 0.6)
	case t.Kind == core.TurnAsk:
		return ag.LeftLine, theme.Mix(theme.Text, theme.StatusColor(core.Blocked), 0.6)
	case t.Kind == core.TurnResult && ag.LeftLine != "":
		return ag.LeftLine, theme.TextDim
	case t.Kind == core.TurnResult && t.Why == core.ResultStopped:
		return "Interrupted: it waits for your next word", theme.TextDim
	case t.Kind == core.TurnResult && t.Why == core.ResultCut:
		return "Cut off by a restart", theme.TextDim
	case ag.Status == core.Working && s.scan != "":
		return s.scan, theme.TextDim
	case ag.Status == core.Working && u.preparingOf(ag) != "":
		return upperFirst(u.preparingOf(ag)), theme.TextDim
	case ag.Status == core.Working && silentSince(ag, now):
		return "No new output for 5 min", theme.StatusColor(core.Working)
	case ag.Status == core.Working && !ag.API.None():
		return ag.API.Words(now), theme.TextDim
	case ag.Status == core.Working && ag.Activity != "":
		return ag.Activity, theme.TextDim
	case ag.Status == core.Working:
		return "Working", theme.TextDim
	}
	return ag.LeftLine, theme.TextDim
}

func silentSince(ag *core.Agent, now time.Time) bool {
	last := ag.TurnAt
	if ag.ActivityAt.After(last) {
		last = ag.ActivityAt
	}
	return !last.IsZero() && now.Sub(last) >= ovSilent
}

func (b *ovBoard) miniature(u *UI, gtx layout.Context, s *ovShown) {
	size := gtx.Constraints.Max
	t := u.shells(s.it.PaneID)
	if t == nil {
		text := "No process running"
		if s.pane != nil && s.pane.StartError != "" {
			text = "Could not start"
		}
		layout.Center.Layout(gtx, u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, text).Layout)
		return
	}
	tp := &u.term
	tp.sc = theme.TerminalOf(u.terminalMode())
	tp.measure(u, gtx)
	u.termWatch.drewTile(t)
	padX, padTop, padBottom := gtx.Dp(ovTermPadX), gtx.Dp(ovTermPadTop), gtx.Dp(ovTermPadBot)
	room := size.Y - padTop - padBottom
	if room <= 0 || tp.cellH <= 0 || b.rowPx <= 0 {
		return
	}
	scale := b.rowPx / float32(tp.cellH)
	snap := t.Snapshot()
	from, n := tileRows(snap, s.agent != nil, int(float32(room)/b.rowPx))
	if n <= 0 {
		return
	}
	sub := snap
	if from != 0 || n != snap.Rows {
		sub.Rows = n
		sub.Cells = snap.Cells[from*snap.Cols : (from+n)*snap.Cols]
		sub.Wrapped = nil
		if len(snap.RowHash) >= from+n {
			sub.RowHash = snap.RowHash[from : from+n]
		} else {
			sub.RowHash = nil
		}
	}
	top := padTop + room - int(float32(n*tp.cellH)*scale)
	defer clip.Rect{Min: image.Pt(padX, padTop), Max: image.Pt(size.X-padX, size.Y-padBottom)}.Push(gtx.Ops).Pop()
	defer op.Offset(image.Pt(padX, top)).Push(gtx.Ops).Pop()
	defer op.Affine(f32.Affine2D{}.Scale(f32.Point{}, f32.Pt(scale, scale))).Push(gtx.Ops).Pop()
	tp.drawRows(u, gtx, sub, &u.term.state(s.it.PaneID).drawn, nil, nil, false)
}

func (b *ovBoard) tileMenu(u *UI, v *overviewView, id core.ID) []menuItem {
	b.selectTile(u, id)
	i, ok := b.find(id)
	if !ok {
		return nil
	}
	s := &b.shown[i]
	items := []menuItem{
		{id: "overview-open", label: "Open", hint: "return", action: func() { v.open(u, id) }},
		{id: "overview-look", label: "Quick Look", hint: "space", action: func() { v.look.toggle(u, v, id) }},
		{id: "overview-open-tab", label: "Open Its Tab", hint: u.hint(keymap.OverviewOpenTab), action: func() { v.openTab(u, id) }},
		separator(),
		{id: "overview-pin-digit", label: "Pin to Digit", sub: b.digitMenu(u, v, id)},
		{id: "overview-hide", label: "Hide", hint: u.hint(keymap.OverviewHide), action: func() { b.hide(u, id) }},
	}
	if u.state.Overview.Space == "" && len(u.state.Spaces) > 1 {
		sp := s.space
		items = append(items, menuItem{id: "overview-only-space", label: "Show Only " + sp.Name, action: func() {
			v.showSpace(u, sp.ID, "Show Only "+sp.Name)
		}})
	}
	items = append(items, menuItem{id: "overview-cpu-use", label: "Show CPU Use", action: func() { u.showCPUUse(string(id)) }})
	if s.agent == nil {
		return append(items,
			separator(),
			menuItem{id: "overview-copy-path", label: "Copy Path", action: func() {
				u.pendingCopy = s.wt.Path
				u.wakeAt(u.now)
			}},
			separator(),
			menuItem{id: "overview-close", label: "Close", hint: u.hint(keymap.OverviewClose), action: func() { v.closeAgent(u, id) }},
		)
	}
	items = append(items, separator())
	if canDone(u, s) {
		items = append(items, menuItem{id: "overview-done", label: "Done", hint: u.hint(keymap.OverviewDone), action: func() { v.deck.doneWith(u, v, id) }})
	}
	ag := *s.agent
	group := u.agentGroup(ag, agentAt{
		rename: func() {
			v.openTab(u, id)
			u.renameAgent(ag)
		},
		info: func() {
			v.openTab(u, id)
			u.openAgentInfo(ag.PaneID)
		},
	})
	for j := range group {
		switch group[j].id {
		case "kill-agent":
			group[j].hint, group[j].action = u.hint(keymap.OverviewClose), func() { v.closeAgent(u, id) }
		case "agent-interrupt":
			group[j].hint, group[j].action = "⌃C", func() { v.deck.interrupt(u, id) }
		}
	}
	return append(items, group...)
}

func (b *ovBoard) digitMenu(u *UI, v *overviewView, id core.ID) []menuItem {
	var items []menuItem
	own, _ := u.state.Overview.DigitOf(id)
	for n := 1; n <= 9; n++ {
		label := "free"
		if d, ok := u.state.Overview.PaneOfDigit(n); ok {
			if d.PaneID == id {
				label = "this one"
			} else if s, ok := v.shownOf(d.PaneID); ok {
				label = s.title
			}
		}
		digit := n
		items = append(items, menuItem{id: "overview-digit:" + strconv.Itoa(n), number: strconv.Itoa(n), label: label, ticked: own.Digit == n, action: func() {
			v.undo.push(u, fmt.Sprintf("Pin to Digit %d", digit), core.RestoreDigits{Digits: slices.Clone(u.state.Overview.Digits)})
			u.sink.Push(core.PinDigit{PaneID: id, Digit: digit})
		}})
	}
	if own.Pinned {
		items = append(items, separator(), menuItem{id: "overview-digit:none", label: "Unpin the Digit", action: func() {
			v.undo.push(u, "Unpin the Digit", core.RestoreDigits{Digits: slices.Clone(u.state.Overview.Digits)})
			u.sink.Push(core.PinDigit{PaneID: id})
		}})
	}
	return items
}

func (b *ovBoard) drop(u *UI, v *overviewView) {
	d := &b.drag
	from, ok := b.find(d.id)
	if !ok || from >= b.cells {
		return
	}
	s := b.shown[from]
	off := d.at.Sub(d.from)
	mid := image.Pt((s.rect.Min.X+s.rect.Max.X)/2+int(off.X), (s.rect.Min.Y+s.rect.Max.Y)/2+int(off.Y))
	to := -1
	for i := range b.cells {
		if o := &b.shown[i]; i != from && !o.gap && mid.In(o.rect) {
			to = i
		}
	}
	if to < 0 {
		return
	}
	t := &b.shown[to]
	if t.space == nil || s.space == nil || t.space.ID != s.space.ID {
		v.balloons.notice(u, ovBalloonNote{
			title: "A tile stays with its space",
			text:  s.title + " moves among " + s.space.Name + "'s tiles only.",
		})
		return
	}
	col := u.state.Overview.ColumnOf(s.space.ID)
	if col == nil {
		return
	}
	joined := u.state.Overview.Joined
	tiles := slices.DeleteFunc(slices.Clone(col.Tiles), func(id core.ID) bool { return id == d.id })
	at := slices.Index(tiles, t.it.PaneID)
	switch {
	case at < 0:
		return
	case slices.Contains(joined, t.it.PaneID):
		at = len(tiles)
	case from < to:
		at++
	}
	before := core.ID("")
	if at < len(tiles) {
		before = tiles[at]
	}
	old := slices.Index(col.Tiles, d.id)
	was := core.ID("")
	if old >= 0 && old+1 < len(col.Tiles) {
		was = col.Tiles[old+1]
	}
	wasJoined := slices.Contains(joined, d.id)
	if was == before && !wasJoined {
		return
	}
	v.undo.push(u, "Move "+s.title, core.MoveInOverview{PaneID: d.id, Before: was, Join: wasJoined})
	u.sink.Push(core.MoveInOverview{PaneID: d.id, Before: before})
}

func promptGlyph(u *UI, gtx layout.Context, side unit.Dp, c colour) layout.Dimensions {
	px := gtx.Dp(side)
	w := float32(max(gtx.Dp(1), 1)) * 1.3
	var p clip.Path
	p.Begin(gtx.Ops)
	s := float32(px) / 12
	p.MoveTo(f32.Pt(2*s, 3*s))
	p.LineTo(f32.Pt(5*s, 6*s))
	p.LineTo(f32.Pt(2*s, 9*s))
	p.MoveTo(f32.Pt(6.5*s, 9.5*s))
	p.LineTo(f32.Pt(10*s, 9.5*s))
	paint.FillShape(gtx.Ops, c, clip.Stroke{Path: p.End(), Width: w}.Op())
	return layout.Dimensions{Size: image.Pt(px, px)}
}

func absInt(n int) int {
	if n < 0 {
		return -n
	}
	return n
}
