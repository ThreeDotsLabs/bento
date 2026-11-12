package ui

import (
	"fmt"
	"image"
	"path"
	"strings"
	"time"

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
	"github.com/ThreeDotsLabs/bento/internal/editor/buffer"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/lang"
	"github.com/ThreeDotsLabs/bento/internal/markdown"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

const mdRerender = 150 * time.Millisecond

const mdFlash = time.Second

type docMode struct {
	st        *editorState
	link      func(string)
	jump      func(line int)
	split     bool
	full      int
	lastPress time.Time
	lastLine  int
}

func (d *docMode) press(u *UI, gtx layout.Context, v *diffPane, i int, e pointer.Event) bool {
	gtx.Execute(key.FocusCmd{Tag: &d.st.tag})
	u.focusArea = areaPane
	d.st.docFocused = true
	if e.Buttons != pointer.ButtonPrimary {
		return false
	}
	if gtx.Now.Sub(d.lastPress) < 400*time.Millisecond && d.lastLine == i {
		d.lastPress = time.Time{}
		if from, ok := v.docLineFrom(i); ok {
			d.jump(from)
			return true
		}
	}
	d.lastPress, d.lastLine = gtx.Now, i
	return false
}

func (d *docMode) lit(now time.Time, from, to int) bool {
	st := d.st
	if st.flashUntil.IsZero() || !now.Before(st.flashUntil.Add(mdFlash-reloadFlash)) {
		return false
	}
	return from-1 <= st.flash.End.Line && to-1 >= st.flash.Start.Line
}

func (d *docMode) caretIn(from, to int) bool {
	if !d.split || d.st.buf == nil {
		return false
	}
	l := d.st.caret().Line + 1
	return l >= from && l <= to
}

func (v *diffPane) docLineFrom(i int) (int, bool) {
	if i < 0 || i >= len(v.md.lines) {
		return 0, false
	}
	ri := v.linePair(v.md.lines[i], core.SideNew).rowOn(core.SideNew)
	if ri < 0 {
		return 0, false
	}
	return v.md.rows[ri].from, true
}

func (v *diffPane) docColumn(u *UI, gtx layout.Context, full int) (col mdColumn, x, width int) {
	st := u.mdFileStyle()
	pad := gtx.Dp(theme.Pad)
	left := v.mdMargin(gtx) + pad
	right := 2 * pad
	text := max(full-left-right, 0)
	if m := u.mdMeasure(); m > 0 {
		text = min(text, st.em(gtx, m))
	}
	x = max((full-text)/2-left, 0)
	width = left + text + right
	return mdColumn{left: left, text: text, free: max(full-width, 0)}, x, width
}

func breakout(extra, leftRoom, rightRoom int) int {
	return max(min(max(extra/2, extra-rightRoom), leftRoom), 0)
}

func (v *diffPane) layoutDocLine(u *UI, gtx layout.Context, wt core.Worktree, sel string, i int) layout.Dimensions {
	row := gtx.Constraints.Max.X
	full := max(v.doc.full, row)
	col, x, width := v.docColumn(u, gtx, full)
	v.mdPointer(u, gtx, wt, sel, i)
	cells := v.mdLineCells(v.md.lines[i])
	y := 0
	v.md.lefts[i] = x
	for _, c := range cells {
		laid := v.recordMDCell(u, gtx, wt, sel, c, col)
		shift := breakout(laid.extra, x, full-x-width)
		v.md.lefts[i] = x - shift
		cs := op.Offset(image.Pt(x-shift, y)).Push(gtx.Ops)
		v.paintMDCell(u, gtx, i, c, width+laid.extra, laid.h, laid)
		cs.Pop()
		y += laid.h
	}
	size := image.Pt(row, y)
	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
	defer pointer.PassOp{}.Push(gtx.Ops).Pop()
	event.Op(gtx.Ops, &v.md.tags[i])
	from, _ := v.docLineFrom(i)
	semanticArea(gtx, fmt.Sprintf("doc-block:%d", from))
	return layout.Dimensions{Size: size}
}

func (v *diffPane) layoutDoc(u *UI, gtx layout.Context, wt core.Worktree, sel string) {
	size := gtx.Constraints.Max
	v.doc.full = size.X
	rail := v.outlineRail(u, gtx, sel, size.X)
	if rail == 0 {
		v.layoutRendered(u, gtx, wt, sel)
		return
	}
	rgtx := gtx
	rgtx.Constraints = layout.Exact(image.Pt(rail-gtx.Dp(mdOutlineGap)/2, size.Y))
	c := clip.Rect{Max: rgtx.Constraints.Max}.Push(gtx.Ops)
	v.layoutRendered(u, rgtx, wt, sel)
	c.Pop()
	v.layoutOutline(u, gtx, rail)
}

func (u *UI) mdView(st *editorState) string {
	_, _, pane, ok := u.state.Pane(st.paneID)
	if !ok {
		return core.MDSource
	}
	return pane.MDViewIn(u.state.Settings.Editor)
}

func (u *UI) setMDView(st *editorState, view string) {
	if cur := u.mdView(st); cur != core.MDRendered {
		st.lastSource = cur
	}
	u.sink.Push(core.SetEditorView{PaneID: st.paneID, View: view})
}

func (u *UI) toggleRendered(st *editorState) {
	if !core.RendersPath(st.path) {
		return
	}
	if u.mdView(st) == core.MDRendered {
		u.setMDView(st, st.sourceLayout())
		return
	}
	u.setMDView(st, core.MDRendered)
}

func (st *editorState) sourceLayout() string {
	if st.lastSource == core.MDSplit {
		return core.MDSplit
	}
	return core.MDSource
}

func (v *editorPane) docPane(u *UI, st *editorState, wt core.Worktree, gtx layout.Context, split bool) *diffPane {
	if st.doc == nil {
		st.doc = &diffPane{doc: &docMode{st: st}, unified: true}
		st.doc.md.whole = true
		st.doc.md.list.Axis = layout.Vertical
	}
	d := st.doc
	d.doc.split = split
	d.doc.link = func(link string) { u.openEditorLink(st, wt, link) }
	d.doc.jump = func(line int) { u.jumpToSource(st, line) }
	d.wt, d.path, d.textOK = wt.ID, st.path, true
	if st.docVer == st.buf.Version() && d.text != nil {
		return d
	}
	if split && !st.lastEdit.IsZero() && gtx.Now.Sub(st.lastEdit) < mdRerender {
		u.wakeAt(st.lastEdit.Add(mdRerender))
		return d
	}
	top := -1
	if len(d.md.lines) > 0 {
		top, _ = d.docLineFrom(min(d.md.list.Position.First, len(d.md.lines)-1))
	}
	st.docVer = st.buf.Version()
	lines := make([]string, st.buf.LineCount())
	for i := range lines {
		lines[i] = st.buf.Line(i)
	}
	d.text, d.diff = lines, gitdiff.FileDiff{}
	d.md.key = ""
	if top > 0 {
		d.buildRendered(st.path)
		if p := d.mdPairOf(core.SideNew, top); p >= 0 {
			d.md.scrollPair = p
		}
	}
	return d
}

func (v *editorPane) showFindIn(u *UI, st *editorState) {
	if !st.find.open {
		return
	}
	u.md.highlight = st.find.finder
	u.md.currentIn = func(from, to int) int {
		cur := st.find.cur
		if cur < 0 || cur >= len(st.matches) {
			return -1
		}
		if line := st.matches[cur].r.Start.Line + 1; line < from || line > to {
			return -1
		}
		n := 0
		for i := cur - 1; i >= 0 && st.matches[i].r.Start.Line+1 >= from; i-- {
			n++
		}
		return n
	}
}

func (v *editorPane) layoutRenderedView(u *UI, gtx layout.Context, st *editorState, wt core.Worktree) layout.Dimensions {
	size := gtx.Constraints.Max
	gtx.Constraints = layout.Exact(size)
	fill(gtx, theme.Bg)
	st.rendered = true
	v.handleInput(u, gtx, st, wt)
	kc := clip.Rect{}.Push(gtx.Ops)
	event.Op(gtx.Ops, &st.tag)
	kc.Pop()
	d := v.docPane(u, st, wt, gtx, false)
	v.showFindIn(u, st)
	if isMarkdownPath(st.path) {
		u.md.tick = func(line int) { v.tickTask(u, st, line-1, gtx.Now) }
	}
	d.layoutDoc(u, gtx, wt, st.path)
	u.md.tick = nil
	u.md.highlight, u.md.currentIn = nil, nil
	return layout.Dimensions{Size: size}
}

func (v *editorPane) handleRenderedKey(u *UI, gtx layout.Context, st *editorState, wt core.Worktree, e key.Event) {
	d := st.doc
	if a, ok := u.paneMatch(e, keymap.Editor, keymap.Pane); ok {
		switch a {
		case keymap.EditCopy:
			if d != nil {
				if text := d.mdSelectedText(); text != "" {
					u.pendingCopy = text
				}
			}
		case keymap.EditSelectAll:
			if d != nil {
				d.mdSelectAll()
			}
		case keymap.EditorToggleRendered:
			u.toggleRendered(st)
		case keymap.EditorSoftWrap:
			u.toggleEditorWrap(st)
		case keymap.EditorCommentLines:
			if d != nil {
				d.commentOnMDHover(u, wt)
			}
		case keymap.EditorZoomIn:
			u.zoomReading(1)
		case keymap.EditorZoomOut:
			u.zoomReading(-1)
		case keymap.EditorZoomReset:
			u.zoomReading(0)
		case keymap.EditorSave:
			v.save(u, st)
		case keymap.FindInPage:
			v.openFind(u, gtx, st, false)
		case keymap.EditorFindNext:
			v.stepFind(u, gtx, st, 1)
		case keymap.EditorFindPrev:
			v.stepFind(u, gtx, st, -1)
		case keymap.EditorGotoSymbol:
			u.openSymbols()
		case keymap.EditorGotoLine:
			u.setMDView(st, st.sourceLayout())
			u.openGotoLine()
		default:
			if strings.HasPrefix(string(a), "editor.") {
				v.readOnlyNudge(u, st)
				return
			}
			u.runAction(gtx, a)
		}
		return
	}
	if d == nil {
		return
	}
	pos := &d.md.list.Position
	page := max(st.viewH*3/4, 1)
	switch e.Name {
	case key.NameUpArrow:
		pos.Offset -= gtx.Dp(40)
	case key.NameDownArrow:
		pos.Offset += gtx.Dp(40)
	case key.NamePageUp:
		pos.Offset -= page
	case key.NamePageDown, key.NameSpace:
		pos.Offset += page
	case key.NameHome:
		d.md.list.ScrollTo(0)
	case key.NameEnd:
		d.md.list.ScrollTo(len(d.md.lines))
	case key.NameEscape:
		d.md.textSel = mdTextSel{}
	case key.NameDeleteBackward, key.NameDeleteForward, key.NameReturn, key.NameEnter, key.NameTab:
		v.readOnlyNudge(u, st)
	default:
		if e.Modifiers.Contain(key.ModCommand) && (e.Name == "V" || e.Name == "X" || e.Name == "Z") {
			v.readOnlyNudge(u, st)
		}
	}
}

func (v *editorPane) readOnlyNudge(u *UI, st *editorState) {
	if st.nudged {
		return
	}
	st.nudged = true
	how := "double-click a block"
	if h := u.hint(keymap.EditorToggleRendered); h != "" {
		how = h + " or " + how
	}
	u.editorNotice("Rendered is read-only", "To edit "+path.Base(st.path)+", "+how+".")
}

func (u *UI) jumpToSource(st *editorState, line int) {
	if u.mdView(st) != core.MDSplit {
		u.setMDView(st, st.sourceLayout())
	}
	st.docFocused = false
	st.setCaret(buffer.Pos{Line: line - 1})
	st.pendingReveal, st.pendingCentre = true, true
}

func (u *UI) openEditorLink(st *editorState, wt core.Worktree, link string) {
	link = strings.TrimSpace(link)
	switch {
	case link == "":
		return
	case strings.Contains(link, "://"), strings.HasPrefix(link, "mailto:"), prRefRE.MatchString(link), strings.HasPrefix(link, "@"):
		u.openLink(wt, link)
		return
	case strings.HasPrefix(link, "#"):
		if st.doc != nil {
			st.doc.scrollToHeading(strings.TrimPrefix(link, "#"))
		}
		return
	}
	target, line := resolveDocLink(st.path, link)
	if target == "" {
		return
	}
	u.sink.Push(core.OpenFile{WorktreeID: wt.ID, Path: target, Line: line})
}

func resolveDocLink(from, link string) (string, int) {
	frag := ""
	if i := strings.IndexByte(link, '#'); i >= 0 {
		link, frag = link[:i], link[i+1:]
	}
	if i := strings.IndexByte(link, '?'); i >= 0 {
		link = link[:i]
	}
	if link == "" {
		return "", 0
	}
	p := link
	if strings.HasPrefix(p, "/") {
		p = strings.TrimPrefix(p, "/")
	} else {
		p = path.Join(path.Dir(from), p)
	}
	p = path.Clean(p)
	if p == ".." || strings.HasPrefix(p, "../") || p == "." {
		return "", 0
	}
	line := 0
	if strings.HasPrefix(frag, "L") {
		fmt.Sscanf(frag[1:], "%d", &line)
	}
	return p, line
}

func (v *diffPane) scrollToHeading(slug string) {
	for i, p := range v.md.pairs {
		ri := p.rowOn(core.SideNew)
		if ri < 0 {
			continue
		}
		r := v.md.rows[ri]
		if r.kind == mdRowBlock && r.block.Kind == markdown.Heading && headingSlug(plainOf(r.block.Inlines)) == strings.ToLower(slug) {
			v.md.scrollPair = i
			return
		}
	}
}

func headingSlug(text string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(strings.TrimSpace(text)) {
		switch {
		case r == ' ':
			b.WriteByte('-')
		case r == '-' || r == '_' || r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r > 127:
			b.WriteRune(r)
		}
	}
	return b.String()
}

func renderedStatus(st *editorState) string {
	return "Rendered · read-only"
}

type splitState struct {
	tag              struct{}
	dragging         bool
	startX           float32
	start            float64
	ratio            float64
	srcY, first, off int
}

func (u *UI) splitRatio(st *editorState) float64 {
	r := u.state.Settings.Editor.SplitRatio
	if st.split.dragging {
		r = st.split.ratio
	}
	if r <= 0 {
		r = 0.5
	}
	return min(max(r, 0.2), 0.8)
}

func (v *editorPane) layoutSplitView(u *UI, gtx layout.Context, st *editorState, wt core.Worktree) layout.Dimensions {
	size := gtx.Constraints.Max
	hit := gtx.Dp(theme.DragHandleHit)
	left := max(int(float64(size.X)*u.splitRatio(st))-hit/2, 0)
	right := max(size.X-left-hit, 0)
	st.rendered = false

	lg := gtx
	lg.Constraints = layout.Exact(image.Pt(left, size.Y))
	st.menu.layoutLazy(u, lg, func(gtx layout.Context) layout.Dimensions {
		v.handleInput(u, gtx, st, wt)
		v.draw(u, gtx, st, wt)
		return layout.Dimensions{Size: gtx.Constraints.Max}
	}, func() []menuItem { return v.menuItems(u, st, wt) })

	o := op.Offset(image.Pt(left, 0)).Push(gtx.Ops)
	v.layoutSplitHandle(u, gtx, st, image.Pt(hit, size.Y), size.X)
	o.Pop()

	o = op.Offset(image.Pt(left+hit, 0)).Push(gtx.Ops)
	rg := gtx
	rg.Constraints = layout.Exact(image.Pt(right, size.Y))
	c := clip.Rect{Max: rg.Constraints.Max}.Push(gtx.Ops)
	fill(rg, theme.Bg)
	d := v.docPane(u, st, wt, gtx, true)
	v.showFindIn(u, st)
	if isMarkdownPath(st.path) {
		u.md.tick = func(line int) { v.tickTask(u, st, line-1, gtx.Now) }
	}
	d.layoutDoc(u, rg, wt, st.path)
	u.md.tick = nil
	u.md.highlight, u.md.currentIn = nil, nil
	c.Pop()
	o.Pop()

	v.syncSplit(u, gtx, st, d)
	return layout.Dimensions{Size: size}
}

func (v *editorPane) layoutSplitHandle(u *UI, gtx layout.Context, st *editorState, size image.Point, total int) {
	sp := &st.split
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &sp.tag, Kinds: pointer.Press | pointer.Drag | pointer.Release | pointer.Cancel})
		if !ok {
			break
		}
		e, ok := ev.(pointer.Event)
		if !ok {
			continue
		}
		switch e.Kind {
		case pointer.Press:
			sp.start = u.splitRatio(st)
			sp.startX = e.Position.X
			sp.ratio, sp.dragging = sp.start, true
		case pointer.Drag:
			if sp.dragging && total > 0 {
				sp.ratio = min(max(sp.start+float64(e.Position.X-sp.startX)/float64(total), 0.2), 0.8)
			}
		case pointer.Release, pointer.Cancel:
			if sp.dragging {
				sp.dragging = false
				s := u.state.Settings.Editor
				s.SplitRatio = sp.ratio
				u.sink.Push(core.SetEditorSettings{Editor: s})
			}
		}
	}
	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
	event.Op(gtx.Ops, &sp.tag)
	pointer.CursorColResize.Add(gtx.Ops)
	semanticArea(gtx, "editor:md-split-line")
	fillRectAt(gtx, image.Rect(size.X/2, 0, size.X/2+1, size.Y), theme.Border)
}

