package ui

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
	"gioui.org/widget"
	"golang.org/x/image/math/fixed"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/diffimage"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/github"
	"github.com/ThreeDotsLabs/bento/internal/markdown"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type mdRowKind int

const (
	mdRowBlock mdRowKind = iota
	mdRowItem
	mdRowTable
	mdRowCode
)

type mdRow struct {
	kind        mdRowKind
	block       markdown.Block
	own         []markdown.Block
	index       int
	line        string
	hasLine     bool
	depth       int
	first, last bool
	from, to    int
}

type mdHover struct {
	line int
	side core.ThreadSide
	pos  f32.Point
}

type mdDiff struct {
	on         bool
	chip       widget.Clickable
	picks      [2]bool
	pick       int
	key        string
	shown      bool
	keys       bool
	hasKeys    bool
	nudged     string
	oldText    []string
	old        []mdRow
	rows       []mdRow
	pairs      []mdPair
	lines      []mdLine
	linesKey   string
	whole      bool
	opened     map[int]bool
	foldBtns   map[int]*widget.Clickable
	list       widget.List
	tags       []int
	heights    []int
	splits     []int
	lefts      []int
	width      int
	tables     map[mdBlockKey]*mdTableLaid
	tablesOf   string
	codes      map[mdBlockKey]int
	hover      mdHover
	sel        lineSelection
	textSel    mdTextSel
	geoms      map[mdPartKey]mdPartGeom
	scrollPair int
}

func isMarkdownPath(p string) bool { return core.IsMarkdownPath(p) }

func isHTMLPath(p string) bool { return core.IsHTMLPath(p) }

func docBlocks(path, text string) []markdown.Block {
	if isHTMLPath(path) {
		return markdown.ParseHTML(text)
	}
	return markdown.ParseFile(text)
}

func (v *diffPane) readOnlyKeys(u *UI, gtx layout.Context, sel string) {
	tag := &v.md.keys
	for {
		ev, ok := gtx.Event(
			key.FocusFilter{Target: tag},
			key.Filter{Focus: tag, Name: key.NameDeleteBackward, Optional: key.ModAlt | key.ModCommand},
			key.Filter{Focus: tag, Name: key.NameDeleteForward, Optional: key.ModAlt | key.ModCommand},
			key.Filter{Focus: tag, Name: key.NameReturn},
			key.Filter{Focus: tag, Name: key.NameEscape},
		)
		if !ok {
			break
		}
		switch e := ev.(type) {
		case key.FocusEvent:
			v.md.hasKeys = e.Focus
			continue
		case key.EditEvent:
		case key.Event:
			if e.State != key.Press {
				continue
			}
			if e.Name == key.NameEscape {
				gtx.Execute(key.FocusCmd{Tag: &u.rootTag})
				continue
			}
		default:
			continue
		}
		if v.md.nudged != sel {
			v.md.nudged = sel
			u.editorNotice("Rendered is read-only", "To edit "+path.Base(sel)+", switch Rendered off in the diff's toolbar, or use Jump to Source.")
		}
	}
	area := clip.Rect{}.Push(gtx.Ops)
	event.Op(gtx.Ops, tag)
	area.Pop()
}

func (v *diffPane) canRender(u *UI, sel string) bool {
	return core.RendersPath(sel) && u.texts != nil
}

func renderedPick(sel string) int {
	if isHTMLPath(sel) {
		return 1
	}
	return 0
}

func (v *diffPane) pickRendered(sel string) {
	v.md.pick = renderedPick(sel)
	v.md.on = v.md.picks[v.md.pick]
}

func (v *diffPane) setRendered(u *UI, on bool) {
	v.md.on, v.md.picks[v.md.pick] = on, on
	c := &u.review.composer
	if !on && c.open && c.path == v.path {
		c.anchor = v.rowOfLine(c.side, c.end)
	}
}

func mdRowsOf(doc []markdown.Block) []mdRow {
	var rows []mdRow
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
					rows = append(rows, mdRow{kind: mdRowItem, block: b, own: own, index: i, depth: depth, from: it.From, to: to})
					add(rest, depth+1)
				}
			case b.Kind == markdown.Table && len(b.Rows) > 0:
				for i := range b.Rows {
					rows = append(rows, mdRow{kind: mdRowTable, block: b, index: i, depth: depth, first: i == 0, last: i == len(b.Rows)-1, from: b.RowLines[i], to: b.RowLines[i]})
				}
			case b.Kind == markdown.Code && !isDiagram(b.Lang) && b.TextLine > 0:
				lines := strings.Split(b.Text, "\n")
				for i := range lines {
					no := b.TextLine + i
					rows = append(rows, mdRow{kind: mdRowCode, block: b, index: i, line: lines[i], hasLine: true, depth: depth, first: i == 0, last: i == len(lines)-1, from: no, to: no})
				}
			default:
				rows = append(rows, mdRow{kind: mdRowBlock, block: b, depth: depth, from: b.From, to: b.To})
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

func (m *mdDiff) sideRows(s core.ThreadSide) []mdRow {
	if s == core.SideOld {
		return m.old
	}
	return m.rows
}

func (p mdPair) rowOn(s core.ThreadSide) int {
	if s == core.SideOld {
		return p.old
	}
	return p.new
}

