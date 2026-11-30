package windowview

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
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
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

type OvBoard struct {
	Shown                      []OvShown
	Cells                      int
	wantWorktree               core.ID
	wantIn                     string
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
	Zoom                       float32
	pct                        int
	RowPx                      float32
	size                       image.Point
	ChromeH, termPadX          int
	minW, minH                 int
	GridR, Room                image.Rectangle
	Gap                        int
	GridCols                   int
	perRow                     []int
	Shape                      string
	capped                     bool
	cappedR                    image.Rectangle
	rowHs, colWs               []int
	gutters                    []ovGutter
	gut                        ovGutterDrag
	gutW                       map[ovGutterKey]*ovGutterW
	scroll                     image.Point
	tag                        int
	Area                       image.Point
	reserve                    int
	Found                      int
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
	WidthsAt                   float32
	hiddenBtn                  widget.Clickable
	hiddenMenu                 menus.Menu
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

func (b *OvBoard) gutterW(k ovGutterKey) *ovGutterW {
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

func (b *OvBoard) placeOf(u *WindowView, id core.ID) (ovPlace, bool) {
	if b.places == nil || b.placesAt != u.FrameN() || b.placesOf != u.State() {
		if b.places == nil {
			b.places = map[core.ID]ovPlace{}
		}
		clear(b.places)
		st := u.State()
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
		b.placesAt, b.placesOf = u.FrameN(), u.State()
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

func (b *OvBoard) Width(u *WindowView, gtx layout.Context, bold bool, size unit.Sp, text string) int {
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
		w = u.TextWidth(gtx, f, size, text)
		b.widths[k] = w
	}
	return w
}

func (b *OvBoard) widthIn(u *WindowView, gtx layout.Context, f font.Font, size unit.Sp, text string) int {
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
		w = u.TextWidth(gtx, f, size, text)
		b.widths[k] = w
	}
	return w
}

func (b *OvBoard) measuring(gtx layout.Context) {
	if b.widths == nil || b.WidthsAt != gtx.Metric.PxPerSp {
		b.widths, b.fits, b.WidthsAt = map[ovWidthKey]int{}, map[ovFitKey]string{}, gtx.Metric.PxPerSp
	}
}

func (b *OvBoard) fitWord(u *WindowView, gtx layout.Context, name string, face font.Font, nameSize, wordSize unit.Sp, word string, room int) string {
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
		return b.Width(u, gtx, true, nameSize, text)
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
		ww := b.Width(u, gtx, false, wordSize, w) + gap
		if nameW+ww <= room || keep+ww <= room && w != word {
			fit = w
			break
		}
	}
	b.fits[k] = fit
	return fit
}

type ovTileMove struct {
	x, y, w, h OvSpring
	moving     bool
	seen       int
}

func (b *OvBoard) move(u *WindowView, s *OvShown, shift bool, dt time.Duration, now time.Time) {
	if b.moves == nil {
		b.moves = map[core.ID]*ovTileMove{}
	}
	m, ok := b.moves[s.It.PaneID]
	still := u.ReduceMotion() || uiview.StillFrames || b.away
	arrives := !ok || m.seen != b.built-1 && m.seen != b.built
	if !ok {
		m = &ovTileMove{}
		b.moves[s.It.PaneID] = m
	}
	m.seen = b.built
	r := s.Rect
	at := func(r image.Rectangle) {
		m.x, m.y = OvSpring{X: float64(r.Min.X)}, OvSpring{X: float64(r.Min.Y)}
		m.w, m.h = OvSpring{X: float64(r.Dx())}, OvSpring{X: float64(r.Dy())}
	}
	switch {
	case arrives || still || !shift && !m.moving:
		at(r)
		m.moving = false
		return
	}
	x := m.x.Step(float64(r.Min.X), dt, OvStepFor)
	y := m.y.Step(float64(r.Min.Y), dt, OvStepFor)
	w := m.w.Step(float64(r.Dx()), dt, OvStepFor)
	h := m.h.Step(float64(r.Dy()), dt, OvStepFor)
	m.moving = x || y || w || h
	if m.moving {
		u.WakeAt(now)
	}
	s.Rect.Min = image.Pt(int(math.Round(m.x.X)), int(math.Round(m.y.X)))
	s.Rect.Max = s.Rect.Min.Add(image.Pt(int(math.Round(m.w.X)), int(math.Round(m.h.X))))
}

type ovTileW struct {
	headB                          *OvBoard
	headS                          *OvShown
	afterW                         layout.Widget
	click                          widget.Clickable
	menu                           menus.Menu
	undo                           widget.Clickable
	row                            RowState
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

func (b *OvBoard) tileW(id core.ID) *ovTileW {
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

func (b *OvBoard) tiles() int {
	n := 0
	for i := range b.Shown {
		if !b.Shown[i].Gap {
			n++
		}
	}
	return n
}

func (b *OvBoard) Find(id core.ID) (int, bool) {
	for i := range b.Shown {
		if b.Shown[i].It.PaneID == id && !b.Shown[i].Gap {
			return i, true
		}
	}
	return 0, false
}

func (b *OvBoard) input(u *WindowView, gtx layout.Context) {
	f := u.OverviewFilter()
	u.TreeFilterInput(gtx, f, uiview.TreeFilterNav{
		Step: func(d int) { b.step(u, d) },
		Open: func() { b.openSelected(u, &u.Overview) },
	})
	if f.Active() {
		u.Overview.Arrival.Touch(gtx.Now)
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
		u.Overview.Arrival.Touch(gtx.Now)
		view := e.Position.Round()
		at := e.Position.Add(f32.Pt(float32(b.scroll.X), float32(b.scroll.Y)))
		switch e.Kind {
		case pointer.Scroll:
			b.scroll = b.scroll.Add(image.Pt(int(e.Scroll.X), int(e.Scroll.Y)))
			b.clampScroll()
		case pointer.Press:
			u.SetFocusArea(uiview.AreaOverview)
			b.drag = ovTileDrag{}
			if e.Buttons != pointer.ButtonPrimary || !view.In(b.GridR) {
				break
			}
			if i, ok := b.tileAt(at.Round()); ok {
				b.drag = ovTileDrag{id: b.Shown[i].It.PaneID, from: at, at: at}
			}
		case pointer.Drag:
			if b.drag.id == "" {
				break
			}
			b.drag.at = at
			if d := at.Sub(b.drag.from); !b.drag.moving && max(absInt(int(d.X)), absInt(int(d.Y))) > gtx.Dp(5) {
				b.drag.moving = true
			}
			u.WakeAt(gtx.Now)
		case pointer.Release:
			if b.drag.moving {
				b.drop(u, &u.Overview)
				b.drag.dropped = true
			}
			b.drag.id, b.drag.moving = "", false
		case pointer.Cancel:
			b.drag = ovTileDrag{}
		}
	}
}

func (b *OvBoard) gutterInput(u *WindowView, gtx layout.Context) {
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
				u.Overview.Arrival.Touch(gtx.Now)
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
				u.Overview.Arrival.Touch(gtx.Now)
				if !b.gut.on || b.gut.let || b.gut.key != k {
					break
				}
				g := &b.gut
				d := int(math.Round(float64(along - g.from)))
				if k.edge() {
					g.now = append(g.now[:0], min(max(g.sizes[0]+d, g.least), g.most))
					u.WakeAt(gtx.Now)
					break
				}
				pair := g.sizes[k.i] + g.sizes[k.i+1]
				a := min(max(g.sizes[k.i]+d, g.least), pair-g.least)
				g.now = append(g.now[:0], g.sizes...)
				g.now[k.i], g.now[k.i+1] = a, pair-a
				u.WakeAt(gtx.Now)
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

func (b *OvBoard) gutterList(k ovGutterKey) []int {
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

func (b *OvBoard) pressGutter(u *WindowView, gtx layout.Context, k ovGutterKey, along float32) {
	list := b.gutterList(k)
	if !k.edge() && k.i+1 >= len(list) {
		return
	}
	was, ok := u.State().Overview.GridOf(b.Shape)
	if !ok {
		was = core.OverviewGrid{Shape: b.Shape}
	}
	least := b.minW
	if k.down() {
		least = b.minH
	}
	most := 0
	if k.edge() {
		least, most = b.edgeBounds(k)
	}
	b.gut = ovGutterDrag{key: k, shape: b.Shape, from: along, sizes: slices.Clone(list), now: slices.Clone(list), least: least, most: most, was: was, on: true}
}

func (b *OvBoard) edgeBounds(k ovGutterKey) (least, most int) {
	if k.kind == "bottom" {
		n := len(b.perRow)
		return n*b.minH + (n-1)*b.Gap, b.Room.Dy()
	}
	return b.GridCols*b.minW + (b.GridCols-1)*b.Gap, b.Room.Dx()
}

func permille(part, whole int) int {
	return min(max(int(math.Round(float64(part)*1000/float64(max(whole, 1)))), 1), 1000)
}

func (b *OvBoard) letGutter(u *WindowView) {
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
		grid.Width, name = permille(g.now[0], b.Room.Dx()), "Resize the Tiles"
	case "bottom":
		grid.Height, name = permille(g.now[0], b.Room.Dy()), "Resize the Tiles"
	default:
		grid.Cols = w
	}
	u.Overview.Undo.push(u, name, core.SetOverviewGrid{Grid: g.was})
	u.Sink().Push(core.SetOverviewGrid{Grid: grid})
	g.let, g.letAt = true, b.built
}

func (b *OvBoard) evenGutter(u *WindowView, k ovGutterKey) {
	was, ok := u.State().Overview.GridOf(b.Shape)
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
	u.Overview.Undo.push(u, name, core.SetOverviewGrid{Grid: was})
	u.Sink().Push(core.SetOverviewGrid{Grid: grid})
	u.State().Overview.Grids = slices.DeleteFunc(slices.Clone(u.State().Overview.Grids), func(g core.OverviewGrid) bool { return g.Shape == was.Shape })
	if grid.Rows != nil || grid.Cols != nil || grid.Width != 0 || grid.Height != 0 {
		u.State().Overview.Grids = append(u.State().Overview.Grids, grid)
	}
}

func (b *OvBoard) splitOf(g core.OverviewGrid, k ovGutterKey) []int {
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

func (b *OvBoard) tileAt(p image.Point) (int, bool) {
	for i := range b.Cells {
		if s := &b.Shown[i]; !s.Gap && p.In(s.Rect) {
			return i, true
		}
	}
	return 0, false
}

func (b *OvBoard) build(u *WindowView, gtx layout.Context, v *OverviewView, size image.Point) {
	f := u.OverviewFilter()
	filtering := f.Active()
	if filtering {
		v.match.sync(f.Query())
	}
	b.Shown, b.hidden = b.Shown[:0], b.hidden[:0]
	b.Found, b.shells, b.shellsRunning, b.shellsFailed = 0, 0, 0, 0
	b.built++
	b.away = b.drawnAt+1 != u.FrameN()
	b.drawnAt = u.FrameN()
	if b.away {
		b.gut = ovGutterDrag{}
	}
	if b.built%600 == 0 {
		b.prune(u)
	}
	if b.away && len(b.restedAt) > 0 {
		clear(b.restedAt)
	}
	o := &u.State().Overview
	shell := func(s *OvShown) bool {
		if s.Agent != nil || s.pane == nil || s.pane.Kind != core.PaneShell {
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
	match := func(s *OvShown) bool {
		if !filtering {
			return false
		}
		marks, ok := v.match.match(s.Space.Name, s.wt.DisplayName(), s.Title)
		s.marks = marks
		if ok {
			b.Found++
		} else {
			s.marks = agentMarks{title: []int{-1}}
		}
		return ok
	}
	cell := func(id core.ID) {
		s := OvShown{It: OvItem{PaneID: id}}
		if !u.OvResolve(&s) {
			s.Gap = true
			b.Shown = append(b.Shown, s)
			return
		}
		if !o.ShowsSpace(s.Space.ID) || shell(&s) {
			return
		}
		if slices.Contains(o.Hidden, id) {
			b.hidden = append(b.hidden, id)
			return
		}
		s.rested = !u.State().BoardLive(s.pane)
		switch {
		case s.rested:
			b.notedRested(id, gtx.Now)
		case b.restedAt != nil:
			delete(b.restedAt, id)
		}
		b.noteShell(&s)
		match(&s)
		b.Shown = append(b.Shown, s)
	}
	for i := range u.State().Spaces {
		sp := &u.State().Spaces[i]
		if col := o.ColumnOf(sp.ID); col != nil && o.ShowsSpace(sp.ID) {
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
	b.Cells = len(b.Shown)
	b.resting = 0
	for i := range u.State().Spaces {
		sp := &u.State().Spaces[i]
		if col := o.ColumnOf(sp.ID); col != nil && o.ShowsSpace(sp.ID) {
			for _, id := range col.Panes {
				if p, ok := b.placeOf(u, id); ok && p.agent != nil && !slices.Contains(col.Tiles, id) {
					b.resting++
				}
			}
		}
	}
	b.Area = image.Pt(size.X, size.Y-v.BarPx-u.ovHintPx(gtx))
	b.reserve = 0
	if !u.OverviewInside() && len(v.deckNow) > 0 {
		b.reserve = gtx.Dp(ovStackH + ovStackFoot + 14)
	}
	b.pickWorktree(u, v)
	b.settleSelection(u, filtering)
	b.place(u, gtx)
	if b.reveal {
		b.reveal = false
		if b.revealSelected(u.State().Overview.Selected) {
			b.place(u, gtx)
		}
	}
	b.cellsWere = b.Cells
}

func (b *OvBoard) prune(u *WindowView) {
	for id, m := range b.moves {
		if m.seen < b.built-1 {
			delete(b.moves, id)
		}
	}
	for id, w := range b.w {
		if _, _, _, ok := u.State().Pane(id); ok || w.menu.Area.Active() {
			continue
		}
		delete(b.w, id)
	}
}

func (b *OvBoard) cancelGutter() bool {
	if !b.gut.on || b.gut.let {
		return false
	}
	b.gut = ovGutterDrag{}
	return true
}

func (s *OvShown) unmatched() bool { return len(s.marks.title) == 1 && s.marks.title[0] == -1 }

func (b *OvBoard) noteShell(s *OvShown) {
	if s.Agent != nil || s.pane.Running.None() {
		return
	}
	argv := s.pane.Running.Argv
	if w := b.tileW(s.It.PaneID); len(argv) > 0 && (len(w.shellRan) != len(argv) || &w.shellRan[0] != &argv[0]) {
		w.shellArgv, w.shellRan = strings.Join(argv, " "), argv
	}
}

func GridCols(n, w, h, gap, minW, minH int, read func(tw, th int) int) int {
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

func (b *OvBoard) place(u *WindowView, gtx layout.Context) {
	o := &u.State().Overview
	b.Zoom, b.pct = 1, sizePct(o)
	if !o.Fit {
		b.Zoom = float32(b.pct) / 100
	}
	tp := &u.Term
	tp.Measure(u, gtx)
	b.RowPx = float32(gtx.Dp(ovTermRow)) * b.Zoom
	b.ChromeH = gtx.Dp(ovTileHead) + gtx.Dp(ovTermPadTop) + gtx.Dp(ovTermPadBot)
	cellW := float32(tp.CellW) * b.RowPx / float32(max(tp.CellH, 1))
	b.termPadX = gtx.Dp(ovTermPadX)
	minW := max(int(math.Ceil(float64(ovMinCols*cellW)))+2*b.termPadX, gtx.Dp(ovTileMinW))
	minH := b.ChromeH + int(math.Ceil(float64(ovMinRows*b.RowPx)))
	side, gap := gtx.Dp(ovBoardSide), gtx.Dp(ovGridGap)
	bottom := b.Area.Y - b.reserve
	top := gtx.Dp(ovBoardTop)
	room := image.Rect(side, top, b.Area.X-side, bottom-top)
	b.GridR = image.Rect(0, 0, b.Area.X, bottom)
	b.Room, b.Gap = room, gap
	padX2 := 2 * b.termPadX
	b.minW, b.minH = minW, minH
	cell, across, down := b.sizeCell(room, gap, cellW)
	b.capped = !o.Fit && b.Cells <= across*down
	if b.capped {
		b.GridCols = max(min(b.Cells, across), 1)
	} else {
		b.GridCols = GridCols(b.Cells, room.Dx(), room.Dy(), gap, minW, minH, func(tw, th int) int {
			cols := min(int(float32(tw-padX2)/cellW), ovReadCols)
			rows := min(int(float32(th-b.ChromeH)/b.RowPx), ovReadRows)
			return cols * rows
		})
	}
	b.perRow = gridShape(b.Cells, b.GridCols, b.perRow)
	if name := shapeName(b.perRow); name != b.Shape {
		b.Shape = name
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
	shift := !b.away && b.Cells != b.cellsWere
	b.gutters = b.gutters[:0]
	y, at := room.Min.Y, 0
	for r, k := range b.perRow {
		ws := b.colWs
		x := room.Min.X
		for c := range k {
			s := &b.Shown[at]
			s.row = r
			s.Rect = image.Rect(x, y, x+ws[c], y+b.rowHs[r])
			if !s.Gap {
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
	if b.capped && b.Cells > 0 {
		b.gutters = append(b.gutters,
			ovGutter{key: ovGutterKey{"right", 0}, rect: image.Rect(split.Max.X, split.Min.Y, min(split.Max.X+gap, b.GridR.Max.X), split.Max.Y)},
			ovGutter{key: ovGutterKey{"bottom", 0}, rect: image.Rect(split.Min.X, split.Max.Y, split.Max.X, min(split.Max.Y+gap, b.GridR.Max.Y))})
	}
	for k, w := range b.gutW {
		if w.hover && !slices.ContainsFunc(b.gutters, func(g ovGutter) bool { return g.key == k }) {
			w.hover = false
		}
	}
	content := max(y-gap+b.GridR.Max.Y-room.Max.Y, 0)
	b.size = image.Pt(b.Area.X, max(content, b.GridR.Dy()))
	b.clampScroll()
}

func (b *OvBoard) cappedArea(u *WindowView, room image.Rectangle, cell image.Point) image.Rectangle {
	rows := len(b.perRow)
	w := b.GridCols*(cell.X+b.Gap) - b.Gap
	h := rows*(cell.Y+b.Gap) - b.Gap
	if g, ok := u.State().Overview.GridOf(b.Shape); ok {
		if g.Width > 0 {
			w = g.Width * room.Dx() / 1000
		}
		if g.Height > 0 {
			h = g.Height * room.Dy() / 1000
		}
	}
	if d := &b.gut; d.on && d.shape == b.Shape && d.key.edge() && len(d.now) == 1 {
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

func (b *OvBoard) sizeCell(room image.Rectangle, gap int, cellW float32) (cell image.Point, across, down int) {
	w := b.pct*(room.Dx()+gap)/200 - gap
	h := b.pct*(room.Dy()+gap)/200 - gap
	readW := int(math.Ceil(float64(ovReadCols*cellW))) + 2*b.termPadX
	readH := b.ChromeH + int(math.Ceil(float64(ovReadRows*b.RowPx)))
	if w > readW && h > readH {
		w, h = readW, readH
	}
	w, h = max(w, b.minW), max(h, b.minH)
	if 2*b.minW+gap > room.Dx() {
		w = room.Dx()
	}
	return image.Pt(w, h), max((room.Dx()+gap)/(w+gap), 1), max((room.Dy()+gap)/(h+gap), 1)
}

func (b *OvBoard) PadX() int { return b.termPadX }

func (b *OvBoard) splitGrid(u *WindowView, room image.Rectangle, gap, minW, minH int) {
	g, _ := u.State().Overview.GridOf(b.Shape)
	rows, cols := g.Rows, g.Cols
	if d := &b.gut; d.on {
		switch {
		case d.shape != b.Shape || d.let && b.built > d.letAt+1:
			b.gut = ovGutterDrag{}
		case d.key.edge():
		case d.key.kind == "rows":
			rows = d.now
		default:
			cols = d.now
		}
	}
	n := len(b.perRow)
	b.rowHs = Spread(max(room.Dy(), n*minH+(n-1)*gap), n, gap, rows, minH, b.rowHs)
	b.colWs = Spread(room.Dx(), b.GridCols, gap, cols, minW, b.colWs)
}

func (b *OvBoard) columnBottom(top, gap, col int) int {
	y := top
	for r, k := range b.perRow {
		if k < b.GridCols && k <= col {
			break
		}
		if r > 0 {
			y += gap
		}
		y += b.rowHs[r]
	}
	return y
}

func Spread(total, n, gap int, weights []int, least int, out []int) []int {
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

func (b *OvBoard) clampScroll() {
	b.scroll.X = 0
	b.scroll.Y = min(max(b.scroll.Y, 0), max(b.size.Y-b.GridR.Dy(), 0))
}

func (b *OvBoard) settleSelection(u *WindowView, filtering bool) {
	if u.PanelInOverview() || b.rowsCard(u) {
		return
	}
	sel := u.State().Overview.Selected
	if filtering {
		if i, ok := b.Find(sel); ok && !b.Shown[i].unmatched() {
			return
		}
		for i := range b.Shown {
			if s := &b.Shown[i]; !s.Gap && !s.unmatched() {
				b.SelectTile(u, s.It.PaneID)
				return
			}
		}
		return
	}
	if _, ok := b.Find(sel); ok {
		return
	}
	for i := range b.Shown {
		if s := &b.Shown[i]; !s.Gap {
			b.settleOn(u, s.It.PaneID)
			return
		}
	}
}

func (b *OvBoard) onStack(u *WindowView) bool {
	if b.stackSel && (u.State().Overview.Selected != b.stackOf || !u.Overview.stack.shows(u, &u.Overview)) {
		b.stackSel = false
	}
	return b.stackSel
}

func (b *OvBoard) selectStack(u *WindowView) {
	b.stackSel, b.stackOf = true, u.State().Overview.Selected
}

func (b *OvBoard) SelectTile(u *WindowView, id core.ID) { b.selectAs(u, id, false) }

func (b *OvBoard) settleOn(u *WindowView, id core.ID) { b.selectAs(u, id, true) }

func (b *OvBoard) selectAs(u *WindowView, id core.ID, settled bool) {
	b.stackSel = false
	if u.State().Overview.Selected != id {
		u.Sink().Push(core.SelectInOverview{PaneID: id, Settled: settled})
		u.State().Overview.Selected = id
	}
	b.reveal = true
}

func sizePct(o *core.Overview) int {
	if o.Zoom == 0 {
		return 100
	}
	return min(max(o.Zoom, core.MinOverviewZoom), core.MaxOverviewZoom)
}

func (b *OvBoard) zoomBy(u *WindowView, steps int) {
	b.setSize(u, (sizePct(&u.State().Overview)/ovZoomStep+steps)*ovZoomStep, false)
}

func (b *OvBoard) actualSize(u *WindowView) { b.setSize(u, 100, false) }

func (b *OvBoard) setSize(u *WindowView, pct int, fit bool) {
	pct = min(max(pct, core.MinOverviewZoom), core.MaxOverviewZoom)
	if pct == 100 {
		pct = 0
	}
	o := &u.State().Overview
	if o.Zoom == pct && o.Fit == fit {
		return
	}
	u.Sink().Push(core.SetOverviewSize{Percent: pct, Fit: fit})
	o.Zoom, o.Fit, o.Grids = pct, fit, nil
	b.gut = ovGutterDrag{}
	b.reveal = true
}

func (b *OvBoard) pinchInput(u *WindowView, gtx layout.Context) {
	if u.Pinch() == nil {
		return
	}
	m := u.Pinch()()
	if m == 0 || u.OverviewInside() {
		return
	}
	u.Overview.Arrival.Touch(gtx.Now)
	b.pinchRest += float64(m)
	was := sizePct(&u.State().Overview)
	pct := int(math.Round(float64(was)*(1+b.pinchRest)/ovZoomStep)) * ovZoomStep
	if pct == was {
		return
	}
	b.pinchRest = 0
	b.setSize(u, pct, false)
}

var vimArrows = map[key.Name]key.Name{"H": key.NameLeftArrow, "J": key.NameDownArrow, "K": key.NameUpArrow, "L": key.NameRightArrow}

func (b *OvBoard) key(u *WindowView, v *OverviewView, e key.Event) bool {
	f := u.OverviewFilter()
	if u.VimOn() && e.Modifiers&^key.ModShift == 0 && !f.Active() {
		if e.Name == "/" && e.Modifiers == 0 {
			f.Show()
			return true
		}
		if arrow, ok := vimArrows[e.Name]; ok && e.Modifiers == 0 {
			e.Name = arrow
		}
	}
	if n := uiview.FieldDigit(e, ""); n > 0 && e.Modifiers == 0 && !f.Active() {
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
		if !b.vertical(u, 1) && u.Overview.stack.shows(u, &u.Overview) {
			b.selectStack(u)
		}
	default:
		return false
	}
	return true
}

func (b *OvBoard) fromStack(u *WindowView) {
	b.stackSel = false
	mid := b.Area.X / 2
	if i, ok := b.nearestInRow(len(b.perRow)-1, mid); ok {
		b.SelectTile(u, b.Shown[i].It.PaneID)
	}
}

func (b *OvBoard) nearestInRow(row, x int) (int, bool) {
	best, dist := -1, 0
	for i := range b.Cells {
		s := &b.Shown[i]
		if s.row != row || s.Gap || s.unmatched() {
			continue
		}
		if d := absInt((s.Rect.Min.X+s.Rect.Max.X)/2 - x); best < 0 || d < dist {
			best, dist = i, d
		}
	}
	return best, best >= 0
}

func (b *OvBoard) step(u *WindowView, d int) bool {
	at, ok := b.Find(u.State().Overview.Selected)
	if !ok {
		at = -d
	}
	for i := at + d; i >= 0 && i < len(b.Shown); i += d {
		if s := &b.Shown[i]; !s.Gap && !s.unmatched() {
			b.SelectTile(u, s.It.PaneID)
			return true
		}
	}
	return false
}

func (b *OvBoard) vertical(u *WindowView, d int) bool {
	if u.OverviewFilter().Active() {
		return b.step(u, d)
	}
	at, ok := b.Find(u.State().Overview.Selected)
	if !ok {
		return false
	}
	s := &b.Shown[at]
	x := (s.Rect.Min.X + s.Rect.Max.X) / 2
	if i, ok := b.nearestInRow(s.row+d, x); ok {
		b.SelectTile(u, b.Shown[i].It.PaneID)
		return true
	}
	return d < 0
}

func (b *OvBoard) across(u *WindowView, d int) bool {
	at, ok := b.Find(u.State().Overview.Selected)
	if !ok {
		return false
	}
	s := &b.Shown[at]
	for i := at + d; i >= 0 && i < b.Cells && b.Shown[i].row == s.row; i += d {
		if o := &b.Shown[i]; !o.Gap && !o.unmatched() {
			b.SelectTile(u, o.It.PaneID)
			return true
		}
	}
	return false
}

func (b *OvBoard) panelRight(u *WindowView) bool {
	return u.OverviewPanelRight()
}

func (b *OvBoard) openSelected(u *WindowView, v *OverviewView) {
	if b.onStack(u) {
		v.stack.pickUp(u, v)
		return
	}
	if id, ok := b.selectedTile(u); ok {
		u.OverviewFilter().Close()
		v.Open(u, id)
	}
}

func (b *OvBoard) selectedTile(u *WindowView) (core.ID, bool) {
	id := u.State().Overview.Selected
	if id == "" || b.onStack(u) {
		return "", false
	}
	i, ok := b.Find(id)
	if !ok || b.Shown[i].unmatched() {
		return "", false
	}
	return id, true
}

func (v *OverviewView) openDigit(u *WindowView, n int) {
	d, ok := u.State().Overview.PaneOfDigit(n)
	if !ok || d.Deaf(u.Now()) {
		return
	}
	if u.State().InFront() == d.PaneID {
		return
	}
	v.Open(u, d.PaneID)
}

func (b *OvBoard) hide(u *WindowView, id core.ID) {
	if id == "" || id == core.CallerConcierge {
		return
	}
	show := slices.Contains(u.State().Overview.Hidden, id)
	name := "Hide"
	if show {
		name = "Show"
	}
	if s, ok := u.Overview.ShownOf(id); ok {
		name += " " + s.Title
	} else if s := (OvShown{It: OvItem{PaneID: id}}); u.OvResolve(&s) {
		name += " " + s.Title
	}
	u.Overview.Undo.push(u, name, core.HideInOverview{PaneIDs: []core.ID{id}, Show: !show})
	u.Sink().Push(core.HideInOverview{PaneIDs: []core.ID{id}, Show: show})
}

func (b *OvBoard) hints(u *WindowView, v *OverviewView, out []ovHint) []ovHint {
	if len(u.State().Agents) == 0 && len(b.Shown) == 0 {
		return append(out,
			ovHint{keys: keyWord(u.Hint(keymap.NewTab)), Does: "New agent", Id: "new", strong: true, run: func() { u.OpenOverviewNewTab() }},
			ovHint{keys: "esc", Does: "Close Overview", Id: "close", run: u.CloseOverview})
	}
	if b.onStack(u) {
		out = append(out, ovHint{keys: "return", Does: "Pick up the cards", Id: "pick-up", strong: true, run: func() { v.stack.pickUp(u, v) }})
	}
	move, find := "arrows", "type"
	if u.VimOn() {
		move, find = "hjkl", "/"
	}
	out = append(out,
		ovHint{keys: move, Does: "Move", Id: "move"},
		ovHint{keys: "space", Does: "Quick look", Id: "look", run: func() { v.Look.toggle(u, v, u.State().Overview.Selected) }})
	if _, ok := b.selectedTile(u); ok {
		out = append(out, ovHint{keys: "return", Does: "Open", Id: "open", run: func() { b.openSelected(u, v) }})
	}
	out = append(out,
		ovHint{keys: find, Does: "Find", Id: "find", run: func() { u.OverviewFilter().Show() }},
		ovHint{keys: b.sizeKeys(u), Does: "Size", Id: "size"})
	return append(out, ovHint{keys: "esc", Does: "Close Overview", Id: "close", run: u.CloseOverview})
}

func (b *OvBoard) sizeKeys(u *WindowView) string {
	in, out := u.Hint(keymap.OverviewZoomIn), u.Hint(keymap.OverviewZoomOut)
	if b.sizeIn != in || b.sizeOut != out || b.sizeWords == "" {
		b.sizeIn, b.sizeOut, b.sizeWords = in, out, keyWord(in)+" "+keyWord(out)
	}
	return b.sizeWords
}

func (b *OvBoard) layout(u *WindowView, gtx layout.Context, v *OverviewView) {
	defer func() { b.panelHover = "" }()
	size := gtx.Constraints.Max
	if v.Deck.RootFocus && u.Modal() == "" {
		v.Deck.RootFocus = false
		gtx.Execute(key.FocusCmd{Tag: u.RootFocusTag()})
	}
	if len(b.Shown) == 0 && len(b.hidden) == 0 && b.resting == 0 {
		b.empty(u, gtx)
		return
	}
	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
	event.Op(gtx.Ops, &b.tag)
	kit.LabelledBox("overview:board", func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{Size: size} })(gtx)
	if b.Cells == 0 {
		b.quiet(u, gtx)
	}
	func() {
		defer clip.Rect(b.GridR).Push(gtx.Ops).Pop()
		defer op.Offset(image.Pt(-b.scroll.X, -b.scroll.Y)).Push(gtx.Ops).Pop()
		sight := b.GridR.Add(b.scroll)
		for i := range b.Cells {
			s := &b.Shown[i]
			if s.It.PaneID == b.drag.id && b.drag.moving {
				continue
			}
			if !s.Rect.Overlaps(sight) {
				if w := b.tileW(s.It.PaneID); !w.menu.Area.Active() {
					continue
				}
			}
			b.tile(u, gtx, v, s)
		}
		for i := range b.gutters {
			b.gutter(u, gtx, &b.gutters[i])
		}
	}()
	if b.size.Y > b.GridR.Dy() {
		x := b.Room.Max.X + (gtx.Dp(ovBoardSide)+gtx.Dp(ovScrollBar))/2
		if b.scroll.Y != b.barScroll {
			b.barAt, b.barScroll = gtx.Now, b.scroll.Y
		}
		scrollCues(gtx, image.Rect(b.Room.Min.X, b.GridR.Min.Y, x, b.GridR.Max.Y), b.scroll.Y, b.size.Y, "overview-grid", barAlpha(u, gtx.Now, b.barAt))
	}
	if b.drag.moving {
		if i, ok := b.Find(b.drag.id); ok {
			s := b.Shown[i]
			d := b.drag.at.Sub(b.drag.from)
			s.Rect = s.Rect.Add(image.Pt(int(d.X), int(d.Y)))
			func() {
				defer op.Offset(image.Pt(-b.scroll.X, -b.scroll.Y)).Push(gtx.Ops).Pop()
				defer paint.PushOpacity(gtx.Ops, 0.92).Pop()
				b.tile(u, gtx, v, &s)
			}()
		}
	}
}

func (b *OvBoard) gutter(u *WindowView, gtx layout.Context, g *ovGutter) {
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
		kit.LabelledBox(w.label, menus.Nothing)(gtx)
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
	kit.FillRoundRectAt(gtx, bar, ink, thick/2)
}

func (b *OvBoard) quiet(u *WindowView, gtx layout.Context) {
	defer op.Offset(b.GridR.Min).Push(gtx.Ops).Pop()
	gtx.Constraints = layout.Exact(b.GridR.Size())
	layout.Center.Layout(gtx, u.Area("overview:quiet", u.Label(theme.FontUI, theme.TextSizeTitle, theme.TextDim, "Nothing works or waits for you").Layout))
}

func (b *OvBoard) revealSelected(id core.ID) bool {
	i, ok := b.Find(id)
	if !ok {
		return false
	}
	r := b.Shown[i].Rect
	was := b.scroll.Y
	switch {
	case r.Min.Y < b.scroll.Y+b.GridR.Min.Y:
		b.scroll.Y = r.Min.Y - b.GridR.Min.Y - ovRevealGap
	case r.Max.Y > b.scroll.Y+b.GridR.Max.Y:
		b.scroll.Y = r.Max.Y - b.GridR.Max.Y + ovRevealGap
	}
	b.clampScroll()
	return b.scroll.Y != was
}

const ovRevealGap = 8

func (b *OvBoard) empty(u *WindowView, gtx layout.Context) {
	layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(u.Area("overview:empty", u.Label(theme.FontUIBold, theme.TextSizeDisplay, theme.Text, "No agents yet").Layout)),
			kit.Vspace(10),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.Keycap(gtx, u.Hint(keymap.NewTab)) }),
					kit.Hspace(8),
					layout.Rigid(u.Label(theme.FontUI, theme.TextSizeTitle, theme.TextDim, "starts one").Layout),
				)
			}),
		)
	})
}

func (b *OvBoard) hiddenWords() string {
	if b.hiddenN != len(b.hidden) || b.hiddenText == "" {
		b.hiddenN, b.hiddenText = len(b.hidden), fmt.Sprintf("%d hidden ▾", len(b.hidden))
	}
	return b.hiddenText
}

func (b *OvBoard) hiddenMenuOf(u *WindowView, gtx layout.Context) layout.Dimensions {
	b.hiddenMenu.Area.Activation = pointer.ButtonPrimary
	return b.hiddenMenu.LayoutLazy(u.MenusOf(), gtx, func(gtx layout.Context) layout.Dimensions {
		return u.QuietControl(gtx, &b.hiddenBtn, "overview-hidden", u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, b.hiddenWords()).Layout)
	}, func() []menus.MenuItem {
		var items []menus.MenuItem
		for _, id := range b.hidden {
			s := OvShown{It: OvItem{PaneID: id}}
			if !u.OvResolve(&s) {
				continue
			}
			items = append(items, menus.MenuItem{Id: "overview-show:" + string(id), Label: "Show " + s.Title, Action: func() { b.hide(u, id) }})
		}
		return items
	})
}

func (b *OvBoard) tile(u *WindowView, gtx layout.Context, v *OverviewView, s *OvShown) {
	r := s.Rect
	rad := gtx.Dp(ovTileR)
	if s.Gap {
		u.Strokes.Rrect(gtx, r, rad, float32(gtx.Dp(1)), theme.BorderLight)
		return
	}
	id := s.It.PaneID
	w := b.tileW(id)
	cpu := s.Agent != nil && w.row.cpuMark.Click.Clicked(gtx)
	if cpu {
		u.ShowCPUUse(string(id))
	}
	resumed := s.Agent != nil && uiview.Resumable(*s.Agent) && w.row.Resume.Clicked(gtx)
	if resumed {
		u.Sink().Push(core.ResumeInterrupted{AgentID: s.Agent.ID})
	}
	for {
		cl, ok := w.click.Update(gtx)
		if !ok {
			break
		}
		u.Overview.Arrival.Touch(gtx.Now)
		switch {
		case cl.Modifiers != 0 || b.drag.moving || b.drag.dropped:
		case cpu || resumed:
		default:
			v.Open(u, id)
		}
	}
	if w.undo.Clicked(gtx) && s.Agent != nil {
		u.Sink().Push(core.MarkUnread{AgentID: s.Agent.ID})
	}
	if _, pressed := u.PressedNow(gtx, &w.click); pressed {
		b.SelectTile(u, id)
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
	w.menu.LayoutLazy(u.MenusOf(), gtx, func(gtx layout.Context) layout.Dimensions {
		return w.click.Layout(gtx, kit.Labelled(w.labelsOf(id).tileLabel, func(gtx layout.Context) layout.Dimensions {
			b.fullTile(u, gtx, v, s, w)
			return layout.Dimensions{Size: r.Size()}
		}))
	}, func() []menus.MenuItem { return b.tileMenu(u, v, id) })
	b.ring(u, gtx, s, r.Size())
}

func (b *OvBoard) ring(u *WindowView, gtx layout.Context, s *OvShown, size image.Point) {
	rad := gtx.Dp(ovTileR)
	full := image.Rectangle{Max: size}
	switch {
	case u.State().Overview.Selected == s.It.PaneID && !u.OverviewInside() && !b.onStack(u) && !u.Look().Focus:
		ink := theme.Accent
		if u.FocusArea() != uiview.AreaOverview {
			ink = theme.TextFaint
		}
		u.Strokes.Rrect(gtx, full.Inset(-gtx.Dp(3)), rad+gtx.Dp(3), float32(gtx.Dp(4)), theme.Mix(theme.Bg, ink, 0.28))
		u.Strokes.Rrect(gtx, full.Inset(-1), rad+1, float32(gtx.Dp(2)), ink)
		kit.LabelledBox("overview-selected:"+string(s.It.PaneID), menus.Nothing)(gtx)
	case s.It.PaneID == b.panelHover && !u.OverviewInside():
		b.panelRing(u, gtx, s, size)
	case OvHeadAsks(u, s):
		u.Strokes.Rrect(gtx, full, rad, float32(gtx.Dp(1)), theme.Mix(theme.Border, theme.StatusColor(core.Blocked), 0.5))
	default:
		u.Strokes.Rrect(gtx, full, rad, float32(gtx.Dp(1)), theme.Border)
	}
	b.flashRing(u, gtx, s, size)
}

func (b *OvBoard) flashAt(u *WindowView, pane core.ID) {
	b.flash, b.flashFrom = pane, u.Now()
	u.WakeAt(u.Now())
}

func (b *OvBoard) flashRing(u *WindowView, gtx layout.Context, s *OvShown, size image.Point) {
	if b.flash != s.It.PaneID {
		return
	}
	t := gtx.Now.Sub(b.flashFrom)
	if t >= ovFlashFor || t < 0 {
		b.flash = ""
		return
	}
	u.WakeAt(gtx.Now)
	rad := gtx.Dp(ovTileR)
	a := 1 - float32(t)/float32(ovFlashFor)
	func() {
		defer paint.PushOpacity(gtx.Ops, a).Pop()
		u.Strokes.Rrect(gtx, image.Rectangle{Max: size}.Inset(-1), rad+1, float32(gtx.Dp(2)), theme.Accent)
	}()
	kit.LabelledBox("overview-flash:"+string(s.It.PaneID), menus.Nothing)(gtx)
}

func (b *OvBoard) fullTile(u *WindowView, gtx layout.Context, v *OverviewView, s *OvShown, w *ovTileW) {
	size := gtx.Constraints.Max
	rad := gtx.Dp(ovTileR)
	headH := gtx.Dp(ovTileHead)
	sc := theme.TerminalOf(u.TerminalModeNow())
	headFill := theme.Surface
	if OvHeadAsks(u, s) {
		headFill = theme.BlockedTint
	}
	kit.FillRoundRectAt(gtx, image.Rectangle{Max: size}, sc.BG, rad)
	kit.FillRoundRectAt(gtx, image.Rect(0, 0, size.X, headH), headFill, rad)
	kit.FillRectAt(gtx, image.Rect(0, headH-rad, size.X, headH), headFill)
	kit.FillRectAt(gtx, image.Rect(0, headH, size.X, headH+1), theme.Border)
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
				kit.Vspace(4),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					now, ink := b.nowLine(u, s, gtx.Now)
					return layout.Inset{Left: 14}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						l := u.Label(theme.FontUI, theme.TextSizeSmall, ink, now)
						l.MaxLines = 1
						return u.Area(w.labelsOf(s.It.PaneID).nowLabel, l.Layout)(gtx)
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

func ovAgentRow(s *OvShown) bool {
	return s.Agent != nil && s.It.PaneID != core.CallerConcierge
}

func OvHeadAsks(u *WindowView, s *OvShown) bool {
	if ovAgentRow(s) {
		return u.State().AgentStatus(s.Agent) == core.Blocked
	}
	return s.It.Turn.Kind == core.TurnAsk
}

func (b *OvBoard) agentLinesOn(u *WindowView, s *OvShown, st *RowState) agentLinesOf {
	space := ""
	if u.ovSeveralSpaces() && s.Space != nil {
		space = s.Space.Name
	}
	branch := ""
	if s.wt != nil {
		branch = uiview.AgentBranch(*s.wt)
	}
	sp := s.Space
	if sp == nil {
		sp = &core.Space{}
	}
	a := agentLinesOf{r: agentRow{Agent: s.Agent, Space: sp, branch: branch, marks: s.marks}, st: st, space: space, said: freshSaid(u.State(), s.Agent)}
	if u.State().Settings.UsagePrefs().Shares {
		a.share = u.State().WeeklyShare(core.UsageByAgent, s.Agent.ID, u.Now()).Percent
		a.shareCol = a.share >= core.UsageShareNotable
	}
	a.shareCol = a.shareCol || u.agentLimitAccount(s.Agent) != ""
	return a
}

func (b *OvBoard) agentHead(u *WindowView, gtx layout.Context, s *OvShown, w *ovTileW) layout.Dimensions {
	id := s.It.PaneID
	a := b.agentLinesOn(u, s, &w.row)
	w.headB, w.headS = b, s
	if w.afterW == nil {
		w.afterW = func(gtx layout.Context) layout.Dimensions { return w.afterSigns(u, gtx) }
	}
	a.after = w.afterW
	lines := u.agentLinesFor(a)
	dims := layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: theme.Pad, Right: theme.Pad}.Layout(gtx, lines.title)
		}),
		kit.Vspace(4),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if lines.under != nil {
				return lines.under(gtx)
			}
			if s.Agent.Status != core.Working {
				return layout.Dimensions{}
			}
			now, ink := b.nowLine(u, s, gtx.Now)
			return agentNowLine(u, gtx, w.labelsOf(id).nowLabel, now, ink)
		}),
	)
	u.agentSignsTips(gtx, lines.signs, dims.Size)
	return dims
}

func (w *ovTileW) afterSigns(u *WindowView, gtx layout.Context) layout.Dimensions {
	b, s := w.headB, w.headS
	id := s.It.PaneID
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if !s.rested {
				return layout.Dimensions{}
			}
			word := b.restedWord(u, id, gtx.Now)
			return layout.Inset{Left: 6}.Layout(gtx, kit.LabelledBox(w.labelsOf(id).word.labelOf(word), u.Label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, word).Layout))
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if !s.rested || s.Agent.Status != core.Idle {
				return layout.Dimensions{}
			}
			return layout.Inset{Left: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.SmallButton(gtx, &w.undo, w.labelsOf(id).undoLabel, "Undo", false)
			})
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return digitBox(u, gtx, id, ovTileLook.digit) }),
	)
}

