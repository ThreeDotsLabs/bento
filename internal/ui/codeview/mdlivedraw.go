package codeview

import (
	"image"
	"image/color"
	"math"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/editor/buffer"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/markdown"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

const caretBlink = 530 * time.Millisecond

type liveGeom struct {
	row             int
	at              image.Point
	l               *ProseLayout
	t               liveText
	drawn           liveView
	ascent, descent int
	lead            int
	width           int
	scrolled        int
}

func (g liveGeom) left() int { return g.at.X + g.scrolled }

func (g liveGeom) view(buf *buffer.Buffer) liveView {
	if g.drawn.runs != nil {
		return g.drawn
	}
	return g.t.view(buf, buffer.Pos{}, false)
}

type liveLink struct {
	target string
	row    int
	box    image.Rectangle
}

func (u *CodeView) liveText(gtx layout.Context, id string, l *mdLive, t liveText, colour color.NRGBA) layout.Dimensions {
	st := u.mdStyle()
	t = l.selLines().shows(t)
	run := u.BodyRun(gtx, st, colour)
	if t.kind == liveHead {
		run = u.HeadRun(gtx, st, t.block.Level, colour)
	}
	face := st.Face
	if t.kind == liveOpen {
		run = u.openRun(gtx, st)
		face = st.Mono
	}
	_, at, p, here := l.caret()
	here = here && at.from == t.from
	var v liveView
	if here {
		t.trail = at.trail
	}
	if here || t.shown {
		v = t.view(l.st.Buf, p, here && !l.pressing())
	}
	spans := u.liveSpans(l.st.Buf, st, t, v, run)
	lead := u.liveLead(gtx, id, l, spans, v, run)
	if from, to, _, ok := l.selectedIn(v); ok {
		spans = st.selectedMarks(spans, from, to)
	}
	spans, found := l.foundIn(u, spans, t, v)
	width := gtx.Constraints.Max.X
	if lead > 0 {
		defer op.Offset(image.Pt(-lead, 0)).Push(gtx.Ops).Pop()
		u.setProseOrigin(u.proseOrigin().Sub(image.Pt(lead, 0)))
		width += lead
	}
	laid := u.MdRef().text(id).LaidOut(gtx, u.Th.Shaper, spans, width, run.Lead)
	if laid.Runes == 0 {
		laid.Size.Y = run.Lead.Px
	}
	dims := laid.dims()

	face.Weight = run.Weight
	strut := u.strut(gtx, face, run.Size)
	g := liveGeom{at: u.proseOrigin(), l: laid, t: t, drawn: v, ascent: strut.ascent, descent: strut.descent, lead: run.Lead.Px, width: width}
	if s := u.MdRef().sink; s != nil {
		g.row = s.row
		if s.off == 0 {
			k := mdPartKey{s.side, s.row, s.next}
			s.next++
			s.register(k, mdPartGeom{origin: s.origin, layout: laid, apart: s.apart})
			s.apart = false
		}
	}
	if t.kind == liveOpen {
		g.scrolled = l.wideOf(t).x
	}
	l.geoms[t.from.Line] = g
	if l.measuring {
		return dims
	}
	selected, end := l.selectionRects(gtx, st, g)
	kit.FillRectAt(gtx, end, theme.TextSelection)
	dims = kit.LabelledBox("md-text:"+laid.Text(), func(gtx layout.Context) layout.Dimensions {
		laid.paintBoxes(gtx)
		for _, rc := range selected {
			kit.FillRectAt(gtx, rc, theme.TextSelection)
		}
		for _, f := range found {
			for _, rc := range laid.Rects(f.from, f.to) {
				u.FindFill(gtx, rc, f.current)
			}
		}
		laid.paint(gtx, u.Th.Shaper)
		area := clip.Rect{Max: image.Pt(width, dims.Size.Y)}.Push(gtx.Ops)
		pointer.CursorText.Add(gtx.Ops)
		area.Pop()
		return dims
	})(gtx)
	if here {
		u.liveCaret(gtx, l, g, p, run, face)
	}
	return dims
}

func (u *CodeView) liveLead(gtx layout.Context, id string, l *mdLive, spans []ProseSpan, v liveView, run MdSetting) int {
	if !v.t.shown || v.t.kind.written() || l.hang.line != v.t.from.Line || l.hang.room == 0 {
		return 0
	}
	n := v.offset(v.t.body)
	if n == 0 || len(spans) == 0 {
		return 0
	}
	lead := spans[0]
	lead.Text = string([]rune(lead.Text)[:min(n, utf8.RuneCountInString(lead.Text))])
	laid := u.MdRef().text(id+":lead").LaidOut(gtx, u.Th.Shaper, []ProseSpan{lead}, math.MaxInt32, run.Lead)
	x, _ := laid.place(laid.Runes)
	return min(x, l.hang.room)
}

func (u *CodeView) liveLinkOver(gtx layout.Context, l *mdLive, i int) {
	if l.link.target == "" || l.link.row != i {
		return
	}
	c := clip.Rect(l.link.box).Push(gtx.Ops)
	kit.LinkCursor(gtx.Ops)
	c.Pop()
	u.liveLinkHint(gtx, l)
}

func (u *CodeView) liveSpans(buf *buffer.Buffer, st *MdStyle, t liveText, v liveView, run MdSetting) []ProseSpan {
	span := func(in markdown.Inline) ProseSpan {
		sp := st.Span(in, run)
		if in.Path != "" && u.DocPathFound(in.Path) {
			sp.Link, sp.Under = mdPathLink+in.Path, proseDotted(theme.TextDim)
		}
		return sp
	}
	if t.kind.written() {
		sp := span(markdown.Inline{Text: mdExpandTabs(buf.Slice(buffer.Range{Start: t.from, End: t.to}))})
		sp.AsTyped = true
		if t.kind == liveSource {
			sp.Color = st.Written
		}
		return []ProseSpan{sp}
	}
	marks := 0
	if v.runs == nil {
		out := make([]ProseSpan, 0, len(t.block.Inlines))
		for _, in := range t.block.Inlines {
			out = append(out, span(in))
		}
		if run.Heading && st.HeadNumbers && len(out) > 0 {
			out = HeadNumbered(out)
		}
		return out
	}
	out := make([]ProseSpan, 0, len(v.runs))
	var last markdown.Inline
	plain := false
	for _, r := range v.runs {
		if r.n == 0 {
			continue
		}
		if !r.faint && plain && r.in == last {
			out[len(out)-1].Text += r.text
			continue
		}
		in := r.in
		in.Text = r.text
		if r.faint {
			in = markdown.Inline{Text: r.text}
		}
		sp := span(in)
		if r.faint {
			sp.Color = st.Mark
			if len(out) == marks {
				marks++
			}
		}
		last, plain = r.in, !r.faint
		out = append(out, sp)
	}
	if run.Heading && st.HeadNumbers && len(out) > marks {
		out = append(out[:marks:marks], HeadNumbered(out[marks:])...)
	}
	return out
}

func (st *MdStyle) selectedMarks(spans []ProseSpan, from, to int) []ProseSpan {
	out, at := spans, 0
	for _, sp := range spans {
		n := utf8.RuneCountInString(sp.Text)
		if a, b := max(at, from), min(at+n, to); sp.Color == st.Mark && a < b {
			out = Recolour(out, a, b, st.MarkSelected)
		}
		at += n
	}
	return out
}

func (l *ProseLayout) place(n int) (x int, line int) {
	for i := len(l.Lines) - 1; i >= 0; i-- {
		frags := l.Lines[i].Frags
		if len(frags) == 0 || i > 0 && frags[0].RuneAt > n {
			continue
		}
		for _, f := range frags {
			if n < f.RuneAt+f.Runes {
				return int(f.stops[max(n-f.RuneAt, 0)].X) - f.origin, i
			}
		}
		f := frags[len(frags)-1]
		return int(f.stops[f.Runes-1].End) - f.origin, i
	}
	return 0, 0
}

func (l *ProseLayout) lineEnds(line int) (from, to int) {
	if line >= len(l.Lines) || len(l.Lines[line].Frags) == 0 {
		return 0, 0
	}
	frags := l.Lines[line].Frags
	from = frags[0].RuneAt
	last := frags[len(frags)-1]
	to = last.RuneAt + last.Runes
	if line == len(l.Lines)-1 {
		return from, to
	}
	if end := l.shown(from, to); end < to {
		return from, end
	}
	return from, max(to-1, from)
}

func (l *ProseLayout) near(line, x int) int {
	from, to := l.lineEnds(line)
	best, away := from, math.MaxInt
	for n := from; n <= to; n++ {
		if n > from && n < len(l.Stops) && l.Stops[n].glyph < 0 && l.Stops[n].X == l.Stops[n-1].X {
			continue
		}
		at, on := l.place(n)
		if on != line {
			continue
		}
		if d := max(at-x, x-at); d < away {
			best, away = n, d
		}
	}
	return best
}

func (l *ProseLayout) lineOf(y int) int {
	for i, ln := range l.Lines {
		if y < ln.Y+ln.Height {
			return i
		}
	}
	return max(len(l.Lines)-1, 0)
}

func (g liveGeom) caretBox(buf *buffer.Buffer, p buffer.Pos, width int) image.Rectangle {
	x, line := g.l.place(g.view(buf).offset(p))
	base := (g.lead-g.ascent-g.descent)/2 + g.ascent
	if line < len(g.l.Lines) {
		base = g.l.Lines[line].Y + g.l.Lines[line].Ascent
	}
	x = max(min(x, g.width-width), 0)
	return image.Rect(x, base-g.ascent, x+width, base+g.descent)
}

func (u *CodeView) liveCaret(gtx layout.Context, l *mdLive, g liveGeom, p buffer.Pos, run MdSetting, face font.Font) {
	st := u.mdStyle()
	box := g.caretBox(l.st.Buf, p, max(gtx.Dp(st.CaretWidth), 1))
	if !l.st.Focused {
		return
	}
	if pre := l.st.ime.Preedit; pre != "" {
		laid := LayoutProse(gtx, u.Th.Shaper, []ProseSpan{{Font: face, Size: run.Size, Color: run.Colour, Text: pre}}, math.MaxInt32, run.Lead)
		if len(laid.Lines) == 0 {
			return
		}
		at := make([]int, laid.Runes+1)
		for n := range at {
			x, _ := laid.place(n)
			at[n] = box.Min.X + x
		}
		line := image.Rect(box.Min.X, box.Min.Y, at[laid.Runes], box.Max.Y)
		kit.FillRectAt(gtx, line, st.under(g.t.kind))
		off := op.Offset(image.Pt(box.Min.X, box.Min.Y+g.ascent-laid.Lines[0].Ascent)).Push(gtx.Ops)
		laid.paint(gtx, u.Th.Shaper)
		off.Pop()
		drawPreeditMarks(gtx, &l.st.ime, at, line, box.Min.Y, box.Dy())
		c := clip.Rect(line).Push(gtx.Ops)
		kit.SemanticArea(gtx, "editor:preedit")
		c.Pop()
		return
	}
	c := clip.Rect(box).Push(gtx.Ops)
	kit.SemanticArea(gtx, "live-caret")
	c.Pop()
	if kit.Tick(gtx, caretBlink, 2) == 0 || gtx.Now.Sub(l.st.lastInput) < caretBlink {
		kit.FillRectAt(gtx, box, st.CaretColour)
	}
}

func (l *mdLive) measure(u *CodeView, gtx layout.Context, wt core.Worktree, i int) int {
	v := l.pane
	if i < 0 || i >= len(v.Md.rows) || l.size.X == 0 {
		return 0
	}
	l.scratch.Reset()
	g := gtx.Disabled()
	g.Ops = &l.scratch
	g.Constraints = layout.Exact(l.size)
	col, _, _ := v.docColumn(u, g, l.size.X)
	l.measuring = true
	defer func() { l.measuring = false }()
	return v.recordMDCell(u, g, wt, l.st.Path, mdCell{side: core.SideNew, row: i}, col).h
}

func (l *mdLive) geom(u *CodeView, gtx layout.Context, wt core.Worktree, i int, t liveText) (g liveGeom, height int, ok bool) {
	delete(l.geoms, t.from.Line)
	height = l.measure(u, gtx, wt, i)
	g, ok = l.geoms[t.from.Line]
	return g, height, ok
}

func (l *mdLive) scrollToCaret(u *CodeView, gtx layout.Context, wt core.Worktree) {
	if !l.reveal || l.drag.on {
		return
	}
	centre, first := l.centre, l.top
	l.reveal, l.centre, l.top = false, false, false
	row, t, p, ok := l.caret()
	if !ok {
		return
	}
	g, _, ok := l.geom(u, gtx, wt, row, t)
	if !ok {
		return
	}
	v := l.pane
	st := u.mdFileStyle()
	box := g.caretBox(l.st.Buf, p, 1).Add(image.Pt(0, g.at.Y))
	if t.kind == liveOpen {
		l.wideOf(t).show(box.Min.X)
	}
	pos := &v.Md.list.Position
	pos.BeforeEnd = true
	room, high := st.Em(gtx, st.ItemGap), l.size.Y
	top, _, _ := l.next(-1, buffer.Pos{}, 1)
	switch {
	case first:
		pos.First, pos.Offset = row, 0
	case centre || pos.Count == 0:
		pos.First, pos.Offset = row, box.Min.Y-high/2
	case row == top && box.Max.Y+room < high:
		if row < pos.First || pos.First == 0 && pos.Offset > 0 || row == pos.First && box.Min.Y < pos.Offset+room {
			pos.First, pos.Offset = 0, 0
		}
	case row < pos.First:
		pos.First, pos.Offset = row, box.Min.Y-room
	default:
		y := -pos.Offset
		for i := pos.First; i < row && y <= 2*high; i++ {
			h := 0
			if i < len(v.Md.heights) {
				h = v.Md.heights[i]
			}
			if h == 0 {
				h = l.measure(u, gtx, wt, i)
			}
			y += h
		}
		switch {
		case y > 2*high:
			pos.First, pos.Offset = row, box.Max.Y+room-high
		case y+box.Min.Y < room:
			pos.Offset += y + box.Min.Y - room
		case y+box.Max.Y > high-room:
			pos.Offset += y + box.Max.Y + room - high
		}
	}
}

func (l *mdLive) onScreen() (image.Rectangle, bool) {
	row, t, p, ok := l.caret()
	if !ok {
		return image.Rectangle{}, false
	}
	return l.placeOn(row, t, p)
}

func (l *mdLive) placeOn(row int, t liveText, p buffer.Pos) (image.Rectangle, bool) {
	v := l.pane
	pos := v.Md.list.Position
	g, ok := l.geoms[t.from.Line]
	if !ok || row < pos.First || row >= pos.First+pos.Count || row >= len(v.Md.heights) {
		return image.Rectangle{}, false
	}
	at := g.at.Add(image.Pt(v.Md.lefts[row], -pos.Offset))
	for i := pos.First; i < row; i++ {
		at.Y += v.Md.heights[i]
	}
	return g.caretBox(l.st.Buf, p, 1).Add(at), true
}

func (v *EditorPane) layoutLive(u *CodeView, gtx layout.Context, st *EditorState, wt core.Worktree) {
	l := v.liveOf(u, st, wt)
	size := gtx.Constraints.Max
	l.size = size
	style := u.mdFileStyle()
	l.half = EmPx(gtx, style.OpenSize(), style.Open.PadY) + EmPx(gtx, style.OpenSize(), style.Open.Line)/2
	l.relook(u)
	l.pane.doc.full = size.X
	u.MdRef().live = l
	defer func() { u.MdRef().live = nil }()
	l.firstCaret(u, gtx, wt)
	v.handleInput(u, gtx, st, wt)
	l.pointed(u, gtx)
	l.dragged(u, gtx)
	l.sync()
	l.readWhole(u, gtx)
	l.holdPin(u, gtx, wt)
	l.dragScroll(u, gtx)
	l.dragWide(u, gtx)
	l.scrollToCaret(u, gtx, wt)

	keys := clip.Rect{}.Push(gtx.Ops)
	event.Op(gtx.Ops, &st.Tag)
	keys.Pop()
	v.showFindIn(u, st)
	u.MdRef().tick = func(line int) { v.tickTask(u, st, line-1, gtx.Now) }
	l.pane.layoutDoc(u, gtx, wt, st.Path)
	l.drawnGen, l.drawnVer = l.gen, l.ver
	u.MdRef().tick = nil
	u.MdRef().Highlight, u.MdRef().currentIn = nil, nil
	pass := pointer.PassOp{}.Push(gtx.Ops)
	under := clip.Rect{Max: size}.Push(gtx.Ops)
	event.Op(gtx.Ops, &l.below)
	event.Op(gtx.Ops, &l.early)
	kit.SemanticArea(gtx, "editor:live")
	under.Pop()
	pass.Pop()

	st.ime.Takes(gtx, st.Focused, l.takesText())
	if box, ok := l.onScreen(); ok {
		st.ime.Tell(gtx, &st.Tag, key.Caret{Pos: f32.Pt(float32(box.Min.X), float32(box.Max.Y)), Ascent: float32(box.Dy())})
	}
}

func (l *mdLive) takesText() bool {
	_, _, _, ok := l.caret()
	return ok
}

func (l *mdLive) belowPressed(gtx layout.Context, u *CodeView, e pointer.Event) {
	v := l.pane
	pos := v.Md.list.Position
	if pos.First+pos.Count < len(v.Md.lines) || len(v.Md.heights) < len(v.Md.lines) {
		return
	}
	y := -pos.Offset
	for _, h := range v.Md.heights[pos.First:] {
		y += h
	}
	if int(e.Position.Y) < y {
		return
	}
	if e.Buttons == pointer.ButtonPrimary {
		v.doc.press(u, gtx)
		l.severalAsked(u, e)
		l.pressed(gtx.Now, gtx, livePlace{pos: l.endPos()}, e.Modifiers.Contain(key.ModShift))
	}
}

func (l *mdLive) foundIn(u *CodeView, spans []ProseSpan, t liveText, v liveView) ([]ProseSpan, []proseFound) {
	st := l.st
	if u.MdRef().Highlight == nil || l.measuring {
		return spans, nil
	}
	i := sort.Search(len(st.Matches), func(i int) bool { return !st.Matches[i].r.Start.Less(t.from) })
	if v.runs == nil && i < len(st.Matches) && st.Matches[i].r.Start.Less(t.to) {
		v = t.view(st.Buf, buffer.Pos{}, false)
	}
	var out []proseFound
	for ; i < len(st.Matches) && st.Matches[i].r.Start.Less(t.to); i++ {
		u.MdRef().met++
		r := st.Matches[i].r
		f := proseFound{from: v.offset(r.Start), to: v.offset(r.End), current: i == st.Find.Cur}
		if f.from == f.to {
			continue
		}
		out = append(out, f)
		if f.current {
			spans = Recolour(spans, f.from, f.to, theme.FindCurrentText)
		}
	}
	return spans, out
}

func (v *DiffPane) livePointer(u *CodeView, gtx layout.Context, i int) {
	l := v.doc.live
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &v.Md.tags[i], Kinds: pointer.Enter | pointer.Leave | pointer.Move | pointer.Press | pointer.Release})
		if !ok {
			return
		}
		e, ok := ev.(pointer.Event)
		if !ok {
			continue
		}
		e.Position.X -= float32(v.Md.lefts[i])
		switch e.Kind {
		case pointer.Enter, pointer.Move:
			v.Md.hover = mdHover{line: i, side: core.SideNew, pos: e.Position}
			l.held = e.Modifiers.Contain(keymap.Shortcut())
			l.over(gtx, i, e.Position)
		case pointer.Leave:
			if v.Md.hover.line == i {
				v.Md.hover = mdHover{line: -1}
				l.over(gtx, -1, e.Position)
			}
		case pointer.Press:
			if e.Buttons != pointer.ButtonPrimary {
				continue
			}
			v.doc.press(u, gtx)
			l.press(u, gtx, i, e)
		case pointer.Release:
			l.letGo(u, gtx)
		}
	}
}