func (v *diffPane) buildRendered(sel string) {
	text := v.text
	if deletedFile(v.diff) {
		text = nil
	}
	key := fmt.Sprintf("%s\x00%s\x00%d", sel, hunkKey(v.diff), len(text))
	if key == v.md.key {
		return
	}
	v.md.key = key
	v.md.oldText = oldSideOf(text, v.diff)
	v.md.old = mdRowsOf(docBlocks(sel, strings.Join(v.md.oldText, "\n")))
	v.md.rows = mdRowsOf(docBlocks(sel, strings.Join(text, "\n")))
	v.md.pairs = diffMDRows(v.md.old, v.md.rows, v.diff)
	v.md.opened = map[int]bool{}
	v.md.codes = nil
	if v.md.tablesOf != sel {
		v.md.tables, v.md.tablesOf = nil, sel
	}
	v.md.linesKey = ""
	v.md.hover = mdHover{line: -1}
	v.md.sel = lineSelection{}
	v.md.scrollPair = -1
	v.md.list.Axis = layout.Vertical
	v.outline.stale = true
}

func (v *diffPane) layMDLines(keep map[int]bool) {
	var b strings.Builder
	fmt.Fprintf(&b, "%s\x00%t\x00%t", v.md.key, v.md.whole, v.unified)
	for _, k := range slices.Sorted(maps.Keys(keep)) {
		fmt.Fprintf(&b, " k%d", k)
	}
	for _, k := range slices.Sorted(maps.Keys(v.md.opened)) {
		fmt.Fprintf(&b, " o%d", k)
	}
	if b.String() == v.md.linesKey {
		return
	}
	v.md.linesKey = b.String()
	v.md.lines = foldMD(v.md.pairs, v.md.whole, func(i int) bool { return keep[i] }, v.md.opened)
	if !v.unified {
		v.md.lines = zipMD(v.md.lines, v.md.pairs)
	}
	v.md.tags = make([]int, len(v.md.lines))
	v.md.heights = make([]int, len(v.md.lines))
	v.md.splits = make([]int, len(v.md.lines))
	v.md.lefts = make([]int, len(v.md.lines))
	v.md.hover = mdHover{line: -1}
	v.md.sel = lineSelection{}
}

