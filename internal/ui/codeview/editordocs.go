package codeview

import (
	"fmt"
	"image"
	"net/url"
	"strconv"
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
	"github.com/ThreeDotsLabs/bento/internal/editor/buffer"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/lang"
	"github.com/ThreeDotsLabs/bento/internal/lang/docs"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

const (
	docsRest     = 500 * time.Millisecond
	docsGrace    = 300 * time.Millisecond
	docsMaxWidth = 560
	docsMaxLines = 16
)

type docsPopup struct {
	word           buffer.Range
	version        uint64
	byKey          bool
	caret          buffer.Pos
	asked          time.Time
	id, implID     int
	done, implDone bool
	hover          lang.Hover
	impls          int
	rect           image.Rectangle
	above          bool
	inside         bool
	headed         bool
	from           image.Point
	left           bool
	graceAt        time.Time
	focused        bool
	scroll         int
	content        int
	scrollX        int
	scrollY        int
	tag            struct{}
	decl           widget.Clickable
	impl           widget.Clickable
	usages         widget.Clickable
	parts          *docsParts
	open           [foldCount]bool
	pinTop         bool
	focusRow       int
	folds          [foldCount]widget.Clickable
	originClick    widget.Clickable
}

func (st *EditorState) DocsForTest() string {
	if st.docs == nil || !st.docs.done {
		return ""
	}
	return st.docs.hover.Text
}

func (u *CodeView) docsOn(st *EditorState) bool {
	if u.LangSrc == nil || st.Buf == nil || st.locked() || st.Rendered {
		return false
	}
	s := u.LangStatus(st)
	return (s.State == "ready" || s.State == "loading") && (!s.Can.Known || s.Can.Hover)
}

func (v *EditorPane) wordUnder(st *EditorState, pt image.Point) buffer.Range {
	if st.Buf == nil || v.CellH == 0 || pt.X < st.GutterW {
		return buffer.Range{}
	}
	line := v.lineAt(st, pt.Y+st.ScrollY)
	if line < 0 || line >= st.Buf.LineCount() || pt.Y+st.ScrollY >= v.LineTop(st, line)+v.lineHeight(st, line) {
		return buffer.Range{}
	}
	at := v.posAt(st, image.Pt(pt.X-v.CellW/2, pt.Y))
	w := st.Buf.WordAt(at)
	if w.Empty() || at.Col < w.Start.Col || at.Col >= w.End.Col || at.Line != w.Start.Line {
		return buffer.Range{}
	}
	if r := []rune(st.Buf.Slice(w)); len(r) == 0 || !isNameRune(r[0]) {
		return buffer.Range{}
	}
	return w
}

func isNameRune(r rune) bool {
	return r == '_' || r == '$' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r > 0x7f
}

func (v *EditorPane) askDocs(u *CodeView, st *EditorState, w buffer.Range, byKey bool) {
	v.openDocument(u, st)
	if st.docVersion != st.Buf.Version() {
		st.docVersion = st.Buf.Version()
		u.LangSrc.ChangeDocument(st.Wt, st.Path, st.Buf.Text())
	}
	d := &docsPopup{word: w, version: st.Buf.Version(), byKey: byKey, caret: st.Caret(), scrollX: st.ScrollX, scrollY: st.ScrollY, asked: u.Now(), focusRow: -1}
	if s := u.LangStatus(st); s.State == "ready" || s.State == "loading" {
		v.sendDocs(u, st, d)
	}
	st.docs = d
	u.WakeAt(u.Now().Add(30 * time.Millisecond))
}

func (v *EditorPane) sendDocs(u *CodeView, st *EditorState, d *docsPopup) {
	d.id = u.LangSrc.Hover(st.Wt, st.Path, d.word.Start.Line, d.word.Start.Col)
	d.implID = u.LangSrc.Navigate(lang.Implementation, st.Wt, st.Path, d.word.Start.Line, d.word.Start.Col)
}

func (v *EditorPane) showDocs(u *CodeView, st *EditorState) {
	if d := st.docs; d.hasDocs(st) {
		d.focused, d.byKey, d.caret = true, true, st.Caret()
		return
	}
	s := u.LangStatus(st)
	starting := false
	switch s.State {
	case "starting", "locating", "installing":
		starting = true
	case "stopped":
		u.LangSrc.RestartServer(st.Wt, st.Path)
		starting = true
	}
	if !starting && !u.docsOn(st) {
		if s.Can.Known && !s.Can.Hover {
			u.saidAtCaret(st, st.Caret(), s.Server+" has no documentation", "")
		} else if s.State != "ready" && s.State != "loading" {
			u.noServer(st, s)
		}
		return
	}
	at := st.Caret()
	w := st.Buf.WordAt(at)
	if w.Empty() && at.Col > 0 {
		w = st.Buf.WordAt(buffer.Pos{Line: at.Line, Col: at.Col - 1})
	}
	if w.Empty() || !isNameRune([]rune(st.Buf.Slice(w))[0]) {
		u.saidAtCaret(st, at, "No name at the caret", "")
		return
	}
	v.askDocs(u, st, w, true)
}

func (d *docsPopup) holds(ev event.Event) bool {
	e, ok := ev.(pointer.Event)
	if d == nil || !ok || d.rect.Empty() {
		return false
	}
	switch e.Kind {
	case pointer.Press, pointer.Release, pointer.Drag, pointer.Scroll:
		return e.Position.Round().In(d.rect)
	}
	return false
}

func (st *EditorState) closeDocs() { st.docs = nil }

func (st *EditorState) docsGone() bool {
	d := st.docs
	return st.Buf == nil || st.Buf.Version() != d.version || st.ScrollX != d.scrollX || st.ScrollY != d.scrollY ||
		(d.byKey && st.Caret() != d.caret)
}

func (v *EditorPane) pollDocs(u *CodeView, gtx layout.Context, st *EditorState) {
	if d := st.docs; d != nil {
		v.docsEvents(u, gtx, d)
	}
	if d := st.docs; d != nil {
		if st.docsGone() {
			st.closeDocs()
		} else {
			if !d.done && d.id == 0 {
				switch s := u.LangStatus(st); s.State {
				case "ready", "loading":
					v.sendDocs(u, st, d)
				case "starting", "locating", "installing":
					u.WakeAt(gtx.Now.Add(100 * time.Millisecond))
				default:
					st.closeDocs()
					u.noServer(st, s)
					return
				}
			}
			if !d.done && d.id != 0 {
				h, done, errMsg := u.LangSrc.HoverResult(d.id)
				d.hover, d.done = h, done
				switch {
				case !done:
					u.WakeAt(gtx.Now.Add(40 * time.Millisecond))
				case d.byKey && errMsg != "":
					w := d.word
					st.closeDocs()
					v.failDocs(u, st, w, errMsg)
					return
				case d.byKey && !d.hasDocs(st):
					u.saidAtCaret(st, d.word.Start, "No documentation", "for "+st.Buf.Slice(d.word))
					st.closeDocs()
					return
				}
			}
			if !d.implDone && d.implID != 0 {
				locs, done, _ := u.LangSrc.NavResult(d.implID)
				d.impls, d.implDone = len(locs), done
				if !done {
					u.WakeAt(gtx.Now.Add(40 * time.Millisecond))
				}
			}
		}
	}
	if st.docs != nil && st.docs.byKey {
		return
	}
	v.docsByPointer(u, gtx, st)
}

func (v *EditorPane) docsByPointer(u *CodeView, gtx layout.Context, st *EditorState) {
	d := st.docs
	var w buffer.Range
	if st.probe.on && !st.plus.dragging && u.Modal() == "" {
		w = v.wordUnder(st, st.probe.at)
	}
	switch {
	case d != nil && d.inside:
		d.headed, d.graceAt = true, time.Time{}
		return
	case d != nil && !w.Empty() && w == d.word:
		d.left, d.headed, d.graceAt, d.from = false, false, time.Time{}, st.probe.at
		return
	case d != nil && st.probe.on:
		d.left = true
		if d.towardIt(st.probe.at) {
			d.headed, d.graceAt = true, time.Time{}
			return
		}
	}
	if d != nil {
		if d.headed {
			if d.graceAt.IsZero() {
				d.graceAt = gtx.Now
			}
			if gtx.Now.Sub(d.graceAt) < docsGrace {
				u.WakeAt(d.graceAt.Add(docsGrace))
				return
			}
		}
		st.closeDocs()
	}
	if w.Empty() || u.State().Settings.Editor.NoHoverDocs || !u.docsOn(st) || st.nav != nil {
		return
	}
	if due := st.probe.since.Add(docsRest); gtx.Now.Before(due) {
		u.WakeAt(due)
		return
	}
	v.askDocs(u, st, w, false)
	st.docs.from = st.probe.at
}

func (d *docsPopup) towardIt(pt image.Point) bool {
	if d.rect.Empty() {
		return false
	}
	edge := d.rect.Min.Y
	if d.above {
		edge = d.rect.Max.Y
	}
	a, b, c := d.from, image.Pt(d.rect.Min.X, edge), image.Pt(d.rect.Max.X, edge)
	return inTriangle(pt, a, b, c)
}

func inTriangle(p, a, b, c image.Point) bool {
	side := func(p, q, r image.Point) int {
		return (q.X-p.X)*(r.Y-p.Y) - (q.Y-p.Y)*(r.X-p.X)
	}
	d1, d2, d3 := side(p, a, b), side(p, b, c), side(p, c, a)
	neg := d1 < 0 || d2 < 0 || d3 < 0
	pos := d1 > 0 || d2 > 0 || d3 > 0
	return !(neg && pos)
}

func (v *EditorPane) docsKey(u *CodeView, gtx layout.Context, st *EditorState, e key.Event) bool {
	d := st.docs
	if d == nil {
		return false
	}
	if e.Name == key.NameEscape {
		st.closeDocs()
		return true
	}
	if !d.focused {
		return false
	}
	line := gtx.Dp(unit.Dp(20))
	switch {
	case e.Name == key.NameUpArrow:
		d.scroll -= line
	case e.Name == key.NameDownArrow:
		d.scroll += line
	case e.Name == key.NamePageUp:
		d.scroll -= d.rect.Dy() - line
	case e.Name == key.NamePageDown:
		d.scroll += d.rect.Dy() - line
	case e.Name == "C" && e.Modifiers.Contain(key.ModShortcut):
		u.SetPendingCopy(d.hover.Text)
	case e.Name == key.NameTab && d.parts != nil && len(d.parts.folds) > 0:
		n := len(d.parts.folds)
		if e.Modifiers.Contain(key.ModShift) {
			d.focusRow = (max(d.focusRow, 0) + n - 1) % n
		} else {
			d.focusRow = (d.focusRow + 1) % n
		}
	case (e.Name == key.NameReturn || e.Name == key.NameEnter) && d.parts != nil && d.focusRow >= 0 && d.focusRow < len(d.parts.folds):
		f := d.parts.folds[d.focusRow]
		d.toggle(f)
		if f != foldComments {
			d.focusRow = -1
		}
	default:
		return false
	}
	return true
}

func (v *EditorPane) drawPointerPopup(u *CodeView, gtx layout.Context, st *EditorState, wt core.Worktree, size image.Point) {
	st.probeStands()
	v.pollDocs(u, gtx, st)
	d := st.docs
	var problems []lang.Diagnostic
	if st.probe.on && !st.plus.dragging && u.Modal() == "" && (d == nil || !d.byKey) {
		if on := v.problemsAt(st, st.probe.at); len(on) > 0 {
			if due := st.probe.since.Add(problemRest); gtx.Now.Before(due) {
				u.WakeAt(due)
			} else {
				problems = on
			}
		}
	}
	if d != nil && d.inside && len(problems) == 0 {
		problems = v.problemsOnWord(st, d.word)
	}
	docs := d.hasDocs(st)
	if len(problems) == 0 && !docs {
		return
	}
	width := min(gtx.Dp(docsMaxWidth), size.X-gtx.Dp(16))
	if width <= gtx.Dp(80) {
		return
	}
	var anchor image.Point
	var lineH int
	if docs {
		anchor = v.pointAt(st, d.word.Start)
		lineH = v.lineHeight(st, d.word.Start.Line)
	} else {
		line := v.lineAt(st, st.probe.at.Y+st.ScrollY)
		anchor = image.Pt(max(st.probe.at.X, st.GutterW), v.LineTop(st, line)-st.ScrollY)
		lineH = v.lineHeight(st, line)
	}
	box, dims := v.popupBox(u, gtx, st, wt, width, size.Y, problems, d)
	gap := gtx.Dp(2)
	y := anchor.Y + lineH + gap
	above := false
	if y+dims.Size.Y > size.Y && anchor.Y-dims.Size.Y-gap >= 0 {
		y, above = anchor.Y-dims.Size.Y-gap, true
	}
	if d != nil && d.pinTop && !d.rect.Empty() {
		y, above = max(min(d.rect.Min.Y, size.Y-dims.Size.Y), 0), d.above
	}
	x := max(min(anchor.X, size.X-dims.Size.X-gtx.Dp(8)), 0)
	rect := image.Rectangle{Min: image.Pt(x, y), Max: image.Pt(x, y).Add(dims.Size)}
	off := op.Offset(rect.Min).Push(gtx.Ops)
	if d != nil {
		d.rect, d.above = rect, above
		area := clip.Rect{Max: dims.Size}.Push(gtx.Ops)
		event.Op(gtx.Ops, &d.tag)
		pointer.CursorDefault.Add(gtx.Ops)
		box.Add(gtx.Ops)
		area.Pop()
	} else {
		box.Add(gtx.Ops)
	}
	off.Pop()
	if d == nil || !d.byKey {
		u.DrewBox("editor:popup", st.hand.Moved)
	}
}

func (v *EditorPane) popupBox(u *CodeView, gtx layout.Context, st *EditorState, wt core.Worktree, width, maxH int, problems []lang.Diagnostic, d *docsPopup) (op.CallOp, layout.Dimensions) {
	docs := d.hasDocs(st)
	mgtx := gtx
	mgtx.Constraints = layout.Constraints{Max: image.Pt(width, maxH)}
	pad := layout.Inset{Top: 6, Bottom: 7, Left: 10, Right: 10}
	maxBody := gtx.Dp(unit.Dp(docsMaxLines * 20))
	rec := op.Record(gtx.Ops)
	dims := u.Surface(mgtx, 4, u.Area("editor:popup", func(gtx layout.Context) layout.Dimensions {
		var rows []layout.FlexChild
		if len(problems) > 0 {
			rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return pad.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return v.problemRows(u, gtx, problems) })
			}))
		}
		if docs {
			if len(problems) > 0 {
				rows = append(rows, layout.Rigid(hairline))
			}
			rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return v.docsBody(u, gtx, st, wt, d, pad, maxBody)
			}))
			rows = append(rows, layout.Rigid(hairline), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: 3, Bottom: 3, Left: 4, Right: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return v.docsRow(u, gtx, st, d)
				})
			}))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
	}))
	return rec.Stop(), dims
}

