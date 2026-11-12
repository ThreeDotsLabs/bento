package ui

import (
	"image"
	"io"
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

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/editor/buffer"
	"github.com/ThreeDotsLabs/bento/internal/editor/highlight"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/lang"
)

const doubleTap = 400 * time.Millisecond

func (v *editorPane) handleInput(u *UI, gtx layout.Context, st *editorState, wt core.Worktree) {
	tag := &st.tag
	if st.wantPaste {
		st.wantPaste = false
		gtx.Execute(clipboard.ReadCmd{Tag: tag})
	}
	mods := key.ModCtrl | key.ModAlt | key.ModShift | key.ModSuper | key.ModCommand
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
		switch e := ev.(type) {
		case key.FocusEvent:
			st.focused = e.Focus
			if e.Focus {
				u.focusArea = areaPane
			}
		case key.EditEvent:
			if st.rev != "" {
				continue
			}
			if st.rendered {
				v.readOnlyNudge(u, st)
				continue
			}
			if v.vimOn(u) && st.buf != nil && v.vimHandleText(u, gtx, st, e.Text) {
				continue
			}
			v.noteTypedLikeVim(u, gtx, st, e.Text, nil)
			v.typeText(u, st, e.Text, gtx.Now)
		case key.Event:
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
			if st.rendered || st.rev != "" {
				continue
			}
			if b, err := io.ReadAll(e.Open()); err == nil {
				if !v.vimPasted(u, gtx, st, string(b)) {
					v.paste(u, st, string(b), gtx.Now)
				}
			}
		case pointer.Event:
			if st.rendered {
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

func (v *editorPane) handleKey(u *UI, gtx layout.Context, st *editorState, wt core.Worktree, e key.Event) {
	st.lastInput = gtx.Now
	u.handsAt = gtx.Now
	if st.rendered {
		v.handleRenderedKey(u, gtx, st, wt, e)
		return
	}
	if v.altArmed && (e.Name == key.NameUpArrow || e.Name == key.NameDownArrow) && e.Modifiers.Contain(key.ModAlt) && st.buf != nil {
		v.cloneCaret(st, e.Name == key.NameDownArrow)
		st.revealCaret(v, gtx, false)
		return
	}
	if a, ok := u.matchInText(e, editorScopes(st)...); ok {
		if v.vimOn(u) && st.buf != nil && st.rev == "" {
			switch a {
			case keymap.EditCopy:
				v.vimCommandKey(u, st, keymapCopy)
			case keymap.EditSelectAll:
				defer v.vimCommandKey(u, st, keymapSelectAll)
			}
		}
		if v.runAction(u, gtx, st, wt, a) {
			return
		}
		u.runAction(gtx, a)
		return
	}
	if st.rev != "" {
		switch e.Name {
		case key.NameDeleteBackward, key.NameDeleteForward, key.NameReturn, key.NameEnter, key.NameTab, "Z", "Y", "X", "V":
			return
		}
	} else if v.vimOn(u) && st.buf != nil {
		if e.Name == "X" && e.Modifiers.Contain(key.ModCommand) {
			defer v.vimCommandKey(u, st, keymapCut)
		}
		if v.vimHandleKey(u, gtx, st, e) {
			return
		}
	} else {
		v.noteTypedLikeVim(u, gtx, st, "", &e)
	}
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
		if shift {
			v.indent(u, st, -1, gtx.Now)
		} else if v.anyRangeSelected(st) || v.mdSmartLists(u, st) && mdAllInItems(st.buf, st.sels) {
			v.indent(u, st, 1, gtx.Now)
		} else {
			v.insert(u, st, "\t", gtx.Now)
		}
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

func (v *editorPane) runAction(u *UI, gtx layout.Context, st *editorState, wt core.Worktree, a keymap.Action) bool {
	now := gtx.Now
	if st.rev != "" && pastBlocks(a) {
		return true
	}
	docSide := st.docFocused && st.doc != nil && u.mdView(st) == core.MDSplit
	switch a {
	case keymap.EditCopy:
		if docSide {
			if text := st.doc.mdSelectedText(); text != "" {
				u.pendingCopy = text
			}
			return true
		}
		v.copy(u, st)
	case keymap.EditSelectAll:
		if docSide {
			st.doc.mdSelectAll()
			return true
		}
		st.selectAll()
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
		v.openFind(u, gtx, st, false)
	case keymap.EditorReplace:
		v.openFind(u, gtx, st, true)
	case keymap.EditorFindNext:
		v.stepFind(u, gtx, st, 1)
	case keymap.EditorFindPrev:
		v.stepFind(u, gtx, st, -1)
	case keymap.EditorGotoLine:
		u.openGotoLine()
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
		if tab, ok := u.state.ActiveTab(); ok {
			u.sink.Push(core.PinEditorTab{TabID: tab.ID})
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
		u.commentOnEditorLines(st, wt)
	case keymap.EditorRollbackLines:
		if !st.rendered {
			v.rollbackHere(u, st, now)
		}
	case keymap.EditorAnnotate:
		v.toggleBlame(u, st)
	case keymap.EditorNextChange:
		v.stepChange(gtx, st, 1)
	case keymap.EditorPrevChange:
		v.stepChange(gtx, st, -1)
	case keymap.EditorDeclaration:
		v.navigate(u, st, lang.Definition, st.caret(), false)
	case keymap.EditorImplementation:
		v.navigate(u, st, lang.Implementation, st.caret(), false)
	case keymap.EditorUsages:
		v.navigate(u, st, lang.References, st.caret(), false)
	case keymap.EditorUsagesInFile:
		v.navigate(u, st, lang.References, st.caret(), true)
	case keymap.EditorGotoSymbol:
		u.openSymbols()
	case keymap.EditorToggleVim:
		u.vimToggle()
	case keymap.EditorVimKeys:
		u.openVimHelp(st)
	case keymap.MarkdownBold, keymap.MarkdownItalic, keymap.MarkdownStrike, keymap.MarkdownCode, keymap.MarkdownLink:
		if docSide || !isMarkdownPath(st.path) {
			return true
		}
		v.markdownStyle(u, st, a, now)
	case keymap.MarkdownTask:
		if docSide || !isMarkdownPath(st.path) || st.buf == nil {
			return true
		}
		v.markdownTask(u, st, now)
	default:
		return false
	}
	st.revealCaret(v, gtx, false)
	return true
}

func editorScopes(st *editorState) []keymap.Scope {
	if isMarkdownPath(st.path) {
		return []keymap.Scope{keymap.Markdown, keymap.Editor, keymap.Pane}
	}
	return []keymap.Scope{keymap.Editor, keymap.Pane}
}

func (v *editorPane) escape(u *UI, gtx layout.Context, st *editorState) {
	switch {
	case st.vcs.open:
		st.vcs.open = false
	case st.rev != "" && !st.find.open && !v.anyRangeSelected(st) && len(st.sels) <= 1:
		v.leavePast(u, st)
	case len(st.sels) > 1:
		st.sels = []buffer.Selection{st.sels[min(st.primary, len(st.sels)-1)]}
		st.primary = 0
	case st.find.open:
		st.find.open = false
		st.matches = nil
	case v.anyRangeSelected(st):
		c := st.caret()
		st.sels = []buffer.Selection{buffer.Caret(c)}
		st.primary = 0
	default:
		u.escape()
	}
}

func (u *UI) zoom(rendered bool, step int) {
	if rendered {
		u.zoomReading(step)
		return
	}
	u.zoomEditor(step)
}

func (u *UI) zoomEditor(step int) {
	s := u.state.Settings.Editor
	size := float64(u.editorFontSize())
	switch step {
	case 0:
		size = 0
	default:
		size += float64(step)
	}
	s.FontSize = size
	u.sink.Push(core.SetEditorSettings{Editor: s})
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

func (st *editorState) setCaret(p buffer.Pos) {
	p = st.buf.ClampPos(p)
	st.sels = []buffer.Selection{buffer.Caret(p)}
	st.primary = 0
}

func (st *editorState) setSelections(sels []buffer.Selection) {
	st.sels = normalizeSelections(sels)
	if st.primary >= len(st.sels) {
		st.primary = len(st.sels) - 1
	}
}

func (st *editorState) selectAll() {
	st.sels = []buffer.Selection{{Anchor: buffer.Pos{}, Head: st.buf.EndPos(), Goal: -1}}
	st.primary = 0
}

func (v *editorPane) anyRangeSelected(st *editorState) bool {
	for _, s := range st.sels {
		if !s.Range().Empty() {
			return true
		}
	}
	return false
}

func (v *editorPane) moveEach(st *editorState, extend bool, keepGoal bool, f func(s buffer.Selection) buffer.Pos) {
	for i := range st.sels {
		s := &st.sels[i]
		if !extend && !s.Range().Empty() && !keepGoal {
			s.Anchor = s.Head
		}
		head := st.buf.ClampPos(f(*s))
		s.Head = head
		if !extend {
			s.Anchor = head
		}
		if !keepGoal {
			s.Goal = -1
		}
	}
	st.setSelections(st.sels)
}

func (v *editorPane) moveChar(st *editorState, dir int, extend bool) {
	collapse := !extend && v.anyRangeSelected(st)
	for i := range st.sels {
		s := &st.sels[i]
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
				head.Col = st.buf.LineLen(head.Line)
			}
		default:
			head = s.Head
			if head.Col < st.buf.LineLen(head.Line) {
				head.Col++
			} else if head.Line < st.buf.LineCount()-1 {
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
	st.setSelections(st.sels)
}

func (v *editorPane) moveWord(st *editorState, dir int, extend bool) {
	v.moveEach(st, extend, false, func(s buffer.Selection) buffer.Pos {
		if dir < 0 {
			return st.buf.PrevWordStart(s.Head)
		}
		return st.buf.NextWordEnd(s.Head)
	})
}

func (v *editorPane) moveLineEdge(st *editorState, dir int, extend bool) {
	v.moveEach(st, extend, false, func(s buffer.Selection) buffer.Pos {
		line := st.buf.Line(s.Head.Line)
		if row, rs := st.rowOf(s.Head.Line, s.Head.Col); st.wrap.width > 0 && st.lineRows(s.Head.Line) > 1 {
			if end := st.colAtRowX(s.Head.Line, row, 1<<30); dir > 0 && s.Head.Col < end {
				return buffer.Pos{Line: s.Head.Line, Col: end}
			}
			if dir < 0 && row > 0 && s.Head.Col > rs {
				return buffer.Pos{Line: s.Head.Line, Col: rs}
			}
		}
		if dir > 0 {
			return buffer.Pos{Line: s.Head.Line, Col: st.buf.LineLen(s.Head.Line)}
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

func (v *editorPane) moveDoc(st *editorState, dir int, extend bool) {
	v.moveEach(st, extend, false, func(s buffer.Selection) buffer.Pos {
		if dir < 0 {
			return buffer.Pos{}
		}
		return st.buf.EndPos()
	})
}

func (v *editorPane) moveLine(st *editorState, dir int, extend bool) {
	if st.wrap.width > 0 {
		v.moveRow(st, dir, extend)
		return
	}
	for i := range st.sels {
		s := &st.sels[i]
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
		case line >= st.buf.LineCount():
			head = st.buf.EndPos()
			goal = head.Col
		default:
			head = buffer.Pos{Line: line, Col: min(goal, st.buf.LineLen(line))}
		}
		s.Head = head
		if !extend {
			s.Anchor = head
		}
		s.Goal = goal
	}
	st.setSelections(st.sels)
}

func (v *editorPane) moveRow(st *editorState, dir int, extend bool) {
	for i := range st.sels {
		s := &st.sels[i]
		goal := s.Goal
		if goal < 0 {
			goal = st.rowX(s.Head)
		}
		head, ok := st.rowStep(s.Head, dir, goal)
		if !ok {
			head = buffer.Pos{}
			if dir > 0 {
				head = st.buf.EndPos()
			}
			goal = st.rowX(head)
		}
		s.Head = head
		if !extend {
			s.Anchor = head
		}
		s.Goal = goal
	}
	st.setSelections(st.sels)
}

func (v *editorPane) movePage(st *editorState, dir int, extend bool) {
	if v.cellH == 0 {
		return
	}
	lines := max(st.viewH/v.cellH-1, 1)
	for i := range st.sels {
		s := &st.sels[i]
		goal := s.Goal
		if goal < 0 {
			goal = s.Head.Col
		}
		line := min(max(s.Head.Line+dir*lines, 0), st.buf.LineCount()-1)
		head := buffer.Pos{Line: line, Col: min(goal, st.buf.LineLen(line))}
		s.Head = head
		if !extend {
			s.Anchor = head
		}
		s.Goal = goal
	}
	st.setSelections(st.sels)
	st.scrollY = max(0, st.scrollY+dir*lines*v.cellH)
}

func (v *editorPane) cloneCaret(st *editorState, below bool) {
	if n := len(st.sels); n > 1 && isCaretColumn(st.sels) {
		leadsDown := st.primary == n-1
		leadsUp := st.primary == 0
		if (below && leadsUp) || (!below && leadsDown) {
			st.sels = append(st.sels[:st.primary], st.sels[st.primary+1:]...)
			st.primary = 0
			if leadsDown {
				st.primary = len(st.sels) - 1
			}
			return
		}
	}
	var added []buffer.Selection
	for _, s := range st.sels {
		line := s.Head.Line - 1
		if below {
			line = s.Head.Line + 1
		}
		if line < 0 || line >= st.buf.LineCount() {
			continue
		}
		goal := s.Goal
		if goal < 0 {
			goal = s.Head.Col
		}
		p := buffer.Pos{Line: line, Col: min(goal, st.buf.LineLen(line))}
		added = append(added, buffer.Selection{Anchor: p, Head: p, Goal: goal})
	}
	if len(added) == 0 {
		return
	}
	st.sels = normalizeSelections(append(st.sels, added...))
	if below {
		st.primary = len(st.sels) - 1
	} else {
		st.primary = 0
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

func (v *editorPane) applyEdits(u *UI, st *editorState, edits []buffer.Edit, kind buffer.EditKind, now time.Time) []buffer.Pos {
	if len(edits) == 0 {
		return nil
	}
	if st.rev != "" {
		ends := make([]buffer.Pos, len(edits))
		for i := range edits {
			ends[i] = edits[i].Range.Start
		}
		return ends
	}
	ends := st.buf.Edit(edits, st.sels, kind, now)
	st.shiftSpans(edits)
	st.shiftMarks(edits)
	st.lastEdit = now
	st.matches = nil
	v.scheduleHighlightNow(u, st, now)
	if _, _, pane, ok := u.state.Pane(st.paneID); ok && !pane.Pinned {
		u.sink.Push(core.PinEditorTab{TabID: u.tabOfPane(st.paneID)})
	}
	return ends
}

func (v *editorPane) scheduleHighlightNow(u *UI, st *editorState, now time.Time) {
	if st.hl == nil {
		return
	}
	if _, none := st.hl.(highlight.None); none {
		return
	}
	st.hlDue = now.Add(highlightDebounce)
	u.wakeAt(st.hlDue)
}

func (u *UI) tabOfPane(paneID core.ID) core.ID {
	t, _ := u.state.TabOfPane(paneID)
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

func (v *editorPane) insert(u *UI, st *editorState, text string, now time.Time) {
	if st.buf == nil || text == "" {
		return
	}
	text = strings.ReplaceAll(text, "\r\n", "\n")
	edits := make([]buffer.Edit, len(st.sels))
	for i, s := range st.sels {
		edits[i] = buffer.Edit{Range: s.Range(), Text: text}
	}
	ends := v.applyEdits(u, st, edits, editKindOf(text), now)
	for i := range st.sels {
		st.sels[i] = buffer.Caret(ends[i])
	}
	st.setSelections(st.sels)
	st.buf.SetSelectionsAfter(st.sels)
}

func (v *editorPane) paste(u *UI, st *editorState, text string, now time.Time) {
	if st.buf == nil || text == "" {
		return
	}
	text = strings.ReplaceAll(text, "\r\n", "\n")
	if mdOn(st) && !u.state.Settings.Editor.MarkdownNoPasteLink {
		if edits, ok := mdPasteLinks(st.buf, st.sels, text); ok {
			u.mdSmartHint()
			ends := v.applyEdits(u, st, edits, buffer.KindOther, now)
			for i := range st.sels {
				st.sels[i] = buffer.Caret(ends[i])
			}
			st.setSelections(st.sels)
			st.buf.SetSelectionsAfter(st.sels)
			return
		}
	}
	lines := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
	if len(st.sels) > 1 && len(lines) == len(st.sels) {
		edits := make([]buffer.Edit, len(st.sels))
		for i, s := range st.sels {
			edits[i] = buffer.Edit{Range: s.Range(), Text: lines[i]}
		}
		ends := v.applyEdits(u, st, edits, buffer.KindOther, now)
		for i := range st.sels {
			st.sels[i] = buffer.Caret(ends[i])
		}
		st.setSelections(st.sels)
		st.buf.SetSelectionsAfter(st.sels)
		return
	}
	st.buf.BreakUndo()
	v.insert(u, st, text, now)
	st.buf.BreakUndo()
}

func (v *editorPane) newline(u *UI, st *editorState, now time.Time) {
	edits := make([]buffer.Edit, len(st.sels))
	var inList []bool
	if v.mdSmartLists(u, st) {
		edits, inList = mdListEnters(st.buf, st.sels, !u.state.Settings.Editor.MarkdownNoRenumber)
	}
	if slices.Contains(inList, true) {
		u.mdSmartHint()
	}
	for i, s := range st.sels {
		if inList != nil && inList[i] {
			continue
		}
		r := s.Range()
		line := st.buf.Line(r.Start.Line)
		indent := leadingSpace(line)
		if len([]rune(indent)) > r.Start.Col {
			indent = string([]rune(indent)[:r.Start.Col])
		}
		edits[i] = buffer.Edit{Range: r, Text: "\n" + indent}
	}
	ends := v.applyEdits(u, st, edits, buffer.KindOther, now)
	for i := range st.sels {
		st.sels[i] = buffer.Caret(ends[i])
	}
	st.setSelections(st.sels)
	st.buf.SetSelectionsAfter(st.sels)
}

func (v *editorPane) newLineBelow(u *UI, st *editorState, now time.Time) {
	for i := range st.sels {
		p := buffer.Pos{Line: st.sels[i].Head.Line, Col: st.buf.LineLen(st.sels[i].Head.Line)}
		st.sels[i] = buffer.Caret(p)
	}
	st.setSelections(st.sels)
	v.newline(u, st, now)
}

func leadingSpace(line string) string {
	i := 0
	for i < len(line) && (line[i] == ' ' || line[i] == '\t') {
		i++
	}
	return line[:i]
}

func (v *editorPane) deleteChar(u *UI, st *editorState, dir int, now time.Time) {
	edits := make([]buffer.Edit, 0, len(st.sels))
	pairs, lists := v.mdSmartPairs(u, st), v.mdSmartLists(u, st)
	for _, s := range st.sels {
		r := s.Range()
		if r.Empty() {
			p := s.Head
			back, marker := buffer.Range{}, false
			if dir < 0 && lists {
				if back, marker = mdMarkerBack(st.buf, p); !marker {
					back, marker = mdBoxBack(st.buf, p)
				}
			}
			switch {
			case marker:
				r = back
			case dir < 0 && pairs && mdPairAt(st.buf, p):
				r = buffer.Range{Start: buffer.Pos{Line: p.Line, Col: p.Col - 1}, End: buffer.Pos{Line: p.Line, Col: p.Col + 1}}
			case dir < 0 && p.Col > 0:
				r = buffer.Range{Start: buffer.Pos{Line: p.Line, Col: p.Col - 1}, End: p}
			case dir < 0 && p.Line > 0:
				r = buffer.Range{Start: buffer.Pos{Line: p.Line - 1, Col: st.buf.LineLen(p.Line - 1)}, End: p}
			case dir > 0 && p.Col < st.buf.LineLen(p.Line):
				r = buffer.Range{Start: p, End: buffer.Pos{Line: p.Line, Col: p.Col + 1}}
			case dir > 0 && p.Line < st.buf.LineCount()-1:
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

func (v *editorPane) applyDeletes(u *UI, st *editorState, edits []buffer.Edit, kind buffer.EditKind, now time.Time) {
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
	st.buf.SetSelectionsAfter(st.sels)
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

func (v *editorPane) deleteWord(u *UI, st *editorState, dir int, now time.Time) {
	edits := make([]buffer.Edit, 0, len(st.sels))
	for _, s := range st.sels {
		r := s.Range()
		if r.Empty() {
			if dir < 0 {
				r = buffer.Range{Start: st.buf.PrevWordStart(s.Head), End: s.Head}
			} else {
				r = buffer.Range{Start: s.Head, End: st.buf.NextWordEnd(s.Head)}
			}
		}
		if !r.Empty() {
			edits = append(edits, buffer.Edit{Range: r})
		}
	}
	v.applyDeletes(u, st, edits, buffer.KindOther, now)
}

func (v *editorPane) deleteToLineEdge(u *UI, st *editorState, dir int, now time.Time) {
	edits := make([]buffer.Edit, 0, len(st.sels))
	for _, s := range st.sels {
		r := s.Range()
		if r.Empty() {
			if dir < 0 {
				r = buffer.Range{Start: buffer.Pos{Line: s.Head.Line}, End: s.Head}
			} else {
				r = buffer.Range{Start: s.Head, End: buffer.Pos{Line: s.Head.Line, Col: st.buf.LineLen(s.Head.Line)}}
			}
		}
		if !r.Empty() {
			edits = append(edits, buffer.Edit{Range: r})
		}
	}
	v.applyDeletes(u, st, edits, buffer.KindOther, now)
}

func (st *editorState) lineSpan(s buffer.Selection) (first, last int) {
	r := s.Range()
	first, last = r.Start.Line, r.End.Line
	if !r.Empty() && r.End.Col == 0 && last > first {
		last--
	}
	return first, last
}

func (v *editorPane) deleteLines(u *UI, st *editorState, now time.Time) {
	edits := make([]buffer.Edit, 0, len(st.sels))
	for _, s := range st.sels {
		first, last := st.lineSpan(s)
		var r buffer.Range
		if last < st.buf.LineCount()-1 {
			r = buffer.Range{Start: buffer.Pos{Line: first}, End: buffer.Pos{Line: last + 1}}
		} else if first > 0 {
			r = buffer.Range{Start: buffer.Pos{Line: first - 1, Col: st.buf.LineLen(first - 1)}, End: buffer.Pos{Line: last, Col: st.buf.LineLen(last)}}
		} else {
			r = buffer.Range{Start: buffer.Pos{}, End: st.buf.EndPos()}
		}
		edits = append(edits, buffer.Edit{Range: r})
	}
	cells := make([]int, len(st.sels))
	for i, s := range st.sels {
		cells[i] = st.rowX(s.Head)
	}
	edits = mergeEdits(edits)
	ends := v.applyEdits(u, st, edits, buffer.KindOther, now)
	sels := make([]buffer.Selection, len(ends))
	for i, p := range ends {
		line := min(p.Line, st.buf.LineCount()-1)
		switch {
		case i >= len(cells):
		case p.Col > 0:
			p = buffer.Pos{Line: line, Col: st.colAtRowX(line, st.lineRows(line)-1, cells[i])}
		default:
			p = buffer.Pos{Line: line, Col: runeAtCells(st.buf.Line(line), cells[i])}
		}
		sels[i] = buffer.Caret(p)
	}
	st.setSelections(sels)
	st.buf.SetSelectionsAfter(st.sels)
}

func (v *editorPane) duplicate(u *UI, st *editorState, now time.Time) {
	edits := make([]buffer.Edit, len(st.sels))
	after := make([]buffer.Selection, len(st.sels))
	for i, s := range st.sels {
		r := s.Range()
		if r.Empty() {
			line := s.Head.Line
			text := st.buf.Line(line)
			edits[i] = buffer.Edit{Range: buffer.Range{Start: buffer.Pos{Line: line, Col: st.buf.LineLen(line)}, End: buffer.Pos{Line: line, Col: st.buf.LineLen(line)}}, Text: "\n" + text}
			after[i] = buffer.Selection{Anchor: buffer.Pos{Line: line + 1, Col: s.Head.Col}, Head: buffer.Pos{Line: line + 1, Col: s.Head.Col}, Goal: -1}
			continue
		}
		text := st.buf.Slice(r)
		edits[i] = buffer.Edit{Range: buffer.Range{Start: r.End, End: r.End}, Text: text}
		after[i] = buffer.Selection{Anchor: r.End, Head: buffer.Pos{}, Goal: -1}
	}
	ends := v.applyEdits(u, st, edits, buffer.KindOther, now)
	for i := range after {
		if after[i].Head == (buffer.Pos{}) && !st.sels[i].Range().Empty() {
			after[i].Head = ends[i]
		}
	}
	for i := range after {
		after[i].Anchor = buffer.MapPos(after[i].Anchor, edits[:i], buffer.Right)
		after[i].Head = buffer.MapPos(after[i].Head, edits[:i], buffer.Right)
	}
	st.setSelections(after)
	st.buf.SetSelectionsAfter(st.sels)
}

func (v *editorPane) moveLines(u *UI, st *editorState, dir int, now time.Time) {
	if len(st.sels) != 1 {
		return
	}
	s := st.sels[0]
	first, last := st.lineSpan(s)
	if dir < 0 && first == 0 || dir > 0 && last >= st.buf.LineCount()-1 {
		return
	}
	var block []string
	for l := first; l <= last; l++ {
		block = append(block, st.buf.Line(l))
	}
	var edit buffer.Edit
	if dir < 0 {
		above := st.buf.Line(first - 1)
		edit = buffer.Edit{
			Range: buffer.Range{Start: buffer.Pos{Line: first - 1}, End: buffer.Pos{Line: last, Col: st.buf.LineLen(last)}},
			Text:  strings.Join(block, "\n") + "\n" + above,
		}
	} else {
		below := st.buf.Line(last + 1)
		edit = buffer.Edit{
			Range: buffer.Range{Start: buffer.Pos{Line: first}, End: buffer.Pos{Line: last + 1, Col: st.buf.LineLen(last + 1)}},
			Text:  below + "\n" + strings.Join(block, "\n"),
		}
	}
	v.applyEdits(u, st, []buffer.Edit{edit}, buffer.KindOther, now)
	s.Anchor.Line += dir
	s.Head.Line += dir
	st.setSelections([]buffer.Selection{s})
	st.buf.SetSelectionsAfter(st.sels)
}

func (v *editorPane) indent(u *UI, st *editorState, dir int, now time.Time) {
	var edits []buffer.Edit
	done := map[int]bool{}
	lists := v.mdSmartLists(u, st)
	for _, s := range st.sels {
		first, last := st.lineSpan(s)
		for l := first; l <= last; l++ {
			if done[l] {
				continue
			}
			done[l] = true
			line := st.buf.Line(l)
			if add, cut, ok := mdItemShift(line, dir); ok && lists && !mdInFence(st.buf, l) {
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
	before := append([]buffer.Selection(nil), st.sels...)
	v.applyEdits(u, st, edits, buffer.KindOther, now)
	for i := range before {
		before[i].Anchor = st.buf.ClampPos(buffer.MapPos(before[i].Anchor, edits, buffer.Right))
		before[i].Head = st.buf.ClampPos(buffer.MapPos(before[i].Head, edits, buffer.Right))
	}
	st.setSelections(before)
	st.buf.SetSelectionsAfter(st.sels)
}

func (v *editorPane) toggleComment(u *UI, st *editorState, now time.Time) {
	l := lang.ForPath(st.path)
	prefix := l.LineComment
	if prefix == "" {
		return
	}
	var lines []int
	done := map[int]bool{}
	for _, s := range st.sels {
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
		text := st.buf.Line(i)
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
		text := st.buf.Line(i)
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
	before := append([]buffer.Selection(nil), st.sels...)
	v.applyEdits(u, st, edits, buffer.KindOther, now)
	for i := range before {
		before[i].Anchor = st.buf.ClampPos(buffer.MapPos(before[i].Anchor, edits, buffer.Right))
		before[i].Head = st.buf.ClampPos(buffer.MapPos(before[i].Head, edits, buffer.Right))
	}
	st.setSelections(before)
	st.buf.SetSelectionsAfter(st.sels)
}

func (v *editorPane) undo(st *editorState) {
	if sels, ok := st.buf.Undo(); ok {
		st.spans, st.spansVer = nil, 0
		st.hlAgain = true
		if len(sels) > 0 {
			st.setSelections(clampSelections(sels, st.buf))
		}
	}
}

func (v *editorPane) redo(st *editorState) {
	if sels, ok := st.buf.Redo(); ok {
		st.spans, st.spansVer = nil, 0
		st.hlAgain = true
		if len(sels) > 0 {
			st.setSelections(clampSelections(sels, st.buf))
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

func (v *editorPane) selectedText(st *editorState) string {
	var parts []string
	for _, s := range st.sels {
		r := s.Range()
		if r.Empty() {
			parts = append(parts, st.buf.Line(s.Head.Line)+"\n")
			continue
		}
		parts = append(parts, st.buf.Slice(r))
	}
	return strings.Join(parts, "\n")
}

func (v *editorPane) copy(u *UI, st *editorState) {
	if st.buf == nil {
		return
	}
	if t := v.selectedText(st); t != "" {
		u.pendingCopy = t
	}
}

func (v *editorPane) cut(u *UI, st *editorState, now time.Time) {
	if st.buf == nil {
		return
	}
	v.copy(u, st)
	if v.anyRangeSelected(st) {
		var edits []buffer.Edit
		for _, s := range st.sels {
			edits = append(edits, buffer.Edit{Range: s.Range()})
		}
		v.applyDeletes(u, st, edits, buffer.KindOther, now)
		return
	}
	v.deleteLines(u, st, now)
}

func (v *editorPane) selectNextOccurrence(st *editorState) {
	s := st.sels[min(st.primary, len(st.sels)-1)]
	if s.Range().Empty() {
		r := st.buf.WordAt(s.Head)
		if r.Empty() {
			return
		}
		st.sels[st.primary] = buffer.Selection{Anchor: r.Start, Head: r.End, Goal: -1}
		return
	}
	needle := st.buf.Slice(s.Range())
	last := st.sels[len(st.sels)-1].Range()
	if r, ok := findText(st.buf, needle, last.End, true); ok {
		st.sels = normalizeSelections(append(st.sels, buffer.Selection{Anchor: r.Start, Head: r.End, Goal: -1}))
		for i := range st.sels {
			if st.sels[i].Range() == r {
				st.primary = i
			}
		}
	}
}

func (v *editorPane) unselectLast(st *editorState) {
	if len(st.sels) <= 1 {
		return
	}
	st.sels = append(st.sels[:st.primary], st.sels[st.primary+1:]...)
	st.primary = min(st.primary, len(st.sels)-1)
}

func (v *editorPane) selectAllOccurrences(st *editorState) {
	s := st.sels[min(st.primary, len(st.sels)-1)]
	if s.Range().Empty() {
		v.selectNextOccurrence(st)
		s = st.sels[st.primary]
	}
	needle := st.buf.Slice(s.Range())
	if needle == "" {
		return
	}
	var sels []buffer.Selection
	from := buffer.Pos{}
	for {
		r, ok := findText(st.buf, needle, from, false)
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

func (v *editorPane) extendSelection(u *UI, st *editorState) {
	if !st.extendLive() {
		st.extendStack = nil
		st.extendFrom = st.caret()
	}
	before := append([]buffer.Selection(nil), st.sels...)
	if !u.extendWithServer(st) {
		l := &ladder{buf: st.buf, prose: isMarkdownPath(st.path), keywords: blockKeywords(st.path)}
		if !l.prose && st.spansVer == st.buf.Version() {
			l.spans = st.spans
		}
		for i := range st.sels {
			st.sels[i] = l.step(st.sels[i])
		}
		st.setSelections(st.sels)
	}
	if slices.Equal(before, st.sels) {
		return
	}
	st.extendStack = append(st.extendStack, before)
	st.extendKeep()
}

func (v *editorPane) shrinkSelection(st *editorState) {
	if !st.extendLive() {
		st.extendStack = nil
		return
	}
	prev := st.extendStack[len(st.extendStack)-1]
	st.extendStack = st.extendStack[:len(st.extendStack)-1]
	st.setSelections(prev)
	st.extendKeep()
}

func (st *editorState) extendLive() bool {
	return len(st.extendStack) > 0 && st.extendVer == st.buf.Version() && slices.Equal(st.sels, st.extendLast)
}

func (st *editorState) extendKeep() {
	st.extendLast = append(st.extendLast[:0], st.sels...)
	st.extendVer = st.buf.Version()
}

func (st *editorState) ladderPos() buffer.Pos {
	if st.extendLive() {
		return st.extendFrom
	}
	return st.caret()
}

func (v *editorPane) handlePointer(u *UI, gtx layout.Context, st *editorState, e pointer.Event) {
	switch e.Kind {
	case pointer.Move, pointer.Enter:
		st.plusMoved(e.Position.Round())
	case pointer.Leave:
		st.plus.over = false
	case pointer.Scroll:
		st.scrollY = max(0, st.scrollY+int(e.Scroll.Y))
		st.scrollX = max(0, st.scrollX+int(e.Scroll.X))
		v.clampScroll(st)
	case pointer.Press:
		if e.Buttons != pointer.ButtonPrimary {
			st.menuLine = -1
			if pt := e.Position.Round(); st.buf != nil {
				st.menuLine = v.lineAt(st, pt.Y+st.scrollY)
			}
			return
		}
		gtx.Execute(key.FocusCmd{Tag: &st.tag})
		u.focusArea = areaPane
		st.docFocused = false
		pt := e.Position.Round()
		if st.inStrip(pt) {
			return
		}
		if vt, ht, _, _, _, _ := v.editorBars(gtx, st, image.Pt(st.viewW, st.viewH)); pt.In(vt) || pt.In(ht) {
			return
		}
		if pt.X < st.gutterW {
			if v.plusPress(u, gtx, st, pt) {
				return
			}
			line := v.lineAt(st, pt.Y+st.scrollY)
			if v.vcsPress(gtx, st, pt, line) {
				return
			}
			st.vcs.open = false
			if a, ok := v.arrows(u, st)[line]; ok && pt.X >= v.gutterEdge(gtx, st)-gtx.Dp(gutterIcon)-gtx.Dp(gutterPad) {
				st.setCaret(buffer.Pos{Line: line, Col: a.Col})
				v.navigate(u, st, lang.Implementation, buffer.Pos{Line: line, Col: a.Col}, false)
				return
			}
			end := buffer.Pos{Line: line + 1}
			if line+1 >= st.buf.LineCount() {
				end = buffer.Pos{Line: line, Col: st.buf.LineLen(line)}
			}
			st.sels = []buffer.Selection{{Anchor: buffer.Pos{Line: line}, Head: end, Goal: -1}}
			st.primary = 0
			return
		}
		st.vcs.open = false
		p := v.posAt(st, pt)
		if e.Modifiers.Contain(key.ModCommand) {
			st.setCaret(p)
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
				st.dragging, st.dragSel = true, st.primary
				st.colDrag, st.colAnchor, st.colMoved = true, p, false
			}
		case st.clicks == 2:
			r := st.buf.WordAt(p)
			st.sels[st.primary] = buffer.Selection{Anchor: r.Start, Head: r.End, Goal: -1}
			st.setSelections(st.sels)
		case st.clicks >= 3:
			end := buffer.Pos{Line: p.Line + 1}
			if p.Line >= st.buf.LineCount()-1 {
				end = st.buf.EndPos()
			}
			st.sels[st.primary] = buffer.Selection{Anchor: buffer.Pos{Line: p.Line}, Head: end, Goal: -1}
			st.setSelections(st.sels)
		case shift:
			s := &st.sels[st.primary]
			s.Head = p
			s.Goal = -1
			st.dragging, st.dragSel = true, st.primary
		default:
			st.setCaret(p)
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
		st.setSelections(st.sels)
	}
}

func (v *editorPane) toggleCaret(st *editorState, p buffer.Pos) bool {
	for i, s := range st.sels {
		if s.Range().Empty() && s.Head == p && len(st.sels) > 1 {
			st.sels = append(st.sels[:i], st.sels[i+1:]...)
			st.primary = min(st.primary, len(st.sels)-1)
			return false
		}
	}
	st.sels = normalizeSelections(append(st.sels, buffer.Caret(p)))
	for i, s := range st.sels {
		if s.Head == p {
			st.primary = i
		}
	}
	return true
}

func (v *editorPane) autoScrollTo(st *editorState, pt imagePoint) {
	if v.cellH == 0 {
		return
	}
	if pt.Y < 0 {
		st.scrollY = max(0, st.scrollY-v.cellH)
	} else if pt.Y > st.viewH {
		st.scrollY += v.cellH
	}
	v.clampScroll(st)
}

func (v *editorPane) dragTo(st *editorState, pt imagePoint) {
	if !st.dragging || st.dragSel >= len(st.sels) {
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
	s := &st.sels[st.dragSel]
	if st.clicks >= 2 {
		if st.clicks == 2 {
			w := st.buf.WordAt(p)
			if p.Less(s.Anchor) {
				s.Head = w.Start
			} else {
				s.Head = w.End
			}
		} else {
			if p.Less(s.Anchor) {
				s.Head = buffer.Pos{Line: p.Line}
			} else {
				s.Head = buffer.Pos{Line: min(p.Line+1, st.buf.LineCount()-1)}
			}
		}
	} else {
		s.Head = p
	}
	s.Goal = -1
}

const dragScrollFrame = 16 * time.Millisecond

const dragScrollMax = 50 * time.Millisecond

func (v *editorPane) dragScroll(u *UI, gtx layout.Context, st *editorState) {
	if !st.dragging || st.plus.dragging || v.cellH == 0 || st.buf == nil {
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
	case st.dragPt.X < st.gutterW:
		out.X = st.dragPt.X - st.gutterW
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
	st.dragRest.X += dragSpeed(out.X, v.cellW) * float32(dt.Seconds())
	st.dragRest.Y += dragSpeed(out.Y, v.cellH) * float32(dt.Seconds())
	dx, dy := int(st.dragRest.X), int(st.dragRest.Y)
	st.dragRest.X -= float32(dx)
	st.dragRest.Y -= float32(dy)
	x0, y0 := st.scrollX, st.scrollY
	st.scrollX += dx
	st.scrollY += dy
	v.clampScroll(st)
	moved := st.scrollX != x0 || st.scrollY != y0
	if moved {
		v.dragTo(st, st.dragPt)
	}
	if moved || (dx == 0 && dy == 0) {
		u.wakeAt(gtx.Now.Add(dragScrollFrame))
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

func (u *UI) commentOnEditorLines(st *editorState, wt core.Worktree) {
	u.openEditorComposer(st, wt)
}

func (u *UI) extendWithServer(st *editorState) bool { return u.extendSelectionLSP(st) }

var _ = event.Op