func (l *mdLive) under(i int, p f32.Point) (g liveGeom, pos mdTextPos, ok bool) {
	c, local, ok := l.pane.mdCellAt(i, p)
	if !ok {
		return g, pos, false
	}
	pos, ok = l.pane.mdPosAt(c, local)
	if !ok {
		return g, pos, false
	}
	part := l.pane.Md.geoms[mdPartKey{c.side, pos.row, pos.part}]
	for _, g := range l.geoms {
		if g.l == part.layout && g.row == pos.row {
			at := local.Sub(g.at)
			pos.off = g.l.near(g.l.lineOf(at.Y), at.X)
			return g, pos, true
		}
	}
	return g, pos, false
}

func (l *mdLive) press(u *CodeView, gtx layout.Context, i int, e pointer.Event) {
	v := l.pane
	if int(e.Position.X) < v.mdMargin(gtx) {
		return
	}
	if l.controlAt(i, e.Position) {
		return
	}
	l.held = e.Modifiers.Contain(keymap.Shortcut())
	if l.over(gtx, i, e.Position); l.link.target != "" {
		u.followLink(l.link.target, v.doc.link)
		return
	}
	at, ok := l.placeIn(u, gtx, i, e.Position)
	if !ok {
		return
	}
	if st := u.mdFileStyle(); !at.block && int(e.Position.X) < at.left-st.Em(gtx, st.BulletPad) && l.onBox(i) {
		return
	}
	l.severalAsked(u, e)
	l.pressed(gtx.Now, gtx, at, e.Modifiers.Contain(key.ModShift))
}