func agentNowLine(u *WindowView, gtx layout.Context, label, now string, ink kit.Colour) layout.Dimensions {
	return layout.Inset{Left: theme.Pad + theme.Dot + theme.Pad, Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min = image.Point{}
		l := u.Label(theme.FontUI, theme.TextSizeNote, ink, now)
		l.MaxLines = 1
		return u.Area(label, l.Layout)(gtx)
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
	s                 *OvShown
	look              ovHeadLook
	st                *RowState
	word              string
	ink               kit.Colour
	labels            *ovWordLabel
	name              string
	face              font.Font
	title             layout.Widget
	lead              layout.Widget
	where, whereLabel string
	before, after     layout.Widget
}

func (b *OvBoard) nameRow(u *WindowView, gtx layout.Context, v *OverviewView, s *OvShown, w *ovTileW) layout.Dimensions {
	word, ink := tileWord(u, s, gtx.Now)
	word = signedWord(s, word)
	h := ovHeadRow{s: s, look: ovTileLook, st: &w.row, ink: ink}
	if s.rested {
		word, h.ink = b.restedWord(u, s.It.PaneID, gtx.Now), theme.TextDim
		if wd, c, ok := shellWord(s.pane); ok && s.Agent == nil {
			word, h.ink = wd, c
		}
		if s.Agent != nil && s.Agent.Status == core.Idle {
			h.after = func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.SmallButton(gtx, &w.undo, w.labelsOf(s.It.PaneID).undoLabel, "Undo", false)
				})
			}
		}
	}
	h.word, h.labels = word, &w.labelsOf(s.It.PaneID).word
	if !s.rested && conciergeCardWidens(u, s) {
		h.before = func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.Caution(gtx, "tile-word:"+string(s.It.PaneID), kit.CautionSizeSmall)
			})
		}
	}
	return b.headRow(u, gtx, h)
}

