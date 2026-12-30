package codeview

import (
	"fmt"
	"image"
	"image/color"
	"maps"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/diffimage"
	"github.com/ThreeDotsLabs/bento/internal/forge"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/markdown"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
	"golang.org/x/image/math/fixed"
)

type mdRowKind int

const (
	MdRowBlock mdRowKind = iota
	MdRowItem
	MdRowTable
	MdRowCode
)

type MdRow struct {
	Kind        mdRowKind
	Block       markdown.Block
	own         []markdown.Block
	index       int
	line        string
	hasLine     bool
	Depth       int
	First, last bool
	cols        int32
	from, to    int
}

type mdSpot struct{ top, mid, bottom int }

type mdHover struct {
	line int
	side core.ThreadSide
	pos  f32.Point
}

type mdDiff struct {
	On         bool
	chip       widget.Clickable
	key        string
	Shown      bool
	keys       bool
	HasKeys    bool
	nudged     string
	oldText    []string
	old        []MdRow
	rows       []MdRow
	pairs      []MdPair
	lines      []MdLine
	linesKey   string
	whole      bool
	opened     map[int]bool
	foldBtns   map[int]*widget.Clickable
	list       widget.List
	tags       []int
	heights    []int
	splits     []int
	lefts      []int
	spots      []mdSpot
	width      int
	tables     map[mdBlockKey]*MdTableLaid
	tablesOf   string
	codes      map[mdBlockKey]int
	hover      mdHover
	sel        lineSelection
	TextSel    mdTextSel
	geoms      map[mdPartKey]mdPartGeom
	scrollPair int
}

func IsMarkdownPath(p string) bool { return core.IsMarkdownPath(p) }

func (v *DiffPane) readOnlyKeys(u *CodeView, gtx layout.Context, sel string) {
	tag := &v.Md.keys
	filters := v.mdF.with(tag, false,
		key.FocusFilter{Target: tag},
		key.Filter{Focus: tag, Name: key.NameDeleteBackward, Optional: key.ModAlt | key.ModCommand | key.ModCtrl},
		key.Filter{Focus: tag, Name: key.NameDeleteForward, Optional: key.ModAlt | key.ModCommand | key.ModCtrl},
		key.Filter{Focus: tag, Name: key.NameReturn},
		key.Filter{Focus: tag, Name: key.NameEscape},
	)
	for {
		ev, ok := gtx.Event(filters...)
		if !ok {
			break
		}
		if e, ok := ev.(key.Event); ok && v.ReadKey(e) {
			continue
		}
		switch e := ev.(type) {
		case key.FocusEvent:
			v.Md.HasKeys = e.Focus
			continue
		case key.EditEvent:
		case key.Event:
			if e.State != key.Press {
				continue
			}
			if e.Name == key.NameEscape {
				gtx.Execute(key.FocusCmd{Tag: u.RootFocusTag()})
				u.Escape()
				continue
			}
		default:
			continue
		}
		if v.Md.nudged != sel {
			v.Md.nudged = sel
			u.editorSaid("Rendered is read-only", "To edit "+path.Base(sel)+", switch Rendered off in the diff's toolbar, or use Jump to Source.")
		}
	}
	area := clip.Rect{}.Push(gtx.Ops)
	event.Op(gtx.Ops, tag)
	area.Pop()
}

func (v *DiffPane) canRender(u *CodeView, sel string) bool {
	return core.IsMarkdownPath(sel) && u.Texts != nil
}

func (v *DiffPane) SetRendered(u *CodeView, on bool) {
	v.Md.On = on
	c := &u.ReviewRef().Composer
	if !on && c.Open && c.Path == v.Path {
		c.Anchor = v.rowOfLine(c.Side, c.End)
	}
}

func MdRowsOf(doc []markdown.Block) []MdRow {
	var rows []MdRow
	var add func(bs []markdown.Block, depth int)
	add = func(bs []markdown.Block, depth int) {
		for _, b := range bs {
			switch {
			case b.Kind == markdown.List:
				for i, it := range b.Items {
					var own []markdown.Block
					rest := it.Blocks
					if len(rest) > 0 && rest[0].Kind != markdown.List {
						own, rest = rest[:1], rest[1:]
					}
					to := it.From
					if len(own) > 0 {
						to = max(to, own[0].To)
					}
					rows = append(rows, MdRow{Kind: MdRowItem, Block: b, own: own, index: i, Depth: depth, from: it.From, to: to})
					add(rest, depth+1)
				}
			case b.Kind == markdown.Table && len(b.Rows) > 0:
				for i := range b.Rows {
					rows = append(rows, MdRow{Kind: MdRowTable, Block: b, index: i, Depth: depth, First: i == 0, last: i == len(b.Rows)-1, from: b.RowLines[i], to: b.RowLines[i]})
				}
			case b.Kind == markdown.Code && !isDiagram(b.Lang) && b.TextLine > 0:
				lines := strings.Split(b.Text, "\n")
				for i := range lines {
					no := b.TextLine + i
					if b.Text == "" && no > b.To {
						no = max(b.To, b.From)
					}
					rows = append(rows, MdRow{Kind: MdRowCode, Block: b, index: i, line: lines[i], hasLine: true, Depth: depth, First: i == 0, last: i == len(lines)-1, from: no, to: no})
				}
			default:
				rows = append(rows, MdRow{Kind: MdRowBlock, Block: b, Depth: depth, from: b.From, to: b.To})
			}
		}
	}
	add(doc, 0)
	return rows
}

func sideIndex(s core.ThreadSide) int {
	if s == core.SideOld {
		return 0
	}
	return 1
}

func (m *mdDiff) sideRows(s core.ThreadSide) []MdRow {
	if s == core.SideOld {
		return m.old
	}
	return m.rows
}

func (p MdPair) rowOn(s core.ThreadSide) int {
	if s == core.SideOld {
		return p.Old
	}
	return p.New
}

func (v *DiffPane) buildRendered(sel string) {
	if v.doc != nil && v.doc.live != nil {
		return
	}
	text := v.Text
	if deletedFile(v.Diff) {
		text = nil
	}
	key := fmt.Sprintf("%s\x00%s\x00%d", sel, hunkKey(v.Diff), len(text))
	if key == v.Md.key {
		return
	}
	v.Md.key = key
	v.Md.oldText = OldSideOf(text, v.Diff)
	v.Md.old = MdRowsOf(markdown.ParseFile(strings.Join(v.Md.oldText, "\n")))
	v.Md.rows = MdRowsOf(markdown.ParseFile(strings.Join(text, "\n")))
	v.Md.pairs = DiffMDRows(v.Md.old, v.Md.rows, v.Diff)
	v.Md.opened = map[int]bool{}
	v.Md.codes = nil
	if v.Md.tablesOf != sel {
		v.Md.tables, v.Md.tablesOf = nil, sel
	}
	v.Md.linesKey = ""
	v.Md.hover = mdHover{line: -1}
	v.Md.sel = lineSelection{}
	v.Md.scrollPair = -1
	v.Md.list.Axis = layout.Vertical
	v.outline.stale = true
}