func (l *mdLive) severalAsked(u *CodeView, e pointer.Event) {
	if e.Modifiers.Contain(key.ModAlt) {
		u.Code.liveLeaves(u, l.st, leftCarets)
	}
}

func (l *mdLive) onBox(i int) bool {
	r := &l.pane.Md.rows[i]
	return r.Kind == MdRowItem && r.Block.Items[r.index].Task != nil && !l.markerShows(&r.Block.Items[r.index])
}

func (l *mdLive) over(gtx layout.Context, i int, p f32.Point) {
	l.overLine, l.overAt = i, p
	was := l.link
	l.link = liveLink{}
	if l.held && i >= 0 && i < len(l.pane.Md.lines) {
		for _, d := range l.laidAt(i, p) {
			if link, box := d.layout.linkUnder(pt(p).Sub(d.origin)); link != "" {
				l.link = liveLink{target: link, row: i, box: box.Add(d.origin)}
			}
		}
	}
	if l.link != was {
		gtx.Execute(op.InvalidateCmd{})
	}
}

func (u *CodeView) liveLinkHint(gtx layout.Context, l *mdLive) {
	if u.Quiet {
		return
	}
	m := op.Record(gtx.Ops)
	cgtx := gtx
	cgtx.Constraints = layout.Constraints{Max: image.Pt(l.size.X, l.size.Y)}
	cmd, _ := kit.LinkKeys()
	dims := u.LinkHintChip(cgtx, "live:link-hint", []kit.LinkWay{{Keys: cmd, Words: u.liveLinkWords(l.link.target)}}, 0)
	call := m.Stop()
	top := math.MaxInt
	if pos := l.pane.Md.list.Position; l.overLine >= pos.First && l.overLine < len(l.pane.Md.heights) {
		top = l.link.box.Min.Y - pos.Offset
		for i := pos.First; i < l.overLine; i++ {
			top += l.pane.Md.heights[i]
		}
	}
	gap := gtx.Dp(theme.PadSmall)
	at := image.Pt(l.link.box.Min.X, l.link.box.Min.Y-gap-dims.Size.Y)
	if top < gap+dims.Size.Y {
		at.Y = l.link.box.Max.Y + gap
	}
	at.X = max(min(at.X, gtx.Constraints.Max.X-dims.Size.X), 0)
	over := op.Record(gtx.Ops)
	off := op.Offset(at).Push(gtx.Ops)
	call.Add(gtx.Ops)
	off.Pop()
	op.Defer(gtx.Ops, over.Stop())
}