func (v *editorPane) syncSplit(u *UI, gtx layout.Context, st *editorState, d *diffPane) {
	sp := &st.split
	if len(d.md.lines) == 0 || v.cellH == 0 {
		return
	}
	pos := &d.md.list.Position
	srcMoved := st.scrollY != sp.srcY
	docMoved := pos.First != sp.first || pos.Offset != sp.off
	switch {
	case srcMoved && !docMoved:
		top := v.lineAt(st, st.scrollY)
		if l := d.mdLineOfPair(d.mdPairOf(core.SideNew, top+1)); l >= 0 && l != pos.First {
			pos.First, pos.Offset = l, 0
			gtx.Execute(op.InvalidateCmd{})
		}
	case docMoved && !srcMoved:
		if from, ok := d.docLineFrom(pos.First); ok {
			y := v.lineTop(st, from-1)
			if y != st.scrollY {
				st.scrollY = y
				v.clampScroll(st)
				gtx.Execute(op.InvalidateCmd{})
			}
		}
	}
	sp.srcY, sp.first, sp.off = st.scrollY, pos.First, pos.Offset
}

func (st *editorState) revealInDoc(line int) {
	if st.doc == nil || len(st.doc.md.pairs) == 0 {
		return
	}
	if p := st.doc.mdPairOf(core.SideNew, line); p >= 0 {
		st.doc.md.scrollPair = p
	}
}