func (v *DiffPane) layMDLines(keep map[int]bool) {
	var b strings.Builder
	fmt.Fprintf(&b, "%s\x00%t\x00%t", v.Md.key, v.Md.whole, v.Unified)
	for _, k := range slices.Sorted(maps.Keys(keep)) {
		fmt.Fprintf(&b, " k%d", k)
	}
	for _, k := range slices.Sorted(maps.Keys(v.Md.opened)) {
		fmt.Fprintf(&b, " o%d", k)
	}
	if b.String() == v.Md.linesKey {
		return
	}
	v.Md.linesKey = b.String()
	v.Md.lines = FoldMD(v.Md.pairs, v.Md.whole, func(i int) bool { return keep[i] }, v.Md.opened)
	if !v.Unified {
		v.Md.lines = ZipMD(v.Md.lines, v.Md.pairs)
	}
	v.Md.tags = make([]int, len(v.Md.lines))
	v.Md.heights = make([]int, len(v.Md.lines))
	v.Md.splits = make([]int, len(v.Md.lines))
	v.Md.lefts = make([]int, len(v.Md.lines))
	v.Md.spots = make([]mdSpot, len(v.Md.lines))
	v.Md.hover = mdHover{line: -1}
	v.Md.sel = lineSelection{}
}

func (v *DiffPane) mdPairOf(side core.ThreadSide, line int) int {
	rows := v.Md.sideRows(side)
	next, last := -1, -1
	for i, p := range v.Md.pairs {
		ri := p.rowOn(side)
		if ri < 0 {
			continue
		}
		r := rows[ri]
		if line >= r.from && line <= r.to {
			return i
		}
		if next < 0 && r.from > line {
			next = i
		}
		last = i
	}
	if next >= 0 {
		return next
	}
	return last
}

func (v *DiffPane) mdLineOfPair(pair int) int {
	for i, l := range v.Md.lines {
		if pair >= l.Pair && pair < l.Pair+max(l.Fold, 1) || l.Zipped && l.Beside == pair {
			return i
		}
	}
	return -1
}

func (v *DiffPane) linePair(l MdLine, side core.ThreadSide) MdPair {
	if l.Zipped && side == core.SideNew {
		return v.Md.pairs[l.Beside]
	}
	return v.Md.pairs[l.Pair]
}

type mdThreads struct {
	ours [2][]core.Thread
	gh   [2][]forge.Thread
}

func (v *DiffPane) layoutRendered(u *CodeView, gtx layout.Context, wt core.Worktree, sel string) layout.Dimensions {
	if !v.TextOK && !deletedFile(v.Diff) {
		return u.LoadingHint(gtx, "Reading "+path.Base(sel)+"…", u.readLoad(wt.ID, "git is reading", path.Base(sel), "load/diff-file"))
	}
	v.buildRendered(sel)
	if len(v.Md.pairs) == 0 {
		return u.EmptyHint(gtx, "Nothing to render.")
	}
	threads := map[int]*mdThreads{}
	keep := map[int]bool{}
	under := func(side core.ThreadSide, line int) *mdThreads {
		p := v.mdPairOf(side, line)
		if p < 0 {
			return nil
		}
		keep[p] = true
		if threads[p] == nil {
			threads[p] = &mdThreads{}
		}
		return threads[p]
	}
	var ours []core.Thread
	if v.doc != nil && v.doc.live != nil {
		ours = v.doc.live.liveThreads()
	} else if v.doc == nil || !v.doc.split {
		v.syncPlaces(u, wt.ID, sel, v.Diff, true)
		for i, pl := range v.places.at {
			if pl.side != "" {
				ours = append(ours, v.places.placedThread(i))
			}
		}
	}
	for _, t := range ours {
		if th := under(t.Side, t.End); th != nil {
			th.ours[sideIndex(t.Side)] = append(th.ours[sideIndex(t.Side)], t)
		}
	}
	var detail forge.Detail
	if v.Pr > 0 && u.Pulls() != nil {
		detail, _ = u.Pulls().PRDetail(wt.ID, v.Pr)
		for _, t := range detail.Threads {
			if t.Path != sel || t.Line == 0 {
				continue
			}
			side := core.SideNew
			if t.Side == "LEFT" {
				side = core.SideOld
			}
			if th := under(side, t.Line); th != nil {
				th.gh[sideIndex(side)] = append(th.gh[sideIndex(side)], t)
			}
		}
	}
	c := &u.ReviewRef().Composer
	composerPair := -1
	if c.Open && c.Path == sel && c.Ctx.Same(v.contextKey()) && (v.doc == nil || !v.doc.split && c.Pane == v.doc.st.paneID) {
		composerPair = v.mdPairOf(c.Side, c.End)
		keep[composerPair] = true
	}
	for pair, btn := range v.Md.foldBtns {
		if btn.Clicked(gtx) {
			v.Md.opened[pair] = true
		}
	}
	v.layMDLines(keep)
	if v.Md.scrollPair >= 0 {
		if l := v.mdLineOfPair(v.Md.scrollPair); l >= 0 {
			v.Md.list.ScrollTo(max(l-2, 0))
		}
		v.Md.scrollPair = -1
	}
	v.Md.width = gtx.Constraints.Max.X
	drag := -1
	if v.Md.TextSel.dragging {
		drag = v.Md.TextSel.lastLine
	} else if v.Md.sel.active {
		drag = v.Md.sel.from
	}
	if drag >= 0 && drag < len(v.Md.tags) && v.Md.lines[drag].Fold == 0 {
		v.mdPointer(u, gtx, wt, sel, drag)
	}
	size := gtx.Constraints.Max
	v.dragMDScrollbar(gtx, size)
	defer v.layoutMDScrollbar(gtx, size)
	return kit.LayoutList(gtx, &v.Md.list.List, len(v.Md.lines), func(gtx layout.Context, i int) layout.Dimensions {
		l := v.Md.lines[i]
		children := []layout.FlexChild{layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return v.layoutMDLine(u, gtx, wt, sel, i)
		})}
		th, composer := threads[l.Pair], composerPair == l.Pair
		if l.Zipped {
			th = mergeMDThreads(th, threads[l.Beside])
			composer = composer || composerPair == l.Beside
		}
		if l.Fold == 0 && (th != nil || composer) {
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return v.layoutMDThreads(u, gtx, wt, detail, th, composer)
			}))
		}
		dims := layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
		if i < len(v.Md.heights) {
			v.Md.heights[i] = dims.Size.Y
		}
		v.Read.shown.add(i, dims.Size.Y)
		return dims
	})
}

func (v *DiffPane) mdBar(gtx layout.Context, size image.Point) (track image.Rectangle, start, end float32) {
	start, end = listViewport(v.Md.list.Position, len(v.Md.lines), size.Y)
	if start > 0 || end < 1 {
		track = image.Rect(size.X-gtx.Dp(12), 0, size.X, size.Y)
	}
	return track, start, end
}

func (v *DiffPane) dragMDScrollbar(gtx layout.Context, size image.Point) {
	track, start, end := v.mdBar(gtx, size)
	if track.Empty() {
		return
	}
	if d := uiview.ScrollbarDelta(gtx, &v.Md.list.Scrollbar, layout.Vertical, track, start, end); d != 0 {
		v.Md.list.List.ScrollBy(d * float32(len(v.Md.lines)))
	}
}

