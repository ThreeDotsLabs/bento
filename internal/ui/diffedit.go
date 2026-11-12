package ui

import (
	"image"
	"io"
	"path"
	"slices"
	"time"

	"gioui.org/io/clipboard"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/transfer"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/unit"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/editor/buffer"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

var diffEditActions = map[keymap.Action]bool{
	keymap.EditCopy:             true,
	keymap.EditSelectAll:        true,
	keymap.EditorSave:           true,
	keymap.EditorDuplicate:      true,
	keymap.EditorDeleteLine:     true,
	keymap.EditorMoveLineUp:     true,
	keymap.EditorMoveLineDown:   true,
	keymap.EditorMoveStmtUp:     true,
	keymap.EditorMoveStmtDown:   true,
	keymap.EditorComment:        true,
	keymap.EditorCloneCaretUp:   true,
	keymap.EditorCloneCaretDown: true,
	keymap.EditorSelectNext:     true,
	keymap.EditorUnselectLast:   true,
	keymap.EditorSelectAllOcc:   true,
	keymap.EditorExtendSel:      true,
	keymap.EditorShrinkSel:      true,
	keymap.MarkdownBold:         true,
	keymap.MarkdownItalic:       true,
	keymap.MarkdownStrike:       true,
	keymap.MarkdownCode:         true,
	keymap.MarkdownLink:         true,
	keymap.MarkdownTask:         true,
}

type diffEdit struct {
	code      editorPane
	st        *editorState
	closing   []*editorState
	held      []*editorState
	sessionAt time.Time

	head      string
	headOK    bool
	headLines []string
	lines     []string
	linesVer  uint64
	diff      gitdiff.FileDiff
	diffOK    bool
	diffVer   uint64
	diffHead  string
	gitKey    string
	gitVer    uint64
	gitOK     bool
	rowsOK    bool
	rowsVer   uint64
	builtOK   bool
	builtVer  uint64
	edited    bool
	touched   bool
	reveal    bool

	dragging  bool
	pressRow  int
	clicks    int
	lastPress time.Time
	lastLine  int
	anchor    buffer.Selection
}

func (v *diffPane) editable(u *UI) bool {
	return v.sourceEditable(u) && !v.md.shown
}

func (v *diffPane) sourceEditable(u *UI) bool {
	return v == &u.diff && u.editorSrc != nil && v.pr == 0 && !v.branch && v.scope.All() &&
		!u.state.Settings.ChangesStaged
}

func (v *diffPane) editSession(u *UI, gtx layout.Context, wt core.ID, sel string, on bool) {
	e := &v.edit
	e.sessionAt = gtx.Now
	e.tickClosing(u)
	if e.st != nil && (!on || e.st.wt != wt || e.st.path != sel) {
		e.close(u)
	}
	if !on {
		return
	}
	if e.st == nil {
		e.code.hosted = true
		e.headOK, e.head, e.headLines = false, "", nil
		e.forget()
		if st := e.takeHeld(wt, sel); st != nil {
			e.st = st
		} else {
			e.st = &editorState{wt: wt, path: sel, changed: map[int]bool{}, gotoSeen: -1, primary: 0}
			u.editorSrc.WatchFile(wt, sel)
		}
	}
	st := e.st
	e.code.sync(u, st, gtx)
	e.code.followSave(u, st)
	if st.buf != nil {
		e.code.syncThreads(u, st)
		e.code.autosave(u, st, gtx, true)
	}
}

func (e *diffEdit) tick(u *UI, gtx layout.Context) {
	if u.editorSrc == nil {
		return
	}
	e.dropGone(u)
	if e.sessionAt.Equal(gtx.Now) {
		return
	}
	e.tickClosing(u)
	st := e.st
	if st == nil || st.buf == nil {
		return
	}
	e.code.followSave(u, st)
	if !st.dirty() {
		return
	}
	e.code.sync(u, st, gtx)
	e.code.autosave(u, st, gtx, false)
}

func (e *diffEdit) buffers() []*editorState {
	if e.st == nil && len(e.closing) == 0 {
		return e.held
	}
	out := make([]*editorState, 0, 1+len(e.held)+len(e.closing))
	if e.st != nil {
		out = append(out, e.st)
	}
	return append(append(out, e.held...), e.closing...)
}

func (e *diffEdit) dropGone(u *UI) {
	if e.st == nil && len(e.held) == 0 && len(e.closing) == 0 {
		return
	}
	gone := func(st *editorState) bool {
		if u.hasWorktree(st.wt) {
			return false
		}
		e.drop(u, st)
		return true
	}
	if e.st != nil && gone(e.st) {
		e.st, e.dragging = nil, false
	}
	e.held = slices.DeleteFunc(e.held, gone)
	e.closing = slices.DeleteFunc(e.closing, gone)
}

func (u *UI) hasWorktree(id core.ID) bool {
	for i := range u.state.Spaces {
		wts := u.state.Spaces[i].Worktrees
		for j := range wts {
			if wts[j].ID == id {
				return true
			}
		}
	}
	return false
}

const never = ^uint64(0)

func (e *diffEdit) forget() {
	e.diffVer, e.gitVer, e.linesVer = never, never, never
	e.rowsOK, e.builtOK, e.touched = false, false, false
}

func (e *diffEdit) close(u *UI) {
	st := e.st
	e.st = nil
	e.dragging = false
	if st.dirty() && !e.code.save(u, st) {
		e.held = append(e.held, st)
		u.editorNotice("Your edits to "+path.Base(st.path)+" are kept", "The file changed on disk while you had unsaved edits. Open it in the diff again to choose between the two.")
		return
	}
	if st.savePending {
		e.closing = append(e.closing, st)
		return
	}
	e.drop(u, st)
}

func (e *diffEdit) drop(u *UI, st *editorState) {
	e.code.closeDocument(u, st)
	u.editorSrc.UnwatchFile(st.wt, st.path)
}

func (e *diffEdit) takeHeld(wt core.ID, p string) *editorState {
	for _, list := range []*[]*editorState{&e.held, &e.closing} {
		for i, st := range *list {
			if st.wt == wt && st.path == p {
				*list = slices.Delete(*list, i, i+1)
				return st
			}
		}
	}
	return nil
}

func (e *diffEdit) tickClosing(u *UI) {
	e.closing = slices.DeleteFunc(e.closing, func(st *editorState) bool {
		failed := e.code.landSave(u, st)
		switch {
		case st.savePending:
			return false
		case failed == "" && st.saveErr == "" && st.dirty():
			if e.code.save(u, st) {
				return false
			}
			e.held = append(e.held, st)
			u.editorNotice("Your edits to "+path.Base(st.path)+" are kept", "The file changed on disk while you had unsaved edits. Open it in the diff again to choose between the two.")
		case st.dirty():
			e.held = append(e.held, st)
			if failed != "" {
				u.editorNotice("Could not save "+path.Base(st.path), failed+". Your edits are kept: open the file in the diff again to retry.")
			}
		default:
			e.drop(u, st)
		}
		return true
	})
}

func (u *UI) saveDiffEdit() {
	if st := u.diff.edit.st; st != nil && st.dirty() {
		u.diff.edit.code.save(u, st)
	}
}

func (e *diffEdit) ready() bool {
	return e.st != nil && e.st.buf != nil && !e.st.missing && e.rowsOK && e.rowsVer == e.st.buf.Version()
}

func (u *UI) diffEditFocused() bool {
	st := u.diff.edit.st
	return st != nil && st.focused && u.focusArea == areaPane
}

func (e *diffEdit) current(u *UI, git gitdiff.FileDiff, gitLoaded bool) (gitdiff.FileDiff, bool) {
	st := e.st
	e.rowsOK = false
	if st == nil || st.buf == nil || st.missing {
		return git, gitLoaded
	}
	head, ok := u.editorSrc.HeadText(st.wt, st.path)
	if !ok {
		if !gitLoaded || !newFileDiff(git) {
			return git, gitLoaded
		}
		head = ""
	}
	if !e.headOK || head != e.head {
		e.head, e.headOK, e.headLines = head, true, gitdiff.SplitLines(head)
		e.gitVer = never
	}
	ver := st.buf.Version()
	if e.linesVer != ver {
		e.lines, e.linesVer = gitdiff.SplitLines(st.buf.Text()), ver
	}
	e.rowsOK, e.rowsVer = true, ver
	if gitLoaded {
		if key := hunkKey(git); e.gitVer != ver || e.gitKey != key {
			side, ok := gitdiff.NewSide(e.headLines, git)
			e.gitKey, e.gitVer, e.gitOK = key, ver, ok && slices.Equal(side, e.lines)
		}
		if e.gitOK {
			return git, true
		}
	}
	if e.diffVer != ver || e.diffHead != head {
		e.diff, e.diffOK = gitdiff.DiffTexts(st.path, head, st.buf.Text())
		e.diffVer, e.diffHead = ver, head
	}
	if !e.diffOK {
		e.rowsOK = false
		return git, gitLoaded
	}
	return e.diff, true
}

func newFileDiff(d gitdiff.FileDiff) bool {
	return len(d.Hunks) == 1 && d.Hunks[0].OldStart == 0 && d.Hunks[0].OldLines == 0
}

func (e *diffEdit) takes(side core.ThreadSide, l *gitdiff.Line) bool {
	return e.ready() && side == core.SideNew && l != nil && l.Kind != gitdiff.Removed && l.NewNo > 0
}

func (v *diffPane) editPress(u *UI, gtx layout.Context, i int, l *gitdiff.Line, col int, mods key.Modifiers) {
	e := &v.edit
	st := e.st
	line := l.NewNo - 1
	pos := buffer.Pos{Line: line, Col: min(col, st.buf.LineLen(line))}
	if gtx.Now.Sub(e.lastPress) < 400*time.Millisecond && e.lastLine == line {
		e.clicks++
	} else {
		e.clicks = 1
	}
	e.lastPress, e.lastLine, e.pressRow, e.dragging = gtx.Now, line, i, true
	v.textSel = textSelection{}
	var s buffer.Selection
	switch {
	case e.clicks == 2:
		from, to := wordAround(l.Text, pos.Col)
		s = buffer.Selection{Anchor: buffer.Pos{Line: line, Col: from}, Head: buffer.Pos{Line: line, Col: to}, Goal: -1}
	case e.clicks >= 3:
		s = buffer.Selection{Anchor: buffer.Pos{Line: line}, Head: buffer.Pos{Line: line, Col: st.buf.LineLen(line)}, Goal: -1}
	case mods.Contain(key.ModShift) && len(st.sels) > 0:
		s = st.sels[min(st.primary, len(st.sels)-1)]
		s.Head, s.Goal = pos, -1
	default:
		s = buffer.Caret(pos)
	}
	e.anchor = s
	if mods.Contain(key.ModAlt) && e.clicks == 1 && len(st.sels) > 0 {
		st.setSelections(append(slices.Clone(st.sels), s))
	} else {
		st.setSelections([]buffer.Selection{s})
	}
	st.lastInput = gtx.Now
	gtx.Execute(key.FocusCmd{Tag: &st.tag})
	u.focusArea = areaPane
}

func (v *diffPane) editDrag(row int, x float32) {
	e := &v.edit
	if !e.dragging || !e.ready() {
		return
	}
	row = min(max(row, 0), len(v.rows)-1)
	l, _ := v.rows[row].lineOn(core.SideNew, v.unified)
	if !e.takes(core.SideNew, l) {
		return
	}
	st := e.st
	line := l.NewNo - 1
	s := e.anchor
	s.Head = buffer.Pos{Line: line, Col: min(v.colAt(l.Text, x), st.buf.LineLen(line))}
	if e.clicks >= 3 && line < e.anchor.Anchor.Line {
		s.Anchor = e.anchor.Head
		s.Head.Col = 0
	}
	st.setSelections([]buffer.Selection{s})
}

func (v *diffPane) editInput(u *UI, gtx layout.Context, wt core.Worktree) {
	e := &v.edit
	st := e.st
	if st == nil {
		return
	}
	tag := &st.tag
	if st.wantPaste {
		st.wantPaste = false
		gtx.Execute(clipboard.ReadCmd{Tag: tag})
	}
	before := uint64(0)
	if st.buf != nil {
		before = st.buf.Version()
	}
	sels := slices.Clone(st.sels)
	mods := key.ModCtrl | key.ModAlt | key.ModShift | key.ModSuper | key.ModCommand
	for {
		ev, ok := gtx.Event(
			key.FocusFilter{Target: tag},
			key.Filter{Focus: tag, Optional: mods},
			key.Filter{Focus: tag, Name: key.NameTab, Optional: mods},
			key.Filter{Focus: tag, Name: key.NameEscape, Optional: mods},
			transfer.TargetFilter{Target: tag, Type: "application/text"},
		)
		if !ok {
			break
		}
		switch ev := ev.(type) {
		case key.FocusEvent:
			st.focused = ev.Focus
			if ev.Focus {
				u.focusArea = areaPane
				st.lastInput = gtx.Now
			}
		case key.EditEvent:
			if e.ready() {
				e.code.typeText(u, st, ev.Text, gtx.Now)
			}
		case key.Event:
			if ev.State != key.Press {
				if ev.Name == key.NameAlt {
					e.code.altArmed = false
				}
				continue
			}
			if ev.Name == key.NameAlt {
				e.code.altArmed = gtx.Now.Sub(e.code.altTap) < doubleTap
				e.code.altTap = gtx.Now
				continue
			}
			v.editKey(u, gtx, wt, ev)
		case transfer.DataEvent:
			if b, err := io.ReadAll(ev.Open()); err == nil && e.ready() {
				e.code.paste(u, st, string(b), gtx.Now)
			}
		}
	}
	if st.wantPaste {
		st.wantPaste = false
		gtx.Execute(clipboard.ReadCmd{Tag: tag})
	}
	area := clip.Rect{}.Push(gtx.Ops)
	event.Op(gtx.Ops, tag)
	area.Pop()
	if st.buf != nil && st.buf.Version() != before {
		e.edited, e.touched, e.reveal = true, true, true
	} else if !slices.Equal(sels, st.sels) {
		e.reveal = true
	}
}

func (v *diffPane) editKey(u *UI, gtx layout.Context, wt core.Worktree, ev key.Event) {
	e := &v.edit
	st := e.st
	if !e.ready() {
		return
	}
	st.lastInput = gtx.Now
	if ev.Name == key.NameEscape && ev.Modifiers == 0 {
		switch {
		case len(st.sels) > 1:
			st.setSelections([]buffer.Selection{st.sels[min(st.primary, len(st.sels)-1)]})
		case e.code.anyRangeSelected(st):
			st.setSelections([]buffer.Selection{buffer.Caret(st.caret())})
		default:
			gtx.Execute(key.FocusCmd{Tag: &u.rootTag})
		}
		return
	}
	if e.code.altArmed && (ev.Name == key.NameUpArrow || ev.Name == key.NameDownArrow) && ev.Modifiers.Contain(key.ModAlt) {
		e.code.cloneCaret(st, ev.Name == key.NameDownArrow)
		return
	}
	if a, ok := u.matchInText(ev, append(editorScopes(st), keymap.Diff)...); ok {
		switch {
		case a == keymap.EditCopy && !e.code.anyRangeSelected(st):
			u.copyDiffSelection()
		case diffEditActions[a]:
			e.code.runAction(u, gtx, st, wt, a)
		case a == keymap.EditorDeclaration || a == keymap.EditorImplementation || a == keymap.EditorUsages || a == keymap.EditorUsagesInFile:
			v.navKey(st, a)
		default:
			if info, ok := keymap.Lookup(a); ok && info.Scope != keymap.Editor {
				u.runAction(gtx, a)
			}
		}
		return
	}
	e.code.handleKey(u, gtx, st, wt, ev)
}

func (v *diffPane) editReveal(d gitdiff.FileDiff, old []diffRow) {
	e := &v.edit
	if !e.ready() {
		return
	}
	caret := e.st.caret().Line + 1
	if !e.edited && v.rowOfNewLine(caret) >= 0 {
		return
	}
	seen := map[int]bool{}
	if e.edited {
		for _, r := range old {
			for _, l := range []*gitdiff.Line{r.line, r.left, r.right} {
				if l != nil && l.Kind != gitdiff.AddedLine && l.OldNo > 0 {
					seen[l.OldNo] = true
				}
			}
		}
	}
	reveal := map[int]gapReveal{}
	for i := 0; i <= len(d.Hunks); i++ {
		rv := v.reveal[i]
		if !e.edited && rv.all {
			reveal[i] = rv
			continue
		}
		if !e.edited {
			reveal[i] = rv
		}
		g := gapOf(d, i, len(e.lines))
		if g.size() == 0 {
			continue
		}
		top, bottom := reveal[i].top, reveal[i].bottom
		mid := (g.start + g.end) / 2
		for n := g.start; n <= g.end; n++ {
			if !seen[n+g.offset] && n != caret {
				continue
			}
			if n <= mid {
				top = max(top, n-g.start+1)
			} else {
				bottom = max(bottom, g.end-n+1)
			}
		}
		if top > 0 || bottom > 0 {
			reveal[i] = gapReveal{top: top, bottom: bottom}
		}
	}
	v.reveal = reveal
	v.revealGen++
}

func (v *diffPane) rowOfNewLine(n int) int {
	for i, r := range v.rows {
		if l, no := r.lineOn(core.SideNew, v.unified); l != nil && no == n && l.Kind != gitdiff.Removed {
			return i
		}
	}
	return -1
}

func (v *diffPane) followCaret() {
	e := &v.edit
	if !e.reveal || !e.ready() {
		return
	}
	e.reveal = false
	st := e.st
	i := v.rowOfNewLine(st.caret().Line + 1)
	if i < 0 {
		return
	}
	pos := &v.list.List.Position
	count := max(pos.Count, 1)
	switch {
	case i < pos.First || i == pos.First && pos.Offset > 0:
		pos.First, pos.Offset = i, 0
	case i >= pos.First+count-1 && pos.Count > 0:
		pos.First, pos.Offset = max(i-count+2, 0), 0
	}
	if v.wrap || v.textW == 0 {
		return
	}
	l, _ := v.rows[i].lineOn(core.SideNew, v.unified)
	x := v.colX(cellsOfRunes(l.Text, st.caret().Col))
	margin := v.colX(4)
	switch {
	case x < v.scrollX:
		v.scrollX = max(0, x-margin)
	case x > v.scrollX+v.textW-margin:
		v.scrollX = x - v.textW + margin
	}
}

func (v *diffPane) drawEdit(gtx layout.Context, side core.ThreadSide, l *gitdiff.Line, height int) {
	e := &v.edit
	if !e.takes(side, l) {
		return
	}
	st := e.st
	line := l.NewNo - 1
	n := len([]rune(l.Text))
	for _, s := range st.sels {
		r := s.Range()
		if line < r.Start.Line || line > r.End.Line {
			continue
		}
		if !r.Empty() {
			from, to := 0, n
			if line == r.Start.Line {
				from = r.Start.Col
			}
			if line == r.End.Line {
				to = r.End.Col
			}
			x0, x1 := v.colX(cellsOfRunes(l.Text, from)), v.colX(cellsOfRunes(l.Text, to))
			if line < r.End.Line {
				x1 = v.colX(cells(l.Text) + 1)
			}
			colour := theme.TextSelection
			if !st.focused {
				colour = theme.Selected
			}
			fillRectAt(gtx, image.Rect(x0, 0, x1, height), colour)
		}
	}
}

func (v *diffPane) drawCarets(gtx layout.Context, side core.ThreadSide, l *gitdiff.Line, height, end int) {
	e := &v.edit
	if !e.takes(side, l) || !e.st.focused {
		return
	}
	st := e.st
	line := l.NewNo - 1
	for _, s := range st.sels {
		if s.Head.Line == line && blink(gtx, st.lastInput) {
			w := max(gtx.Dp(unit.Dp(1.5)), 1)
			x := v.colX(cellsOfRunes(l.Text, s.Head.Col))
			if end > 0 {
				x = min(x, end-w)
			}
			fillRectAt(gtx, image.Rect(x, 1, x+w, height-1), theme.Accent)
		}
	}
}

func (v *diffPane) editRevert(u *UI, bs []int) bool {
	e := &v.edit
	if !e.ready() || !e.st.dirty() {
		return false
	}
	hunks := map[string]*gitdiff.Hunk{}
	for i := range v.diff.Hunks {
		hunks[v.diff.Hunks[i].ID] = &v.diff.Hunks[i]
	}
	var cs []buffer.LineChange
	for _, b := range bs {
		if b < 0 || b >= len(v.blocks) {
			continue
		}
		blk := v.blocks[b]
		if h := hunks[blk.HunkID]; h != nil {
			cs = append(cs, blockChange(h, blk))
		}
	}
	edits := rollbackEdits(e.st.buf, e.headLines, cs)
	if len(edits) == 0 {
		return true
	}
	now := time.Now()
	e.code.applyEdits(u, e.st, edits, buffer.KindOther, now)
	e.st.buf.BreakUndo()
	e.st.setCaret(buffer.Pos{Line: min(cs[0].New0, e.st.buf.LineCount()-1)})
	e.edited, e.touched, e.reveal = true, true, true
	u.wakeAt(now)
	return true
}

func blockChange(h *gitdiff.Hunk, b gitdiff.Block) buffer.LineChange {
	o, n := hunkFirst(h.OldStart, h.OldLines)-1, hunkFirst(h.NewStart, h.NewLines)-1
	var c buffer.LineChange
	for i, l := range h.Lines[:b.To] {
		if i == b.From {
			c.Old0, c.New0 = o, n
		}
		if l.Kind != gitdiff.AddedLine {
			o++
		}
		if l.Kind != gitdiff.Removed {
			n++
		}
	}
	c.Old1, c.New1 = o, n
	return c
}

func (v *diffPane) editBlocks() []int {
	e := &v.edit
	if !e.ready() || !e.st.focused {
		return nil
	}
	var out []int
	for _, s := range e.st.sels {
		r := s.Range()
		for line := r.Start.Line; line <= r.End.Line; line++ {
			if b := v.rowBlock(v.rowOfNewLine(line + 1)); b >= 0 && !slices.Contains(out, b) {
				out = append(out, b)
			}
		}
	}
	slices.Sort(out)
	return out
}

func (v *diffPane) layoutEditStrips(u *UI, gtx layout.Context) layout.Dimensions {
	st := v.edit.st
	if st == nil || st.buf == nil || st.missing {
		return layout.Dimensions{}
	}
	conflict := st.conflict
	dims := v.edit.code.layoutStrips(u, gtx, st)
	if conflict && !st.conflict {
		v.edit.edited, v.edit.reveal = true, true
		u.wakeAt(gtx.Now)
	}
	return dims
}