func (v *diffPane) mdPairOf(side core.ThreadSide, line int) int {
	rows := v.md.sideRows(side)
	next, last := -1, -1
	for i, p := range v.md.pairs {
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

func (v *diffPane) mdLineOfPair(pair int) int {
	for i, l := range v.md.lines {
		if pair >= l.pair && pair < l.pair+max(l.fold, 1) || l.zipped && l.beside == pair {
			return i
		}
	}
	return -1
}

func (v *diffPane) linePair(l mdLine, side core.ThreadSide) mdPair {
	if l.zipped && side == core.SideNew {
		return v.md.pairs[l.beside]
	}
	return v.md.pairs[l.pair]
}

type mdThreads struct {
	ours [2][]core.Thread
	gh   [2][]github.Thread
}

func (v *diffPane) layoutRendered(u *UI, gtx layout.Context, wt core.Worktree, sel string) layout.Dimensions {
	if !v.textOK && !deletedFile(v.diff) {
		return u.loadingHint(gtx, "Reading "+path.Base(sel)+"…")
	}
	v.buildRendered(sel)
	if len(v.md.pairs) == 0 {
		return u.emptyHint(gtx, "Nothing to render.")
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
	if v.doc == nil || !v.doc.split {
		v.syncPlaces(u, wt.ID, sel, v.diff, true)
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
	var detail github.Detail
	if v.pr > 0 && u.pulls != nil {
		detail, _ = u.pulls.PRDetail(wt.ID, v.pr)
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
	c := &u.review.composer
	composerPair := -1
	if c.open && c.path == sel && c.ctx.Same(v.contextKey()) && (v.doc == nil || !v.doc.split && c.pane == v.doc.st.paneID) {
		composerPair = v.mdPairOf(c.side, c.end)
		keep[composerPair] = true
	}
	for pair, btn := range v.md.foldBtns {
		if btn.Clicked(gtx) {
			v.md.opened[pair] = true
		}
	}
	v.layMDLines(keep)
	if v.md.scrollPair >= 0 {
		if l := v.mdLineOfPair(v.md.scrollPair); l >= 0 {
			v.md.list.ScrollTo(max(l-2, 0))
		}
		v.md.scrollPair = -1
	}
	v.md.width = gtx.Constraints.Max.X
	drag := -1
	if v.md.textSel.dragging {
		drag = v.md.textSel.lastLine
	} else if v.md.sel.active {
		drag = v.md.sel.from
	}
	if drag >= 0 && drag < len(v.md.tags) && v.md.lines[drag].fold == 0 {
		v.mdPointer(u, gtx, wt, sel, drag)
	}
	return layoutList(gtx, &v.md.list.List, len(v.md.lines), func(gtx layout.Context, i int) layout.Dimensions {
		l := v.md.lines[i]
		children := []layout.FlexChild{layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return v.layoutMDLine(u, gtx, wt, sel, i)
		})}
		th, composer := threads[l.pair], composerPair == l.pair
		if l.zipped {
			th = mergeMDThreads(th, threads[l.beside])
			composer = composer || composerPair == l.beside
		}
		if l.fold == 0 && (th != nil || composer) {
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return v.layoutMDThreads(u, gtx, wt, detail, th, composer)
			}))
		}
		dims := layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
		if i < len(v.md.heights) {
			v.md.heights[i] = dims.Size.Y
		}
		v.read.shown.add(i, dims.Size.Y)
		return dims
	})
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

func (v *diffPane) layoutMDThreads(u *UI, gtx layout.Context, wt core.Worktree, detail github.Detail, th *mdThreads, composer bool) layout.Dimensions {
	c := &u.review.composer
	column := func(side core.ThreadSide) []layout.FlexChild {
		var out []layout.FlexChild
		if th != nil {
			for _, t := range th.gh[sideIndex(side)] {
				out = append(out, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.layoutGitHubThread(gtx, wt, detail, t, true)
				}))
			}
			for _, t := range th.ours[sideIndex(side)] {
				out = append(out, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.layoutThread(gtx, wt, t, v.frame)
				}))
			}
		}
		if composer && c.side == side {
			out = append(out, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.layoutComposer(gtx, wt)
			}))
		}
		return out
	}
	if v.unified {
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

func (v *diffPane) mdMargin(gtx layout.Context) int {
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

func (v *diffPane) mdColumnIn(u *UI, gtx layout.Context, width int) mdColumn {
	st := u.mdFileStyle()
	left := v.mdMargin(gtx) + gtx.Dp(theme.Pad)
	room := max(width-left-gtx.Dp(theme.Pad), 0)
	text := room
	if m := u.mdMeasure(); m > 0 {
		text = min(room, st.em(gtx, m))
	}
	return mdColumn{left: left, text: text, free: room - text}
}

type mdLaid struct {
	call         op.CallOp
	h            int
	lineY, lineH int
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
	parts    [][]markedInline
	code     []gitdiff.Span
	codeMark inlineMark
}

type mdCell struct {
	side  core.ThreadSide
	row   int
	state mdCellState
	marks mdCellMarks
}

func mdPartInlines(r mdRow, k int) []markdown.Inline {
	switch r.kind {
	case mdRowTable:
		if row := r.block.Rows[r.index]; k < len(row) {
			return row[k]
		}
	case mdRowItem:
		if len(r.own) == 1 {
			return r.own[0].Inlines
		}
	case mdRowBlock:
		return r.block.Inlines
	}
	return nil
}

func trackable(o, n mdRow) bool {
	if o.kind != n.kind || len(mdParts(o)) != 1 || len(mdParts(n)) != 1 {
		return false
	}
	if picturesOnly(o.block) || picturesOnly(n.block) {
		return false
	}
	switch o.kind {
	case mdRowItem:
		return true
	case mdRowBlock:
		return o.block.Kind == n.block.Kind && o.block.Level == n.block.Level
	}
	return false
}

func (v *diffPane) mdCellFor(p mdPair, side core.ThreadSide) mdCell {
	c := mdCell{side: side, row: p.rowOn(side)}
	if c.row < 0 {
		return c
	}
	switch p.kind {
	case mdFormat:
		c.state = cellFormat
	case mdChanged, mdRemoved, mdAdded:
		c.state = cellAdd
		if side == core.SideOld {
			c.state = cellDel
		}
	}
	if p.kind != mdChanged {
		return c
	}
	r := v.md.sideRows(side)[c.row]
	spans, mark := p.words.new, markAdd
	if side == core.SideOld {
		spans, mark = p.words.old, markDel
	}
	if r.kind == mdRowCode {
		if len(spans) > 0 {
			c.marks.code, c.marks.codeMark = spans[0], mark
		}
		return c
	}
	c.marks.parts = make([][]markedInline, len(spans))
	for k, sp := range spans {
		if len(sp) > 0 {
			c.marks.parts[k] = splitMarks(mdPartInlines(r, k), sp, mark)
		}
	}
	return c
}

func (v *diffPane) mdLineCells(l mdLine) []mdCell {
	if !v.unified {
		return []mdCell{v.mdCellFor(v.linePair(l, core.SideOld), core.SideOld), v.mdCellFor(v.linePair(l, core.SideNew), core.SideNew)}
	}
	p := v.md.pairs[l.pair]
	switch p.kind {
	case mdRemoved:
		return []mdCell{v.mdCellFor(p, core.SideOld)}
	case mdChanged:
		o, n := v.md.old[p.old], v.md.rows[p.new]
		if !trackable(o, n) || len(p.words.old) == 0 {
			return []mdCell{v.mdCellFor(p, core.SideOld), v.mdCellFor(p, core.SideNew)}
		}
		track := trackChanges(mdPartInlines(o, 0), p.words.old[0], mdPartInlines(n, 0), p.words.new[0])
		return []mdCell{{side: core.SideNew, row: p.new, state: cellTrack, marks: mdCellMarks{parts: [][]markedInline{track}}}}
	}
	return []mdCell{v.mdCellFor(p, core.SideNew)}
}

var mdPairNames = [...]string{"same", "format", "changed", "removed", "added"}

func (v *diffPane) layoutMDLine(u *UI, gtx layout.Context, wt core.Worktree, sel string, i int) layout.Dimensions {
	if v.doc != nil {
		return v.layoutDocLine(u, gtx, wt, sel, i)
	}
	l := v.md.lines[i]
	if l.fold > 0 {
		return v.layoutMDFold(u, gtx, l)
	}
	v.mdPointer(u, gtx, wt, sel, i)
	width := gtx.Constraints.Max.X
	cells := v.mdLineCells(l)
	var size image.Point
	if v.unified {
		y := 0
		col := v.mdColumnIn(u, gtx, width)
		for k, c := range cells {
			laid := v.recordMDCell(u, gtx, wt, sel, c, col)
			st := op.Offset(image.Pt(0, y)).Push(gtx.Ops)
			v.paintMDCell(u, gtx, i, c, width, laid.h, laid)
			st.Pop()
			y += laid.h
			if k == 0 && len(cells) == 2 {
				v.md.splits[i] = y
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
		fillRectAt(gtx, image.Rect(half, 0, half+1, h), theme.Border)
		size = image.Pt(width, h)
	}
	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
	defer pointer.PassOp{}.Push(gtx.Ops).Pop()
	event.Op(gtx.Ops, &v.md.tags[i])
	from := func(side core.ThreadSide) int {
		if ri := v.linePair(l, side).rowOn(side); ri >= 0 {
			return v.md.sideRows(side)[ri].from
		}
		return 0
	}
	kind := mdPairNames[v.md.pairs[l.pair].kind]
	if l.zipped {
		kind = "removed+added"
	}
	semanticArea(gtx, fmt.Sprintf("md-pair:%s:%d:%d", kind, from(core.SideOld), from(core.SideNew)))
	return layout.Dimensions{Size: size}
}

func (v *diffPane) recordMDCell(u *UI, gtx layout.Context, wt core.Worktree, sel string, c mdCell, col mdColumn) mdLaid {
	if c.row < 0 {
		return mdLaid{h: gtx.Dp(22)}
	}
	rows := v.md.sideRows(c.side)
	r := rows[c.row]
	st := u.mdFileStyle()
	indent := st.em(gtx, st.MarkerWidth) * r.depth
	textW := max(col.text-indent, 0)
	wide := v.mdRowWidth(u, gtx, st, c, r, textW, min(int(float32(textW)*st.Table.Max), textW+col.free))
	above := v.mdAbove(gtx, st, rows, c.row)
	m := op.Record(gtx.Ops)
	cgtx := gtx
	cgtx.Constraints = layout.Constraints{Max: image.Pt(max(textW, wide), gtx.Constraints.Max.Y)}
	left := col.left + indent
	off := op.Offset(image.Pt(left, above)).Push(gtx.Ops)
	if v.md.geoms == nil {
		v.md.geoms = map[mdPartKey]mdPartGeom{}
	}
	sink := &proseSink{side: c.side, row: c.row, origin: image.Pt(left, above),
		register: func(k mdPartKey, g mdPartGeom) { v.md.geoms[k] = g },
		selected: v.mdSelectedRange}
	prev, prevStyle := u.md.sink, u.md.style
	u.md.sink, u.md.style = sink, st
	if u.md.currentIn != nil && c.side == core.SideNew {
		u.md.expectCurrent(u.md.currentIn(r.from, r.to))
	}
	dims := v.mdRowContent(u, cgtx, wt, sel, c, rows, st, wide)
	u.md.expectCurrent(-1)
	u.md.sink, u.md.style = prev, prevStyle
	for k := sink.next; ; k++ {
		if _, ok := v.md.geoms[mdPartKey{c.side, c.row, k}]; !ok {
			break
		}
		delete(v.md.geoms, mdPartKey{c.side, c.row, k})
	}
	off.Pop()
	laid := mdLaid{call: m.Stop(), h: above + dims.Size.Y, extra: max(wide-textW, 0)}
	switch {
	case c.row == len(rows)-1:
		laid.h += v.mdAbove(gtx, st, rows, 0)
	case v.doc == nil && (r.last || r.kind != mdRowTable && r.kind != mdRowCode):
		laid.h += gtx.Dp(theme.PadSmall)
	}
	laid.lineY, laid.lineH = mdFirstLine(gtx, st, r)
	laid.lineY += above
	return laid
}

func (v *diffPane) mdAbove(gtx layout.Context, st *mdStyle, rows []mdRow, i int) int {
	if i > 0 {
		return st.em(gtx, st.rowGap(rows[i-1], rows[i]))
	}
	if v.doc != nil {
		return gtx.Dp(st.Top)
	}
	return gtx.Dp(theme.Pad)
}

func (st *mdStyle) rowGap(prev, cur mdRow) float32 {
	heading := func(r mdRow) int {
		if r.kind == mdRowBlock && r.block.Kind == markdown.Heading {
			return r.block.Level
		}
		return 0
	}
	rule := func(r mdRow) bool { return r.kind == mdRowBlock && r.block.Kind == markdown.Rule }
	switch {
	case (cur.kind == mdRowTable || cur.kind == mdRowCode) && !cur.first:
		return 0
	case heading(prev) > 0:
		return st.head(heading(prev)).Below
	case heading(cur) > 0:
		return st.head(heading(cur)).Above
	case rule(prev) || rule(cur):
		return st.RuleGap
	case cur.depth > 0, cur.kind == mdRowItem && (prev.kind == mdRowItem || prev.depth > 0):
		return st.ItemGap
	}
	return st.Gap
}

func mdFirstLine(gtx layout.Context, st *mdStyle, r mdRow) (y, h int) {
	switch {
	case r.kind == mdRowTable:
		return emPx(gtx, st.tableSize(), st.Table.PadY), emPx(gtx, st.tableSize(), st.Table.Line)
	case r.kind == mdRowCode:
		if r.first {
			y = emPx(gtx, st.preSize(), st.Pre.PadY)
		}
		return y, emPx(gtx, st.preSize(), st.Pre.Line)
	case r.kind == mdRowBlock && r.block.Kind == markdown.Heading:
		h := st.head(r.block.Level)
		return 0, emPx(gtx, st.size(h.Size), h.Line)
	case r.kind == mdRowBlock && r.block.Kind == markdown.Rule:
		return 0, 1
	}
	return 0, emPx(gtx, st.Body, st.Line)
}

func (v *diffPane) mdRowWidth(u *UI, gtx layout.Context, st *mdStyle, c mdCell, r mdRow, textW, limit int) int {
	key := mdBlockKey{c.side, c.row - r.index}
	switch r.kind {
	case mdRowTable:
		t := v.mdTable(key)
		u.mdTableFit(gtx, t, st, r.block, textW, limit)
		return t.shown()
	case mdRowCode:
		cols, ok := v.md.codes[key]
		if !ok {
			for line := range strings.SplitSeq(r.block.Text, "\n") {
				cols = max(cols, utf8.RuneCountInString(mdExpandTabs(line)))
			}
			if v.md.codes == nil {
				v.md.codes = map[mdBlockKey]int{}
			}
			v.md.codes[key] = cols
		}
		size := st.preSize()
		advance := fixed.I(u.strut(gtx, st.Mono, size).advance.Ceil())
		need := (advance * fixed.Int26_6(cols)).Ceil() + 2*emPx(gtx, size, st.Pre.PadX) + 2
		return max(textW, min(need, limit))
	}
	return textW
}

func (v *diffPane) mdTable(key mdBlockKey) *mdTableLaid {
	t, ok := v.md.tables[key]
	if !ok {
		if v.md.tables == nil {
			v.md.tables = map[mdBlockKey]*mdTableLaid{}
		}
		t = &mdTableLaid{}
		v.md.tables[key] = t
	}
	return t
}

func (v *diffPane) paintMDCell(u *UI, gtx layout.Context, i int, c mdCell, width, h int, laid mdLaid) {
	size := image.Pt(width, h)
	if c.row < 0 {
		fillRectAt(gtx, image.Rectangle{Max: size}, theme.Surface)
		return
	}
	r := v.md.sideRows(c.side)[c.row]
	switch c.state {
	case cellDel:
		fillRectAt(gtx, image.Rectangle{Max: size}, theme.DiffDelSoft)
	case cellAdd:
		fillRectAt(gtx, image.Rectangle{Max: size}, theme.DiffAddSoft)
	}
	if v.mdSelected(u, i, c.side, r) {
		fillRectAt(gtx, image.Rectangle{Max: size}, theme.Selected)
	}
	if v.doc != nil && v.doc.lit(gtx.Now, r.from, r.to) {
		fillRectAt(gtx, image.Rectangle{Max: size}, theme.DiffAddSoft)
	}
	if v.doc != nil && v.doc.caretIn(r.from, r.to) {
		fillRectAt(gtx, image.Rectangle{Max: size}, theme.Hover)
		fillRectAt(gtx, image.Rect(0, 0, gtx.Dp(3), h), theme.Accent)
	}
	margin := v.mdMargin(gtx)
	numColour := theme.TextFaint
	if v.doc != nil && (v.md.hover.line != i || u.modal() != "") {
		numColour = color.NRGBA{}
	}
	no := u.label(theme.FontMono, theme.TextSizeSmall, numColour, strconv.Itoa(r.from))
	m := op.Record(gtx.Ops)
	ngtx := gtx
	ngtx.Constraints.Min = image.Point{}
	nd := no.Layout(ngtx)
	ncall := m.Stop()
	st := op.Offset(image.Pt(margin-gtx.Dp(11)-nd.Size.X, laid.lineY+(laid.lineH-nd.Size.Y)/2)).Push(gtx.Ops)
	ncall.Add(gtx.Ops)
	st.Pop()
	bar := image.Rect(margin-gtx.Dp(7), 0, margin-gtx.Dp(4), h)
	switch c.state {
	case cellDel:
		fillRectAt(gtx, bar, theme.Danger)
	case cellAdd:
		fillRectAt(gtx, bar, theme.PROpen)
	case cellTrack:
		mid := h / 2
		fillRectAt(gtx, image.Rect(bar.Min.X, 0, bar.Max.X, mid), theme.Danger)
		fillRectAt(gtx, image.Rect(bar.Min.X, mid, bar.Max.X, h), theme.PROpen)
	case cellFormat:
		dash := max(gtx.Dp(2), 1)
		for y := gtx.Dp(2); y < h-dash; y += 2 * dash {
			fillRectAt(gtx, image.Rect(bar.Min.X, y, bar.Max.X, y+dash), theme.TextFaint)
		}
	}
	if c.state != cellPlain {
		name := map[mdCellState]string{cellFormat: "format", cellDel: "del", cellAdd: "add", cellTrack: "track"}[c.state]
		bc := clip.Rect(bar).Push(gtx.Ops)
		semanticArea(gtx, fmt.Sprintf("md-bar:%s:%s:%d", name, c.side, r.from))
		bc.Pop()
	}
	laid.call.Add(gtx.Ops)
	hv := v.md.hover
	if hv.line == i && hv.side == c.side && u.modal() == "" {
		px, py := gtx.Dp(20), gtx.Dp(18)
		ps := op.Offset(image.Pt(gtx.Dp(2), laid.lineY+(laid.lineH-py)/2)).Push(gtx.Ops)
		pc := clip.Rect{Max: image.Pt(px, py)}.Push(gtx.Ops)
		fillRoundRectAt(gtx, image.Rect(0, 0, px, py), theme.Accent, gtx.Dp(theme.Radius))
		pgtx := gtx
		pgtx.Constraints = layout.Exact(image.Pt(px, py))
		layout.Center.Layout(pgtx, func(gtx layout.Context) layout.Dimensions {
			return smallIconColour(gtx, u.icons.add, 14, theme.TextOnAccent)
		})
		semanticArea(gtx, fmt.Sprintf("md-plus:%s:%d", c.side, r.from))
		pc.Pop()
		ps.Pop()
		x := int(hv.pos.X)
		if !v.unified && c.side == core.SideNew {
			x -= (v.md.width-1)/2 + 1
		}
		if c.state == cellFormat && x >= bar.Min.X-gtx.Dp(6) && x < margin {
			why := "Only the Markdown changed (line breaks or markers); the text reads the same."
			if isHTMLPath(v.path) {
				why = "Only the HTML changed (tags or attributes); the text reads the same."
			}
			u.tooltipBox(gtx, "tooltip:md-format", image.Pt(margin, h), tipRight, 300,
				u.label(theme.FontUI, theme.TextSizeSmall, theme.Text, why).Layout)
		}
	}
}

func (v *diffPane) layoutMDFold(u *UI, gtx layout.Context, l mdLine) layout.Dimensions {
	if v.md.foldBtns == nil {
		v.md.foldBtns = map[int]*widget.Clickable{}
	}
	btn, ok := v.md.foldBtns[l.pair]
	if !ok {
		btn = &widget.Clickable{}
		v.md.foldBtns[l.pair] = btn
	}
	if btn.Clicked(gtx) {
		v.md.opened[l.pair] = true
		gtx.Execute(op.InvalidateCmd{})
	}
	s := fmt.Sprintf("%d unchanged blocks", l.fold)
	p := v.md.pairs[l.pair]
	for _, side := range []core.ThreadSide{core.SideNew, core.SideOld} {
		if ri := p.rowOn(side); ri >= 0 {
			if first := strings.Join(mdParts(v.md.sideRows(side)[ri]), " "); first != "" {
				s += " · " + truncateRunes(first, 90)
			}
			break
		}
	}
	width := gtx.Constraints.Max.X
	h := gtx.Dp(24)
	return btn.Layout(gtx, labelled(fmt.Sprintf("md-fold:%d", l.pair), func(gtx layout.Context) layout.Dimensions {
		fillRectAt(gtx, image.Rect(0, 0, width, h), theme.Surface)
		fillRectAt(gtx, image.Rect(0, 0, width, 1), theme.BorderLight)
		fillRectAt(gtx, image.Rect(0, h-1, width, h), theme.BorderLight)
		gtx.Constraints = layout.Exact(image.Pt(width, h))
		return layout.Inset{Left: theme.Pad * 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return smallIconColour(gtx, u.icons.collapsed, 14, theme.TextFaint)
				}),
				hspace(theme.PadSmall),
				layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, s).Layout),
			)
		})
	}))
}