func conciergeCardWidens(u *WindowView, s *OvShown) bool {
	if s.Agent != nil || s.It.PaneID != core.CallerConcierge || s.It.Turn.Kind != core.TurnAsk {
		return false
	}
	c, ok := u.State().CardOf(core.CallerConcierge)
	return ok && c.Open() && u.State().CardWidens(c)
}

func signedWord(s *OvShown, word string) string {
	if s.Agent != nil && s.It.PaneID != core.CallerConcierge {
		word, _, _ = strings.Cut(word, " · ")
	}
	return word
}

func (b *OvBoard) headRow(u *WindowView, gtx layout.Context, h ovHeadRow) layout.Dimensions {
	s, word := h.s, h.word
	signed := s.Agent != nil && s.It.PaneID != core.CallerConcierge
	room := gtx.Constraints.Max.X - gtx.Dp(7+h.look.dotGap)
	if _, ok := u.State().Overview.DigitOf(s.It.PaneID); ok {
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
		signs = agentSignsOf{st: h.st, ag: s.Agent, shown: s.status()}
		signs.limitAccount = u.agentLimitAccount(s.Agent)
		if u.State().Settings.UsagePrefs().Shares {
			signs.share = u.State().WeeklyShare(core.UsageByAgent, s.Agent.ID, u.Now()).Percent
			signs.shareCol = signs.share >= core.UsageShareNotable
		}
		signs.shareCol = signs.shareCol || signs.limitAccount != ""
		signsCall, signsDims = measure(func(gtx layout.Context) layout.Dimensions { return u.agentSigns(gtx, signs) })
		room -= signsDims.Size.X
	}
	name := h.name
	if name == "" {
		name = s.Title
	}
	nameW := func(text string) int {
		if h.face != (font.Font{}) {
			return b.widthIn(u, gtx, h.face, h.look.name, text)
		}
		return b.Width(u, gtx, true, h.look.name, text)
	}
	word = b.fitWord(u, gtx, name, h.face, h.look.name, h.look.word, word, room)
	space := ""
	if u.ovSeveralSpaces() && s.Space != nil {
		space = b.tileW(s.It.PaneID).spaceOf(s.Space.Name)
		sw := b.Width(u, gtx, false, h.look.name, space) + gtx.Dp(6)
		if word != "" {
			room -= b.Width(u, gtx, false, h.look.word, word) + gtx.Dp(6)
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
		kit.Hspace(h.look.dotGap),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if space == "" {
				return layout.Dimensions{}
			}
			return layout.Inset{Right: 6}.Layout(gtx, u.Label(theme.FontUI, h.look.name, theme.TextFaint, space).Layout)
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
			return u.TileCPUMark(gtx, string(s.It.PaneID))
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if word == "" {
				return layout.Dimensions{}
			}
			return layout.Inset{Left: 6}.Layout(gtx, kit.LabelledBox(h.labels.labelOf(word), u.Label(theme.FontUIMedium, h.look.word, h.ink, word).Layout))
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if h.after == nil {
				return layout.Dimensions{}
			}
			afterCall.Add(gtx.Ops)
			return afterDims
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return digitBox(u, gtx, s.It.PaneID, h.look.digit) }),
	)
	if signed {
		u.agentSignsTips(gtx, signs, dims.Size)
	}
	return dims
}