func (v *DiffPane) layoutMDScrollbar(gtx layout.Context, size image.Point) {
	track, start, end := v.mdBar(gtx, size)
	if track.Empty() {
		return
	}
	uiview.LayoutScrollbar(gtx, &v.Md.list.Scrollbar, layout.Vertical, track, start, end)
	c := clip.Rect(track).Push(gtx.Ops)
	kit.SemanticArea(gtx, "md:scrollbar")
	c.Pop()
}

func mergeMDThreads(a, b *mdThreads) *mdThreads {
	if a == nil || b == nil {
		if a == nil {
			return b
		}
		return a
	}
	m := &mdThreads{}
	for s := range 2 {
		m.ours[s] = append(slices.Clone(a.ours[s]), b.ours[s]...)
		m.gh[s] = append(slices.Clone(a.gh[s]), b.gh[s]...)
	}
	return m
}

func (v *DiffPane) layoutMDThreads(u *CodeView, gtx layout.Context, wt core.Worktree, detail forge.Detail, th *mdThreads, composer bool) layout.Dimensions {
	c := &u.ReviewRef().Composer
	column := func(side core.ThreadSide) []layout.FlexChild {
		var out []layout.FlexChild
		if th != nil {
			for _, t := range th.gh[sideIndex(side)] {
				out = append(out, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.LayoutGitHubThread(gtx, wt, detail, t, true)
				}))
			}
			for _, t := range th.ours[sideIndex(side)] {
				out = append(out, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.layoutThread(gtx, wt, t, v.Frame)
				}))
			}
		}
		if composer && c.Side == side {
			out = append(out, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.LayoutComposer(gtx, wt)
			}))
		}
		return out
	}
	if v.Unified {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, append(column(core.SideOld), column(core.SideNew)...)...)
	}
	half := func(side core.ThreadSide) layout.FlexChild {
		return layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			dims := layout.Flex{Axis: layout.Vertical}.Layout(gtx, column(side)...)
			dims.Size.X = gtx.Constraints.Max.X
			return dims
		})
	}
	return layout.Flex{Axis: layout.Horizontal}.Layout(gtx, half(core.SideOld), half(core.SideNew))
}

func deletedFile(d gitdiff.FileDiff) bool {
	if len(d.Hunks) == 0 {
		return false
	}
	for _, h := range d.Hunks {
		if h.NewLines != 0 || h.NewStart != 0 {
			return false
		}
	}
	return true
}

func (v *DiffPane) mdMargin(gtx layout.Context) int {
	if v.doc != nil {
		return gtx.Dp(theme.DiffLineNoWidth) + gtx.Dp(20)
	}
	return gtx.Dp(theme.DiffLineNoWidth)
}

type mdBlockKey struct {
	side core.ThreadSide
	row  int
}

type mdColumn struct{ left, text, free int }

func (v *DiffPane) mdColumnIn(u *CodeView, gtx layout.Context, width int) mdColumn {
	st := u.mdFileStyle()
	left := v.mdMargin(gtx) + gtx.Dp(theme.Pad)
	room := max(width-left-gtx.Dp(theme.Pad), 0)
	text := room
	if m := u.mdMeasure(); m > 0 {
		text = min(room, st.Em(gtx, m))
	}
	return mdColumn{left: left, text: text, free: room - text}
}

type mdLaid struct {
	call         op.CallOp
	h            int
	lineY, lineH int
	top, bottom  int
	extra        int
}

type mdCellState int

const (
	cellPlain mdCellState = iota
	cellFormat
	cellDel
	cellAdd
	cellTrack
)

type mdCellMarks struct {
	parts    [][]MarkedInline
	code     []gitdiff.Span
	codeMark inlineMark
}

type mdCell struct {
	side  core.ThreadSide
	row   int
	state mdCellState
	marks mdCellMarks
}

func mdPartInlines(r MdRow, k int) []markdown.Inline {
	switch r.Kind {
	case MdRowTable:
		if row := r.Block.Rows[r.index]; k < len(row) {
			return row[k]
		}
	case MdRowItem:
		if len(r.own) == 1 {
			return r.own[0].Inlines
		}
	case MdRowBlock:
		return r.Block.Inlines
	}
	return nil
}

func trackable(o, n MdRow) bool {
	if o.Kind != n.Kind || len(MdParts(o)) != 1 || len(MdParts(n)) != 1 {
		return false
	}
	if picturesOnly(o.Block) || picturesOnly(n.Block) {
		return false
	}
	switch o.Kind {
	case MdRowItem:
		return true
	case MdRowBlock:
		return o.Block.Kind == n.Block.Kind && o.Block.Level == n.Block.Level
	}
	return false
}

func (v *DiffPane) mdCellFor(p MdPair, side core.ThreadSide) mdCell {
	c := mdCell{side: side, row: p.rowOn(side)}
	if c.row < 0 {
		return c
	}
	switch p.Kind {
	case MdFormat:
		c.state = cellFormat
	case MdChanged, MdRemoved, MdAdded:
		c.state = cellAdd
		if side == core.SideOld {
			c.state = cellDel
		}
	}
	if p.Kind != MdChanged {
		return c
	}
	r := v.Md.sideRows(side)[c.row]
	spans, mark := p.Words.New, MarkAdd
	if side == core.SideOld {
		spans, mark = p.Words.Old, MarkDel
	}
	if r.Kind == MdRowCode {
		if len(spans) > 0 {
			c.marks.code, c.marks.codeMark = spans[0], mark
		}
		return c
	}
	c.marks.parts = make([][]MarkedInline, len(spans))
	for k, sp := range spans {
		if len(sp) > 0 {
			c.marks.parts[k] = SplitMarks(mdPartInlines(r, k), sp, mark)
		}
	}
	return c
}

func (v *DiffPane) mdLineCells(l MdLine) []mdCell {
	if !v.Unified {
		return []mdCell{v.mdCellFor(v.linePair(l, core.SideOld), core.SideOld), v.mdCellFor(v.linePair(l, core.SideNew), core.SideNew)}
	}
	p := v.Md.pairs[l.Pair]
	switch p.Kind {
	case MdRemoved:
		return []mdCell{v.mdCellFor(p, core.SideOld)}
	case MdChanged:
		o, n := v.Md.old[p.Old], v.Md.rows[p.New]
		if !trackable(o, n) || len(p.Words.Old) == 0 {
			return []mdCell{v.mdCellFor(p, core.SideOld), v.mdCellFor(p, core.SideNew)}
		}
		track := TrackChanges(mdPartInlines(o, 0), p.Words.Old[0], mdPartInlines(n, 0), p.Words.New[0])
		return []mdCell{{side: core.SideNew, row: p.New, state: cellTrack, marks: mdCellMarks{parts: [][]MarkedInline{track}}}}
	}
	return []mdCell{v.mdCellFor(p, core.SideNew)}
}

var mdPairNames = [...]string{"same", "format", "changed", "removed", "added"}