func (v *EditorPane) docsEvents(u *CodeView, gtx layout.Context, d *docsPopup) {
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &d.tag, Kinds: pointer.Enter | pointer.Leave | pointer.Move | pointer.Scroll | pointer.Press,
			ScrollY: pointer.ScrollRange{Min: -1 << 20, Max: 1 << 20}})
		if !ok {
			break
		}
		e, ok := ev.(pointer.Event)
		if !ok {
			continue
		}
		switch e.Kind {
		case pointer.Enter, pointer.Move, pointer.Press:
			d.inside = true
		case pointer.Leave:
			d.inside = false
			u.WakeAt(gtx.Now)
		case pointer.Scroll:
			d.scroll += int(e.Scroll.Y)
		}
	}
}

func WrapSignature(sig string, cols int) []string {
	var out []string
	for _, line := range strings.Split(strings.ReplaceAll(sig, "\t", "    "), "\n") {
		r := []rune(line)
		lead := len(r) - len([]rune(strings.TrimLeft(line, " ")))
		indent := strings.Repeat(" ", lead) + "  "
		breaks := []string{",(", ".", " ", ".,( "}
		if t := strings.TrimLeft(line, " "); strings.HasPrefix(t, "//") || strings.HasPrefix(t, "# ") {
			indent = strings.Repeat(" ", lead) + t[:strings.IndexByte(t, ' ')+1]
			breaks = []string{" ", ".,( "}
		}
		first := true
		for (first && len(r) > cols) || (!first && len([]rune(indent))+len(r) > cols) {
			room := cols
			if !first {
				room = cols - len([]rune(indent))
			}
			cut := -1
			for pass, at := range breaks {
				least := room / 3
				if pass == len(breaks)-1 {
					least = 0
				}
				for i := min(room, len(r)); i > least && cut < 0; i-- {
					if strings.ContainsRune(at, r[i-1]) && (!first || i > lead) {
						cut = i
					}
				}
				if cut > 0 {
					break
				}
			}
			if cut <= 0 {
				cut = max(room, 1)
			}
			head := strings.TrimRight(string(r[:cut]), " ")
			if !first {
				head = indent + head
			}
			out = append(out, head)
			r = []rune(strings.TrimLeft(string(r[cut:]), " "))
			first = false
		}
		if first {
			out = append(out, string(r))
		} else {
			out = append(out, indent+string(r))
		}
	}
	return out
}