func (b *OvBoard) nameCell(u *WindowView, gtx layout.Context, h ovHeadRow, nameW int) layout.Dimensions {
	title := h.title
	if title == nil {
		l := u.Label(theme.FontUIBold, h.look.name, theme.Text, h.s.Title)
		l.MaxLines = 1
		title = func(gtx layout.Context) layout.Dimensions { return uiview.DrawMarked(gtx, l, h.s.marks.title) }
	}
	gap := gtx.Dp(10)
	if h.where == "" || gtx.Constraints.Max.X-nameW-gap < gtx.Dp(40) {
		return title(gtx)
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(title),
		kit.Hspace(10),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = 0
			l := u.Label(theme.FontMono, theme.TextSizeNote, theme.TextFaint, h.where)
			l.MaxLines = 1
			return u.Area(h.whereLabel, l.Layout)(gtx)
		}),
	)
}

func (b *OvBoard) notedRested(id core.ID, now time.Time) {
	if b.restedAt == nil {
		b.restedAt = map[core.ID]time.Time{}
	}
	if _, ok := b.restedAt[id]; !ok {
		b.restedAt[id] = now
	}
}

func (b *OvBoard) restedWord(u *WindowView, id core.ID, now time.Time) string {
	at, ok := b.restedAt[id]
	if !ok {
		at = now
	}
	d := now.Sub(at)
	u.WakeAt(at.Add((d/time.Minute + 1) * time.Minute))
	if d < time.Minute {
		return "rested just now"
	}
	return "rested · " + AgeLabel(d)
}