func truncateRunes(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}

func (v *diffPane) mdSelected(u *UI, i int, side core.ThreadSide, r mdRow) bool {
	if s := v.md.sel; s.active {
		return s.side == side && i >= min(s.from, s.to) && i <= max(s.from, s.to)
	}
	c := &u.review.composer
	return c.open && c.path == v.path && c.side == side && r.from <= c.end && r.to >= c.start
}

func (v *diffPane) mdRowContent(u *UI, gtx layout.Context, wt core.Worktree, sel string, c mdCell, rows []mdRow, st *mdStyle, wide int) layout.Dimensions {
	i, r := c.row, rows[c.row]
	id := fmt.Sprintf("diffmd:%s:%s/%d", c.side, sel, i)
	open := func(link string) { u.openDocLink(wt, link) }
	if v.doc != nil {
		open = v.doc.link
	}
	var marked []markedInline
	if len(c.marks.parts) > 0 {
		marked = c.marks.parts[0]
	}
	switch r.kind {
	case mdRowItem:
		return v.mdItemRow(u, gtx, id, st, r, marked, open)
	case mdRowTable:
		return labelledBox(fmt.Sprintf("md-table-row:%d", r.from), func(gtx layout.Context) layout.Dimensions {
			return u.mdTableCells(gtx, id, st, v.mdTable(mdBlockKey{c.side, i - r.index}), r.block, r.index, c.marks.parts, open)
		})(gtx)
	case mdRowCode:
		return v.mdCodeRow(u, gtx, id, st, r, c, wide)
	}
	body := func(gtx layout.Context) layout.Dimensions {
		switch {
		case marked != nil && r.block.Kind == markdown.Heading:
			return u.mdHeading(gtx, id, r.block, marked, open, theme.Text)
		case marked != nil:
			return u.mdMarkedText(gtx, id, marked, u.bodyRun(gtx, st, theme.Text), open)
		}
		return u.mdBlock(gtx, id, r.block, open, theme.Text)
	}
	if r.block.Kind == markdown.Paragraph {
		imgs, only := v.docImages(u, wt, c.side, r.block)
		switch {
		case only:
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, imgs...)
		case len(imgs) > 0:
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, append([]layout.FlexChild{layout.Rigid(body)}, imgs...)...)
		}
	}
	return body(gtx)
}