func (v *DiffPane) layoutMDLine(u *CodeView, gtx layout.Context, wt core.Worktree, sel string, i int) layout.Dimensions {
	if v.doc != nil {
		return v.layoutDocLine(u, gtx, wt, sel, i)
	}
	l := v.Md.lines[i]
	if l.Fold > 0 {
		return v.layoutMDFold(u, gtx, l)
	}
	v.mdPointer(u, gtx, wt, sel, i)
	width := gtx.Constraints.Max.X
	cells := v.mdLineCells(l)
	var size image.Point
	if v.Unified {
		y := 0
		col := v.mdColumnIn(u, gtx, width)
		for k, c := range cells {
			laid := v.recordMDCell(u, gtx, wt, sel, c, col)
			st := op.Offset(image.Pt(0, y)).Push(gtx.Ops)
			v.paintMDCell(u, gtx, i, c, width, laid.h, laid)
			st.Pop()
			y += laid.h
			if k == 0 && len(cells) == 2 {
				v.Md.splits[i] = y
			}
		}
		size = image.Pt(width, y)
	} else {
		half := (width - 1) / 2
		left := v.recordMDCell(u, gtx, wt, sel, cells[0], v.mdColumnIn(u, gtx, half))
		right := v.recordMDCell(u, gtx, wt, sel, cells[1], v.mdColumnIn(u, gtx, width-half-1))
		h := max(left.h, right.h)
		v.paintMDCell(u, gtx, i, cells[0], half, h, left)
		st := op.Offset(image.Pt(half+1, 0)).Push(gtx.Ops)
		v.paintMDCell(u, gtx, i, cells[1], width-half-1, h, right)
		st.Pop()
		kit.FillRectAt(gtx, image.Rect(half, 0, half+1, h), theme.Border)
		size = image.Pt(width, h)
	}
	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
	defer pointer.PassOp{}.Push(gtx.Ops).Pop()
	event.Op(gtx.Ops, &v.Md.tags[i])
	from := func(side core.ThreadSide) int {
		if ri := v.linePair(l, side).rowOn(side); ri >= 0 {
			return v.Md.sideRows(side)[ri].from
		}
		return 0
	}
	kind := mdPairNames[v.Md.pairs[l.Pair].Kind]
	if l.Zipped {
		kind = "removed+added"
	}
	kit.SemanticArea(gtx, fmt.Sprintf("md-pair:%s:%d:%d", kind, from(core.SideOld), from(core.SideNew)))
	return layout.Dimensions{Size: size}
}

func (v *DiffPane) recordMDCell(u *CodeView, gtx layout.Context, wt core.Worktree, sel string, c mdCell, col mdColumn) mdLaid {
	if c.row < 0 {
		return mdLaid{h: gtx.Dp(22)}
	}
	rows := v.Md.sideRows(c.side)
	r := rows[c.row]
	st := u.mdFileStyle()
	indent := st.Em(gtx, st.MarkerWidth) * r.Depth
	textW := max(col.text-indent, 0)
	wide := v.mdRowWidth(u, gtx, st, c, r, textW, min(int(float32(textW)*st.Table.Max), textW+col.free))
	above := v.mdAbove(gtx, st, rows, c.row)
	if v.doc != nil && v.doc.live != nil && c.row == 0 {
		above += v.doc.live.slackTop
	}
	m := op.Record(gtx.Ops)
	cgtx := gtx
	cgtx.Constraints = layout.Constraints{Max: image.Pt(max(textW, wide), gtx.Constraints.Max.Y)}
	left := col.left + indent
	off := op.Offset(image.Pt(left, above)).Push(gtx.Ops)
	if v.Md.geoms == nil {
		v.Md.geoms = map[mdPartKey]mdPartGeom{}
	}
	sink := &proseSink{side: c.side, row: c.row, origin: image.Pt(left, above),
		register: func(k mdPartKey, g mdPartGeom) { v.Md.geoms[k] = g },
		selected: v.mdSelectedRange}
	if v.doc != nil && v.doc.live != nil {
		l := v.doc.live
		delete(l.boxes, c.row)
		delete(l.controls, c.row)
		l.hang = liveHang{line: -1}
		if r.Kind == MdRowBlock && r.Block.Kind != markdown.Quote {
			l.hang = liveHang{line: r.from - 1, room: indent}
		}
	}
	prev, prevStyle := u.MdRef().sink, u.MdRef().style
	u.MdRef().sink, u.MdRef().style = sink, st
	if u.MdRef().currentIn != nil && c.side == core.SideNew {
		u.MdRef().ExpectCurrent(u.MdRef().currentIn(r.from, r.to))
	}
	dims := v.mdRowContent(u, cgtx, wt, sel, c, rows, st, wide)
	u.MdRef().ExpectCurrent(-1)
	u.MdRef().sink, u.MdRef().style = prev, prevStyle
	for k := sink.next; ; k++ {
		if _, ok := v.Md.geoms[mdPartKey{c.side, c.row, k}]; !ok {
			break
		}
		delete(v.Md.geoms, mdPartKey{c.side, c.row, k})
	}
	off.Pop()
	laid := mdLaid{call: m.Stop(), h: above + dims.Size.Y, top: above, bottom: above + dims.Size.Y, extra: max(wide-textW, 0)}
	switch {
	case c.row == len(rows)-1:
		laid.h += v.mdAbove(gtx, st, rows, 0)
		if v.doc != nil && v.doc.live != nil {
			laid.h += v.doc.live.slackBottom
		}
	case v.doc == nil && (r.last || r.Kind != MdRowTable && r.Kind != MdRowCode):
		laid.h += gtx.Dp(theme.PadSmall)
	}
	laid.lineY, laid.lineH = mdFirstLine(gtx, st, r)
	laid.lineY += above
	return laid
}

func (v *DiffPane) mdAbove(gtx layout.Context, st *MdStyle, rows []MdRow, i int) int {
	if i > 0 {
		return st.Em(gtx, st.RowGap(rows[i-1], rows[i]))
	}
	if v.doc != nil {
		return gtx.Dp(st.Top)
	}
	return gtx.Dp(theme.Pad)
}

func (st *MdStyle) RowGap(prev, cur MdRow) float32 {
	heading := func(r MdRow) int {
		if r.Kind == MdRowBlock && r.Block.Kind == markdown.Heading {
			return r.Block.Level
		}
		return 0
	}
	rule := func(r MdRow) bool { return r.Kind == MdRowBlock && r.Block.Kind == markdown.Rule }
	switch {
	case (cur.Kind == MdRowTable || cur.Kind == MdRowCode) && !cur.First, writtenOn(prev, cur):
		return 0
	case prev.isBlank() && cur.isBlank():
		return 0
	case heading(prev) > 0:
		return st.HeadStyle(heading(prev)).Below
	case heading(cur) > 0:
		return st.HeadStyle(heading(cur)).Above
	case rule(prev) || rule(cur):
		return st.RuleGap
	case cur.Depth > 0, cur.Kind == MdRowItem && (prev.Kind == MdRowItem || prev.Depth > 0):
		return st.ItemGap
	}
	return st.Gap
}

