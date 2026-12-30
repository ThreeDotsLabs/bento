package codeview

import (
	"image"
	"io"
	"path"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode"

	"gioui.org/f32"
	"gioui.org/io/clipboard"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/io/transfer"
	"gioui.org/layout"
	"github.com/ThreeDotsLabs/bento/internal/analytics"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/editor/buffer"
	"github.com/ThreeDotsLabs/bento/internal/editor/highlight"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/lang"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

const doubleTap = 400 * time.Millisecond

func (v *EditorPane) handleInput(u *CodeView, gtx layout.Context, st *EditorState, wt core.Worktree) {
	tag := &st.Tag
	if st.wantPaste {
		st.wantPaste = false
		gtx.Execute(clipboard.ReadCmd{Tag: tag})
	}
	mods := key.ModCtrl | key.ModAlt | key.ModShift | key.ModSuper | key.ModCommand
	u.StartPointed(&st.hand)
	for {
		ev, ok := gtx.Event(
			key.FocusFilter{Target: tag},
			key.Filter{Focus: tag, Optional: mods},
			key.Filter{Focus: tag, Name: key.NameTab, Optional: mods},
			key.Filter{Focus: tag, Name: key.NameEscape, Optional: mods},
			pointer.Filter{Target: tag, Kinds: pointer.Press | pointer.Drag | pointer.Release | pointer.Cancel | pointer.Scroll | pointer.Move | pointer.Enter | pointer.Leave, ScrollY: pointer.ScrollRange{Min: -1 << 20, Max: 1 << 20}, ScrollX: pointer.ScrollRange{Min: -1 << 20, Max: 1 << 20}},
			transfer.TargetFilter{Target: tag, Type: "application/text"},
		)
		if !ok {
			break
		}
		if st.docs.holds(ev) {
			continue
		}
		if sendsHintAway(ev) {
			st.hint, st.probe.on = nil, false
			if _, isKey := ev.(key.Event); !isKey {
				st.closeDocs()
			}
		}
		switch e := ev.(type) {
		case key.FocusEvent:
			st.Focused = e.Focus
			if e.Focus {
				u.SetFocusArea(uiview.AreaPane)
			}
		case key.PreeditEvent:
			st.ime.Composed(e)
			st.lastInput = gtx.Now
		case key.EditEvent:
			st.ime.Typed()
			if st.locked() {
				continue
			}
			if st.liveOn() {
				v.liveType(u, st, e.Text, gtx.Now)
				continue
			}
			if st.Rendered {
				v.readOnlyNudge(u, st)
				continue
			}
			if v.vimOn(u) && st.Buf != nil && v.vimHandleText(u, gtx, st, e.Text) {
				continue
			}
			v.noteTypedLikeVim(u, gtx, st, e.Text, nil)
			v.typeText(u, st, e.Text, gtx.Now)
		case key.Event:
			u.SeenKey(e)
			if st.liveOn() {
				st.live.seenKey(gtx, e)
			}
			if e.State != key.Press {
				if e.Name == key.NameAlt {
					v.altArmed = false
				}
				continue
			}
			if e.Name == key.NameAlt {
				v.altArmed = gtx.Now.Sub(v.altTap) < doubleTap
				v.altTap = gtx.Now
				continue
			}
			st.plus.over = false
			v.handleKey(u, gtx, st, wt, e)
		case transfer.DataEvent:
			if st.Rendered && !st.liveOn() || st.locked() {
				continue
			}
			if b, err := io.ReadAll(e.Open()); err == nil {
				if st.liveOn() {
					v.livePaste(u, st, string(b), gtx.Now)
				} else if !v.vimPasted(u, gtx, st, string(b)) {
					v.paste(u, st, string(b), gtx.Now)
				}
			}
		case pointer.Event:
			if st.Rendered {
				continue
			}
			v.handlePointer(u, gtx, st, e)
		}
	}
	v.dragScroll(u, gtx, st)
	if st.wantPaste {
		st.wantPaste = false
		gtx.Execute(clipboard.ReadCmd{Tag: tag})
	}
}

func (v *EditorPane) handleKey(u *CodeView, gtx layout.Context, st *EditorState, wt core.Worktree, e key.Event) {
	st.lastInput = gtx.Now
	u.SetHandsAt(gtx.Now)
	if e.Name == key.NameEscape && e.Modifiers == 0 && v.waitKey(u, st) {
		return
	}
	if v.docsKey(u, gtx, st, e) {
		return
	}
	if st.docs != nil {
		if a, ok := u.MatchInText(e, EditorScopes(st)...); !ok || a != keymap.EditorShowDocs {
			st.closeDocs()
		}
	}
	if st.liveOn() {
		v.handleLiveKey(u, gtx, st, wt, e)
		return
	}
	if st.Rendered {
		v.handleRenderedKey(u, gtx, st, wt, e)
		return
	}
	if v.altArmed && (e.Name == key.NameUpArrow || e.Name == key.NameDownArrow) && e.Modifiers.Contain(key.ModAlt) && st.Buf != nil {
		v.cloneCaret(st, e.Name == key.NameDownArrow)
		st.revealCaret(v, gtx, false)
		return
	}
	a, ok := u.MatchInText(e, EditorScopes(st)...)
	if keymap.InsertEdit(e) == keymap.InsertCopy {
		a, ok = keymap.EditCopy, true
	}
	if ok && !(v.vimOn(u) && vimOwns(e)) {
		if v.vimOn(u) && st.Buf != nil && st.rev == "" {
			switch a {
			case keymap.EditCopy:
				v.vimCommandKey(u, st, keymapCopy)
			case keymap.EditSelectAll:
				defer v.vimCommandKey(u, st, keymapSelectAll)
			}
		}
		if v.RunAction(u, gtx, st, wt, a) {
			u.CountAction(a, analytics.Shortcut)
			return
		}
		u.RunAction(gtx, a, analytics.Shortcut)
		return
	}
	if st.locked() {
		switch e.Name {
		case key.NameDeleteBackward, key.NameDeleteForward, key.NameReturn, key.NameEnter, key.NameTab, "Z", "Y", "X", "V":
			return
		}
	} else if v.vimOn(u) && st.Buf != nil {
		if e.Name == "X" && e.Modifiers.Contain(key.ModCommand) {
			defer v.vimCommandKey(u, st, keymapCut)
		}
		if v.vimHandleKey(u, gtx, st, e) {
			return
		}
	} else {
		v.noteTypedLikeVim(u, gtx, st, "", &e)
	}
	e = keymap.AsMacEditing(e)
	shift := e.Modifiers.Contain(key.ModShift)
	alt := e.Modifiers.Contain(key.ModAlt)
	cmd := e.Modifiers.Contain(key.ModCommand)
	ctrl := e.Modifiers.Contain(key.ModCtrl)
	v.altArmed = false
	switch e.Name {
	case key.NameLeftArrow, key.NameRightArrow:
		dir := 1
		if e.Name == key.NameLeftArrow {
			dir = -1
		}
		switch {
		case cmd:
			v.moveLineEdge(st, dir, shift)
		case alt:
			v.moveWord(st, dir, shift)
		default:
			v.moveChar(st, dir, shift)
		}
	case key.NameUpArrow, key.NameDownArrow:
		dir := 1
		if e.Name == key.NameUpArrow {
			dir = -1
		}
		switch {
		case cmd:
			v.moveDoc(st, dir, shift)
		case alt:
			v.moveLine(st, dir, shift)
		default:
			v.moveLine(st, dir, shift)
		}
	case key.NameHome:
		v.moveLineEdge(st, -1, shift)
	case key.NameEnd:
		v.moveLineEdge(st, 1, shift)
	case key.NamePageUp, key.NamePageDown:
		dir := 1
		if e.Name == key.NamePageUp {
			dir = -1
		}
		v.movePage(st, dir, shift)
	case key.NameDeleteBackward:
		switch {
		case alt:
			v.deleteWord(u, st, -1, gtx.Now)
		default:
			v.deleteChar(u, st, -1, gtx.Now)
		}
	case key.NameDeleteForward:
		switch {
		case alt:
			v.deleteWord(u, st, 1, gtx.Now)
		case cmd:
			v.deleteToLineEdge(u, st, 1, gtx.Now)
		default:
			v.deleteChar(u, st, 1, gtx.Now)
		}
	case key.NameReturn, key.NameEnter:
		if shift {
			v.newLineBelow(u, st, gtx.Now)
		} else {
			v.newline(u, st, gtx.Now)
		}
	case key.NameTab:
		v.tab(u, st, shift, gtx.Now)
	case key.NameEscape:
		v.escape(u, gtx, st)
	case "Z":
		if cmd && shift {
			v.redo(st)
		} else if cmd {
			v.undo(st)
		}
	case "Y":
		if cmd {
			v.redo(st)
		}
	case "X":
		if cmd {
			v.cut(u, st, gtx.Now)
		}
	case "V":
		if cmd {
			st.wantPaste = true
		}
	case "A":
		if ctrl && !cmd {
			v.moveLineEdge(st, -1, shift)
		}
	case "E":
		if ctrl && !cmd {
			v.moveLineEdge(st, 1, shift)
		}
	default:
		return
	}
	st.revealCaret(v, gtx, false)
}

func (v *EditorPane) RunAction(u *CodeView, gtx layout.Context, st *EditorState, wt core.Worktree, a keymap.Action) bool {
	now := gtx.Now
	if st.locked() && pastBlocks(a) {
		v.sayBlocked(u, st, a)
		return true
	}
	if st.liveOn() && v.liveAction(u, gtx, st, a) {
		return true
	}
	if st.Rendered && !st.liveOn() && v.needsSource(st, a) {
		return true
	}
	docSide := u.zoomsReading(st)
	switch a {
	case keymap.EditCopy:
		if docSide {
			if text := st.Doc.MdSelectedText(); text != "" {
				u.SetPendingCopy(text)
			}
			return true
		}
		v.Copy(u, st)
	case keymap.EditSelectAll:
		if docSide {
			st.Doc.mdSelectAll()
			return true
		}
		st.SelectAll()
	case keymap.EditorSave:
		v.save(u, st)
	case keymap.EditorDuplicate:
		v.duplicate(u, st, now)
	case keymap.EditorDeleteLine:
		v.deleteLines(u, st, now)
	case keymap.EditorMoveLineUp, keymap.EditorMoveStmtUp:
		v.moveLines(u, st, -1, now)
	case keymap.EditorMoveLineDown, keymap.EditorMoveStmtDown:
		v.moveLines(u, st, 1, now)
	case keymap.EditorComment:
		v.toggleComment(u, st, now)
	case keymap.FindInPage:
		v.OpenFind(u, gtx, st, false)
	case keymap.EditorReplace:
		v.OpenFind(u, gtx, st, true)
	case keymap.EditorFindNext:
		v.stepFind(u, gtx, st, 1)
	case keymap.EditorFindPrev:
		v.stepFind(u, gtx, st, -1)
	case keymap.EditorGotoLine:
		if st.Rendered {
			u.setMDView(st, st.sourceLayout())
		}
		u.OpenGotoLine()
	case keymap.EditorZoomIn:
		u.zoom(docSide, 1)
	case keymap.EditorZoomOut:
		u.zoom(docSide, -1)
	case keymap.EditorZoomReset:
		u.zoom(docSide, 0)
	case keymap.EditorSoftWrap:
		u.toggleEditorWrap(st)
	case keymap.EditorToggleRendered:
		u.toggleRendered(st)
	case keymap.EditorPinTab:
		if tab, ok := u.State().ActiveTab(); ok {
			u.Sink().Push(core.PinEditorTab{TabID: tab.ID})
		}
	case keymap.EditorCloneCaretUp, keymap.EditorCloneCaretDown:
		v.cloneCaret(st, a == keymap.EditorCloneCaretDown)
		st.revealCaret(v, gtx, false)
	case keymap.EditorSelectNext:
		v.selectNextOccurrence(st)
	case keymap.EditorUnselectLast:
		v.unselectLast(st)
	case keymap.EditorSelectAllOcc:
		v.selectAllOccurrences(st)
	case keymap.EditorExtendSel:
		v.extendSelection(u, st)
	case keymap.EditorShrinkSel:
		v.shrinkSelection(st)
	case keymap.EditorCommentLines:
		if st.Rendered {
			st.Doc.commentOnMDHover(u, wt)
			return true
		}
		u.commentOnEditorLines(st, wt)
	case keymap.EditorShowDocs:
		v.showDocs(u, st)
	case keymap.EditorReformat:
		v.reformat(u, st, false)
	case keymap.EditorReformatFile:
		v.reformat(u, st, true)
	case keymap.EditorRollbackLines:
		v.rollbackHere(u, st, now)
	case keymap.EditorAnnotate:
		v.toggleBlame(u, st)
	case keymap.EditorNextChange, keymap.EditorPrevChange:
		dir := 1
		if a == keymap.EditorPrevChange {
			dir = -1
		}
		v.stepChange(gtx, st, dir)
	case keymap.EditorDeclaration:
		v.navigate(u, st, lang.Definition, st.Caret(), false)
	case keymap.EditorImplementation:
		v.navigate(u, st, lang.Implementation, st.Caret(), false)
	case keymap.EditorUsages:
		v.navigate(u, st, lang.References, st.Caret(), false)
	case keymap.EditorUsagesInFile:
		v.navigate(u, st, lang.References, st.Caret(), true)
	case keymap.EditorGotoSymbol:
		u.openSymbols()
	case keymap.ServerLog:
		u.ShowServerLog(st.Wt, u.LangStatus(st))
	case keymap.CodeProblems:
		u.ShowCodeProblems(st)
	case keymap.EditorToggleVim:
		u.vimToggle()
	case keymap.EditorVimKeys:
		u.openVimHelp(st)
	case keymap.MarkdownBold, keymap.MarkdownItalic, keymap.MarkdownStrike, keymap.MarkdownCode, keymap.MarkdownLink:
		if docSide || !IsMarkdownPath(st.Path) {
			return true
		}
		v.markdownStyle(u, st, a, now)
	case keymap.MarkdownCopyPlain:
		if !IsMarkdownPath(st.Path) {
			return true
		}
		if docSide || st.Rendered {
			if st.Doc != nil && st.Doc.MdSelectedText() != "" {
				u.SetPendingCopy(st.Doc.MdSelectedText())
			}
			return true
		}
		v.copyPlain(u, st)
	case keymap.MarkdownTask:
		if docSide || !IsMarkdownPath(st.Path) || st.Buf == nil {
			return true
		}
		v.markdownTask(u, st, now)
	default:
		return false
	}
	st.revealCaret(v, gtx, false)
	return true
}

func EditorScopes(st *EditorState) []keymap.Scope {
	if IsMarkdownPath(st.Path) {
		return []keymap.Scope{keymap.Markdown, keymap.Editor, keymap.Pane}
	}
	return []keymap.Scope{keymap.Editor, keymap.Pane}
}

func (v *EditorPane) escNext(u *CodeView, st *EditorState) EscStep {
	switch {
	case st.liveOn():
		switch {
		case st.Find.Open:
			return EscFind
		case st.LiveSelection() && v.anyRangeSelected(st):
			return EscSelection
		}
	case st.Rendered:
		if st.Doc != nil && st.Doc.Md.TextSel.On {
			return EscSelection
		}
	case v.vimTakesEsc(u, st):
		return EscVim
	case st.vcs.open:
		return EscPopover
	case len(st.Sels) > 1:
		return EscCarets
	case st.Find.Open:
		return EscFind
	case v.anyRangeSelected(st):
		return EscSelection
	case st.rev != "":
		return EscRevision
	case v.vimOn(u) && !st.Rendered && !st.locked():
		return EscStay
	}
	return EscLeave
}

func (v *EditorPane) escape(u *CodeView, gtx layout.Context, st *EditorState) {
	switch v.escNext(u, st) {
	case EscPopover:
		st.vcs.open = false
	case EscRevision:
		v.leavePast(u, st)
	case EscCarets:
		st.Sels = []buffer.Selection{st.Sels[min(st.Primary, len(st.Sels)-1)]}
		st.Primary = 0
	case EscFind:
		st.Find.Open = false
		st.Matches = nil
	case EscSelection:
		c := st.Caret()
		st.Sels = []buffer.Selection{buffer.Caret(c)}
		st.Primary = 0
	case EscStay:
	default:
		u.Escape()
	}
}

func (u *CodeView) EditorEscape(gtx layout.Context) {
	st, _, ok := u.ActiveEditor()
	if !ok {
		return
	}
	if u.Code.escNext(u, st) == EscVim {
		u.Code.vimHandleKey(u, gtx, st, key.Event{Name: key.NameEscape, State: key.Press})
		return
	}
	u.Code.escape(u, gtx, st)
}

func (u *CodeView) EditorEscNext() (EscStep, bool) {
	st, _, ok := u.ActiveEditor()
	if !ok {
		return EscLeave, false
	}
	return u.Code.escNext(u, st), true
}

func (u *CodeView) zoom(rendered bool, step int) {
	if rendered {
		u.zoomReading(step)
		return
	}
	u.zoomEditor(step)
}

func (u *CodeView) zoomEditor(step int) {
	s := u.State().Settings.Editor
	size := float64(u.EditorFontSize())
	switch step {
	case 0:
		size = 0
	default:
		size += float64(step)
	}
	s.FontSize = size
	u.Sink().Push(core.SetEditorSettings{Editor: s})
}

func normalizeSelections(sels []buffer.Selection) []buffer.Selection {
	if len(sels) <= 1 {
		return sels
	}
	sort.SliceStable(sels, func(i, j int) bool { return sels[i].Range().Start.Less(sels[j].Range().Start) })
	out := sels[:0]
	for _, s := range sels {
		if len(out) > 0 {
			last := &out[len(out)-1]
			lr, sr := last.Range(), s.Range()
			overlap := sr.Start.Less(lr.End) || sr.Start == lr.End && (lr.Empty() || sr.Empty())
			if overlap {
				end := lr.End
				if end.Less(sr.End) {
					end = sr.End
				}
				if last.Head.Less(last.Anchor) {
					last.Anchor, last.Head = end, lr.Start
				} else {
					last.Anchor, last.Head = lr.Start, end
				}
				continue
			}
		}
		out = append(out, s)
	}
	return out
}

func (st *EditorState) SetCaret(p buffer.Pos) {
	p = st.Buf.ClampPos(p)
	st.Sels = []buffer.Selection{buffer.Caret(p)}
	st.Primary = 0
}

func (st *EditorState) setSelections(sels []buffer.Selection) {
	st.Sels = normalizeSelections(sels)
	if st.Primary >= len(st.Sels) {
		st.Primary = len(st.Sels) - 1
	}
}

func (st *EditorState) SelectAll() {
	if st.liveOn() {
		st.live.placed = true
	}
	st.Sels = []buffer.Selection{{Anchor: buffer.Pos{}, Head: st.Buf.EndPos(), Goal: -1}}
	st.Primary = 0
}

func (v *EditorPane) anyRangeSelected(st *EditorState) bool {
	for _, s := range st.Sels {
		if !s.Range().Empty() {
			return true
		}
	}
	return false
}

func (v *EditorPane) moveEach(st *EditorState, extend bool, keepGoal bool, f func(s buffer.Selection) buffer.Pos) {
	for i := range st.Sels {
		s := &st.Sels[i]
		if !extend && !s.Range().Empty() && !keepGoal {
			s.Anchor = s.Head
		}
		head := st.Buf.ClampPos(f(*s))
		s.Head = head
		if !extend {
			s.Anchor = head
		}
		if !keepGoal {
			s.Goal = -1
		}
	}
	st.setSelections(st.Sels)
}

func (v *EditorPane) moveChar(st *EditorState, dir int, extend bool) {
	collapse := !extend && v.anyRangeSelected(st)
	for i := range st.Sels {
		s := &st.Sels[i]
		var head buffer.Pos
		switch {
		case collapse && !s.Range().Empty():
			r := s.Range()
			head = r.Start
			if dir > 0 {
				head = r.End
			}
		case dir < 0:
			head = s.Head
			if head.Col > 0 {
				head.Col--
			} else if head.Line > 0 {
				head.Line--
				head.Col = st.Buf.LineLen(head.Line)
			}
		default:
			head = s.Head
			if head.Col < st.Buf.LineLen(head.Line) {
				head.Col++
			} else if head.Line < st.Buf.LineCount()-1 {
				head.Line++
				head.Col = 0
			}
		}
		s.Head = head
		if !extend {
			s.Anchor = head
		}
		s.Goal = -1
	}
	st.setSelections(st.Sels)
}

func (v *EditorPane) moveWord(st *EditorState, dir int, extend bool) {
	v.moveEach(st, extend, false, func(s buffer.Selection) buffer.Pos {
		if dir < 0 {
			return st.Buf.PrevWordStart(s.Head)
		}
		return st.Buf.NextWordEnd(s.Head)
	})
}

func (v *EditorPane) moveLineEdge(st *EditorState, dir int, extend bool) {
	v.moveEach(st, extend, false, func(s buffer.Selection) buffer.Pos {
		line := st.Buf.Line(s.Head.Line)
		if row, rs := st.rowOf(s.Head.Line, s.Head.Col); st.wrap.width > 0 && st.lineRows(s.Head.Line) > 1 {
			if end := st.ColAtRowX(s.Head.Line, row, 1<<30); dir > 0 && s.Head.Col < end {
				return buffer.Pos{Line: s.Head.Line, Col: end}
			}
			if dir < 0 && row > 0 && s.Head.Col > rs {
				return buffer.Pos{Line: s.Head.Line, Col: rs}
			}
		}
		if dir > 0 {
			return buffer.Pos{Line: s.Head.Line, Col: st.Buf.LineLen(s.Head.Line)}
		}
		first := 0
		for _, r := range line {
			if r != ' ' && r != '\t' {
				break
			}
			first++
		}
		if s.Head.Col == first || first >= len([]rune(line)) {
			return buffer.Pos{Line: s.Head.Line}
		}
		return buffer.Pos{Line: s.Head.Line, Col: first}
	})
}

func (v *EditorPane) moveDoc(st *EditorState, dir int, extend bool) {
	v.moveEach(st, extend, false, func(s buffer.Selection) buffer.Pos {
		if dir < 0 {
			return buffer.Pos{}
		}
		return st.Buf.EndPos()
	})
}

func (v *EditorPane) moveLine(st *EditorState, dir int, extend bool) {
	if st.wrap.width > 0 {
		v.moveRow(st, dir, extend)
		return
	}
	for i := range st.Sels {
		s := &st.Sels[i]
		goal := s.Goal
		if goal < 0 {
			goal = s.Head.Col
		}
		line := s.Head.Line + dir
		var head buffer.Pos
		switch {
		case line < 0:
			head = buffer.Pos{}
			goal = 0
		case line >= st.Buf.LineCount():
			head = st.Buf.EndPos()
			goal = head.Col
		default:
			head = buffer.Pos{Line: line, Col: min(goal, st.Buf.LineLen(line))}
		}
		s.Head = head
		if !extend {
			s.Anchor = head
		}
		s.Goal = goal
	}
	st.setSelections(st.Sels)
}

func (v *EditorPane) moveRow(st *EditorState, dir int, extend bool) {
	for i := range st.Sels {
		s := &st.Sels[i]
		goal := s.Goal
		if goal < 0 {
			goal = st.RowX(s.Head)
		}
		head, ok := st.RowStep(s.Head, dir, goal)
		if !ok {
			head = buffer.Pos{}
			if dir > 0 {
				head = st.Buf.EndPos()
			}
			goal = st.RowX(head)
		}
		s.Head = head
		if !extend {
			s.Anchor = head
		}
		s.Goal = goal
	}
	st.setSelections(st.Sels)
}

func (v *EditorPane) movePage(st *EditorState, dir int, extend bool) {
	lines := v.pageLines
	if lines == 0 {
		if v.CellH == 0 {
			return
		}
		lines = max(st.viewH/v.CellH-1, 1)
	}
	for i := range st.Sels {
		s := &st.Sels[i]
		goal := s.Goal
		if goal < 0 {
			goal = s.Head.Col
		}
		line := min(max(s.Head.Line+dir*lines, 0), st.Buf.LineCount()-1)
		head := buffer.Pos{Line: line, Col: min(goal, st.Buf.LineLen(line))}
		s.Head = head
		if !extend {
			s.Anchor = head
		}
		s.Goal = goal
	}
	st.setSelections(st.Sels)
	st.ScrollY = max(0, st.ScrollY+dir*lines*v.CellH)
}

func (v *EditorPane) cloneCaret(st *EditorState, below bool) {
	if n := len(st.Sels); n > 1 && isCaretColumn(st.Sels) {
		leadsDown := st.Primary == n-1
		leadsUp := st.Primary == 0
		if (below && leadsUp) || (!below && leadsDown) {
			st.Sels = append(st.Sels[:st.Primary], st.Sels[st.Primary+1:]...)
			st.Primary = 0
			if leadsDown {
				st.Primary = len(st.Sels) - 1
			}
			return
		}
	}
	var added []buffer.Selection
	for _, s := range st.Sels {
		line := s.Head.Line - 1
		if below {
			line = s.Head.Line + 1
		}
		if line < 0 || line >= st.Buf.LineCount() {
			continue
		}
		goal := s.Goal
		if goal < 0 {
			goal = s.Head.Col
		}
		p := buffer.Pos{Line: line, Col: min(goal, st.Buf.LineLen(line))}
		added = append(added, buffer.Selection{Anchor: p, Head: p, Goal: goal})
	}
	if len(added) == 0 {
		return
	}
	st.Sels = normalizeSelections(append(st.Sels, added...))
	if below {
		st.Primary = len(st.Sels) - 1
	} else {
		st.Primary = 0
	}
}

func isCaretColumn(sels []buffer.Selection) bool {
	for i, s := range sels {
		if !s.Range().Empty() || (i > 0 && s.Head.Line != sels[i-1].Head.Line+1) {
			return false
		}
	}
	return true
}

func (v *EditorPane) applyEdits(u *CodeView, st *EditorState, edits []buffer.Edit, kind buffer.EditKind, now time.Time) []buffer.Pos {
	if len(edits) == 0 {
		return nil
	}
	if st.locked() {
		ends := make([]buffer.Pos, len(edits))
		for i := range edits {
			ends[i] = edits[i].Range.Start
		}
		return ends
	}
	ends := st.Buf.Edit(edits, st.Sels, kind, now)
	u.countEdited(v, st)
	st.shiftSpans(edits)
	st.shiftMarks(edits)
	st.lastEdit = now
	st.Matches = nil
	v.scheduleHighlightNow(u, st, now)
	if _, _, pane, ok := u.State().Pane(st.paneID); ok && !pane.Pinned {
		u.Sink().Push(core.PinEditorTab{TabID: u.tabOfPane(st.paneID)})
	}
	return ends
}

func (u *CodeView) countEdited(v *EditorPane, st *EditorState) {
	if st.editCounted {
		return
	}
	st.editCounted = true
	where := analytics.InEditor
	if v.hosted {
		where = v.typedIn
	}
	u.AnalyticsRecorder().Edited(path.Join(string(st.Wt), st.Path), where)
}

func (v *EditorPane) scheduleHighlightNow(u *CodeView, st *EditorState, now time.Time) {
	if st.hl == nil {
		return
	}
	if _, none := st.hl.(highlight.None); none {
		return
	}
	st.HlDue = now.Add(highlightDebounce)
	u.WakeAt(st.HlDue)
}

func (u *CodeView) tabOfPane(paneID core.ID) core.ID {
	t, _ := u.State().TabOfPane(paneID)
	return t.ID
}

func editKindOf(text string) buffer.EditKind {
	for _, r := range text {
		if unicode.IsSpace(r) {
			return buffer.KindTypeSpace
		}
	}
	return buffer.KindTypeWord
}

func (v *EditorPane) insert(u *CodeView, st *EditorState, text string, now time.Time) {
	if st.Buf == nil || text == "" {
		return
	}
	text = strings.ReplaceAll(text, "\r\n", "\n")
	edits := make([]buffer.Edit, len(st.Sels))
	for i, s := range st.Sels {
		edits[i] = buffer.Edit{Range: s.Range(), Text: text}
	}
	ends := v.applyEdits(u, st, edits, editKindOf(text), now)
	for i := range st.Sels {
		st.Sels[i] = buffer.Caret(ends[i])
	}
	st.setSelections(st.Sels)
	st.Buf.SetSelectionsAfter(st.Sels)
}

func (v *EditorPane) paste(u *CodeView, st *EditorState, text string, now time.Time) {
	if st.Buf == nil || text == "" {
		return
	}
	text = strings.ReplaceAll(text, "\r\n", "\n")
	if mdOn(st) && !u.State().Settings.Editor.MarkdownNoPasteLink {
		if edits, ok := MdPasteLinks(st.Buf, st.Sels, text); ok {
			u.mdSmartHint()
			ends := v.applyEdits(u, st, edits, buffer.KindOther, now)
			for i := range st.Sels {
				st.Sels[i] = buffer.Caret(ends[i])
			}
			st.setSelections(st.Sels)
			st.Buf.SetSelectionsAfter(st.Sels)
			return
		}
	}
	lines := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
	if len(st.Sels) > 1 && len(lines) == len(st.Sels) {
		edits := make([]buffer.Edit, len(st.Sels))
		for i, s := range st.Sels {
			edits[i] = buffer.Edit{Range: s.Range(), Text: lines[i]}
		}
		ends := v.applyEdits(u, st, edits, buffer.KindOther, now)
		for i := range st.Sels {
			st.Sels[i] = buffer.Caret(ends[i])
		}
		st.setSelections(st.Sels)
		st.Buf.SetSelectionsAfter(st.Sels)
		return
	}
	st.Buf.BreakUndo()
	v.insert(u, st, text, now)
	st.Buf.BreakUndo()
}

func (v *EditorPane) tab(u *CodeView, st *EditorState, back bool, now time.Time) {
	switch {
	case back:
		v.indent(u, st, -1, now)
	case v.anyRangeSelected(st), v.mdSmartLists(u, st) && mdAllInItems(st.Buf, st.Sels):
		v.indent(u, st, 1, now)
	default:
		v.insert(u, st, "\t", now)
	}
}

func (v *EditorPane) newline(u *CodeView, st *EditorState, now time.Time) {
	edits := make([]buffer.Edit, len(st.Sels))
	var inList []bool
	if v.mdSmartLists(u, st) {
		edits, inList = MdListEnters(st.Buf, st.Sels, !u.State().Settings.Editor.MarkdownNoRenumber)
	}
	if slices.Contains(inList, true) {
		u.mdSmartHint()
	}
	for i, s := range st.Sels {
		if inList != nil && inList[i] {
			continue
		}
		r := s.Range()
		line := st.Buf.Line(r.Start.Line)
		indent := leadingSpace(line)
		if len([]rune(indent)) > r.Start.Col {
			indent = string([]rune(indent)[:r.Start.Col])
		}
		edits[i] = buffer.Edit{Range: r, Text: "\n" + indent}
	}
	ends := v.applyEdits(u, st, edits, buffer.KindOther, now)
	for i := range st.Sels {
		st.Sels[i] = buffer.Caret(ends[i])
	}
	st.setSelections(st.Sels)
	st.Buf.SetSelectionsAfter(st.Sels)
}

func (v *EditorPane) newLineBelow(u *CodeView, st *EditorState, now time.Time) {
	for i := range st.Sels {
		p := buffer.Pos{Line: st.Sels[i].Head.Line, Col: st.Buf.LineLen(st.Sels[i].Head.Line)}
		st.Sels[i] = buffer.Caret(p)
	}
	st.setSelections(st.Sels)
	v.newline(u, st, now)
}

func leadingSpace(line string) string {
	i := 0
	for i < len(line) && (line[i] == ' ' || line[i] == '\t') {
		i++
	}
	return line[:i]
}

func (v *EditorPane) deleteChar(u *CodeView, st *EditorState, dir int, now time.Time) {
	edits := make([]buffer.Edit, 0, len(st.Sels))
	pairs, lists := v.mdSmartPairs(u, st), v.mdSmartLists(u, st)
	for _, s := range st.Sels {
		r := s.Range()
		if r.Empty() {
			p := s.Head
			back, marker := buffer.Range{}, false
			if dir < 0 && lists {
				if back, marker = MdMarkerBack(st.Buf, p); !marker {
					back, marker = MdBoxBack(st.Buf, p)
				}
			}
			switch {
			case marker:
				r = back
			case dir < 0 && pairs && mdPairAt(st.Buf, p):
				r = buffer.Range{Start: buffer.Pos{Line: p.Line, Col: p.Col - 1}, End: buffer.Pos{Line: p.Line, Col: p.Col + 1}}
			case dir < 0 && p.Col > 0:
				r = buffer.Range{Start: buffer.Pos{Line: p.Line, Col: p.Col - 1}, End: p}
			case dir < 0 && p.Line > 0:
				r = buffer.Range{Start: buffer.Pos{Line: p.Line - 1, Col: st.Buf.LineLen(p.Line - 1)}, End: p}
			case dir > 0 && p.Col < st.Buf.LineLen(p.Line):
				r = buffer.Range{Start: p, End: buffer.Pos{Line: p.Line, Col: p.Col + 1}}
			case dir > 0 && p.Line < st.Buf.LineCount()-1:
				r = buffer.Range{Start: p, End: buffer.Pos{Line: p.Line + 1}}
			default:
				continue
			}
		}
		edits = append(edits, buffer.Edit{Range: r})
	}
	kind := buffer.KindDeleteBack
	if dir > 0 {
		kind = buffer.KindDeleteForward
	}
	v.applyDeletes(u, st, edits, kind, now)
}

func (v *EditorPane) applyDeletes(u *CodeView, st *EditorState, edits []buffer.Edit, kind buffer.EditKind, now time.Time) {
	if len(edits) == 0 {
		return
	}
	edits = mergeEdits(edits)
	ends := v.applyEdits(u, st, edits, kind, now)
	sels := make([]buffer.Selection, len(ends))
	for i, p := range ends {
		sels[i] = buffer.Caret(p)
	}
	st.setSelections(sels)
	st.Buf.SetSelectionsAfter(st.Sels)
}

func mergeEdits(edits []buffer.Edit) []buffer.Edit {
	sort.SliceStable(edits, func(i, j int) bool { return edits[i].Range.Start.Less(edits[j].Range.Start) })
	out := edits[:0]
	for _, e := range edits {
		if len(out) > 0 {
			last := &out[len(out)-1]
			if e.Range.Start.Less(last.Range.End) || e.Range.Start == last.Range.End && e.Text == "" && last.Text == "" {
				if last.Range.End.Less(e.Range.End) {
					last.Range.End = e.Range.End
				}
				continue
			}
		}
		out = append(out, e)
	}
	return out
}

func (v *EditorPane) deleteWord(u *CodeView, st *EditorState, dir int, now time.Time) {
	edits := make([]buffer.Edit, 0, len(st.Sels))
	for _, s := range st.Sels {
		r := s.Range()
		if r.Empty() {
			if dir < 0 {
				r = buffer.Range{Start: st.Buf.PrevWordStart(s.Head), End: s.Head}
			} else {
				r = buffer.Range{Start: s.Head, End: st.Buf.NextWordEnd(s.Head)}
			}
		}
		if !r.Empty() {
			edits = append(edits, buffer.Edit{Range: r})
		}
	}
	v.applyDeletes(u, st, edits, buffer.KindOther, now)
}

func (v *EditorPane) deleteToLineEdge(u *CodeView, st *EditorState, dir int, now time.Time) {
	edits := make([]buffer.Edit, 0, len(st.Sels))
	for _, s := range st.Sels {
		r := s.Range()
		if r.Empty() {
			if dir < 0 {
				r = buffer.Range{Start: buffer.Pos{Line: s.Head.Line}, End: s.Head}
			} else {
				r = buffer.Range{Start: s.Head, End: buffer.Pos{Line: s.Head.Line, Col: st.Buf.LineLen(s.Head.Line)}}
			}
		}
		if !r.Empty() {
			edits = append(edits, buffer.Edit{Range: r})
		}
	}
	v.applyDeletes(u, st, edits, buffer.KindOther, now)
}

func (st *EditorState) lineSpan(s buffer.Selection) (first, last int) {
	r := s.Range()
	first, last = r.Start.Line, r.End.Line
	if !r.Empty() && r.End.Col == 0 && last > first {
		last--
	}
	return first, last
}

func (v *EditorPane) deleteLines(u *CodeView, st *EditorState, now time.Time) {
	edits := make([]buffer.Edit, 0, len(st.Sels))
	for _, s := range st.Sels {
		first, last := st.lineSpan(s)
		var r buffer.Range
		if last < st.Buf.LineCount()-1 {
			r = buffer.Range{Start: buffer.Pos{Line: first}, End: buffer.Pos{Line: last + 1}}
		} else if first > 0 {
			r = buffer.Range{Start: buffer.Pos{Line: first - 1, Col: st.Buf.LineLen(first - 1)}, End: buffer.Pos{Line: last, Col: st.Buf.LineLen(last)}}
		} else {
			r = buffer.Range{Start: buffer.Pos{}, End: st.Buf.EndPos()}
		}
		edits = append(edits, buffer.Edit{Range: r})
	}
	cells := make([]int, len(st.Sels))
	for i, s := range st.Sels {
		cells[i] = st.RowX(s.Head)
	}
	edits = mergeEdits(edits)
	ends := v.applyEdits(u, st, edits, buffer.KindOther, now)
	sels := make([]buffer.Selection, len(ends))
	for i, p := range ends {
		line := min(p.Line, st.Buf.LineCount()-1)
		switch {
		case i >= len(cells):
		case p.Col > 0:
			p = buffer.Pos{Line: line, Col: st.ColAtRowX(line, st.lineRows(line)-1, cells[i])}
		default:
			p = buffer.Pos{Line: line, Col: RuneAtCells(st.Buf.Line(line), cells[i])}
		}
		sels[i] = buffer.Caret(p)
	}
	st.setSelections(sels)
	st.Buf.SetSelectionsAfter(st.Sels)
}

func (v *EditorPane) duplicate(u *CodeView, st *EditorState, now time.Time) {
	edits := make([]buffer.Edit, len(st.Sels))
	after := make([]buffer.Selection, len(st.Sels))
	for i, s := range st.Sels {
		r := s.Range()
		if r.Empty() {
			line := s.Head.Line
			text := st.Buf.Line(line)
			edits[i] = buffer.Edit{Range: buffer.Range{Start: buffer.Pos{Line: line, Col: st.Buf.LineLen(line)}, End: buffer.Pos{Line: line, Col: st.Buf.LineLen(line)}}, Text: "\n" + text}
			after[i] = buffer.Selection{Anchor: buffer.Pos{Line: line + 1, Col: s.Head.Col}, Head: buffer.Pos{Line: line + 1, Col: s.Head.Col}, Goal: -1}
			continue
		}
		text := st.Buf.Slice(r)
		edits[i] = buffer.Edit{Range: buffer.Range{Start: r.End, End: r.End}, Text: text}
		after[i] = buffer.Selection{Anchor: r.End, Head: buffer.Pos{}, Goal: -1}
	}
	ends := v.applyEdits(u, st, edits, buffer.KindOther, now)
	for i := range after {
		if after[i].Head == (buffer.Pos{}) && !st.Sels[i].Range().Empty() {
			after[i].Head = ends[i]
		}
	}
	for i := range after {
		after[i].Anchor = buffer.MapPos(after[i].Anchor, edits[:i], buffer.Right)
		after[i].Head = buffer.MapPos(after[i].Head, edits[:i], buffer.Right)
	}
	st.setSelections(after)
	st.Buf.SetSelectionsAfter(st.Sels)
}

func (v *EditorPane) moveLines(u *CodeView, st *EditorState, dir int, now time.Time) {
	if len(st.Sels) != 1 {
		return
	}
	s := st.Sels[0]
	first, last := st.lineSpan(s)
	if dir < 0 && first == 0 || dir > 0 && last >= st.Buf.LineCount()-1 {
		return
	}
	var block []string
	for l := first; l <= last; l++ {
		block = append(block, st.Buf.Line(l))
	}
	var edit buffer.Edit
	if dir < 0 {
		above := st.Buf.Line(first - 1)
		edit = buffer.Edit{
			Range: buffer.Range{Start: buffer.Pos{Line: first - 1}, End: buffer.Pos{Line: last, Col: st.Buf.LineLen(last)}},
			Text:  strings.Join(block, "\n") + "\n" + above,
		}
	} else {
		below := st.Buf.Line(last + 1)
		edit = buffer.Edit{
			Range: buffer.Range{Start: buffer.Pos{Line: first}, End: buffer.Pos{Line: last + 1, Col: st.Buf.LineLen(last + 1)}},
			Text:  below + "\n" + strings.Join(block, "\n"),
		}
	}
	v.applyEdits(u, st, []buffer.Edit{edit}, buffer.KindOther, now)
	s.Anchor.Line += dir
	s.Head.Line += dir
	end := st.Buf.EndPos()
	if end.Less(s.Anchor) {
		s.Anchor = end
	}
	if end.Less(s.Head) {
		s.Head = end
	}
	st.setSelections([]buffer.Selection{s})
	st.Buf.SetSelectionsAfter(st.Sels)
}

func (v *EditorPane) indent(u *CodeView, st *EditorState, dir int, now time.Time) {
	var edits []buffer.Edit
	done := map[int]bool{}
	lists := v.mdSmartLists(u, st)
	for _, s := range st.Sels {
		first, last := st.lineSpan(s)
		for l := first; l <= last; l++ {
			if done[l] {
				continue
			}
			done[l] = true
			line := st.Buf.Line(l)
			if add, cut, ok := MdItemShift(line, dir); ok && lists && !mdInFence(st.Buf, l) {
				if add != "" || cut > 0 {
					edits = append(edits, buffer.Edit{Range: buffer.Range{Start: buffer.Pos{Line: l}, End: buffer.Pos{Line: l, Col: cut}}, Text: add})
				}
				continue
			}
			if dir > 0 {
				if line == "" && !s.Range().Empty() {
					continue
				}
				edits = append(edits, buffer.Edit{Range: buffer.Range{Start: buffer.Pos{Line: l}, End: buffer.Pos{Line: l}}, Text: "\t"})
				continue
			}
			n := 0
			switch {
			case strings.HasPrefix(line, "\t"):
				n = 1
			case strings.HasPrefix(line, "    "):
				n = 4
			default:
				for n < len(line) && n < 4 && line[n] == ' ' {
					n++
				}
			}
			if n > 0 {
				edits = append(edits, buffer.Edit{Range: buffer.Range{Start: buffer.Pos{Line: l}, End: buffer.Pos{Line: l, Col: n}}})
			}
		}
	}
	if len(edits) == 0 {
		return
	}
	before := append([]buffer.Selection(nil), st.Sels...)
	v.applyEdits(u, st, edits, buffer.KindOther, now)
	for i := range before {
		before[i].Anchor = st.Buf.ClampPos(buffer.MapPos(before[i].Anchor, edits, buffer.Right))
		before[i].Head = st.Buf.ClampPos(buffer.MapPos(before[i].Head, edits, buffer.Right))
	}
	st.setSelections(before)
	st.Buf.SetSelectionsAfter(st.Sels)
}

func (v *EditorPane) toggleComment(u *CodeView, st *EditorState, now time.Time) {
	l := lang.ForPath(st.Path)
	prefix := l.LineComment
	if prefix == "" {
		return
	}
	var lines []int
	done := map[int]bool{}
	for _, s := range st.Sels {
		first, last := st.lineSpan(s)
		for i := first; i <= last; i++ {
			if !done[i] {
				done[i] = true
				lines = append(lines, i)
			}
		}
	}
	sort.Ints(lines)
	all := true
	minIndent := -1
	for _, i := range lines {
		text := st.Buf.Line(i)
		trimmed := strings.TrimLeft(text, " \t")
		if trimmed == "" {
			continue
		}
		if !strings.HasPrefix(trimmed, prefix) {
			all = false
		}
		indent := len(text) - len(trimmed)
		if minIndent < 0 || indent < minIndent {
			minIndent = indent
		}
	}
	if minIndent < 0 {
		return
	}
	var edits []buffer.Edit
	for _, i := range lines {
		text := st.Buf.Line(i)
		trimmed := strings.TrimLeft(text, " \t")
		if trimmed == "" {
			continue
		}
		indent := len(text) - len(trimmed)
		col := len([]rune(text[:indent]))
		if all {
			n := len(prefix)
			if strings.HasPrefix(trimmed[n:], " ") {
				n++
			}
			edits = append(edits, buffer.Edit{Range: buffer.Range{Start: buffer.Pos{Line: i, Col: col}, End: buffer.Pos{Line: i, Col: col + n}}})
			continue
		}
		col = len([]rune(text[:minIndent]))
		edits = append(edits, buffer.Edit{Range: buffer.Range{Start: buffer.Pos{Line: i, Col: col}, End: buffer.Pos{Line: i, Col: col}}, Text: prefix + " "})
	}
	if len(edits) == 0 {
		return
	}
	before := append([]buffer.Selection(nil), st.Sels...)
	v.applyEdits(u, st, edits, buffer.KindOther, now)
	for i := range before {
		before[i].Anchor = st.Buf.ClampPos(buffer.MapPos(before[i].Anchor, edits, buffer.Right))
		before[i].Head = st.Buf.ClampPos(buffer.MapPos(before[i].Head, edits, buffer.Right))
	}
	st.setSelections(before)
	st.Buf.SetSelectionsAfter(st.Sels)
}

func (v *EditorPane) undo(st *EditorState) {
	if sels, ok := st.Buf.Undo(); ok {
		st.Spans, st.spansVer = nil, 0
		st.spansGen++
		st.HlAgain = true
		if len(sels) > 0 {
			st.setSelections(clampSelections(sels, st.Buf))
		}
	}
}

func (v *EditorPane) redo(st *EditorState) {
	if sels, ok := st.Buf.Redo(); ok {
		st.Spans, st.spansVer = nil, 0
		st.spansGen++
		st.HlAgain = true
		if len(sels) > 0 {
			st.setSelections(clampSelections(sels, st.Buf))
		}
	}
}

func clampSelections(sels []buffer.Selection, buf *buffer.Buffer) []buffer.Selection {
	out := make([]buffer.Selection, len(sels))
	for i, s := range sels {
		s.Anchor, s.Head = buf.ClampPos(s.Anchor), buf.ClampPos(s.Head)
		out[i] = s
	}
	return out
}

func (v *EditorPane) selectedText(st *EditorState) string {
	var parts []string
	for _, s := range st.Sels {
		r := s.Range()
		if r.Empty() {
			parts = append(parts, st.Buf.Line(s.Head.Line)+"\n")
			continue
		}
		parts = append(parts, st.Buf.Slice(r))
	}
	return strings.Join(parts, "\n")
}

func (v *EditorPane) Copy(u *CodeView, st *EditorState) {
	if st.Buf == nil {
		return
	}
	if st.LiveSelection() {
		st.live.ready()
	}
	if t := v.selectedText(st); t != "" {
		u.SetPendingCopy(t)
	}
}

func (v *EditorPane) cut(u *CodeView, st *EditorState, now time.Time) {
	if st.Buf == nil {
		return
	}
	v.Copy(u, st)
	if v.anyRangeSelected(st) {
		var edits []buffer.Edit
		for _, s := range st.Sels {
			edits = append(edits, buffer.Edit{Range: s.Range()})
		}
		v.applyDeletes(u, st, edits, buffer.KindOther, now)
		return
	}
	v.deleteLines(u, st, now)
}

func (v *EditorPane) selectNextOccurrence(st *EditorState) {
	s := st.Sels[min(st.Primary, len(st.Sels)-1)]
	if s.Range().Empty() {
		r := st.Buf.WordAt(s.Head)
		if r.Empty() {
			return
		}
		st.Sels[st.Primary] = buffer.Selection{Anchor: r.Start, Head: r.End, Goal: -1}
		return
	}
	needle := st.Buf.Slice(s.Range())
	last := st.Sels[len(st.Sels)-1].Range()
	if r, ok := findText(st.Buf, needle, last.End, true); ok {
		st.Sels = normalizeSelections(append(st.Sels, buffer.Selection{Anchor: r.Start, Head: r.End, Goal: -1}))
		for i := range st.Sels {
			if st.Sels[i].Range() == r {
				st.Primary = i
			}
		}
	}
}

func (v *EditorPane) unselectLast(st *EditorState) {
	if len(st.Sels) <= 1 {
		return
	}
	st.Sels = append(st.Sels[:st.Primary], st.Sels[st.Primary+1:]...)
	st.Primary = min(st.Primary, len(st.Sels)-1)
}

func (v *EditorPane) selectAllOccurrences(st *EditorState) {
	s := st.Sels[min(st.Primary, len(st.Sels)-1)]
	if s.Range().Empty() {
		v.selectNextOccurrence(st)
		s = st.Sels[st.Primary]
	}
	needle := st.Buf.Slice(s.Range())
	if needle == "" {
		return
	}
	var sels []buffer.Selection
	from := buffer.Pos{}
	for {
		r, ok := findText(st.Buf, needle, from, false)
		if !ok {
			break
		}
		sels = append(sels, buffer.Selection{Anchor: r.Start, Head: r.End, Goal: -1})
		from = r.End
	}
	if len(sels) > 0 {
		st.setSelections(sels)
	}
}

func findText(buf *buffer.Buffer, needle string, from buffer.Pos, wrap bool) (buffer.Range, bool) {
	if needle == "" || strings.Contains(needle, "\n") {
		return buffer.Range{}, false
	}
	n := buf.LineCount()
	nr := len([]rune(needle))
	search := func(line int, col int) (buffer.Range, bool) {
		runes := []rune(buf.Line(line))
		if col > len(runes) {
			return buffer.Range{}, false
		}
		idx := strings.Index(string(runes[col:]), needle)
		if idx < 0 {
			return buffer.Range{}, false
		}
		start := col + len([]rune(string(runes[col:])[:idx]))
		return buffer.Range{Start: buffer.Pos{Line: line, Col: start}, End: buffer.Pos{Line: line, Col: start + nr}}, true
	}
	if r, ok := search(from.Line, from.Col); ok {
		return r, true
	}
	for l := from.Line + 1; l < n; l++ {
		if r, ok := search(l, 0); ok {
			return r, true
		}
	}
	if !wrap {
		return buffer.Range{}, false
	}
	for l := 0; l <= from.Line && l < n; l++ {
		if r, ok := search(l, 0); ok {
			if l == from.Line && !r.Start.Less(from) {
				break
			}
			return r, true
		}
	}
	return buffer.Range{}, false
}

func (v *EditorPane) extendSelection(u *CodeView, st *EditorState) {
	if !st.extendLive() {
		st.extendStack = nil
		st.extendFrom = st.Caret()
	}
	before := append([]buffer.Selection(nil), st.Sels...)
	if !u.extendWithServer(st) {
		l := &Ladder{Buf: st.Buf, Prose: IsMarkdownPath(st.Path), Keywords: BlockKeywords(st.Path)}
		if !l.Prose && st.spansVer == st.Buf.Version() {
			l.Spans = st.Spans
		}
		for i := range st.Sels {
			st.Sels[i] = l.Step(st.Sels[i])
		}
		st.setSelections(st.Sels)
	}
	if slices.Equal(before, st.Sels) {
		return
	}
	st.extendStack = append(st.extendStack, before)
	st.extendKeep()
}

func (v *EditorPane) shrinkSelection(st *EditorState) {
	if !st.extendLive() {
		st.extendStack = nil
		return
	}
	prev := st.extendStack[len(st.extendStack)-1]
	st.extendStack = st.extendStack[:len(st.extendStack)-1]
	st.setSelections(prev)
	st.extendKeep()
}

func (st *EditorState) extendLive() bool {
	return len(st.extendStack) > 0 && st.extendVer == st.Buf.Version() && slices.Equal(st.Sels, st.extendLast)
}

func (st *EditorState) extendKeep() {
	st.extendLast = append(st.extendLast[:0], st.Sels...)
	st.extendVer = st.Buf.Version()
}

func (st *EditorState) ladderPos() buffer.Pos {
	if st.extendLive() {
		return st.extendFrom
	}
	return st.Caret()
}

func (v *EditorPane) handlePointer(u *CodeView, gtx layout.Context, st *EditorState, e pointer.Event) {
	if u.PointedBy(gtx, &st.Tag, &st.hand, e) {
		st.pointerMoved(e.Position.Round(), gtx.Now)
	}
	switch e.Kind {
	case pointer.Move, pointer.Enter:
		st.plusMoved(e.Position.Round())
	case pointer.Leave:
		st.probe.on = false
		st.plus.over = false
	case pointer.Scroll:
		st.ScrollY = max(0, st.ScrollY+int(e.Scroll.Y))
		st.ScrollX = max(0, st.ScrollX+int(e.Scroll.X))
		v.clampScroll(st)
	case pointer.Press:
		if e.Buttons != pointer.ButtonPrimary {
			st.menuLine, st.menuOnWord = -1, false
			if pt := e.Position.Round(); st.Buf != nil {
				st.menuLine = v.lineAt(st, pt.Y+st.ScrollY)
				st.menuWord, st.menuOnWord = v.wordStartAt(st, pt)
			}
			return
		}
		gtx.Execute(key.FocusCmd{Tag: &st.Tag})
		u.SetFocusArea(uiview.AreaPane)
		st.docFocused = false
		pt := e.Position.Round()
		if st.inStrip(pt) {
			return
		}
		if vt, ht, _, _, _, _ := v.editorBars(gtx, st, image.Pt(st.viewW, st.viewH)); pt.In(vt) || pt.In(ht) {
			return
		}
		if pt.X < st.GutterW {
			if v.plusPress(u, gtx, st, pt) {
				return
			}
			line := v.lineAt(st, pt.Y+st.ScrollY)
			if v.vcsPress(gtx, st, pt, line) {
				return
			}
			st.vcs.open = false
			if a, ok := v.arrows(u, st)[line]; ok && pt.X >= v.gutterEdge(gtx, st)-gtx.Dp(gutterIcon)-gtx.Dp(gutterPad) {
				st.SetCaret(buffer.Pos{Line: line, Col: a.Col})
				v.navigate(u, st, lang.Implementation, buffer.Pos{Line: line, Col: a.Col}, false)
				return
			}
			end := buffer.Pos{Line: line + 1}
			if line+1 >= st.Buf.LineCount() {
				end = buffer.Pos{Line: line, Col: st.Buf.LineLen(line)}
			}
			st.Sels = []buffer.Selection{{Anchor: buffer.Pos{Line: line}, Head: end, Goal: -1}}
			st.Primary = 0
			return
		}
		st.vcs.open = false
		p := v.posAt(st, pt)
		if e.Modifiers.Contain(keymap.Shortcut()) {
			st.SetCaret(p)
			v.navigate(u, st, lang.Definition, p, false)
			return
		}
		if gtx.Now.Sub(st.lastClick) < 400*time.Millisecond && st.clickPos == p {
			st.clicks++
		} else {
			st.clicks = 1
		}
		st.lastClick, st.clickPos = gtx.Now, p
		shift := e.Modifiers.Contain(key.ModShift)
		alt := e.Modifiers.Contain(key.ModAlt)
		switch {
		case shift && alt:
			v.toggleCaret(st, p)
		case alt:
			if v.toggleCaret(st, p) {
				st.dragging, st.dragSel = true, st.Primary
				st.colDrag, st.colAnchor, st.colMoved = true, p, false
			}
		case st.clicks == 2:
			r := st.Buf.WordAt(p)
			st.Sels[st.Primary] = buffer.Selection{Anchor: r.Start, Head: r.End, Goal: -1}
			st.setSelections(st.Sels)
		case st.clicks >= 3:
			end := buffer.Pos{Line: p.Line + 1}
			if p.Line >= st.Buf.LineCount()-1 {
				end = st.Buf.EndPos()
			}
			st.Sels[st.Primary] = buffer.Selection{Anchor: buffer.Pos{Line: p.Line}, Head: end, Goal: -1}
			st.setSelections(st.Sels)
		case shift:
			s := &st.Sels[st.Primary]
			s.Head = p
			s.Goal = -1
			st.dragging, st.dragSel = true, st.Primary
		default:
			st.SetCaret(p)
			st.dragging, st.dragSel = true, 0
			st.colDrag = false
		}
	case pointer.Drag:
		if st.plus.dragging {
			v.plusDrag(st, e.Position.Round())
			return
		}
		st.plus.pos = e.Position.Round()
		st.dragPt = e.Position.Round()
		v.dragTo(st, st.dragPt)
	case pointer.Release, pointer.Cancel:
		if st.plus.dragging {
			if e.Kind == pointer.Release {
				v.plusRelease(u, st)
			}
			st.plus.dragging = false
			return
		}
		st.dragging, st.colDrag = false, false
		st.setSelections(st.Sels)
	}
}

func (v *EditorPane) toggleCaret(st *EditorState, p buffer.Pos) bool {
	for i, s := range st.Sels {
		if s.Range().Empty() && s.Head == p && len(st.Sels) > 1 {
			st.Sels = append(st.Sels[:i], st.Sels[i+1:]...)
			st.Primary = min(st.Primary, len(st.Sels)-1)
			return false
		}
	}
	st.Sels = normalizeSelections(append(st.Sels, buffer.Caret(p)))
	for i, s := range st.Sels {
		if s.Head == p {
			st.Primary = i
		}
	}
	return true
}

func (v *EditorPane) autoScrollTo(st *EditorState, pt imagePoint) {
	if v.CellH == 0 {
		return
	}
	if pt.Y < 0 {
		st.ScrollY = max(0, st.ScrollY-v.CellH)
	} else if pt.Y > st.viewH {
		st.ScrollY += v.CellH
	}
	v.clampScroll(st)
}

func (v *EditorPane) dragTo(st *EditorState, pt imagePoint) {
	if !st.dragging || st.dragSel >= len(st.Sels) {
		return
	}
	p := v.posAt(st, pt)
	if st.colDrag {
		if p == st.colAnchor && !st.colMoved {
			return
		}
		st.colMoved = true
		v.columnSelect(st, st.colAnchor, p)
		return
	}
	s := &st.Sels[st.dragSel]
	if st.clicks >= 2 {
		if st.clicks == 2 {
			w := st.Buf.WordAt(p)
			if p.Less(s.Anchor) {
				s.Head = w.Start
			} else {
				s.Head = w.End
			}
		} else {
			if p.Less(s.Anchor) {
				s.Head = buffer.Pos{Line: p.Line}
			} else {
				s.Head = buffer.Pos{Line: min(p.Line+1, st.Buf.LineCount()-1)}
			}
		}
	} else {
		s.Head = p
	}
	s.Goal = -1
}

const dragScrollFrame = 16 * time.Millisecond

const dragScrollMax = 50 * time.Millisecond

func (v *EditorPane) dragScroll(u *CodeView, gtx layout.Context, st *EditorState) {
	if !st.dragging || st.plus.dragging || v.CellH == 0 || st.Buf == nil {
		st.dragStep = time.Time{}
		return
	}
	var out imagePoint
	switch {
	case st.dragPt.Y < 0:
		out.Y = st.dragPt.Y
	case st.dragPt.Y > st.viewH:
		out.Y = st.dragPt.Y - st.viewH
	}
	switch {
	case st.dragPt.X < st.GutterW:
		out.X = st.dragPt.X - st.GutterW
	case st.dragPt.X > st.viewW:
		out.X = st.dragPt.X - st.viewW
	}
	if out == (imagePoint{}) {
		st.dragStep, st.dragRest = time.Time{}, f32.Point{}
		return
	}
	dt := dragScrollFrame
	if !st.dragStep.IsZero() {
		dt = min(gtx.Now.Sub(st.dragStep), dragScrollMax)
	}
	st.dragStep = gtx.Now
	st.dragRest.X += dragSpeed(out.X, v.CellW) * float32(dt.Seconds())
	st.dragRest.Y += dragSpeed(out.Y, v.CellH) * float32(dt.Seconds())
	dx, dy := int(st.dragRest.X), int(st.dragRest.Y)
	st.dragRest.X -= float32(dx)
	st.dragRest.Y -= float32(dy)
	x0, y0 := st.ScrollX, st.ScrollY
	st.ScrollX += dx
	st.ScrollY += dy
	v.clampScroll(st)
	moved := st.ScrollX != x0 || st.ScrollY != y0
	if moved {
		v.dragTo(st, st.dragPt)
	}
	if moved || (dx == 0 && dy == 0) {
		u.WakeAt(gtx.Now.Add(dragScrollFrame))
	}
}

func dragSpeed(out, cell int) float32 {
	if out == 0 {
		return 0
	}
	d := out
	if d < 0 {
		d = -d
	}
	speed := min(float32(cell*10+d*10), float32(cell*150))
	if out < 0 {
		return -speed
	}
	return speed
}

func (u *CodeView) commentOnEditorLines(st *EditorState, wt core.Worktree) {
	u.openEditorComposer(st, wt)
}

func (u *CodeView) extendWithServer(st *EditorState) bool { return u.extendSelectionLSP(st) }

func vimOwns(e key.Event) bool {
	c, ok := keymap.FromEvent(e)
	return ok && c.Name != key.NameReturn && keymap.TerminalOwns(c)
}

func sendsHintAway(ev event.Event) bool {
	switch e := ev.(type) {
	case key.Event:
		return e.State == key.Press
	case key.EditEvent:
		return true
	case pointer.Event:
		return e.Kind == pointer.Press || e.Kind == pointer.Scroll
	}
	return false
}