func (v *diffPane) mdItemRow(u *UI, gtx layout.Context, id string, st *mdStyle, r mdRow, marked []markedInline, open func(string)) layout.Dimensions {
	run := u.bodyRun(gtx, st, theme.Text)
	base := u.proseOrigin()
	column := max(u.mdMarker(gtx, id, st, r, run), st.em(gtx, st.MarkerWidth))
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
	fillRoundRectAt(gtx, box, edge, radius)
	fillRoundRectAt(gtx, box.Inset(1), fill, max(radius-1, 0))
}

func (v *diffPane) mdCodeRow(u *UI, gtx layout.Context, id string, st *mdStyle, r mdRow, c mdCell, boxW int) layout.Dimensions {
	line := mdCodeLine(r)
	size := st.preSize()
	padX, padY := emPx(gtx, size, st.Pre.PadX), emPx(gtx, size, st.Pre.PadY)
	top, bottom := 0, 0
	if r.first {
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
	spans := codeSpans(u.md.text(id).codeTokens(r.block.Lang, drawn), st.Mono, size)
	lead := u.mdLead(gtx, st.Mono, size, st.Pre.Line)
	if stems := u.stemTable(gtx, st.Mono, size); stems != nil {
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
	boxSlice(gtx, dims.Size, r.first, r.last, fill, edge, gtx.Dp(st.Pre.Radius))
	call.Add(gtx.Ops)
	return dims
}

func mdCodeLine(r mdRow) string {
	if r.hasLine {
		return r.line
	}
	text := r.block.Text
	for range r.index {
		text = text[strings.IndexByte(text, '\n')+1:]
	}
	line, _, _ := strings.Cut(text, "\n")
	return line
}

func mdExpandTabs(line string) string {
	return strings.ReplaceAll(line, "\t", "    ")
}

func (u *UI) mdMarker(gtx layout.Context, id string, st *mdStyle, r mdRow, run mdSetting) int {
	list, i := r.block, r.index
	it := list.Items[i]
	sp := proseSpan{Font: st.Face, Size: st.Body, Color: st.Marker}
	sp.Font.Weight = st.Text
	end := st.em(gtx, st.MarkerWidth) - st.em(gtx, st.MarkerEnd)
	switch {
	case it.Task != nil:
		ic, c := u.icons.unchecked, theme.TextFaint
		if *it.Task {
			ic, c = u.icons.checked, theme.Accent
		}
		side := gtx.Dp(16)
		x := 0
		if st.MarkerEnd > 0 {
			x = max(end-side, 0)
		}
		box := labelledBox(fmt.Sprintf("md-task:%s/%d:%t", id, i, *it.Task), func(gtx layout.Context) layout.Dimensions {
			defer op.Offset(image.Pt(x, max(run.Lead.Px-side, 0)/2)).Push(gtx.Ops).Pop()
			return smallIconColour(gtx, ic, 16, c)
		})
		gtx.Constraints.Min = image.Point{}
		tick := u.md.tick
		if tick == nil {
			box(gtx)
			return 0
		}
		click := u.stripButton("md-task", fmt.Sprintf("%s/%d", id, i))
		if click.Clicked(gtx) {
			tick(it.From)
		}
		click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			pointer.CursorPointer.Add(gtx.Ops)
			return box(gtx)
		})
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
			return x + d.Size.X + st.em(gtx, st.MarkerEnd)
		}
		d := u.mdPlain(gtx, id+"/marker", sp, run.Lead)
		return d.Size.X + st.em(gtx, 0.3)
	}
	if st.BulletSize > 0 {
		side := st.em(gtx, st.BulletSize)
		at := image.Pt(st.em(gtx, st.BulletPad), st.em(gtx, st.BulletTop))
		box := image.Rectangle{Min: at, Max: at.Add(image.Pt(side, side))}
		switch r.depth {
		case 0:
			fillEllipse(gtx, box, st.Marker)
		case 1:
			off := op.Offset(box.Min).Push(gtx.Ops)
			u.strokes.ellipse(gtx, box.Size(), 1, st.Marker)
			off.Pop()
		default:
			fillRectAt(gtx, box, st.Marker)
		}
		return 0
	}
	sp.Text = st.Bullets[r.depth%len(st.Bullets)]
	defer op.Offset(image.Pt(st.em(gtx, st.BulletPad), 0)).Push(gtx.Ops).Pop()
	u.mdPlain(gtx, id+"/marker", sp, run.Lead)
	return 0
}