func mdFirstLine(gtx layout.Context, st *MdStyle, r MdRow) (y, h int) {
	switch {
	case r.Kind == MdRowTable:
		return EmPx(gtx, st.TableSize(), st.Table.PadY), EmPx(gtx, st.TableSize(), st.Table.Line)
	case r.Kind == MdRowCode:
		if r.First {
			y = EmPx(gtx, st.PreSize(), st.Pre.PadY)
		}
		return y, EmPx(gtx, st.PreSize(), st.Pre.Line)
	case r.Kind == MdRowBlock && r.Block.Kind == markdown.Heading:
		h := st.HeadStyle(r.Block.Level)
		return 0, EmPx(gtx, st.Size(h.Size), h.Line)
	case r.Kind == MdRowBlock && r.Block.Kind == markdown.Rule:
		return 0, 1
	}
	return 0, EmPx(gtx, st.Body, st.Line)
}

func (v *DiffPane) mdRowWidth(u *CodeView, gtx layout.Context, st *MdStyle, c mdCell, r MdRow, textW, limit int) int {
	key := mdBlockKey{c.side, c.row - r.index}
	switch r.Kind {
	case MdRowTable:
		t := v.mdTable(key)
		u.MdTableFit(gtx, t, st, r.Block, textW, limit)
		return t.shown()
	case MdRowCode:
		if r.isOpen() {
			return max(textW, min(u.codeWidth(gtx, st, st.OpenSize(), st.Open, int(r.cols)), limit))
		}
		cols, ok := v.Md.codes[key]
		if !ok {
			for line := range strings.SplitSeq(r.Block.Text, "\n") {
				cols = max(cols, utf8.RuneCountInString(mdExpandTabs(line)))
			}
			if v.Md.codes == nil {
				v.Md.codes = map[mdBlockKey]int{}
			}
			v.Md.codes[key] = cols
		}
		return max(textW, min(u.codeWidth(gtx, st, st.PreSize(), st.Pre, cols), limit))
	}
	return textW
}

func (u *CodeView) codeWidth(gtx layout.Context, st *MdStyle, size unit.Sp, box MdPreStyle, cols int) int {
	advance := fixed.I(u.strut(gtx, st.Mono, size).advance.Ceil())
	return (advance * fixed.Int26_6(cols)).Ceil() + 2*EmPx(gtx, size, box.PadX) + 2
}

func (v *DiffPane) mdTable(key mdBlockKey) *MdTableLaid {
	t, ok := v.Md.tables[key]
	if !ok {
		if v.Md.tables == nil {
			v.Md.tables = map[mdBlockKey]*MdTableLaid{}
		}
		t = &MdTableLaid{}
		v.Md.tables[key] = t
	}
	return t
}

func (v *DiffPane) paintMDCell(u *CodeView, gtx layout.Context, i int, c mdCell, width, h int, laid mdLaid) {
	size := image.Pt(width, h)
	if c.row < 0 {
		kit.FillRectAt(gtx, image.Rectangle{Max: size}, theme.Surface)
		return
	}
	r := v.Md.sideRows(c.side)[c.row]
	switch c.state {
	case cellDel:
		kit.FillRectAt(gtx, image.Rectangle{Max: size}, theme.DiffDelSoft)
	case cellAdd:
		kit.FillRectAt(gtx, image.Rectangle{Max: size}, theme.DiffAddSoft)
	}
	if v.mdSelected(u, i, c.side, r) {
		kit.FillRectAt(gtx, image.Rectangle{Max: size}, theme.Selected)
	}
	if v.doc != nil && v.doc.lit(gtx.Now, r.from, r.to) {
		kit.FillRectAt(gtx, image.Rectangle{Max: size}, theme.DiffAddSoft)
	}
	if v.doc != nil && v.doc.caretIn(r.from, r.to) {
		kit.FillRectAt(gtx, image.Rectangle{Max: size}, theme.Hover)
		kit.FillRectAt(gtx, image.Rect(0, 0, gtx.Dp(3), h), theme.Accent)
	}
	margin := v.mdMargin(gtx)
	if v.doc == nil || v.doc.live == nil {
		numColour := theme.TextFaint
		if v.doc != nil && (v.Md.hover.line != i || u.Modal() != "") {
			numColour = color.NRGBA{}
		}
		no := u.Label(theme.FontMono, theme.TextSizeSmall, numColour, strconv.Itoa(r.from))
		m := op.Record(gtx.Ops)
		ngtx := gtx
		ngtx.Constraints.Min = image.Point{}
		nd := no.Layout(ngtx)
		ncall := m.Stop()
		st := op.Offset(image.Pt(margin-gtx.Dp(11)-nd.Size.X, laid.lineY+(laid.lineH-nd.Size.Y)/2)).Push(gtx.Ops)
		ncall.Add(gtx.Ops)
		st.Pop()
	}
	bar := image.Rect(margin-gtx.Dp(7), 0, margin-gtx.Dp(4), h)
	switch c.state {
	case cellDel:
		kit.FillRectAt(gtx, bar, theme.Danger)
	case cellAdd:
		kit.FillRectAt(gtx, bar, theme.PROpen)
	case cellTrack:
		mid := h / 2
		kit.FillRectAt(gtx, image.Rect(bar.Min.X, 0, bar.Max.X, mid), theme.Danger)
		kit.FillRectAt(gtx, image.Rect(bar.Min.X, mid, bar.Max.X, h), theme.PROpen)
	case cellFormat:
		dash := max(gtx.Dp(2), 1)
		for y := gtx.Dp(2); y < h-dash; y += 2 * dash {
			kit.FillRectAt(gtx, image.Rect(bar.Min.X, y, bar.Max.X, y+dash), theme.TextFaint)
		}
	}
	if c.state != cellPlain {
		name := map[mdCellState]string{cellFormat: "format", cellDel: "del", cellAdd: "add", cellTrack: "track"}[c.state]
		bc := clip.Rect(bar).Push(gtx.Ops)
		kit.SemanticArea(gtx, fmt.Sprintf("md-bar:%s:%s:%d", name, c.side, r.from))
		bc.Pop()
	}
	laid.call.Add(gtx.Ops)
	hv := v.Md.hover
	if hv.line == i && hv.side == c.side && u.Modal() == "" && (v.doc == nil || v.doc.live == nil) {
		px, py := gtx.Dp(20), gtx.Dp(18)
		ps := op.Offset(image.Pt(gtx.Dp(2), laid.lineY+(laid.lineH-py)/2)).Push(gtx.Ops)
		pc := clip.Rect{Max: image.Pt(px, py)}.Push(gtx.Ops)
		kit.FillRoundRectAt(gtx, image.Rect(0, 0, px, py), theme.Accent, gtx.Dp(theme.Radius))
		pgtx := gtx
		pgtx.Constraints = layout.Exact(image.Pt(px, py))
		layout.Center.Layout(pgtx, func(gtx layout.Context) layout.Dimensions {
			return kit.SmallIconColour(gtx, u.Icons().Add, 14, theme.TextOnAccent)
		})
		kit.SemanticArea(gtx, fmt.Sprintf("md-plus:%s:%d", c.side, r.from))
		pc.Pop()
		ps.Pop()
		x := int(hv.pos.X)
		if !v.Unified && c.side == core.SideNew {
			x -= (v.Md.width-1)/2 + 1
		}
		if c.state == cellFormat && x >= bar.Min.X-gtx.Dp(6) && x < margin {
			why := "Only the Markdown changed (line breaks or markers); the text reads the same."
			u.TooltipBox(gtx, "tooltip:md-format", image.Pt(margin, h), kit.TipRight, 300,
				u.Label(theme.FontUI, theme.TextSizeSmall, theme.Text, why).Layout)
		}
	}
}

