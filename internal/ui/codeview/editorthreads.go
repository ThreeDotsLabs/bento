package codeview

import (
	"image"

	"gioui.org/layout"
	"gioui.org/op"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/editor/buffer"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type editorThread struct {
	start, end buffer.AnchorID
	outdated   bool
	known      [2]int
}

func (u *CodeView) openEditorThreadComposer(st *EditorState, wt core.Worktree) {
	if st.Buf == nil {
		return
	}
	sel := st.Sels[min(st.Primary, len(st.Sels)-1)]
	first, last := st.lineSpan(sel)
	u.openEditorComposerOn(st, first, last)
}

func (u *CodeView) fileThreads(st *EditorState) []core.Thread {
	all := u.ThreadsFor(st.Wt, core.ThreadContext{Kind: core.ContextFile}, st.Path)
	threads := all[:0]
	for _, t := range all {
		if t.Side != core.SideOld {
			threads = append(threads, t)
		}
	}
	return threads
}

func (u *CodeView) ThreadsFor(wt core.ID, ctx core.ThreadContext, p string) []core.Thread {
	if len(u.State().ThreadsOn(wt, p)) == 0 {
		return nil
	}
	return u.State().ThreadsFor(wt, ctx, u.OwnPR(wt), p)
}

func (u *CodeView) OwnPR(wt core.ID) int {
	if u.Pulls() == nil {
		return 0
	}
	if pr, ok := u.Pulls().PRForBranch(wt); ok {
		return pr.Number
	}
	return 0
}

func linesAround(line func(no int) (string, bool), start, end int) (before, after []string) {
	for no := start - 1; no >= start-core.ContextLines; no-- {
		s, ok := line(no)
		if !ok {
			break
		}
		before = append([]string{s}, before...)
	}
	for no := end + 1; no <= end+core.ContextLines; no++ {
		s, ok := line(no)
		if !ok {
			break
		}
		after = append(after, s)
	}
	return before, after
}

func (v *EditorPane) syncThreads(u *CodeView, st *EditorState) {
	if st.Buf == nil {
		return
	}
	if st.threads == nil {
		st.threads = map[core.ID]*editorThread{}
	}
	threads := u.fileThreads(st)
	st.cards = threads
	if len(threads) == 0 && len(st.threads) == 0 {
		return
	}
	live := map[core.ID]bool{}
	var lines []string
	for _, t := range threads {
		live[t.ID] = true
		et, ok := st.threads[t.ID]
		if ok {
			if et.known != [2]int{t.Start, t.End} && !st.Dirty() {
				st.Buf.MoveAnchor(et.start, st.Buf.ClampPos(buffer.Pos{Line: t.Start - 1}))
				st.Buf.MoveAnchor(et.end, st.Buf.ClampPos(buffer.Pos{Line: t.End - 1}))
				et.known = [2]int{t.Start, t.End}
			}
			continue
		}
		if lines == nil {
			lines = make([]string, st.Buf.LineCount())
			for i := range lines {
				lines[i] = st.Buf.Line(i)
			}
		}
		start, found := core.RelocateThread(lines, t)
		et = &editorThread{known: [2]int{t.Start, t.End}, outdated: !found}
		span := t.End - t.Start
		if !found {
			start = min(max(t.Start, 1), len(lines))
		}
		et.start = st.Buf.AddAnchor(st.Buf.ClampPos(buffer.Pos{Line: start - 1}), buffer.Right)
		et.end = st.Buf.AddAnchor(st.Buf.ClampPos(buffer.Pos{Line: start - 1 + span}), buffer.Right)
		st.threads[t.ID] = et
		if start != t.Start || found == t.Outdated {
			u.Sink().Push(core.MoveThread{WorktreeID: st.Wt, ThreadID: t.ID, Start: start, End: start + span, Outdated: !found})
			et.known = [2]int{start, start + span}
		}
	}
	for id, et := range st.threads {
		if !live[id] {
			st.Buf.RemoveAnchor(et.start)
			st.Buf.RemoveAnchor(et.end)
			delete(st.threads, id)
		}
	}
}

func (st *EditorState) threadLines(id core.ID) (first, last int, ok bool) {
	et, ok := st.threads[id]
	if !ok {
		return 0, 0, false
	}
	a, _ := st.Buf.Anchor(et.start)
	b, _ := st.Buf.Anchor(et.end)
	return a.Line, max(b.Line, a.Line), true
}