func (b *OvBoard) dot(u *WindowView, gtx layout.Context, s *OvShown) layout.Dimensions {
	switch {
	case s.It.PaneID == core.CallerConcierge:
		return u.DotWidget(core.Blocked, false)(gtx)
	case s.Agent == nil && s.pane != nil && !s.pane.Running.None():
		return u.Dot(gtx, core.Working, false)
	case s.Agent == nil:
		return u.Dot(gtx, core.Idle, true)
	}
	shown := u.State().AgentStatus(s.Agent)
	return u.PulsedDot(gtx, shown, false, uiview.PulseOf{Agent: s.Agent.ID})
}

func digitBox(u *WindowView, gtx layout.Context, id core.ID, side unit.Dp) layout.Dimensions {
	d, ok := u.State().Overview.DigitOf(id)
	if !ok {
		return layout.Dimensions{}
	}
	px := gtx.Dp(side)
	return layout.Inset{Left: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		fill, ink := theme.SurfaceRaised, theme.Text
		marked := d.Marked(gtx.Now)
		if marked {
			fill, ink = theme.Accent, theme.TextOnAccent
			u.WakeAt(d.Moved.Add(core.DigitMarked))
		}
		kit.FillRoundRectAt(gtx, image.Rectangle{Max: image.Pt(px, px)}, fill, gtx.Dp(4))
		if !marked {
			u.Strokes.Rrect(gtx, image.Rectangle{Max: image.Pt(px, px)}, gtx.Dp(4), 1, theme.BorderLight)
		}
		gtx.Constraints = layout.Exact(image.Pt(px, px))
		id := "digit:" + string(id) + ":" + strconv.Itoa(d.Digit)
		if marked {
			id += ":marked"
		}
		return kit.LabelledBox(id, func(gtx layout.Context) layout.Dimensions {
			return layout.Center.Layout(gtx, u.Label(theme.FontUIBold, theme.TextSizeSmall, ink, strconv.Itoa(d.Digit)).Layout)
		})(gtx)
	})
}