var prRefRE = regexp.MustCompile(`^#\d+$`)

func (u *UI) openDocLink(wt core.Worktree, link string) {
	switch {
	case strings.HasPrefix(link, "https://"), strings.HasPrefix(link, "http://"), strings.HasPrefix(link, "mailto:"),
		prRefRE.MatchString(link), strings.HasPrefix(link, "@"):
		u.openLink(wt, link)
	}
}

func (v *diffPane) mdSideAt(i int, p f32.Point) (core.ThreadSide, int, bool) {
	l := v.md.lines[i]
	if l.fold > 0 {
		return "", 0, false
	}
	pair := v.md.pairs[l.pair]
	side, x := core.SideNew, int(p.X)
	switch {
	case !v.unified:
		if half := (v.md.width - 1) / 2; x < half {
			side = core.SideOld
		} else {
			x -= half + 1
		}
	case pair.kind == mdRemoved:
		side = core.SideOld
	case pair.kind == mdChanged && int(p.Y) < v.md.splits[i]:
		side = core.SideOld
	}
	return side, x, v.linePair(l, side).rowOn(side) >= 0
}

func (v *diffPane) mdPointer(u *UI, gtx layout.Context, wt core.Worktree, sel string, i int) {
	tag := &v.md.tags[i]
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
			e.Position.X -= float32(v.md.lefts[i])
			if e.Kind == pointer.Press && v.doc.press(u, gtx, v, i, e) {
				continue
			}
		}
		switch e.Kind {
		case pointer.Enter, pointer.Move:
			if v.md.sel.active {
				continue
			}
			v.md.hover = mdHover{line: -1}
			if side, _, ok := v.mdSideAt(i, e.Position); ok {
				v.md.hover = mdHover{line: i, side: side, pos: e.Position}
			}
		case pointer.Leave:
			if v.md.hover.line == i && !v.md.sel.active {
				v.md.hover = mdHover{line: -1}
			}
		case pointer.Press:
			side, x, ok := v.mdSideAt(i, e.Position)
			if e.Buttons != pointer.ButtonPrimary || !ok {
				continue
			}
			if v.doc == nil && v.sourceEditable(u) {
				gtx.Execute(key.FocusCmd{Tag: &v.md.keys})
				u.focusArea = areaPane
			}
			if x >= margin {
				if c, local, ok := v.mdCellAt(i, e.Position); ok {
					if pos, ok := v.mdPosAt(c, local); ok {
						v.mdPressText(i, c.side, pos, e.Modifiers.Contain(key.ModShift), gtx.Now)
						continue
					}
				}
				v.md.textSel = mdTextSel{}
				continue
			}
			v.md.textSel = mdTextSel{}
			v.md.sel = lineSelection{active: true, side: side, from: i, to: i}
		case pointer.Drag:
			if v.md.textSel.dragging && v.md.textSel.lastLine == i {
				v.mdDragText(v.mdLineAt(i, e.Position))
				continue
			}
			if v.md.sel.active && v.md.sel.from == i {
				v.md.sel.to = v.mdLineAtY(i, e.Position)
			}
		case pointer.Release:
			if v.md.textSel.dragging && v.md.textSel.lastLine == i {
				v.md.textSel.dragging = false
				continue
			}
			if !v.md.sel.active || v.md.sel.from != i {
				continue
			}
			s := v.md.sel
			v.md.sel = lineSelection{}
			v.openMDComposer(u, wt, sel, s.side, min(s.from, s.to), max(s.from, s.to))
		}
	}
}