func docsLinkHere(link, path string, line int) bool {
	if !strings.HasPrefix(link, "file:") || path == "" {
		return false
	}
	target, frag, _ := strings.Cut(link, "#")
	target = "/" + strings.TrimLeft(strings.TrimPrefix(target, "file:"), "/")
	if u, err := url.PathUnescape(target); err == nil {
		target = u
	}
	frag = strings.TrimPrefix(frag, "L")
	n, _ := strconv.Atoi(strings.TrimRightFunc(frag, func(r rune) bool { return r < '0' || r > '9' }))
	same := target == path || strings.HasSuffix(target, "/"+strings.TrimPrefix(path, "/"))
	return same && n == line+1
}

func DocsLinksShownForTest(md, path string, line int) []string {
	return DocsLinksOf(docs.Fallback(md), path, line)
}

func DocsLinksOf(d docs.Docs, path string, line int) []string {
	var out []string
	if d.OriginLink != "" && !docsLinkHere(d.OriginLink, path, line) {
		out = append(out, d.OriginLink)
	}
	text := d.Text
	for _, r := range d.Rows {
		text += "\n" + r.Text
	}
	for _, m := range docs.LinkRE.FindAllStringSubmatch(text, -1) {
		out = append(out, m[2])
	}
	return out
}

func (v *EditorPane) openDocLink(u *CodeView, st *EditorState, wt core.Worktree, link string) {
	if docs.WebLink(link) {
		u.OpenLink(wt, link)
		return
	}
	if u.LangSrc == nil || st.Buf == nil {
		return
	}
	at := st.Caret()
	if d := st.docs; d != nil {
		at = d.word.Start
	}
	st.closeDocs()
	st.probe.on = false
	st.nav = &navRequest{kind: lang.Definition, from: st.Caret(), at: at, version: st.Buf.Version(), word: st.wordAt(at), link: link, sent: true,
		id: u.LangSrc.LinkTarget(st.Wt, st.Path, link), asked: u.Now(), byClick: true}
	id := st.nav.id
	src := u.LangSrc
	st.nav.cancel = func() { src.CancelAsk(id) }
	u.WakeAt(u.Now().Add(30 * time.Millisecond))
}