func (v *EditorPane) reportThreadMoves(u *CodeView, st *EditorState) {
	for id, et := range st.threads {
		first, last, ok := st.threadLines(id)
		if !ok {
			continue
		}
		if et.known != [2]int{first + 1, last + 1} {
			et.known = [2]int{first + 1, last + 1}
			u.Sink().Push(core.MoveThread{WorktreeID: st.Wt, ThreadID: id, Start: first + 1, End: last + 1, Outdated: et.outdated})
		}
	}
}

func (v *EditorPane) cardsUnder(u *CodeView, st *EditorState, line int) (threads []core.Thread, composer bool) {
	for _, t := range st.cards {
		if _, last, ok := st.threadLines(t.ID); ok && last == line {
			threads = append(threads, t)
		}
	}
	c := &u.ReviewRef().Composer
	composer = c.Open && c.Pane == st.paneID && c.Anchor == line
	return threads, composer
}

func (st *EditorState) extraBefore(line int) int {
	total := 0
	for l, h := range st.cardH {
		if l < line {
			total += h
		}
	}
	return total
}

func (st *EditorState) totalExtra() int {
	total := 0
	for _, h := range st.cardH {
		total += h
	}
	return total
}

func (v *EditorPane) LineTop(st *EditorState, line int) int {
	return st.rowsBefore(line)*v.CellH + st.extraBefore(line)
}

func (v *EditorPane) lineHeight(st *EditorState, line int) int {
	return st.lineRows(line) * v.CellH
}

func (v *EditorPane) lineAt(st *EditorState, y int) int {
	if v.CellH == 0 {
		return 0
	}
	n := st.Buf.LineCount()
	line := min(max(st.lineOfRow(max(y, 0)/v.CellH), 0), n-1)
	for line > 0 && v.LineTop(st, line) > y {
		line--
	}
	for line < n-1 && v.LineTop(st, line+1) <= y {
		line++
	}
	return line
}

func (v *EditorPane) drawCards(u *CodeView, gtx layout.Context, st *EditorState, wt core.Worktree, line, y, width int) int {
	threads, composer := v.cardsUnder(u, st, line)
	if len(threads) == 0 && !composer {
		if _, had := st.cardH[line]; had {
			delete(st.cardH, line)
		}
		return 0
	}
	st.frame++
	total := 0
	inset := image.Pt(st.GutterW, y)
	for _, t := range threads {
		t := t
		if first, last, ok := st.threadLines(t.ID); ok {
			t.Start, t.End = first+1, last+1
		}
		t.Outdated = false
		if et, ok := st.threads[t.ID]; ok && et.outdated {
			t.Outdated = true
		}
		h := v.drawCard(gtx, inset, width-st.GutterW-gtx.Dp(theme.Pad), func(gtx layout.Context) layout.Dimensions {
			return u.LayoutThreadIn(gtx, wt, t, st.frame, false)
		})
		inset.Y += h
		total += h
	}
	if composer {
		h := v.drawCard(gtx, inset, width-st.GutterW-gtx.Dp(theme.Pad), func(gtx layout.Context) layout.Dimensions {
			return u.LayoutComposer(gtx, wt)
		})
		total += h
		v.revealComposer(u, gtx, st, y, inset.Y+h)
	}
	if st.cardH == nil {
		st.cardH = map[int]int{}
	}
	st.cardH[line] = total
	return total
}

func (v *EditorPane) drawCard(gtx layout.Context, at image.Point, width int, w layout.Widget) int {
	cgtx := gtx
	cgtx.Constraints = layout.Constraints{Min: image.Pt(width, 0), Max: image.Pt(width, gtx.Constraints.Max.Y)}
	macro := op.Record(gtx.Ops)
	dims := w(cgtx)
	call := macro.Stop()
	stack := op.Offset(at).Push(gtx.Ops)
	call.Add(gtx.Ops)
	stack.Pop()
	return dims.Size.Y
}

func (v *EditorPane) revealComposer(u *CodeView, gtx layout.Context, st *EditorState, top, bottom int) {
	if st.composerSeen {
		return
	}
	st.composerSeen = true
	if over := min(bottom-st.viewH, top-v.CellH); over > 0 {
		st.ScrollY += over
		u.WakeAt(gtx.Now)
	}
}
