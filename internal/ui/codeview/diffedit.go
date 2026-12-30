package codeview

import (
	"image"
	"io"
	"path"
	"slices"
	"strings"
	"time"

	"gioui.org/io/clipboard"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/transfer"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"github.com/ThreeDotsLabs/bento/internal/analytics"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/editor/buffer"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

var DiffEditActions = map[keymap.Action]bool{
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
	code      EditorPane
	St        *EditorState
	closing   []*EditorState
	held      []*EditorState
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
	arrive    arrival
	placed    bool

	ticks tickAnchors

	owner   *DiffPane
	wroteSt *EditorState
	wroteBy *DiffPane

	dragging  bool
	pressRow  int
	clicks    int
	lastPress time.Time
	lastLine  int
	anchor    buffer.Selection
}

func (v *DiffPane) editable(u *CodeView) bool {
	return v.sourceEditable(u) && !v.Md.Shown
}

func (v *DiffPane) sourceEditable(u *CodeView) bool {
	own := v == u.DiffRef() || v.src.Ship != nil && v.src.Ship.Editable
	if !own || u.EditorSrc() == nil || !v.scope.All() {
		return false
	}
	return v.ownChanges() && !u.State().Settings.ChangesStaged || v.branchOnDisk()
}

func (v *DiffPane) branchOnDisk() bool { return v.Branch && v.Listed.OnDisk() }

func (v *DiffPane) goneFromDisk() bool {
	st := v.ed().St
	return v.branchOnDisk() && v.scope.All() && st != nil && st.missing
}

type forkTextReader interface {
	BranchForkText(worktreeID core.ID, path string) (text string, missing, ok bool)
}

func (e *diffEdit) oldText(u *CodeView) (string, bool) {
	if v := e.owner; v != nil && v.Branch && v.Listed == core.BranchAll {
		r, ok := u.Branches().(forkTextReader)
		if !ok {
			return "", false
		}
		text, missing, ok := r.BranchForkText(e.St.Wt, e.St.Path)
		return text, ok && !missing
	}
	return u.EditorSrc().HeadText(e.St.Wt, e.St.Path)
}

func (v *DiffPane) editSession(u *CodeView, gtx layout.Context, wt core.ID, sel string, on bool) {
	e := v.ed()
	e.sessionAt = gtx.Now
	e.tickClosing(u)
	if e.owner != v {
		e.owner = v
		e.forget()
		e.dragging = false
		e.code.typedIn = analytics.InDiffTab
		if v.src.Ship != nil {
			e.code.typedIn = analytics.InShipCard
		}
	}
	if e.St != nil && (!on || e.St.Wt != wt || e.St.Path != sel) {
		e.close(u)
	}
	if !on {
		return
	}
	if e.St == nil {
		e.placed = false
		e.code.hosted = true
		e.headOK, e.head, e.headLines = false, "", nil
		e.forget()
		if st := e.takeHeld(wt, sel); st != nil {
			e.St = st
		} else {
			e.St = &EditorState{Wt: wt, Path: sel, changed: map[int]bool{}, gotoSeen: -1, Primary: 0}
			u.EditorSrc().WatchFile(wt, sel)
		}
	}
	st := e.St
	if e.wroteSt != st || e.wroteBy != v {
		e.wroteSt, e.wroteBy, st.wrote = st, v, nil
		if s := v.src.Ship; s != nil && s.Saved != nil {
			saved := s.Saved
			st.wrote = func() { saved(sel) }
		}
	}
	e.code.sync(u, st, gtx)
	e.code.followSave(u, st)
	if st.Buf != nil {
		e.code.syncThreads(u, st)
		e.code.autosave(u, st, gtx, true)
	}
}

func (e *diffEdit) Tick(u *CodeView, gtx layout.Context) {
	if u.EditorSrc() == nil {
		return
	}
	e.dropGone(u)
	if e.sessionAt.Equal(gtx.Now) {
		return
	}
	e.tickClosing(u)
	st := e.St
	if st == nil || st.Buf == nil {
		return
	}
	e.code.followSave(u, st)
	if !st.Dirty() {
		return
	}
	e.code.sync(u, st, gtx)
	e.code.autosave(u, st, gtx, false)
}

func (e *diffEdit) buffers() []*EditorState {
	if e.St == nil && len(e.closing) == 0 {
		return e.held
	}
	out := make([]*EditorState, 0, 1+len(e.held)+len(e.closing))
	if e.St != nil {
		out = append(out, e.St)
	}
	return append(append(out, e.held...), e.closing...)
}

func (e *diffEdit) dropGone(u *CodeView) {
	if e.St == nil && len(e.held) == 0 && len(e.closing) == 0 {
		return
	}
	gone := func(st *EditorState) bool {
		if u.hasWorktree(st.Wt) {
			return false
		}
		e.drop(u, st)
		return true
	}
	if e.St != nil && gone(e.St) {
		e.St, e.dragging = nil, false
	}
	e.held = slices.DeleteFunc(e.held, gone)
	e.closing = slices.DeleteFunc(e.closing, gone)
}

func (u *CodeView) hasWorktree(id core.ID) bool {
	for i := range u.State().Spaces {
		wts := u.State().Spaces[i].Worktrees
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

func (e *diffEdit) close(u *CodeView) {
	st := e.St
	e.St = nil
	e.dragging = false
	if st.Dirty() && !e.code.save(u, st) {
		e.held = append(e.held, st)
		u.editorKept("Your edits to "+path.Base(st.Path)+" are kept", "The file changed on disk while you had unsaved edits. Open it in the diff again to choose between the two.")
		return
	}
	if st.SavePending {
		e.closing = append(e.closing, st)
		return
	}
	e.drop(u, st)
}

func (e *diffEdit) drop(u *CodeView, st *EditorState) {
	e.code.closeDocument(u, st)
	u.EditorSrc().UnwatchFile(st.Wt, st.Path)
}

func (e *diffEdit) takeHeld(wt core.ID, p string) *EditorState {
	for _, list := range []*[]*EditorState{&e.held, &e.closing} {
		for i, st := range *list {
			if st.Wt == wt && st.Path == p {
				*list = slices.Delete(*list, i, i+1)
				return st
			}
		}
	}
	return nil
}

func (e *diffEdit) tickClosing(u *CodeView) {
	e.closing = slices.DeleteFunc(e.closing, func(st *EditorState) bool {
		failed := e.code.landSave(u, st)
		switch {
		case st.SavePending:
			return false
		case failed == "" && st.SaveErr == "" && st.Dirty():
			if e.code.save(u, st) {
				return false
			}
			e.held = append(e.held, st)
			u.editorKept("Your edits to "+path.Base(st.Path)+" are kept", "The file changed on disk while you had unsaved edits. Open it in the diff again to choose between the two.")
		case st.Dirty():
			e.held = append(e.held, st)
			if failed != "" {
				u.editorKept("Could not save "+path.Base(st.Path), failed+". Your edits are kept: open the file in the diff again to retry.")
			}
		default:
			e.drop(u, st)
		}
		return true
	})
}

func (u *CodeView) DiffEditUnsaved(wt core.ID) string {
	for _, st := range u.DiffRef().Edit.buffers() {
		if st.Wt == wt && (st.Dirty() || st.SavePending) {
			return st.Path
		}
	}
	return ""
}

func (u *CodeView) SaveDiffEdit() { u.saveDiffEdit() }

func (u *CodeView) saveDiffEdit() {
	if st := u.DiffRef().Edit.St; st != nil && st.Dirty() {
		u.DiffRef().Edit.code.save(u, st)
	}
}

func (e *diffEdit) ready() bool {
	return e.St != nil && e.St.Buf != nil && !e.St.missing && e.rowsOK && e.rowsVer == e.St.Buf.Version()
}

func (u *CodeView) DiffEditFocused() bool {
	st := u.DiffRef().Edit.St
	return st != nil && st.Focused && u.FocusArea() == uiview.AreaPane
}

func (e *diffEdit) current(u *CodeView, git gitdiff.FileDiff, gitLoaded bool) (gitdiff.FileDiff, bool) {
	st := e.St
	e.rowsOK = false
	if st == nil || st.Buf == nil || st.missing {
		return git, gitLoaded
	}
	head, ok := e.oldText(u)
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
	ver := st.Buf.Version()
	if e.linesVer != ver {
		e.lines, e.linesVer = gitdiff.SplitLines(st.Buf.Text()), ver
	}
	e.rowsOK, e.rowsVer = true, ver
	if gitLoaded {
		if key := hunkKey(git); e.gitVer != ver || e.gitKey != key {
			side, ok := gitdiff.NewSide(e.headLines, git)
			e.gitKey, e.gitVer, e.gitOK = key, ver, ok && slices.Equal(side, e.lines)
		}
		if e.gitOK {
			if v := e.owner; v == nil || !v.Branch || v.Listed != core.BranchAll {
				e.followTicks(u, git)
			}
			return git, true
		}
	}
	if e.diffVer != ver || e.diffHead != head {
		e.diff, e.diffOK = gitdiff.DiffTexts(st.Path, head, st.Buf.Text())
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

func (v *DiffPane) editPress(u *CodeView, gtx layout.Context, i int, l *gitdiff.Line, col int, mods key.Modifiers) {
	e := v.ed()
	st := e.St
	line := l.NewNo - 1
	pos := buffer.Pos{Line: line, Col: min(col, st.Buf.LineLen(line))}
	if gtx.Now.Sub(e.lastPress) < 400*time.Millisecond && e.lastLine == line {
		e.clicks++
	} else {
		e.clicks = 1
	}
	e.lastPress, e.lastLine, e.pressRow, e.dragging = gtx.Now, line, i, true
	v.TextSel = textSelection{}
	var s buffer.Selection
	switch {
	case e.clicks == 2:
		from, to := WordAround(l.Text, pos.Col)
		s = buffer.Selection{Anchor: buffer.Pos{Line: line, Col: from}, Head: buffer.Pos{Line: line, Col: to}, Goal: -1}
	case e.clicks >= 3:
		s = buffer.Selection{Anchor: buffer.Pos{Line: line}, Head: buffer.Pos{Line: line, Col: st.Buf.LineLen(line)}, Goal: -1}
	case mods.Contain(key.ModShift) && len(st.Sels) > 0:
		s = st.Sels[min(st.Primary, len(st.Sels)-1)]
		s.Head, s.Goal = pos, -1
	default:
		s = buffer.Caret(pos)
	}
	e.anchor = s
	if mods.Contain(key.ModAlt) && e.clicks == 1 && len(st.Sels) > 0 {
		st.setSelections(append(slices.Clone(st.Sels), s))
	} else {
		st.setSelections([]buffer.Selection{s})
	}
	st.lastInput = gtx.Now
	e.placed = true
	u.FocusPressed(gtx, &st.Tag)
	u.SetFocusArea(uiview.AreaPane)
}

func (v *DiffPane) editDrag(row int, x float32) {
	e := v.ed()
	if !e.dragging || !e.ready() {
		return
	}
	row = min(max(row, 0), len(v.Rows)-1)
	l, _ := v.Rows[row].LineOn(core.SideNew, v.Unified)
	if !e.takes(core.SideNew, l) {
		return
	}
	st := e.St
	line := l.NewNo - 1
	s := e.anchor
	s.Head = buffer.Pos{Line: line, Col: min(v.colAt(l.Text, x), st.Buf.LineLen(line))}
	if e.clicks >= 3 && line < e.anchor.Anchor.Line {
		s.Anchor = e.anchor.Head
		s.Head.Col = 0
	}
	st.setSelections([]buffer.Selection{s})
}

func (v *DiffPane) editInput(u *CodeView, gtx layout.Context, wt core.Worktree) {
	e := v.ed()
	st := e.St
	if st == nil {
		return
	}
	tag := &st.Tag
	u.TabTypes(tag)
	v.imeFrame(u, gtx)
	e.code.pageLines = max(v.readH/max(v.CellH, 1)-1, 1)
	if st.wantPaste {
		st.wantPaste = false
		gtx.Execute(clipboard.ReadCmd{Tag: tag})
	}
	before := uint64(0)
	if st.Buf != nil {
		before = st.Buf.Version()
	}
	sels := slices.Clone(st.Sels)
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
			st.Focused = ev.Focus
			if ev.Focus {
				u.SetFocusArea(uiview.AreaPane)
				st.lastInput = gtx.Now
			}
		case key.PreeditEvent:
			st.ime.Composed(ev)
			st.lastInput = gtx.Now
		case key.EditEvent:
			st.ime.Typed()
			if e.ready() {
				e.code.typeText(u, st, ev.Text, gtx.Now)
			}
		case key.Event:
			u.SeenKey(ev)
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
	if st.Buf != nil && st.Buf.Version() != before {
		e.edited, e.touched, e.reveal = true, true, true
	} else if !slices.Equal(sels, st.Sels) {
		e.reveal = true
	}
}

type EscStep int

const (
	EscLeave EscStep = iota
	EscCarets
	EscFind
	EscSelection
	EscComment
	EscPopover
	EscRevision
	EscVim
	EscStay
)

func (v *DiffPane) EscNext(u *CodeView) EscStep {
	e := v.ed()
	st := e.St
	if st == nil || st.Buf == nil {
		return EscLeave
	}
	c := &u.ReviewRef().Composer
	switch {
	case len(st.Sels) > 1:
		return EscCarets
	case v.Find.Bar.Open:
		return EscFind
	case e.code.anyRangeSelected(st):
		return EscSelection
	case c.Open && c.Path == v.Path && !c.run.Running():
		return EscComment
	}
	return EscLeave
}

func (v *DiffPane) EscapeCaret(u *CodeView, gtx layout.Context) {
	e := v.ed()
	st := e.St
	switch v.EscNext(u) {
	case EscCarets:
		st.setSelections([]buffer.Selection{st.Sels[min(st.Primary, len(st.Sels)-1)]})
	case EscFind:
		v.Find.Bar.Open = false
		if q := v.Find.Bar.Query.Text(); strings.TrimSpace(q) != "" {
			u.Sink().Push(core.RememberFind{Query: q})
		}
	case EscSelection:
		st.setSelections([]buffer.Selection{buffer.Caret(st.Caret())})
	case EscComment:
		wt, _ := u.State().ActiveWorktree()
		u.discardComposer(wt)
	default:
		u.LeaveDiffCaret(gtx)
	}
}

func (v *DiffPane) editKey(u *CodeView, gtx layout.Context, wt core.Worktree, ev key.Event) {
	e := v.ed()
	st := e.St
	if !e.ready() {
		return
	}
	st.lastInput = gtx.Now
	if e.code.docsKey(u, gtx, st, ev) {
		return
	}
	if ev.Name == key.NameEscape && ev.Modifiers == 0 {
		v.EscapeCaret(u, gtx)
		return
	}
	if e.code.altArmed && (ev.Name == key.NameUpArrow || ev.Name == key.NameDownArrow) && ev.Modifiers.Contain(key.ModAlt) {
		e.code.cloneCaret(st, ev.Name == key.NameDownArrow)
		return
	}
	if a, ok := u.MatchInText(ev, append(EditorScopes(st), keymap.Diff)...); ok {
		switch {
		case a == keymap.EditCopy && !e.code.anyRangeSelected(st):
			u.CopyDiffSelection()
		case DiffEditActions[a]:
			e.code.RunAction(u, gtx, st, wt, a)
			u.CountAction(a, analytics.Shortcut)
		case a == keymap.EditorDeclaration || a == keymap.EditorImplementation || a == keymap.EditorUsages || a == keymap.EditorUsagesInFile || a == keymap.EditorShowDocs:
			v.navKey(st, a)
			u.CountAction(a, analytics.Shortcut)
		default:
			if info, ok := keymap.Lookup(a); ok && info.Scope != keymap.Editor {
				u.RunAction(gtx, a, analytics.Shortcut)
			}
		}
		return
	}
	e.code.handleKey(u, gtx, st, wt, ev)
}

func (v *DiffPane) editReveal(d gitdiff.FileDiff, old []DiffRow) {
	e := v.ed()
	if !e.ready() {
		return
	}
	caret := e.St.Caret().Line + 1
	if !e.edited && v.rowOfNewLine(caret) >= 0 {
		return
	}
	seen := map[int]bool{}
	if e.edited {
		for _, r := range old {
			for _, l := range []*gitdiff.Line{r.Line, r.Left, r.Right} {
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

func (v *DiffPane) rowOfNewLine(n int) int {
	for i, r := range v.Rows {
		if l, no := r.LineOn(core.SideNew, v.Unified); l != nil && no == n && l.Kind != gitdiff.Removed {
			return i
		}
	}
	return -1
}

func (v *DiffPane) lastNewRowBefore(n int) int {
	for i := len(v.Rows) - 1; i >= 0; i-- {
		if l, no := v.Rows[i].LineOn(core.SideNew, v.Unified); l != nil && l.Kind != gitdiff.Removed {
			if no < n {
				return i
			}
			return -1
		}
	}
	return -1
}

func (v *DiffPane) followCaret() {
	e := v.ed()
	if !e.reveal || !e.ready() {
		return
	}
	e.reveal = false
	st := e.St
	i := v.rowOfNewLine(st.Caret().Line + 1)
	if i < 0 {
		i = v.lastNewRowBefore(st.Caret().Line + 1)
	}
	if i < 0 {
		return
	}
	pos := &v.List.List.Position
	count := max(pos.Count, 1)
	switch {
	case i < pos.First || i == pos.First && pos.Offset > 0:
		pos.First, pos.Offset = i, 0
	case i >= pos.First+count-1 && pos.Count > 0:
		pos.First, pos.Offset = max(i-count+2, 0), 0
	}
	if v.Wrap || v.textW == 0 {
		return
	}
	l, _ := v.Rows[i].LineOn(core.SideNew, v.Unified)
	x := v.ColX(cellsOfRunes(l.Text, st.Caret().Col))
	margin := v.ColX(4)
	switch {
	case x < v.ScrollX:
		v.ScrollX = max(0, x-margin)
	case x > v.ScrollX+v.textW-margin:
		v.ScrollX = x - v.textW + margin
	}
}

func (v *DiffPane) drawEdit(gtx layout.Context, side core.ThreadSide, l *gitdiff.Line, height int) {
	e := v.ed()
	if !e.takes(side, l) {
		return
	}
	st := e.St
	line := l.NewNo - 1
	n := len([]rune(l.Text))
	for _, s := range st.Sels {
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
			x0, x1 := v.ColX(cellsOfRunes(l.Text, from)), v.ColX(cellsOfRunes(l.Text, to))
			if line < r.End.Line {
				x1 = v.ColX(uiview.Cells(l.Text) + 1)
			}
			colour := theme.TextSelection
			if !st.Focused {
				colour = theme.Selected
			}
			kit.FillRectAt(gtx, image.Rect(x0, 0, x1, height), colour)
		}
	}
}

func (v *DiffPane) drawCarets(gtx layout.Context, side core.ThreadSide, l *gitdiff.Line, height, end int) {
	e := v.ed()
	if !e.takes(side, l) || !e.St.Focused {
		return
	}
	st := e.St
	line := l.NewNo - 1
	for _, s := range st.Sels {
		if s.Head.Line == line && uiview.Blink(gtx, st.lastInput) {
			w := max(gtx.Dp(unit.Dp(1.5)), 1)
			x := v.ColX(cellsOfRunes(l.Text, s.Head.Col))
			if end > 0 {
				x = min(x, end-w)
			}
			kit.FillRectAt(gtx, image.Rect(x, 1, x+w, height-1), theme.Accent)
		}
	}
}

func (v *DiffPane) editRevert(u *CodeView, bs []int) bool {
	e := v.ed()
	if !e.ready() || !e.St.Dirty() {
		return false
	}
	hunks := map[string]*gitdiff.Hunk{}
	for i := range v.Diff.Hunks {
		hunks[v.Diff.Hunks[i].ID] = &v.Diff.Hunks[i]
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
	edits := rollbackEdits(e.St.Buf, e.headLines, cs)
	if len(edits) == 0 {
		return true
	}
	now := time.Now()
	e.code.applyEdits(u, e.St, edits, buffer.KindOther, now)
	e.St.Buf.BreakUndo()
	e.St.SetCaret(buffer.Pos{Line: min(cs[0].New0, e.St.Buf.LineCount()-1)})
	e.edited, e.touched, e.reveal = true, true, true
	u.WakeAt(now)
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

func (v *DiffPane) editBlocks() []int {
	e := v.ed()
	if !e.ready() || !e.St.Focused {
		return nil
	}
	var out []int
	for _, s := range e.St.Sels {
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

func (v *DiffPane) layoutEditStrips(u *CodeView, gtx layout.Context) layout.Dimensions {
	st := v.ed().St
	if st == nil || st.Buf == nil || st.missing {
		return layout.Dimensions{}
	}
	conflict := st.Conflict
	dims := v.ed().code.layoutStrips(u, gtx, st)
	if conflict && !st.Conflict {
		v.ed().edited, v.ed().reveal = true, true
		u.WakeAt(gtx.Now)
	}
	return dims
}

func (v *DiffPane) ed() *diffEdit {
	if v.shared != nil {
		return v.shared
	}
	return &v.Edit
}

func (v *DiffPane) ShareEdit(e *diffEdit) { v.shared = e }

func (v *DiffPane) EditOf() *diffEdit { return &v.Edit }
