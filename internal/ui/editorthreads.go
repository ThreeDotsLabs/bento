package ui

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

func (u *UI) openEditorThreadComposer(st *editorState, wt core.Worktree) {
	if st.buf == nil {
		return
	}
	sel := st.sels[min(st.primary, len(st.sels)-1)]
	first, last := st.lineSpan(sel)
	u.openEditorComposerOn(st, first, last)
}

func (u *UI) fileThreads(st *editorState) []core.Thread {
	all := u.threadsFor(st.wt, core.ThreadContext{Kind: core.ContextFile}, st.path)
	threads := all[:0]
	for _, t := range all {
		if t.Side != core.SideOld {
			threads = append(threads, t)
		}
	}
	return threads
}

func (u *UI) threadsFor(wt core.ID, ctx core.ThreadContext, p string) []core.Thread {
	if len(u.state.ThreadsOn(wt, p)) == 0 {
		return nil
	}
	return u.state.ThreadsFor(wt, ctx, u.ownPR(wt), p)
}

func (u *UI) ownPR(wt core.ID) int {
	if u.pulls == nil {
		return 0
	}
	if pr, ok := u.pulls.PRForBranch(wt); ok {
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

func (v *editorPane) syncThreads(u *UI, st *editorState) {
	if st.buf == nil {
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
			if et.known != [2]int{t.Start, t.End} && !st.dirty() {
				st.buf.MoveAnchor(et.start, st.buf.ClampPos(buffer.Pos{Line: t.Start - 1}))
				st.buf.MoveAnchor(et.end, st.buf.ClampPos(buffer.Pos{Line: t.End - 1}))
				et.known = [2]int{t.Start, t.End}
			}
			continue
		}
		if lines == nil {
			lines = make([]string, st.buf.LineCount())
			for i := range lines {
				lines[i] = st.buf.Line(i)
			}
		}
		start, found := core.RelocateThread(lines, t)
		et = &editorThread{known: [2]int{t.Start, t.End}, outdated: !found}
		span := t.End - t.Start
		if !found {
			start = min(max(t.Start, 1), len(lines))
		}
		et.start = st.buf.AddAnchor(st.buf.ClampPos(buffer.Pos{Line: start - 1}), buffer.Right)
		et.end = st.buf.AddAnchor(st.buf.ClampPos(buffer.Pos{Line: start - 1 + span}), buffer.Right)
		st.threads[t.ID] = et
		if start != t.Start || found == t.Outdated {
			u.sink.Push(core.MoveThread{WorktreeID: st.wt, ThreadID: t.ID, Start: start, End: start + span, Outdated: !found})
			et.known = [2]int{start, start + span}
		}
	}
	for id, et := range st.threads {
		if !live[id] {
			st.buf.RemoveAnchor(et.start)
			st.buf.RemoveAnchor(et.end)
			delete(st.threads, id)
		}
	}
}

func (st *editorState) threadLines(id core.ID) (first, last int, ok bool) {
	et, ok := st.threads[id]
	if !ok {
		return 0, 0, false
	}
	a, _ := st.buf.Anchor(et.start)
	b, _ := st.buf.Anchor(et.end)
	return a.Line, max(b.Line, a.Line), true
}

func (v *editorPane) reportThreadMoves(u *UI, st *editorState) {
	for id, et := range st.threads {
		first, last, ok := st.threadLines(id)
		if !ok {
			continue
		}
		if et.known != [2]int{first + 1, last + 1} {
			et.known = [2]int{first + 1, last + 1}
			u.sink.Push(core.MoveThread{WorktreeID: st.wt, ThreadID: id, Start: first + 1, End: last + 1, Outdated: et.outdated})
		}
	}
}

func (v *editorPane) cardsUnder(u *UI, st *editorState, line int) (threads []core.Thread, composer bool) {
	for _, t := range st.cards {
		if _, last, ok := st.threadLines(t.ID); ok && last == line {
			threads = append(threads, t)
		}
	}
	c := &u.review.composer
	composer = c.open && c.pane == st.paneID && c.anchor == line
	return threads, composer
}

func (st *editorState) extraBefore(line int) int {
	total := 0
	for l, h := range st.cardH {
		if l < line {
			total += h
		}
	}
	return total
}

func (st *editorState) totalExtra() int {
	total := 0
	for _, h := range st.cardH {
		total += h
	}
	return total
}

func (v *editorPane) lineTop(st *editorState, line int) int {
	return st.rowsBefore(line)*v.cellH + st.extraBefore(line)
}

func (v *editorPane) lineHeight(st *editorState, line int) int {
	return st.lineRows(line) * v.cellH
}

func (v *editorPane) lineAt(st *editorState, y int) int {
	if v.cellH == 0 {
		return 0
	}
	n := st.buf.LineCount()
	line := min(max(st.lineOfRow(max(y, 0)/v.cellH), 0), n-1)
	for line > 0 && v.lineTop(st, line) > y {
		line--
	}
	for line < n-1 && v.lineTop(st, line+1) <= y {
		line++
	}
	return line
}

func (v *editorPane) drawCards(u *UI, gtx layout.Context, st *editorState, wt core.Worktree, line, y, width int) int {
	threads, composer := v.cardsUnder(u, st, line)
	if len(threads) == 0 && !composer {
		if _, had := st.cardH[line]; had {
			delete(st.cardH, line)
		}
		return 0
	}
	st.frame++
	total := 0
	inset := image.Pt(st.gutterW, y)
	for _, t := range threads {
		t := t
		if first, last, ok := st.threadLines(t.ID); ok {
			t.Start, t.End = first+1, last+1
		}
		t.Outdated = false
		if et, ok := st.threads[t.ID]; ok && et.outdated {
			t.Outdated = true
		}
		h := v.drawCard(gtx, inset, width-st.gutterW-gtx.Dp(theme.Pad), func(gtx layout.Context) layout.Dimensions {
			return u.layoutThreadIn(gtx, wt, t, st.frame, false)
		})
		inset.Y += h
		total += h
	}
	if composer {
		h := v.drawCard(gtx, inset, width-st.gutterW-gtx.Dp(theme.Pad), func(gtx layout.Context) layout.Dimensions {
			return u.layoutComposer(gtx, wt)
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

func (v *editorPane) drawCard(gtx layout.Context, at image.Point, width int, w layout.Widget) int {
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

func (v *editorPane) revealComposer(u *UI, gtx layout.Context, st *editorState, top, bottom int) {
	if st.composerSeen {
		return
	}
	st.composerSeen = true
	if over := min(bottom-st.viewH, top-v.cellH); over > 0 {
		st.scrollY += over
		u.wakeAt(gtx.Now)
	}
}