func (v *DiffPane) layoutMDFold(u *CodeView, gtx layout.Context, l MdLine) layout.Dimensions {
	if v.Md.foldBtns == nil {
		v.Md.foldBtns = map[int]*widget.Clickable{}
	}
	btn, ok := v.Md.foldBtns[l.Pair]
	if !ok {
		btn = &widget.Clickable{}
		v.Md.foldBtns[l.Pair] = btn
	}
	if btn.Clicked(gtx) {
		v.Md.opened[l.Pair] = true
		gtx.Execute(op.InvalidateCmd{})
	}
	s := fmt.Sprintf("%d unchanged blocks", l.Fold)
	p := v.Md.pairs[l.Pair]
	for _, side := range []core.ThreadSide{core.SideNew, core.SideOld} {
		if ri := p.rowOn(side); ri >= 0 {
			if first := strings.Join(MdParts(v.Md.sideRows(side)[ri]), " "); first != "" {
				s += " · " + TruncateRunes(first, 90)
			}
			break
		}
	}
	width := gtx.Constraints.Max.X
	h := gtx.Dp(24)
	return btn.Layout(gtx, kit.Labelled(fmt.Sprintf("md-fold:%d", l.Pair), func(gtx layout.Context) layout.Dimensions {
		kit.FillRectAt(gtx, image.Rect(0, 0, width, h), theme.Surface)
		kit.FillRectAt(gtx, image.Rect(0, 0, width, 1), theme.BorderLight)
		kit.FillRectAt(gtx, image.Rect(0, h-1, width, h), theme.BorderLight)
		gtx.Constraints = layout.Exact(image.Pt(width, h))
		return layout.Inset{Left: theme.Pad * 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return kit.SmallIconColour(gtx, u.Icons().Collapsed, 14, theme.TextFaint)
				}),
				kit.Hspace(theme.PadSmall),
				layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, s).Layout),
			)
		})
	}))
}

func TruncateRunes(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}

func (v *DiffPane) mdSelected(u *CodeView, i int, side core.ThreadSide, r MdRow) bool {
	if s := v.Md.sel; s.active {
		return s.side == side && i >= min(s.from, s.to) && i <= max(s.from, s.to)
	}
	c := &u.ReviewRef().Composer
	return c.Open && c.Path == v.Path && c.Side == side && r.from <= c.End && r.to >= c.Start
}

func (v *DiffPane) mdRowContent(u *CodeView, gtx layout.Context, wt core.Worktree, sel string, c mdCell, rows []MdRow, st *MdStyle, wide int) layout.Dimensions {
	i, r := c.row, rows[c.row]
	id := fmt.Sprintf("diffmd:%s:%s/%d", c.side, sel, i)
	open := func(link string) { u.openDocLink(wt, link) }
	if v.doc != nil {
		open = v.doc.link
	}
	var marked []MarkedInline
	if len(c.marks.parts) > 0 {
		marked = c.marks.parts[0]
	}
	switch r.Kind {
	case MdRowItem:
		return v.mdItemRow(u, gtx, id, st, r, marked, open)
	case MdRowTable:
		return kit.LabelledBox(fmt.Sprintf("md-table-row:%d", r.from), func(gtx layout.Context) layout.Dimensions {
			return u.mdTableCells(gtx, id, st, v.mdTable(mdBlockKey{c.side, i - r.index}), r.Block, r.index, c.marks.parts, open)
		})(gtx)
	case MdRowCode:
		if r.isOpen() {
			l := v.doc.live
			t, _ := liveTextOf(l.st.Buf, r.Block)
			return u.liveOpen(gtx, id, l, t, wide, r.First, r.last)
		}
		return v.mdCodeRow(u, gtx, id, st, r, c, wide)
	}
	body := func(gtx layout.Context) layout.Dimensions {
		switch {
		case marked != nil && r.Block.Kind == markdown.Heading:
			return u.mdHeading(gtx, id, r.Block, marked, open, theme.Text)
		case marked != nil:
			return u.mdMarkedText(gtx, id, marked, u.BodyRun(gtx, st, theme.Text), open)
		}
		return u.mdBlock(gtx, id, r.Block, open, theme.Text)
	}
	if r.Block.Kind == markdown.Paragraph {
		imgs, only := v.docImages(u, wt, c.side, r.Block)
		switch {
		case only:
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, imgs...)
		case len(imgs) > 0:
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, append([]layout.FlexChild{layout.Rigid(body)}, imgs...)...)
		}
	}
	return body(gtx)
}

func (v *DiffPane) mdItemRow(u *CodeView, gtx layout.Context, id string, st *MdStyle, r MdRow, marked []MarkedInline, open func(string)) layout.Dimensions {
	run := u.BodyRun(gtx, st, theme.Text)
	base := u.proseOrigin()
	column := u.liveMarker(gtx, id, st, r, run)
	off := op.Offset(image.Pt(column, 0)).Push(gtx.Ops)
	gtx.Constraints = layout.Constraints{Max: image.Pt(max(gtx.Constraints.Max.X-column, 0), gtx.Constraints.Max.Y)}
	u.setProseOrigin(base.Add(image.Pt(column, 0)))
	var d layout.Dimensions
	if marked != nil && len(r.own) == 1 {
		d = u.mdMarkedText(gtx, id+"/0", marked, run, open)
	} else {
		d = u.mdBlocks(gtx, id, r.own, open, theme.Text)
	}
	off.Pop()
	return layout.Dimensions{Size: image.Pt(column+d.Size.X, max(d.Size.Y, run.Lead.Px))}
}

func boxFill(s mdCellState) color.NRGBA {
	switch s {
	case cellDel:
		return theme.DiffDelBg
	case cellAdd:
		return theme.DiffAddBg
	}
	return theme.Surface
}

func boxSlice(gtx layout.Context, size image.Point, first, last bool, fill, edge color.NRGBA, radius int) {
	box := image.Rectangle{Max: size}
	if !first {
		box.Min.Y -= radius + 1
	}
	if !last {
		box.Max.Y += radius + 1
	}
	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
	kit.FillRoundRectAt(gtx, box, edge, radius)
	kit.FillRoundRectAt(gtx, box.Inset(1), fill, max(radius-1, 0))
}