func mdHeadings(st *editorState, q string) []lang.Location {
	if st.buf == nil {
		return nil
	}
	q = strings.ToLower(q)
	out := []lang.Location{}
	for _, b := range docBlocks(st.path, st.buf.Text()) {
		if b.Kind != markdown.Heading {
			continue
		}
		text := strings.TrimSpace(plainOf(b.Inlines))
		if q != "" && !strings.Contains(strings.ToLower(text), q) {
			continue
		}
		out = append(out, lang.Location{
			WorktreeID: string(st.wt), Path: st.path, Line: b.From,
			Name: strings.Repeat("  ", max(b.Level-1, 0)) + text, Detail: fmt.Sprintf("H%d", b.Level),
		})
	}
	return out
}

const mdImageMaxPixels = 16 << 20

const mdImageMaxHeight = unit.Dp(480)

func (v *diffPane) docImages(u *UI, wt core.Worktree, side core.ThreadSide, b markdown.Block) (out []layout.FlexChild, only bool) {
	if u.state.Settings.Editor.MarkdownNoImages || u.images == nil {
		return nil, false
	}
	only = true
	for _, in := range b.Inlines {
		if !in.Image {
			only = only && strings.TrimSpace(in.Text) == ""
			continue
		}
		target, remote := in.Link, isRemoteLink(in.Link)
		switch {
		case remote && !u.fetchesImage(target):
			target = ""
		case remote:
			if pic, ok := u.remoteImages.RemoteImage(target); ok && pic.SVG && pic.Image == nil {
				target = ""
			}
		default:
			target, _ = resolveDocLink(v.path, in.Link)
		}
		if target == "" {
			only = false
			continue
		}
		in := in
		out = append(out, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Bottom: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return v.docImage(u, gtx, wt, side, target, in.Alt, remote)
			})
		}))
	}
	return out, only && len(out) > 0
}