func (v *diffPane) mdLineAtY(i int, p f32.Point) int {
	y := int(p.Y)
	j, top := i, 0
	for y >= top+v.md.heights[j] && j < len(v.md.lines)-1 {
		top += v.md.heights[j]
		j++
	}
	for y < top && j > 0 {
		j--
		top -= v.md.heights[j]
	}
	return j
}

func (v *diffPane) openMDComposer(u *UI, wt core.Worktree, sel string, side core.ThreadSide, from, to int) {
	start, end := 0, 0
	rows := v.md.sideRows(side)
	for i := from; i <= to && i < len(v.md.lines); i++ {
		l := v.md.lines[i]
		if l.fold > 0 {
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
	text := v.text
	if side == core.SideOld {
		text = v.md.oldText
	}
	if start == 0 || end > len(text) {
		return
	}
	hunk := ""
	for _, h := range v.diff.Hunks {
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
		c, ok := u.placeComposer(composerState{ctx: core.ThreadContext{Kind: core.ContextFile}, path: sel, start: start, end: end, side: core.SideNew, quote: quote, anchor: end - 1, pane: v.doc.st.paneID})
		if !ok {
			return
		}
		c.before, c.after = linesAround(textLine(text), start, end)
		u.focusArea = areaPane
		return
	}
	v.openComposer(u, wt, sel, hunk, start, end, side, quote, v.rowOfLine(side, end))
	u.focusArea = areaPane
}

func (v *diffPane) commentOnMDHover(u *UI, wt core.Worktree) {
	if h := v.md.hover; h.line >= 0 {
		v.openMDComposer(u, wt, v.path, h.side, h.line, h.line)
		return
	}
	for i, l := range v.md.lines {
		if l.fold > 0 {
			continue
		}
		if v.md.pairs[l.pair].kind.changed() {
			side := core.SideNew
			if v.linePair(l, side).new < 0 {
				side = core.SideOld
			}
			v.openMDComposer(u, wt, v.path, side, i, i)
			return
		}
	}
}

func (v *diffPane) mdChangeStarts() []int {
	var out []int
	prev := false
	least := max(mdFoldsAround(v.md.pairs), mdFormat)
	for i, l := range v.md.lines {
		changed := l.fold == 0 && v.md.pairs[l.pair].kind >= least
		if changed && !prev {
			out = append(out, i)
		}
		prev = changed
	}
	return out
}

func (v *diffPane) mdStep(step int) {
	cur := v.md.list.Position.First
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
		v.md.list.ScrollTo(target)
	}
}

func (v *diffPane) mdChanges() int {
	n, prev := 0, false
	for _, p := range v.md.pairs {
		if p.kind.changed() && !prev {
			n++
		}
		prev = p.kind.changed()
	}
	return n
}

func (v *diffPane) mdScrollToThread(u *UI, sel string, t core.Thread) bool {
	if !v.textOK && !deletedFile(v.diff) {
		return false
	}
	v.buildRendered(sel)
	v.syncPlaces(u, v.wt, sel, v.diff, true)
	if pl, ok := v.places.placeOf(t.ID); ok {
		v.md.scrollPair = v.mdPairOf(pl.side, pl.end)
	}
	return true
}

func (v *diffPane) drawsSVG(u *UI, sel string) bool {
	return v.md.on && u.images != nil && diffimage.IsSVG(sel)
}

func (v *diffPane) renderChip(u *UI, gtx layout.Context, sel string) layout.Dimensions {
	if !v.canRender(u, sel) && !(u.images != nil && diffimage.IsSVG(sel)) {
		return layout.Dimensions{}
	}
	return layout.Inset{Left: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return u.chip(gtx, &v.md.chip, "diff:rendered", "Rendered", v.md.on)
	})
}

func isDiagram(lang string) bool { return strings.EqualFold(strings.TrimSpace(lang), "mermaid") }