func (v *DiffPane) mdCodeRow(u *CodeView, gtx layout.Context, id string, st *MdStyle, r MdRow, c mdCell, boxW int) layout.Dimensions {
	line := MdCodeLine(r)
	size := st.PreSize()
	padX, padY := EmPx(gtx, size, st.Pre.PadX), EmPx(gtx, size, st.Pre.PadY)
	top, bottom := 0, 0
	if r.First {
		top = padY
	}
	if r.last {
		bottom = padY
	}
	base := u.proseOrigin()
	m := op.Record(gtx.Ops)
	off := op.Offset(image.Pt(padX, top)).Push(gtx.Ops)
	u.setProseOrigin(base.Add(image.Pt(padX, top)))
	var marks []proseMark
	for _, sp := range c.marks.code {
		from := utf8.RuneCountInString(mdExpandTabs(line[:sp.Start]))
		to := utf8.RuneCountInString(mdExpandTabs(line[:sp.End]))
		marks = append(marks, proseMark{from: from, to: to, kind: c.marks.codeMark, text: line[sp.Start:sp.End]})
	}
	drawn := mdExpandTabs(line)
	if drawn == "" {
		drawn = " "
	}
	tgtx := gtx
	tgtx.Constraints = layout.Constraints{Max: image.Pt(max(boxW-2*padX, 0), gtx.Constraints.Max.Y)}
	block := u.MdRef().codeBlock(u.MdRef().text(id), r.Block.Lang, r.Block.Text)
	spans := CodeProseSpans(drawn, lineOf(block, r.index), st.Mono, size, st.CodeComment)
	lead := u.mdLead(gtx, st.Mono, size, st.Pre.Line)
	if stems := u.StemTable(gtx, st.Mono, size); stems != nil {
		lead.Cell, lead.Stems = u.strut(gtx, st.Mono, size).advance.Ceil(), stems
	}
	d := u.drawProse(tgtx, id, fmt.Sprintf("md-code-line:%d", r.from), spans, marks, tgtx.Constraints.Max.X, lead, nil)
	off.Pop()
	call := m.Stop()
	dims := layout.Dimensions{Size: image.Pt(boxW, top+d.Size.Y+bottom)}
	fill, edge := boxFill(c.state), theme.Border
	if st.Pre.NoEdge {
		edge = fill
	}
	boxSlice(gtx, dims.Size, r.First, r.last, fill, edge, gtx.Dp(st.Pre.Radius))
	call.Add(gtx.Ops)
	return dims
}

func MdCodeLine(r MdRow) string {
	if r.hasLine {
		return r.line
	}
	text := r.Block.Text
	for range r.index {
		text = text[strings.IndexByte(text, '\n')+1:]
	}
	line, _, _ := strings.Cut(text, "\n")
	return line
}

func mdExpandTabs(line string) string {
	return strings.ReplaceAll(line, "\t", "    ")
}

func (u *CodeView) mdMarker(gtx layout.Context, id string, st *MdStyle, r MdRow, run MdSetting) int {
	list, i := r.Block, r.index
	it := list.Items[i]
	sp := ProseSpan{Font: st.Face, Size: st.Body, Color: st.Marker}
	sp.Font.Weight = st.Text
	end := st.Em(gtx, st.MarkerWidth) - st.Em(gtx, st.MarkerEnd)
	switch {
	case it.Task != nil:
		side := gtx.Dp(16)
		x := 0
		if st.MarkerEnd > 0 {
			x = max(end-side, 0)
		}
		tick := u.MdRef().tick
		var click *kit.ActionClick
		if tick != nil {
			click = u.StripButton("md-task", fmt.Sprintf("%s/%d", id, i))
		}
		box := kit.LabelledBox(fmt.Sprintf("md-task:%s/%d:%t", id, i, *it.Task), func(gtx layout.Context) layout.Dimensions {
			return layout.UniformInset(1).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.CheckFace(gtx, u.Icons().Tick, *it.Task, click != nil && click.Hovered(), false)
			})
		})
		gtx.Constraints.Min = image.Point{}
		defer op.Offset(image.Pt(x, max(run.Lead.Px-side, 0)/2)).Push(gtx.Ops).Pop()
		if tick == nil {
			box(gtx)
			return 0
		}
		if click.Clicked(gtx) {
			tick(it.From)
		}
		click.Layout(gtx, box)
		return 0
	case list.Ordered:
		sp.Text = markdown.OrderedMark(list.Nested, list.Start+i)
		if st.MarkerEnd > 0 {
			m := op.Record(gtx.Ops)
			d := u.mdPlain(gtx, id+"/marker", sp, run.Lead)
			number := m.Stop()
			x := max(end-d.Size.X, 0)
			off := op.Offset(image.Pt(x, 0)).Push(gtx.Ops)
			number.Add(gtx.Ops)
			off.Pop()
			return x + d.Size.X + st.Em(gtx, st.MarkerEnd)
		}
		d := u.mdPlain(gtx, id+"/marker", sp, run.Lead)
		return d.Size.X + st.Em(gtx, 0.3)
	}
	if st.BulletSize > 0 {
		side := st.Em(gtx, st.BulletSize)
		at := image.Pt(st.Em(gtx, st.BulletPad), st.Em(gtx, st.BulletTop))
		box := image.Rectangle{Min: at, Max: at.Add(image.Pt(side, side))}
		switch r.Depth {
		case 0:
			kit.FillEllipse(gtx, box, st.Marker)
		case 1:
			off := op.Offset(box.Min).Push(gtx.Ops)
			u.Strokes.Ellipse(gtx, box.Size(), 1, st.Marker)
			off.Pop()
		default:
			kit.FillRectAt(gtx, box, st.Marker)
		}
		return 0
	}
	sp.Text = st.Bullets[r.Depth%len(st.Bullets)]
	defer op.Offset(image.Pt(st.Em(gtx, st.BulletPad), 0)).Push(gtx.Ops).Pop()
	u.mdPlain(gtx, id+"/marker", sp, run.Lead)
	return 0
}

var prRefRE = regexp.MustCompile(`^#\d+$`)

func (u *CodeView) openDocLink(wt core.Worktree, link string) {
	switch {
	case strings.HasPrefix(link, "https://"), strings.HasPrefix(link, "http://"), strings.HasPrefix(link, "mailto:"),
		prRefRE.MatchString(link), strings.HasPrefix(link, "@"):
		u.OpenLink(wt, link)
	}
}

func (v *DiffPane) mdSideAt(i int, p f32.Point) (core.ThreadSide, int, bool) {
	l := v.Md.lines[i]
	if l.Fold > 0 {
		return "", 0, false
	}
	pair := v.Md.pairs[l.Pair]
	side, x := core.SideNew, int(p.X)
	switch {
	case !v.Unified:
		if half := (v.Md.width - 1) / 2; x < half {
			side = core.SideOld
		} else {
			x -= half + 1
		}
	case pair.Kind == MdRemoved:
		side = core.SideOld
	case pair.Kind == MdChanged && int(p.Y) < v.Md.splits[i]:
		side = core.SideOld
	}
	return side, x, v.linePair(l, side).rowOn(side) >= 0
}

