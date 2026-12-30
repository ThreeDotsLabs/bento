package codeview

import (
	"cmp"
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
	"github.com/ThreeDotsLabs/bento/internal/analytics"
	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/diffimage"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/lang"
	"github.com/ThreeDotsLabs/bento/internal/markdown"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

const mdRerender = 150 * time.Millisecond

const mdFlash = time.Second

type docMode struct {
	st    *EditorState
	link  func(string)
	split bool
	full  int
	live  *mdLive
}

func (d *docMode) press(u *CodeView, gtx layout.Context) {
	gtx.Execute(key.FocusCmd{Tag: &d.st.Tag})
	u.SetFocusArea(uiview.AreaPane)
	d.st.docFocused = true
}

func (d *docMode) lit(now time.Time, from, to int) bool {
	st := d.st
	if st.FlashUntil.IsZero() || !now.Before(st.FlashUntil.Add(mdFlash-reloadFlash)) {
		return false
	}
	return from-1 <= st.Flash.End.Line && to-1 >= st.Flash.Start.Line
}

func (d *docMode) caretIn(from, to int) bool {
	if !d.split || d.st.Buf == nil {
		return false
	}
	l := d.st.Caret().Line + 1
	return l >= from && l <= to
}

func (v *DiffPane) docLineFrom(i int) (int, bool) {
	if i < 0 || i >= len(v.Md.lines) {
		return 0, false
	}
	ri := v.linePair(v.Md.lines[i], core.SideNew).rowOn(core.SideNew)
	if ri < 0 {
		return 0, false
	}
	return v.Md.rows[ri].from, true
}

func (v *DiffPane) docColumn(u *CodeView, gtx layout.Context, full int) (col mdColumn, x, width int) {
	st := u.mdFileStyle()
	pad := gtx.Dp(theme.Pad)
	left := v.mdMargin(gtx) + pad
	right := 2 * pad
	text := max(full-left-right, 0)
	if m := u.mdMeasure(); m > 0 {
		text = min(text, st.Em(gtx, m))
	}
	x = max((full-text)/2-left, 0)
	width = left + text + right
	return mdColumn{left: left, text: text, free: max(full-width, 0)}, x, width
}

func Breakout(extra, leftRoom, rightRoom int) int {
	return max(min(max(extra/2, extra-rightRoom), leftRoom), 0)
}

func (v *DiffPane) layoutDocLine(u *CodeView, gtx layout.Context, wt core.Worktree, sel string, i int) layout.Dimensions {
	row := gtx.Constraints.Max.X
	full := max(v.doc.full, row)
	col, x, width := v.docColumn(u, gtx, full)
	v.mdPointer(u, gtx, wt, sel, i)
	cells := v.mdLineCells(v.Md.lines[i])
	y := 0
	v.Md.lefts[i] = x
	for _, c := range cells {
		laid := v.recordMDCell(u, gtx, wt, sel, c, col)
		v.Md.spots[i] = mdSpot{top: laid.top, mid: laid.lineY + laid.lineH/2, bottom: laid.bottom}
		shift := Breakout(laid.extra, x, full-x-width)
		v.Md.lefts[i] = x - shift
		cs := op.Offset(image.Pt(x-shift, y)).Push(gtx.Ops)
		v.paintMDCell(u, gtx, i, c, width+laid.extra, laid.h, laid)
		if v.doc.live != nil {
			u.liveLinkOver(gtx, v.doc.live, i)
		}
		cs.Pop()
		y += laid.h
	}
	size := image.Pt(row, y)
	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
	defer pointer.PassOp{}.Push(gtx.Ops).Pop()
	event.Op(gtx.Ops, &v.Md.tags[i])
	from, _ := v.docLineFrom(i)
	kit.SemanticArea(gtx, fmt.Sprintf("doc-block:%d", from))
	return layout.Dimensions{Size: size}
}

func (v *DiffPane) layoutDoc(u *CodeView, gtx layout.Context, wt core.Worktree, sel string) {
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

func (u *CodeView) mdView(st *EditorState) string {
	_, _, pane, ok := u.State().Pane(st.paneID)
	if !ok {
		return core.MDSource
	}
	return pane.MDViewIn(u.State().Settings.Editor)
}

func (u *CodeView) setMDView(st *EditorState, view string) {
	u.Sink().Push(core.SetEditorView{PaneID: st.paneID, View: view})
}

func (u *CodeView) toggleRendered(st *EditorState) {
	if !core.IsMarkdownPath(st.Path) {
		return
	}
	u.CountUse(func(c *reportpb.Usage) { c.Editor.MarkdownViewSwitched++ })
	if u.mdView(st) == core.MDRendered {
		u.setMDView(st, st.editingLayout())
		return
	}
	u.setMDView(st, core.MDRendered)
}

func (st *EditorState) editingLayout() string {
	return cmp.Or(st.lastEditing, core.MDSource)
}

func (st *EditorState) sourceLayout() string {
	if st.lastEditing == core.MDSplit {
		return core.MDSplit
	}
	return core.MDSource
}

func (v *EditorPane) docPane(u *CodeView, st *EditorState, wt core.Worktree, gtx layout.Context, split bool) *DiffPane {
	st.leaveLive()
	d := v.docView(u, st, wt)
	d.doc.split = split
	if st.docVer == st.Buf.Version() && d.Text != nil {
		return d
	}
	if split && !st.lastEdit.IsZero() && gtx.Now.Sub(st.lastEdit) < mdRerender {
		u.WakeAt(st.lastEdit.Add(mdRerender))
		return d
	}
	top := -1
	if len(d.Md.lines) > 0 {
		top, _ = d.docLineFrom(min(d.Md.list.Position.First, len(d.Md.lines)-1))
	}
	st.docVer = st.Buf.Version()
	lines := make([]string, st.Buf.LineCount())
	for i := range lines {
		lines[i] = st.Buf.Line(i)
	}
	d.Text, d.Diff = lines, gitdiff.FileDiff{}
	d.Md.key = ""
	if top > 0 {
		d.buildRendered(st.Path)
		if p := d.mdPairOf(core.SideNew, top); p >= 0 {
			d.Md.scrollPair = p
		}
	}
	return d
}

func (v *EditorPane) docView(u *CodeView, st *EditorState, wt core.Worktree) *DiffPane {
	if st.Doc == nil {
		st.Doc = &DiffPane{doc: &docMode{st: st}, Unified: true}
		st.Doc.Md.whole = true
		st.Doc.Md.list.Axis = layout.Vertical
	}
	d := st.Doc
	d.doc.link = func(link string) { u.openEditorLink(st, wt, link) }
	d.Wt, d.Path, d.TextOK = wt.ID, st.Path, true
	return d
}

func (v *EditorPane) showFindIn(u *CodeView, st *EditorState) {
	if !st.Find.Open {
		return
	}
	u.MdRef().Highlight = st.Find.Finder
	u.MdRef().currentIn = func(from, to int) int {
		cur := st.Find.Cur
		if cur < 0 || cur >= len(st.Matches) {
			return -1
		}
		if line := st.Matches[cur].r.Start.Line + 1; line < from || line > to {
			return -1
		}
		n := 0
		for i := cur - 1; i >= 0 && st.Matches[i].r.Start.Line+1 >= from; i-- {
			n++
		}
		return n
	}
}

func (v *EditorPane) layoutRenderedView(u *CodeView, gtx layout.Context, st *EditorState, wt core.Worktree) layout.Dimensions {
	size := gtx.Constraints.Max
	gtx.Constraints = layout.Exact(size)
	kit.Fill(gtx, theme.Bg)
	st.Rendered = true
	if st.Live && !st.locked() {
		st.menu.LayoutLazy(u.MenusOf(), gtx, func(gtx layout.Context) layout.Dimensions {
			v.layoutLive(u, gtx, st, wt)
			return layout.Dimensions{Size: size}
		}, func() []menus.MenuItem { return v.MenuItems(u, st, wt) })
		return layout.Dimensions{Size: size}
	}
	v.handleInput(u, gtx, st, wt)
	kc := clip.Rect{}.Push(gtx.Ops)
	event.Op(gtx.Ops, &st.Tag)
	kc.Pop()
	d := v.docPane(u, st, wt, gtx, false)
	v.showFindIn(u, st)
	if IsMarkdownPath(st.Path) {
		u.MdRef().tick = func(line int) { v.tickTask(u, st, line-1, gtx.Now) }
	}
	d.layoutDoc(u, gtx, wt, st.Path)
	st.seenRendered()
	u.MdRef().tick = nil
	u.MdRef().Highlight, u.MdRef().currentIn = nil, nil
	return layout.Dimensions{Size: size}
}

func (v *EditorPane) handleRenderedKey(u *CodeView, gtx layout.Context, st *EditorState, wt core.Worktree, e key.Event) {
	d := st.Doc
	if a, ok := u.PaneMatch(e, keymap.Editor, keymap.Pane); ok {
		switch a {
		case keymap.EditCopy:
			if d != nil {
				if text := d.MdSelectedText(); text != "" {
					u.SetPendingCopy(text)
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
			v.OpenFind(u, gtx, st, false)
		case keymap.EditorFindNext:
			v.stepFind(u, gtx, st, 1)
		case keymap.EditorFindPrev:
			v.stepFind(u, gtx, st, -1)
		case keymap.EditorGotoSymbol:
			u.openSymbols()
		case keymap.EditorGotoLine:
			u.setMDView(st, st.sourceLayout())
			u.OpenGotoLine()
		default:
			if st.liveOn() && v.RunAction(u, gtx, st, wt, a) {
				break
			}
			if strings.HasPrefix(string(a), "editor.") {
				v.readOnlyNudge(u, st)
				return
			}
			u.RunAction(gtx, a, analytics.Shortcut)
			return
		}
		u.CountAction(a, analytics.Shortcut)
		return
	}
	if d == nil {
		return
	}
	pos := &d.Md.list.Position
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
		d.Md.list.ScrollTo(0)
	case key.NameEnd:
		d.Md.list.ScrollTo(len(d.Md.lines))
	case key.NameEscape:
		if d.Md.TextSel.On {
			d.Md.TextSel = mdTextSel{}
		} else {
			u.Escape()
		}
	case key.NameDeleteBackward, key.NameDeleteForward, key.NameReturn, key.NameEnter, key.NameTab:
		v.readOnlyNudge(u, st)
	default:
		if e.Modifiers.Contain(keymap.Shortcut()) && (e.Name == "V" || e.Name == "X" || e.Name == "Z") {
			v.readOnlyNudge(u, st)
		}
	}
}

func (v *EditorPane) readOnlyNudge(u *CodeView, st *EditorState) {
	if st.nudged || st.Live {
		return
	}
	st.nudged = true
	how := "pick Live in the bar above"
	if h := u.Hint(keymap.EditorToggleRendered); h != "" {
		how = h + " or " + how
	}
	u.editorSaid("Rendered is read-only", "To edit "+path.Base(st.Path)+", "+how+".")
}

func (u *CodeView) openEditorLink(st *EditorState, wt core.Worktree, link string) {
	link = strings.TrimSpace(link)
	switch {
	case link == "":
		return
	case strings.Contains(link, "://"), strings.HasPrefix(link, "mailto:"), prRefRE.MatchString(link), strings.HasPrefix(link, "@"):
		u.OpenLink(wt, link)
		return
	case strings.HasPrefix(link, "#"):
		if st.Doc != nil {
			st.Doc.scrollToHeading(strings.TrimPrefix(link, "#"))
		}
		return
	}
	target, line := ResolveDocLink(st.Path, link)
	if target == "" {
		return
	}
	u.CountUse(func(c *reportpb.Usage) { c.Editor.FileOpenedFrom.Link++ })
	u.Sink().Push(core.OpenFile{WorktreeID: wt.ID, Path: target, Line: line})
}

func ResolveDocLink(from, link string) (string, int) {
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

func (v *DiffPane) scrollToHeading(slug string) {
	for i, p := range v.Md.pairs {
		ri := p.rowOn(core.SideNew)
		if ri < 0 {
			continue
		}
		r := v.Md.rows[ri]
		if r.Kind == MdRowBlock && r.Block.Kind == markdown.Heading && HeadingSlug(plainOf(r.Block.Inlines)) == strings.ToLower(slug) {
			v.Md.scrollPair = i
			return
		}
	}
}

func HeadingSlug(text string) string {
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

func RenderedStatus(st *EditorState) string {
	switch {
	case st.past != nil:
		return st.PositionText()
	case st.Live && st.locked():
		return "Live · read-only"
	case st.Live && st.liveOn() && st.live.placed:
		return "Live · " + st.PositionText()
	case st.Live:
		return "Live"
	}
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

func (u *CodeView) splitRatio(st *EditorState) float64 {
	r := u.State().Settings.Editor.SplitRatio
	if st.split.dragging {
		r = st.split.ratio
	}
	if r <= 0 {
		r = 0.5
	}
	return min(max(r, 0.2), 0.8)
}

func (v *EditorPane) layoutSplitView(u *CodeView, gtx layout.Context, st *EditorState, wt core.Worktree) layout.Dimensions {
	size := gtx.Constraints.Max
	hit := gtx.Dp(theme.DragHandleHit)
	left := max(int(float64(size.X)*u.splitRatio(st))-hit/2, 0)
	right := max(size.X-left-hit, 0)
	st.Rendered = false

	lg := gtx
	lg.Constraints = layout.Exact(image.Pt(left, size.Y))
	st.menu.LayoutLazy(u.MenusOf(), lg, func(gtx layout.Context) layout.Dimensions {
		v.handleInput(u, gtx, st, wt)
		v.draw(u, gtx, st, wt)
		return layout.Dimensions{Size: gtx.Constraints.Max}
	}, func() []menus.MenuItem { return v.MenuItems(u, st, wt) })

	o := op.Offset(image.Pt(left, 0)).Push(gtx.Ops)
	v.layoutSplitHandle(u, gtx, st, image.Pt(hit, size.Y), size.X)
	o.Pop()

	o = op.Offset(image.Pt(left+hit, 0)).Push(gtx.Ops)
	rg := gtx
	rg.Constraints = layout.Exact(image.Pt(right, size.Y))
	c := clip.Rect{Max: rg.Constraints.Max}.Push(gtx.Ops)
	kit.Fill(rg, theme.Bg)
	d := v.docPane(u, st, wt, gtx, true)
	v.showFindIn(u, st)
	if IsMarkdownPath(st.Path) {
		u.MdRef().tick = func(line int) { v.tickTask(u, st, line-1, gtx.Now) }
	}
	d.layoutDoc(u, rg, wt, st.Path)
	u.MdRef().tick = nil
	u.MdRef().Highlight, u.MdRef().currentIn = nil, nil
	c.Pop()
	o.Pop()

	v.syncSplit(u, gtx, st, d)
	return layout.Dimensions{Size: size}
}

func (v *EditorPane) layoutSplitHandle(u *CodeView, gtx layout.Context, st *EditorState, size image.Point, total int) {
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
				s := u.State().Settings.Editor
				s.SplitRatio = sp.ratio
				u.Sink().Push(core.SetEditorSettings{Editor: s})
			}
		}
	}
	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
	event.Op(gtx.Ops, &sp.tag)
	pointer.CursorColResize.Add(gtx.Ops)
	kit.SemanticArea(gtx, "editor:md-split-line")
	kit.FillRectAt(gtx, image.Rect(size.X/2, 0, size.X/2+1, size.Y), theme.Border)
}

func (v *EditorPane) syncSplit(u *CodeView, gtx layout.Context, st *EditorState, d *DiffPane) {
	sp := &st.split
	if len(d.Md.lines) == 0 || v.CellH == 0 {
		return
	}
	pos := &d.Md.list.Position
	srcMoved := st.ScrollY != sp.srcY
	docMoved := pos.First != sp.first || pos.Offset != sp.off
	switch {
	case srcMoved && !docMoved:
		top := v.lineAt(st, st.ScrollY)
		if l := d.mdLineOfPair(d.mdPairOf(core.SideNew, top+1)); l >= 0 && l != pos.First {
			pos.First, pos.Offset = l, 0
			gtx.Execute(op.InvalidateCmd{})
		}
	case docMoved && !srcMoved:
		if from, ok := d.docLineFrom(pos.First); ok {
			y := v.LineTop(st, from-1)
			if y != st.ScrollY {
				st.ScrollY = y
				v.clampScroll(st)
				gtx.Execute(op.InvalidateCmd{})
			}
		}
	}
	sp.srcY, sp.first, sp.off = st.ScrollY, pos.First, pos.Offset
}

func (st *EditorState) revealInDoc(line int) {
	if st.Doc == nil || len(st.Doc.Md.pairs) == 0 {
		return
	}
	if p := st.Doc.mdPairOf(core.SideNew, line); p >= 0 {
		st.Doc.Md.scrollPair = p
	}
}

func mdHeadings(st *EditorState, q string) []lang.Location {
	if st.Buf == nil {
		return nil
	}
	q = strings.ToLower(q)
	out := []lang.Location{}
	for _, b := range markdown.ParseFile(st.Buf.Text()) {
		if b.Kind != markdown.Heading {
			continue
		}
		text := strings.TrimSpace(plainOf(b.Inlines))
		if q != "" && !strings.Contains(strings.ToLower(text), q) {
			continue
		}
		out = append(out, lang.Location{
			WorktreeID: string(st.Wt), Path: st.Path, Line: b.From,
			Name: strings.Repeat("  ", max(b.Level-1, 0)) + text, Detail: fmt.Sprintf("H%d", b.Level),
		})
	}
	return out
}

const mdImageMaxPixels = 16 << 20

const mdImageMaxHeight = unit.Dp(480)

func (v *DiffPane) docImages(u *CodeView, wt core.Worktree, side core.ThreadSide, b markdown.Block) (out []layout.FlexChild, only bool) {
	if u.State().Settings.Editor.MarkdownNoImages || u.Images == nil {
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
			if pic, ok := u.RemoteImages.RemoteImage(target); ok && pic.SVG && pic.Image == nil {
				target = ""
			}
		default:
			target, _ = ResolveDocLink(v.Path, in.Link)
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

func (u *CodeView) fetchesImage(link string) bool {
	return !u.State().Settings.Editor.MarkdownNoRemoteImages && u.RemoteImages != nil && strings.HasPrefix(link, "https://")
}

func (v *DiffPane) docImage(u *CodeView, gtx layout.Context, wt core.Worktree, side core.ThreadSide, target, alt string, remote bool) layout.Dimensions {
	var pic diffimage.Picture
	var ok bool
	id := "doc-image:" + target
	if v.doc == nil {
		id = fmt.Sprintf("diffmd-image:%s:%s", side, target)
	}
	switch {
	case remote:
		pic, ok = u.RemoteImages.RemoteImage(target)
	case v.doc != nil:
		_, pic, ok = u.Images.DiffImages(v.Wt, 0, false, core.BranchAll, target, "doc")
	default:
		var old diffimage.Picture
		old, pic, ok = u.Images.DiffImages(v.Wt, v.Pr, v.Branch, v.Listed, target, v.fileHash(u, wt, target))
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
		u.WakeAt(gtx.Now.Add(100 * time.Millisecond))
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
		return kit.LabelledBox(id+":missing", func(gtx layout.Context) layout.Dimensions {
			return u.Box(gtx, theme.BorderLight, theme.Surface, func(gtx layout.Context) layout.Dimensions {
				return layout.UniformInset(theme.Pad).Layout(gtx, u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, why).Layout)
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
	return kit.LabelledBox(id, func(gtx layout.Context) layout.Dimensions {
		return widget.Image{Src: v.img.op(v.img.Current(gtx, pic)), Fit: widget.Contain, Position: layout.NW}.Layout(gtx)
	})(gtx)
}
