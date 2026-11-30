package codeview

import (
	"fmt"
	"image"
	"sort"
	"strings"
	"time"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/analytics"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/editor/buffer"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

const vcsMaxD = 4000

const vcsHit unit.Dp = 10

const vcsStripLines = 12

type vcsMarks struct {
	headText string
	head     []string
	changes  []buffer.LineChange
	ok       bool
	bufVer   uint64
	gen      uint64
	open     bool
	at       int
	rect     image.Rectangle

	prev, next, rollback, diff, copy widget.Clickable
}

func (v *EditorPane) updateVCS(u *CodeView, st *EditorState) {
	m := &st.vcs
	none := func() {
		if m.ok || m.changes != nil {
			m.gen++
		}
		m.ok, m.changes, m.open = false, nil, false
	}
	if u.EditorSrc() == nil || st.Buf == nil || !st.loaded {
		none()
		return
	}
	text, ok := v.baseText(u, st)
	if !ok {
		none()
		return
	}
	if m.ok && text == m.headText && st.Buf.Version() == m.bufVer {
		return
	}
	if text != m.headText || !m.ok {
		m.headText, m.head = text, gitdiff.SplitLines(text)
	}
	m.changes, m.ok = buffer.LineChanges(m.head, bufferLines(st.Buf), vcsMaxD)
	m.bufVer = st.Buf.Version()
	m.gen++
	if m.open && m.at >= len(m.changes) {
		m.open = false
	}
}

func bufferLines(b *buffer.Buffer) []string {
	lines := make([]string, gitLineCount(b))
	for i := range lines {
		lines[i] = b.Line(i)
	}
	return lines
}

func (m *vcsMarks) changeAt(line int) int {
	i := sort.Search(len(m.changes), func(i int) bool {
		c := m.changes[i]
		return c.New1 > line || (c.Deleted() && c.New0 >= line)
	})
	if i < len(m.changes) {
		c := m.changes[i]
		if (c.New0 <= line && line < c.New1) || (c.Deleted() && c.New0 == line) {
			return i
		}
	}
	return -1
}

func (v *EditorPane) drawVCSMark(gtx layout.Context, st *EditorState, line, y, lineH, edge int) {
	m := &st.vcs
	bar := image.Rect(edge-gtx.Dp(4), y, edge-gtx.Dp(1), y+lineH)
	if !m.ok {
		if st.changedLines()[line] {
			kit.FillRectAt(gtx, bar, theme.StatusColor(core.Working))
		}
		return
	}
	i := m.changeAt(line)
	if i < 0 {
		last := len(m.changes) - 1
		if last >= 0 && m.changes[last].Deleted() && m.changes[last].New0 == line+1 && line+1 >= gitLineCount(st.Buf) {
			v.wedge(gtx, edge, y+lineH)
			markLabel(gtx, bar, line, "deleted")
		}
		return
	}
	c := m.changes[i]
	if c.Deleted() {
		v.wedge(gtx, edge, y)
		markLabel(gtx, bar, line, "deleted")
		return
	}
	colour, kind := theme.TreeModified, "modified"
	if c.Added() {
		colour, kind = theme.TreeAdded, "added"
	}
	if m.open && m.at == i {
		bar.Min.X -= gtx.Dp(2)
	}
	kit.FillRectAt(gtx, bar, colour)
	markLabel(gtx, bar, line, kind)
}

func (v *EditorPane) drawChangeMarks(gtx layout.Context, st *EditorState, size image.Point) {
	m := &st.vcs
	if !m.ok || len(m.changes) == 0 {
		return
	}
	total := st.rowsBefore(st.Buf.LineCount())*v.CellH + st.totalExtra() + v.CellH
	if total <= size.Y {
		return
	}
	at := func(line int) int {
		return int(int64(v.LineTop(st, min(line, st.Buf.LineCount()))) * int64(size.Y) / int64(total))
	}
	for _, c := range m.changes {
		colour, kind := theme.TreeModified, "modified"
		switch {
		case c.Added():
			colour, kind = theme.TreeAdded, "added"
		case c.Deleted():
			colour, kind = theme.TextFaint, "deleted"
		}
		uiview.ScrollMark(gtx, size, at(c.New0), at(c.New1), colour, fmt.Sprintf("editor:scroll-mark:%d:%s", c.New0+1, kind))
	}
}

func markLabel(gtx layout.Context, bar image.Rectangle, line int, kind string) {
	st := clip.Rect(bar).Push(gtx.Ops)
	kit.SemanticArea(gtx, fmt.Sprintf("editor:change:%d:%s", line+1, kind))
	st.Pop()
}

func gitLineCount(b *buffer.Buffer) int {
	n := b.LineCount()
	if n > 0 && b.Line(n-1) == "" {
		n--
	}
	return n
}

func (v *EditorPane) wedge(gtx layout.Context, edge, y int) {
	h := gtx.Dp(4)
	var p clip.Path
	p.Begin(gtx.Ops)
	p.MoveTo(f32pt(edge-gtx.Dp(7), y-h))
	p.LineTo(f32pt(edge, y))
	p.LineTo(f32pt(edge-gtx.Dp(7), y+h))
	p.Close()
	paint.FillShape(gtx.Ops, theme.TextFaint, clip.Outline{Path: p.End()}.Op())
}

func f32pt(x, y int) f32.Point { return f32.Pt(float32(x), float32(y)) }

func (v *EditorPane) vcsPress(gtx layout.Context, st *EditorState, pt image.Point, line int) bool {
	m := &st.vcs
	if !m.ok || pt.X < v.gutterEdge(gtx, st)-gtx.Dp(vcsHit) {
		return false
	}
	i := m.changeAt(line)
	if i < 0 {
		i = m.changeAt(line + 1)
		if i < 0 || !m.changes[i].Deleted() {
			return false
		}
	}
	if m.open && m.at == i {
		m.open = false
		return true
	}
	m.open, m.at = true, i
	return true
}

func (st *EditorState) inStrip(pt image.Point) bool {
	return st.vcs.open && pt.In(st.vcs.rect)
}

func (v *EditorPane) stepChange(gtx layout.Context, st *EditorState, dir int) {
	m := &st.vcs
	if !m.ok || len(m.changes) == 0 {
		return
	}
	i := -1
	if m.open {
		i = m.at + dir
	} else {
		line := st.Caret().Line
		if dir > 0 {
			i = sort.Search(len(m.changes), func(i int) bool { return m.changes[i].New0 > line })
		} else {
			i = sort.Search(len(m.changes), func(i int) bool { return m.changes[i].New1 > line || m.changes[i].New0 >= line }) - 1
			if j := m.changeAt(line); j >= 0 {
				i = j - 1
			}
		}
	}
	if i < 0 || i >= len(m.changes) {
		return
	}
	if m.open {
		m.at = i
	}
	st.SetCaret(buffer.Pos{Line: min(m.changes[i].New0, st.Buf.LineCount()-1)})
	st.revealCaret(v, gtx, false)
}

func (v *EditorPane) rollbackChanges(u *CodeView, st *EditorState, idx []int, now time.Time) {
	m := &st.vcs
	if !m.ok || len(idx) == 0 || st.rev != "" {
		return
	}
	var cs []buffer.LineChange
	for _, i := range idx {
		if i >= 0 && i < len(m.changes) {
			cs = append(cs, m.changes[i])
		}
	}
	edits := rollbackEdits(st.Buf, m.head, cs)
	if len(edits) == 0 {
		return
	}
	first := m.changes[idx[0]].New0
	v.applyEdits(u, st, edits, buffer.KindOther, now)
	st.Buf.BreakUndo()
	m.open = false
	st.SetCaret(buffer.Pos{Line: min(first, st.Buf.LineCount()-1)})
}

func rollbackEdits(buf *buffer.Buffer, head []string, cs []buffer.LineChange) []buffer.Edit {
	n := buf.LineCount()
	var edits []buffer.Edit
	for _, c := range cs {
		old := head[c.Old0:c.Old1]
		start := buffer.Pos{Line: c.New0}
		end := buffer.Pos{Line: c.New1}
		text := strings.Join(old, "\n")
		if len(old) > 0 {
			text += "\n"
		}
		if c.New1 >= n {
			end = buffer.Pos{Line: n - 1, Col: buf.LineLen(n - 1)}
			text = strings.TrimSuffix(text, "\n")
			if c.New0 >= n {
				start = end
				text = "\n" + text
			}
		}
		edits = append(edits, buffer.Edit{Range: buffer.Range{Start: start, End: end}, Text: text})
	}
	return edits
}

func (st *EditorState) changesTouched() []int {
	m := &st.vcs
	seen := map[int]bool{}
	var out []int
	for _, s := range st.Sels {
		r := s.Range()
		for line := r.Start.Line; line <= r.End.Line; line++ {
			i := m.changeAt(line)
			if i >= 0 && !seen[i] {
				seen[i] = true
				out = append(out, i)
			}
		}
	}
	sort.Ints(out)
	return out
}

func (v *EditorPane) rollbackHere(u *CodeView, st *EditorState, now time.Time) {
	if st.vcs.open {
		v.rollbackChanges(u, st, []int{st.vcs.at}, now)
		return
	}
	v.rollbackChanges(u, st, st.changesTouched(), now)
}

func (v *EditorPane) layoutStrip(u *CodeView, gtx layout.Context, st *EditorState, wt core.Worktree, size image.Point) {
	m := &st.vcs
	m.rect = image.Rectangle{}
	if !m.open || m.at >= len(m.changes) {
		m.open = false
		return
	}
	c := m.changes[m.at]
	old := m.head[c.Old0:c.Old1]
	if m.prev.Clicked(gtx) {
		u.CountAction(keymap.EditorPrevChange, analytics.Click)
		v.stepChange(gtx, st, -1)
	}
	if m.next.Clicked(gtx) {
		u.CountAction(keymap.EditorNextChange, analytics.Click)
		v.stepChange(gtx, st, 1)
	}
	past := st.rev != ""
	if m.rollback.Clicked(gtx) && !past {
		u.CountAction(keymap.EditorRollbackLines, analytics.Click)
		v.rollbackChanges(u, st, []int{m.at}, gtx.Now)
		return
	}
	if m.diff.Clicked(gtx) && !past {
		u.CountAction(keymap.ShowDiff, analytics.Click)
		u.Sink().Push(core.SelectChange{WorktreeID: wt.ID, Path: st.Path, Open: true})
	}
	if m.copy.Clicked(gtx) {
		u.SetPendingCopy(strings.Join(old, "\n"))
	}
	if !m.open {
		return
	}
	c = m.changes[m.at]
	old = m.head[c.Old0:c.Old1]
	y := v.LineTop(st, c.New1) - st.ScrollY
	if c.Deleted() {
		y = v.LineTop(st, c.New0) - st.ScrollY
	}
	x := gtx.Dp(theme.PadSmall)
	w := min(size.X-x-gtx.Dp(theme.Pad), gtx.Dp(640))
	shown := old[:min(len(old), vcsStripLines)]
	cell := max(v.CellH, 1)
	barH := (gtx.Dp(30) + cell - 1) / cell * cell
	h := barH + len(shown)*v.CellH
	if len(old) > len(shown) {
		h += v.CellH
	}
	if y+h > size.Y {
		y = max(0, size.Y-h)
	}
	m.rect = image.Rect(x, y, x+w, y+h)
	defer op.Offset(image.Pt(x, y)).Push(gtx.Ops).Pop()
	rr := clip.UniformRRect(image.Rectangle{Max: image.Pt(w, h)}, gtx.Dp(4))
	paint.FillShape(gtx.Ops, theme.SurfaceRaised, rr.Op(gtx.Ops))
	u.Strokes.Rrect(gtx, image.Rectangle{Max: image.Pt(w, h)}, gtx.Dp(4), 1, theme.BorderLight)
	kit.SemanticArea(gtx, "editor:change-strip")
	bgtx := gtx
	bgtx.Constraints = layout.Exact(image.Pt(w, barH))
	button := func(c *widget.Clickable, id string, ic *widget.Icon, title string, act keymap.Action) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.ActionTip(gtx, "editor:"+id, title, act, kit.TipBelow, func(gtx layout.Context) layout.Dimensions {
				return u.IconButton(gtx, c, "btn:"+id, ic, false, 24)
			})
		})
	}
	what := fmt.Sprintf("%s · change %d of %d", describeChange(c), m.at+1, len(m.changes))
	layout.Inset{Left: theme.PadSmall, Right: theme.Pad}.Layout(bgtx, func(gtx layout.Context) layout.Dimensions {
		own := func(c layout.FlexChild) layout.FlexChild {
			if past {
				return layout.Rigid(func(layout.Context) layout.Dimensions { return layout.Dimensions{} })
			}
			return c
		}
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			button(&m.prev, "change-prev", u.Icons().Up, "Previous Change", keymap.EditorPrevChange),
			button(&m.next, "change-next", u.Icons().Down, "Next Change", keymap.EditorNextChange),
			own(button(&m.rollback, "change-rollback", u.Icons().Undo, "Rollback", keymap.EditorRollbackLines)),
			own(button(&m.diff, "change-diff", u.Icons().SideBySide, "Show Diff", keymap.ShowDiff)),
			button(&m.copy, "change-copy", u.Icons().Copies, "Copy Old Text", ""),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return layout.E.Layout(gtx, u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, what).Layout)
			}),
		)
	})
	if len(shown) == 0 {
		return
	}
	kit.FillRectAt(gtx, image.Rect(0, barH-1, w, barH), theme.Border)
	f := u.EditorFont(gtx, false)
	for i, l := range shown {
		ly := barH + i*v.CellH
		kit.FillRectAt(gtx, image.Rect(1, ly, w-1, ly+v.CellH), theme.DiffDelBg)
		st := clip.Rect{Min: image.Pt(0, ly), Max: image.Pt(w, ly+v.CellH)}.Push(gtx.Ops)
		v.DrawLine(u, gtx, f, gtx.Dp(theme.Pad), ly, l, nil, 0, w)
		st.Pop()
	}
	if len(old) > len(shown) {
		ly := barH + len(shown)*v.CellH
		v.drawRun(u, gtx, f, gtx.Dp(theme.Pad), ly, theme.TextDim, fmt.Sprintf("… %d more", len(old)-len(shown)))
	}
}

func describeChange(c buffer.LineChange) string {
	switch {
	case c.Added():
		return kit.Plural(c.New1-c.New0, "line added", "lines added")
	case c.Deleted():
		return kit.Plural(c.Old1-c.Old0, "line deleted", "lines deleted")
	}
	return kit.Plural(c.Old1-c.Old0, "line changed", "lines changed")
}