func (v *DiffPane) mdPointer(u *CodeView, gtx layout.Context, wt core.Worktree, sel string, i int) {
	if v.doc != nil && v.doc.live != nil {
		v.livePointer(u, gtx, i)
		return
	}
	tag := &v.Md.tags[i]
	margin := v.mdMargin(gtx)
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: tag, Kinds: pointer.Enter | pointer.Leave | pointer.Move | pointer.Press | pointer.Drag | pointer.Release})
		if !ok {
			break
		}
		e, ok := ev.(pointer.Event)
		if !ok {
			continue
		}
		if v.doc != nil {
			e.Position.X -= float32(v.Md.lefts[i])
			if e.Kind == pointer.Press {
				v.doc.press(u, gtx)
			}
		}
		switch e.Kind {
		case pointer.Enter, pointer.Move:
			if v.Md.sel.active {
				continue
			}
			v.Md.hover = mdHover{line: -1}
			if side, _, ok := v.mdSideAt(i, e.Position); ok {
				v.Md.hover = mdHover{line: i, side: side, pos: e.Position}
			}
		case pointer.Leave:
			if v.Md.hover.line == i && !v.Md.sel.active {
				v.Md.hover = mdHover{line: -1}
			}
		case pointer.Press:
			side, x, ok := v.mdSideAt(i, e.Position)
			if e.Buttons != pointer.ButtonPrimary || !ok {
				continue
			}
			if v.doc == nil && v.sourceEditable(u) {
				gtx.Execute(key.FocusCmd{Tag: &v.Md.keys})
				u.SetFocusArea(uiview.AreaPane)
			}
			if x >= margin {
				if c, local, ok := v.mdCellAt(i, e.Position); ok {
					if pos, ok := v.mdPosAt(c, local); ok {
						v.mdPressText(i, c.side, pos, e.Modifiers.Contain(key.ModShift), gtx.Now)
						continue
					}
				}
				v.Md.TextSel = mdTextSel{}
				continue
			}
			v.Md.TextSel = mdTextSel{}
			v.Md.sel = lineSelection{active: true, side: side, from: i, to: i}
		case pointer.Drag:
			if v.Md.TextSel.dragging && v.Md.TextSel.lastLine == i {
				v.mdDragText(v.mdLineAt(i, e.Position))
				continue
			}
			if v.Md.sel.active && v.Md.sel.from == i {
				v.Md.sel.to = v.mdLineAtY(i, e.Position)
			}
		case pointer.Release:
			if v.Md.TextSel.dragging && v.Md.TextSel.lastLine == i {
				v.Md.TextSel.dragging = false
				continue
			}
			if !v.Md.sel.active || v.Md.sel.from != i {
				continue
			}
			s := v.Md.sel
			v.Md.sel = lineSelection{}
			v.openMDComposer(u, wt, sel, s.side, min(s.from, s.to), max(s.from, s.to))
		}
	}
}

func (v *DiffPane) mdLineAtY(i int, p f32.Point) int {
	y := int(p.Y)
	j, top := i, 0
	for y >= top+v.Md.heights[j] && j < len(v.Md.lines)-1 {
		top += v.Md.heights[j]
		j++
	}
	for y < top && j > 0 {
		j--
		top -= v.Md.heights[j]
	}
	return j
}

func (v *DiffPane) openMDComposer(u *CodeView, wt core.Worktree, sel string, side core.ThreadSide, from, to int) {
	start, end := 0, 0
	rows := v.Md.sideRows(side)
	for i := from; i <= to && i < len(v.Md.lines); i++ {
		l := v.Md.lines[i]
		if l.Fold > 0 {
			continue
		}
		ri := v.linePair(l, side).rowOn(side)
		if ri < 0 {
			continue
		}
		r := rows[ri]
		if start == 0 || r.from < start {
			start = r.from
		}
		end = max(end, r.to)
	}
	text := v.Text
	if side == core.SideOld {
		text = v.Md.oldText
	}
	if start == 0 || end > len(text) {
		return
	}
	hunk := ""
	for _, h := range v.Diff.Hunks {
		first, n := hunkFirst(h.NewStart, h.NewLines), h.NewLines
		if side == core.SideOld {
			first, n = hunkFirst(h.OldStart, h.OldLines), h.OldLines
		}
		if end >= first && end < first+n {
			hunk = h.ID
		}
	}
	quote := append([]string(nil), text[start-1:end]...)
	if v.doc != nil {
		c, ok := u.PlaceComposer(ComposerState{Ctx: core.ThreadContext{Kind: core.ContextFile}, Path: sel, Start: start, End: end, Side: core.SideNew, Quote: quote, Anchor: end - 1, Pane: v.doc.st.paneID})
		if !ok {
			return
		}
		c.Before, c.After = linesAround(textLine(text), start, end)
		u.SetFocusArea(uiview.AreaPane)
		return
	}
	v.openComposer(u, wt, sel, hunk, start, end, side, quote, v.rowOfLine(side, end))
	u.SetFocusArea(uiview.AreaPane)
}

func (v *DiffPane) commentOnMDHover(u *CodeView, wt core.Worktree) {
	if h := v.Md.hover; h.line >= 0 {
		v.openMDComposer(u, wt, v.Path, h.side, h.line, h.line)
		return
	}
	for i, l := range v.Md.lines {
		if l.Fold > 0 {
			continue
		}
		if v.Md.pairs[l.Pair].Kind.changed() {
			side := core.SideNew
			if v.linePair(l, side).New < 0 {
				side = core.SideOld
			}
			v.openMDComposer(u, wt, v.Path, side, i, i)
			return
		}
	}
}

func (v *DiffPane) mdChangeStarts() []int {
	var out []int
	prev := false
	least := max(mdFoldsAround(v.Md.pairs), MdFormat)
	for i, l := range v.Md.lines {
		changed := l.Fold == 0 && v.Md.pairs[l.Pair].Kind >= least
		if changed && !prev {
			out = append(out, i)
		}
		prev = changed
	}
	return out
}

func (v *DiffPane) mdStep(step int) {
	cur := v.Md.list.Position.First
	starts := v.mdChangeStarts()
	target := -1
	if step > 0 {
		for _, s := range starts {
			if s > cur {
				target = s
				break
			}
		}
	} else {
		for k := len(starts) - 1; k >= 0; k-- {
			if starts[k] < cur {
				target = starts[k]
				break
			}
		}
	}
	if target >= 0 {
		v.Md.list.ScrollTo(target)
	}
}

func (v *DiffPane) mdChanges() int {
	n, prev := 0, false
	for _, p := range v.Md.pairs {
		if p.Kind.changed() && !prev {
			n++
		}
		prev = p.Kind.changed()
	}
	return n
}

func (v *DiffPane) mdScrollToThread(u *CodeView, sel string, t core.Thread) bool {
	if !v.TextOK && !deletedFile(v.Diff) {
		return false
	}
	v.buildRendered(sel)
	v.syncPlaces(u, v.Wt, sel, v.Diff, true)
	if pl, ok := v.places.placeOf(t.ID); ok {
		v.Md.scrollPair = v.mdPairOf(pl.side, pl.end)
	}
	return true
}

func (v *DiffPane) drawsSVG(u *CodeView, sel string) bool {
	return v.Md.On && u.Images != nil && diffimage.IsSVG(sel)
}

func (v *DiffPane) renderChip(u *CodeView, gtx layout.Context, sel string) layout.Dimensions {
	if !v.canRender(u, sel) && !(u.Images != nil && diffimage.IsSVG(sel)) {
		return layout.Dimensions{}
	}
	return layout.Inset{Left: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return u.Chip(gtx, &v.Md.chip, "diff:rendered", "Rendered", v.Md.On)
	})
}

func isDiagram(lang string) bool { return strings.EqualFold(strings.TrimSpace(lang), "mermaid") }