func picturesOnly(b markdown.Block) bool {
	if b.Kind != markdown.Paragraph {
		return false
	}
	found := false
	for _, in := range b.Inlines {
		if !in.Image && strings.TrimSpace(in.Text) != "" {
			return false
		}
		found = found || in.Image
	}
	return found
}

func isRemoteLink(link string) bool {
	return strings.Contains(link, "://") || strings.HasPrefix(link, "data:") || strings.HasPrefix(link, "//")
}

func (u *UI) fetchesImage(link string) bool {
	return !u.state.Settings.Editor.MarkdownNoRemoteImages && u.remoteImages != nil && strings.HasPrefix(link, "https://")
}

func (v *diffPane) docImage(u *UI, gtx layout.Context, wt core.Worktree, side core.ThreadSide, target, alt string, remote bool) layout.Dimensions {
	var pic diffimage.Picture
	var ok bool
	id := "doc-image:" + target
	if v.doc == nil {
		id = fmt.Sprintf("diffmd-image:%s:%s", side, target)
	}
	switch {
	case remote:
		pic, ok = u.remoteImages.RemoteImage(target)
	case v.doc != nil:
		_, pic, ok = u.images.DiffImages(v.wt, 0, false, target, "doc")
	default:
		var old diffimage.Picture
		old, pic, ok = u.images.DiffImages(v.wt, v.pr, v.branch, target, v.fileHash(u, wt, target))
		if side == core.SideOld {
			pic = old
		}
	}
	name := target
	if i := strings.IndexAny(name, "?#"); remote && i >= 0 {
		name = name[:i]
	}
	why := ""
	switch {
	case !ok:
		why = "Loading " + path.Base(name) + "…"
		u.wakeAt(gtx.Now.Add(100 * time.Millisecond))
	case pic.Missing:
		why = "Image not found: " + target
	case remote && pic.Image == nil && pic.Size == 0:
		why = "Could not fetch: " + pic.Err
	case pic.Image == nil:
		why = pic.Caption()
	case pic.Dims().X*pic.Dims().Y > mdImageMaxPixels:
		why = "Too large to show inline · " + pic.Caption()
	}
	if why != "" {
		if alt != "" {
			why = alt + " · " + why
		}
		return labelledBox(id+":missing", func(gtx layout.Context) layout.Dimensions {
			return u.box(gtx, theme.BorderLight, theme.Surface, func(gtx layout.Context) layout.Dimensions {
				return layout.UniformInset(theme.Pad).Layout(gtx, u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, why).Layout)
			})
		})(gtx)
	}
	d := pic.Dims()
	w := min(gtx.Constraints.Max.X, gtx.Dp(unit.Dp(d.X)))
	h := w * d.Y / max(d.X, 1)
	if maxH := gtx.Dp(mdImageMaxHeight); h > maxH {
		h, w = maxH, maxH*d.X/max(d.Y, 1)
	}
	gtx.Constraints = layout.Exact(image.Pt(w, h))
	return labelledBox(id, func(gtx layout.Context) layout.Dimensions {
		return widget.Image{Src: v.img.op(v.img.current(gtx, pic)), Fit: widget.Contain, Position: layout.NW}.Layout(gtx)
	})(gtx)
}