func (l *mdLive) laidAt(i int, p f32.Point) []mdPartGeom {
	var out []mdPartGeom
	on := func(g mdPartGeom) {
		if pt(p).In(image.Rectangle{Min: g.origin, Max: g.origin.Add(g.layout.Size)}) {
			out = append(out, g)
		}
	}
	for k := 0; ; k++ {
		g, ok := l.pane.Md.geoms[mdPartKey{core.SideNew, i, k}]
		if !ok {
			break
		}
		on(g)
	}
	for _, g := range l.geoms {
		if g.row == i {
			on(mdPartGeom{origin: g.at, layout: g.l})
		}
	}
	return out
}

func (u *CodeView) liveLinkWords(link string) string {
	switch {
	case strings.HasPrefix(link, mdPathLink):
		return "Editor"
	case strings.HasPrefix(link, "#") && !prRefRE.MatchString(link):
		return "Go to Heading"
	case strings.Contains(link, "://"), strings.HasPrefix(link, "mailto:"):
		if app := u.OpensWith(link); app != "" {
			return app
		}
		return "Browser"
	case strings.HasPrefix(link, "@"):
		return "Browser"
	case prRefRE.MatchString(link):
		return "Open"
	}
	return "Editor"
}

func (l *mdLive) liveThreads() []core.Thread {
	out := slices.Clone(l.st.cards)
	for i := range out {
		if first, last, ok := l.st.threadLines(out[i].ID); ok {
			out[i].Start, out[i].End, out[i].Side = first+1, last+1, core.SideNew
			out[i].Outdated = l.st.threads[out[i].ID].outdated
		}
	}
	return out
}