func tileWord(u *WindowView, s *OvShown, now time.Time) (string, kit.Colour) {
	t := s.It.Turn
	age := func(at time.Time) string {
		if at.IsZero() {
			return ""
		}
		return " · " + AgeLabel(now.Sub(at))
	}
	if s.Agent == nil {
		if s.It.PaneID == core.CallerConcierge {
			return core.WaitWord(core.WaitCard), theme.StatusColor(core.Blocked)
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
			word = core.WaitWord(core.WaitRead)
		case t.For != core.WaitNone:
			word = u.WaitWordOf(s.It.PaneID, t.For)
		case word == core.VerdictAsks:
			word = core.WaitWord(core.WaitQuestion)
		}
		return word + age(t.Since), theme.StatusColor(core.Blocked)
	case core.TurnResult:
		switch t.Why {
		case core.ResultCut:
			return "interrupted", theme.StatusColor(core.Interrupted)
		case core.ResultStopped:
			return "stopped by you", theme.TextDim
		}
		return "finished", theme.StatusColor(core.Done)
	}
	if s.Agent.Status == core.Working {
		return "working", theme.TextDim
	}
	return "idle" + age(s.Agent.OrderAt()), theme.TextDim
}

func (b *OvBoard) nowLine(u *WindowView, s *OvShown, now time.Time) (string, kit.Colour) {
	if s.Agent == nil {
		if s.It.PaneID == core.CallerConcierge {
			return "Its card waits for you", theme.TextDim
		}
		if line, ok := shellLine(s.pane); ok {
			return line, theme.TextDim
		}
		if !s.pane.Running.None() {
			return strings.Join(s.pane.Running.Argv, " "), theme.TextDim
		}
		return b.tileW(s.It.PaneID).shellArgv, theme.TextDim
	}
	ag := s.Agent
	t := s.It.Turn
	switch {
	case t.Kind == core.TurnAsk && (t.For == core.WaitCard || t.For == core.WaitPR || t.For == core.WaitSignIn || t.For == core.WaitRead):
		if w, _ := u.tileCardWords(s); w != "" {
			return w, theme.Mix(theme.Text, theme.StatusColor(core.Blocked), 0.6)
		}
		fallthrough
	case t.Kind == core.TurnAsk && t.For != core.WaitNone:
		w := u.State().WaitingFor(ag)
		if w.Detail != "" {
			return w.Detail, theme.Mix(theme.Text, theme.StatusColor(core.Blocked), 0.6)
		}
		return OvStatusWords(s, now), theme.Mix(theme.Text, theme.StatusColor(core.Blocked), 0.6)
	case t.Kind == core.TurnAsk && t.Read:
		return u.mcpWords(s.It.PaneID), theme.Mix(theme.Text, theme.StatusColor(core.Blocked), 0.6)
	case t.Kind == core.TurnAsk:
		return ag.LeftLine, theme.Mix(theme.Text, theme.StatusColor(core.Blocked), 0.6)
	case t.Kind == core.TurnResult && ag.LeftLine != "":
		return ag.LeftLine, theme.TextDim
	case t.Kind == core.TurnResult && t.Why == core.ResultStopped:
		return "Stopped by you: it waits for your next word", theme.TextDim
	case t.Kind == core.TurnResult && t.Why == core.ResultCut:
		return "Cut off by a restart", theme.TextDim
	case ag.Status == core.Working && s.Scan != "":
		return s.Scan, theme.TextDim
	case ag.Status == core.Working && u.PreparingOf(ag) != "":
		return uiview.UpperFirst(u.PreparingOf(ag)), theme.TextDim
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

func (b *OvBoard) miniature(u *WindowView, gtx layout.Context, s *OvShown) {
	size := gtx.Constraints.Max
	t := u.Shells()(s.It.PaneID)
	if t == nil {
		text := "No process running"
		if s.pane != nil && s.pane.StartError != "" {
			text = "Could not start"
		}
		layout.Center.Layout(gtx, u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, text).Layout)
		return
	}
	tp := &u.Term
	tp.sc = theme.TerminalOf(u.TerminalModeNow())
	tp.Measure(u, gtx)
	u.TermWatch.DrewTile(t)
	padX, padTop, padBottom := gtx.Dp(ovTermPadX), gtx.Dp(ovTermPadTop), gtx.Dp(ovTermPadBot)
	room := size.Y - padTop - padBottom
	if room <= 0 || tp.CellH <= 0 || b.RowPx <= 0 {
		return
	}
	scale := b.RowPx / float32(tp.CellH)
	snap := t.Snapshot()
	from, n := TileRows(snap, s.Agent != nil, int(float32(room)/b.RowPx))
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
	top := padTop + room - int(float32(n*tp.CellH)*scale)
	defer clip.Rect{Min: image.Pt(padX, padTop), Max: image.Pt(size.X-padX, size.Y-padBottom)}.Push(gtx.Ops).Pop()
	defer op.Offset(image.Pt(padX, top)).Push(gtx.Ops).Pop()
	defer op.Affine(f32.Affine2D{}.Scale(f32.Point{}, f32.Pt(scale, scale))).Push(gtx.Ops).Pop()
	tp.drawRows(u, gtx, sub, &u.Term.State(s.It.PaneID).Drawn, nil, nil, false)
}

func (b *OvBoard) tileMenu(u *WindowView, v *OverviewView, id core.ID) []menus.MenuItem {
	b.SelectTile(u, id)
	i, ok := b.Find(id)
	if !ok {
		return nil
	}
	s := &b.Shown[i]
	items := []menus.MenuItem{
		{Id: "overview-open", Label: "Open", Hint: "return", Action: func() { v.Open(u, id) }},
		{Id: "overview-look", Label: "Quick Look", Hint: "space", Action: func() { v.Look.toggle(u, v, id) }},
		{Id: "overview-open-tab", Label: "Open Its Tab", Hint: u.Hint(keymap.OverviewOpenTab), Of: keymap.OverviewOpenTab, Action: func() { v.openTab(u, id) }},
		menus.Separator(),
		{Id: "overview-pin-digit", Label: "Pin to Digit", Sub: b.digitMenu(u, v, id)},
		{Id: "overview-hide", Label: "Hide", Hint: u.Hint(keymap.OverviewHide), Of: keymap.OverviewHide, Action: func() { b.hide(u, id) }},
	}
	if u.ovSeveralSpaces() {
		sp := s.Space
		items = append(items, menus.MenuItem{Id: "overview-only-space", Label: "Show Only " + sp.Name, Action: func() {
			v.showSpace(u, sp.ID, "Show Only "+sp.Name)
		}})
	}
	items = append(items, menus.MenuItem{Id: "overview-cpu-use", Label: "Show CPU Use", Action: func() { u.ShowCPUUse(string(id)) }})
	if s.Agent == nil {
		return append(items,
			menus.Separator(),
			menus.MenuItem{Id: "overview-copy-path", Label: "Copy Path", Action: func() {
				u.SetPendingCopy(s.wt.Path)
				u.WakeAt(u.Now())
			}},
			menus.Separator(),
			menus.MenuItem{Id: "overview-close", Label: "Close", Hint: u.Hint(keymap.OverviewClose), Of: keymap.OverviewClose, Action: func() { v.closeAgent(u, id) }},
		)
	}
	items = append(items, menus.Separator())
	if canDone(u, s) {
		items = append(items, menus.MenuItem{Id: "overview-done", Label: "Done", Hint: u.Hint(keymap.OverviewDone), Of: keymap.OverviewDone, Action: func() { v.Deck.doneWith(u, v, id) }})
	}
	ag := *s.Agent
	group := u.AgentGroup(ag, AgentAt{
		Rename: func() {
			v.openTab(u, id)
			u.RenameAgent(ag)
		},
		info: func() {
			v.openTab(u, id)
			u.OpenAgentInfo(ag.PaneID)
		},
	})
	for j := range group {
		switch group[j].Id {
		case "kill-agent":
			group[j].Hint, group[j].Action = u.Hint(keymap.OverviewClose), func() { v.closeAgent(u, id) }
		case "agent-interrupt":
			group[j].Hint, group[j].Action = keymap.Spell("⌃C"), func() { v.Deck.interrupt(u, id) }
		}
	}
	return append(items, group...)
}

func (b *OvBoard) digitMenu(u *WindowView, v *OverviewView, id core.ID) []menus.MenuItem {
	var items []menus.MenuItem
	own, _ := u.State().Overview.DigitOf(id)
	for n := 1; n <= 9; n++ {
		label := "free"
		if d, ok := u.State().Overview.PaneOfDigit(n); ok {
			if d.PaneID == id {
				label = "this one"
			} else if s, ok := v.ShownOf(d.PaneID); ok {
				label = s.Title
			}
		}
		digit := n
		items = append(items, menus.MenuItem{Id: "overview-digit:" + strconv.Itoa(n), Number: strconv.Itoa(n), Label: label, Radio: true, Ticked: own.Digit == n, Action: func() {
			v.Undo.push(u, fmt.Sprintf("Pin to Digit %d", digit), core.RestoreDigits{Digits: slices.Clone(u.State().Overview.Digits)})
			u.Sink().Push(core.PinDigit{PaneID: id, Digit: digit})
		}})
	}
	if own.Pinned {
		items = append(items, menus.Separator(), menus.MenuItem{Id: "overview-digit:none", Label: "Unpin the Digit", Action: func() {
			v.Undo.push(u, "Unpin the Digit", core.RestoreDigits{Digits: slices.Clone(u.State().Overview.Digits)})
			u.Sink().Push(core.PinDigit{PaneID: id})
		}})
	}
	return items
}

func (b *OvBoard) drop(u *WindowView, v *OverviewView) {
	d := &b.drag
	from, ok := b.Find(d.id)
	if !ok || from >= b.Cells {
		return
	}
	s := b.Shown[from]
	off := d.at.Sub(d.from)
	mid := image.Pt((s.Rect.Min.X+s.Rect.Max.X)/2+int(off.X), (s.Rect.Min.Y+s.Rect.Max.Y)/2+int(off.Y))
	to := -1
	for i := range b.Cells {
		if o := &b.Shown[i]; i != from && !o.Gap && mid.In(o.Rect) {
			to = i
		}
	}
	if to < 0 {
		return
	}
	t := &b.Shown[to]
	if t.Space == nil || s.Space == nil || t.Space.ID != s.Space.ID {
		v.Balloons.notice(u, ovBalloonNote{
			title: "A tile stays with its space",
			text:  s.Title + " moves among " + s.Space.Name + "'s tiles only.",
		})
		return
	}
	col := u.State().Overview.ColumnOf(s.Space.ID)
	if col == nil {
		return
	}
	joined := u.State().Overview.Joined
	tiles := slices.DeleteFunc(slices.Clone(col.Tiles), func(id core.ID) bool { return id == d.id })
	at := slices.Index(tiles, t.It.PaneID)
	switch {
	case at < 0:
		return
	case slices.Contains(joined, t.It.PaneID):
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
	v.Undo.push(u, "Move "+s.Title, core.MoveInOverview{PaneID: d.id, Before: was, Join: wasJoined})
	u.Sink().Push(core.MoveInOverview{PaneID: d.id, Before: before})
}

func promptGlyph(u *WindowView, gtx layout.Context, side unit.Dp, c kit.Colour) layout.Dimensions {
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