func (v *EditorPane) landLink(u *CodeView, st *EditorState, req navRequest, locs []lang.Location, errMsg string) {
	switch {
	case errMsg != "":
		u.editorFailed("Could not open the link", errMsg)
	case len(locs) == 1 && locs[0].OutsideOn != "":
		name := "the remote environment"
		if h, ok := u.State().RemEnv(core.ID(locs[0].OutsideOn)); ok {
			name = h.Name
		}
		u.editorSaid("Nothing to open", "The link goes to "+name+", outside the worktree.")
	case len(locs) == 0:
		u.saidAtCaret(st, req.at, "Nothing to open", "at "+req.link)
	default:
		v.jumpTo(u, st, locs[0])
	}
}

func (v *EditorPane) FollowDocLinkForTest(u *CodeView, st *EditorState, wt core.Worktree, link string) {
	v.openDocLink(u, st, wt, link)
}

func (v *EditorPane) docsRow(u *CodeView, gtx layout.Context, st *EditorState, d *docsPopup) layout.Dimensions {
	at := d.word.Start
	go_ := func(kind lang.Kind) {
		st.closeDocs()
		st.probe.on = false
		v.navigate(u, st, kind, at, false)
		if st.nav != nil {
			st.nav.byClick = true
		}
	}
	if d.decl.Clicked(gtx) {
		go_(lang.Definition)
	}
	if d.impl.Clicked(gtx) {
		go_(lang.Implementation)
	}
	if d.usages.Clicked(gtx) {
		go_(lang.References)
	}
	item := func(c *widget.Clickable, id, label string, a keymap.Action) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return c.Layout(gtx, u.Area("editor:docs-"+id, func(gtx layout.Context) layout.Dimensions {
				rec := op.Record(gtx.Ops)
				dims := layout.Inset{Left: 6, Right: 6, Top: 4, Bottom: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Alignment: layout.Baseline}.Layout(gtx,
						layout.Rigid(u.Label(theme.FontUI, theme.TextSizeNote, theme.Accent, label).Layout),
						layout.Rigid(u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, " "+keymap.Spell(u.Hint(a))).Layout))
				})
				call := rec.Stop()
				contentH := dims.Size.Y
				dims.Size.Y = max(dims.Size.Y, gtx.Dp(24))
				switch {
				case c.Pressed():
					kit.FillRoundRect(gtx, dims.Size, theme.Pressed, kit.ButtonRadius(gtx))
				case c.Hovered():
					kit.FillRoundRect(gtx, dims.Size, theme.Hover, kit.ButtonRadius(gtx))
				}
				off := op.Offset(image.Pt(0, (dims.Size.Y-contentH)/2)).Push(gtx.Ops)
				call.Add(gtx.Ops)
				off.Pop()
				return dims
			}))
		})
	}
	items := []layout.FlexChild{item(&d.decl, "declaration", "Go to Declaration", keymap.EditorDeclaration), item(&d.usages, "usages", "Find Usages", keymap.EditorUsages)}
	switch {
	case d.impls == 1:
		items = append(items, item(&d.impl, "implementations", "Go to Implementation", keymap.EditorImplementation))
	case d.impls > 1:
		items = append(items, item(&d.impl, "implementations", fmt.Sprintf("%d Implementations", d.impls), keymap.EditorImplementation))
	}
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx, items...)
}

func (v *EditorPane) problemsOnWord(st *EditorState, w buffer.Range) []lang.Diagnostic {
	list := st.problems[w.Start.Line]
	if len(list) == 0 {
		return nil
	}
	text := []rune(st.Buf.Line(w.Start.Line))
	var on []lang.Diagnostic
	for _, p := range list {
		if from, to := problemCols(p, text); w.Start.Col < to && w.End.Col > from {
			on = append(on, p)
		}
	}
	return on
}

func Unescaped(md string) string { return docs.Unescape(md) }

func DocsMarkdown(md string) string { return docs.Tidy(md) }

func hairline(gtx layout.Context) layout.Dimensions {
	h := max(gtx.Dp(1), 1)
	kit.FillRectAt(gtx, image.Rect(0, 0, gtx.Constraints.Max.X, h), theme.Border)
	return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, h)}
}

func (v *EditorPane) CellForTest(st *EditorState, line, col int) image.Point {
	p := v.pointAt(st, buffer.Pos{Line: line, Col: col})
	return p.Add(image.Pt(v.CellW/2, v.CellH/2))
}

func (st *EditorState) DocsFocusedForTest() bool { return st.docs != nil && st.docs.focused }
