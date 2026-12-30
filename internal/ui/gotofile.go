package ui

import (
	"fmt"
	"strconv"
	"strings"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/editor/buffer"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/search/fuzzy"
	"github.com/ThreeDotsLabs/bento/internal/ui/codeview"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/search"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type gotoFileEntry struct {
	path    string
	head    string
	detail  string
	line    int
	col     int
	scratch bool
	marks   []int
}

func (u *UI) openGotoFile() {
	wt, ok := u.state.ActiveWorktree()
	if !ok {
		return
	}
	u.openPopup(popupState{PopupList: uiview.PopupList{Kind: uiview.PopupGotoFile}})
	u.popup.Query.SingleLine, u.popup.Query.Submit = true, true
	u.popup.gotoWT = wt.ID
	u.popup.gotoEntries = u.gotoFileEntries(wt, "")
}

func (u *UI) gotoFileEntries(wt core.Worktree, query string) []gotoFileEntry {
	text, line, col := fuzzy.ParseQuery(query)
	var out []gotoFileEntry
	if strings.TrimSpace(text) == "" {
		seen := map[string]bool{}
		add := func(head, p, detail string) {
			if p == "" || seen[p] {
				return
			}
			if head != "" {
				out = append(out, gotoFileEntry{head: head})
			}
			seen[p] = true
			out = append(out, gotoFileEntry{path: p, detail: detail, line: line, col: col})
		}
		head := "Open"
		for _, t := range u.state.EditorTabs(wt.ID) {
			p := t.Active()
			detail := "open"
			if !p.Pinned {
				detail = "preview"
			}
			if st, ok := u.Code.States[p.ID]; ok && st.Dirty() {
				detail += " · unsaved"
			}
			add(head, p.Path, detail)
			head = ""
		}
		head = "Recent"
		for _, r := range u.state.Recent {
			if r.Kind != core.PaneEditor || r.WorktreeID != wt.ID || seen[r.Path] {
				continue
			}
			add(head, r.Path, "")
			head = ""
		}
		if u.changes != nil {
			if ch, ok := u.changes.Changes(wt.ID); ok {
				head = "Uncommitted"
				for _, f := range ch.Files {
					if seen[f.Path] {
						continue
					}
					add(head, f.Path, string(f.Kind))
					head = ""
				}
			}
		}
		head = "Scratches"
		for _, p := range u.scratches() {
			out = append(out, gotoFileEntry{head: head})
			head = ""
			out = append(out, gotoFileEntry{path: p, detail: "scratch", scratch: true})
		}
		return out
	}
	if u.editorSrc == nil {
		return nil
	}
	paths, _, ok := u.editorSrc.FileList(wt.ID)
	if !ok {
		return nil
	}
	for _, r := range fuzzy.Match(text, paths, fuzzy.Options{Limit: 40}) {
		out = append(out, gotoFileEntry{path: paths[r.Index], line: line, col: col, marks: r.Positions})
	}
	return out
}

func (u *UI) layoutGotoFile(gtx layout.Context) {
	p := &u.popup
	wt, ok := u.state.ActiveWorktree()
	if !ok || wt.ID != p.gotoWT {
		u.Escape()
		return
	}
	if !p.Focused {
		p.Focused = true
		gtx.Execute(key.FocusCmd{Tag: &p.Query})
	}
	entries := p.gotoEntries
	n := len(entries)
	pickable := func(i int) bool { return i >= 0 && i < n && entries[i].head == "" }
	step := func(delta int) {
		for i := 1; i <= n; i++ {
			next := ((p.Selected+delta*i)%n + n) % n
			if pickable(next) {
				p.Selected = next
				return
			}
		}
	}
	open := func(pin bool) {
		if !pickable(p.Selected) {
			return
		}
		e := entries[p.Selected]
		u.popup = popupState{}
		u.CountUse(func(c *reportpb.Usage) { c.Editor.FileOpenedFrom.GoToFile++ })
		u.sink.Push(core.OpenFile{WorktreeID: wt.ID, Path: e.path, Line: e.line, Col: max(e.col-1, 0), Pin: pin || e.scratch, Scratch: e.scratch})
		u.focusArea = uiview.AreaPane
		u.askRefocus()
	}
	if p.PickNow {
		p.PickNow = false
		open(false)
		return
	}
	for {
		ev, ok := gtx.Event(codeview.DigitFilters(&p.Query,
			key.Filter{Focus: &p.Query, Name: key.NameUpArrow},
			key.Filter{Focus: &p.Query, Name: key.NameDownArrow},
			key.Filter{Focus: &p.Query, Name: key.NameReturn, Optional: keymap.Shortcut()},
			key.Filter{Focus: &p.Query, Name: key.NameEscape},
			key.Filter{Focus: &p.Query, Name: key.NameTab, Optional: key.ModShift},
		)...)
		if !ok {
			break
		}
		e, ok := ev.(key.Event)
		if !ok || e.State != key.Press {
			continue
		}
		if i := p.digitRow(uiview.FieldDigit(e, p.Query.Text())); i >= 0 {
			p.Selected = i
			open(false)
			return
		}
		switch e.Name {
		case key.NameEscape:
			u.Escape()
			return
		case key.NameDownArrow:
			step(1)
		case key.NameUpArrow:
			step(-1)
		case key.NameTab:
			if e.Modifiers.Contain(key.ModShift) {
				step(-1)
			} else {
				step(1)
			}
		case key.NameReturn:
			open(e.Modifiers.Contain(keymap.Shortcut()))
			return
		}
	}
	for {
		ev, ok := p.Query.Update(gtx)
		if !ok {
			break
		}
		switch ev.(type) {
		case widget.ChangeEvent:
			p.gotoEntries = u.gotoFileEntries(wt, p.Query.Text())
			entries, n = p.gotoEntries, len(p.gotoEntries)
			p.Selected = 0
			if !pickable(0) {
				step(1)
			}
			p.Rows.Restart()
		case widget.SubmitEvent:
			open(false)
			return
		}
	}
	for len(p.Clicks) < n {
		p.Clicks = append(p.Clicks, widget.Clickable{})
	}
	for i := range entries {
		if pickable(i) && p.Clicks[i].Clicked(gtx) {
			p.Selected = i
			open(false)
			return
		}
	}
	if !pickable(p.Selected) {
		step(1)
	}
	first := 0
	for first < n && !pickable(first) {
		first++
	}
	sp, _ := u.state.Space(u.state.ActiveSpaceID)
	foot := []kit.FootKey{{ID: "pinned", Keys: keymap.Spell("⌘↩"), Word: "Open Pinned"}}
	if p.Rows.Longer(n) {
		foot = append([]kit.FootKey{kit.FootSays(fmt.Sprintf("file %d of %d", p.Selected+1, n))}, foot...)
	}
	u.ListPopup(gtx, kit.ListPopup{
		ID:  "popup:gotofile",
		Tag: &p.Tag,
		Head: func(gtx layout.Context) layout.Dimensions {
			return u.ListField(gtx, u.icons.Search,
				u.Area("field:gotofile", kit.ListEditor(u.Editor(&p.Query, "Go to a file in "+sp.Name+" / "+wt.DisplayName()+", or path:line"))))
		},
		Rows: func(gtx layout.Context) layout.Dimensions {
			if n > 0 {
				return u.ListRows(gtx, &p.Rows, n, p.Selected, first, func(gtx layout.Context, i int) layout.Dimensions {
					return u.gotoFileRow(gtx, entries, i)
				})
			}
			says := noneMatches("file", p.Query.Text())
			switch {
			case strings.TrimSpace(p.Query.Text()) == "":
				says = "No file is open here. Type a part of a name or a path."
			case u.editorSrc != nil:
				if _, _, ok := u.editorSrc.FileList(wt.ID); !ok {
					says = "Reading the worktree's files…"
				}
			}
			return u.ListEmpty(gtx, "gotofile:empty", says, "")
		},
		Foot: func(gtx layout.Context) layout.Dimensions { return u.ListFoot(gtx, "goto-file", foot) },
	})
}

func (u *UI) gotoFileRow(gtx layout.Context, entries []gotoFileEntry, i int) layout.Dimensions {
	p := &u.popup
	e := entries[i]
	if e.head != "" {
		return u.ListHead(gtx, "gotofile:head:"+e.head, e.head)
	}
	row := uiview.SwitcherEntry{Path: e.path, LabelMarks: e.marks, End: e.detail}
	if e.line > 0 {
		row.End = "line " + strconv.Itoa(e.line)
	}
	look := popupRowLook{keyWidth: search.SearchKeyColumn, key: p.rowKey(i), iconColumn: true}
	return u.popupRow(gtx, &p.Clicks[i], "gotofile:"+e.path, i == p.Selected, look, row)
}

func (u *UI) OpenGotoLine() {
	if _, _, ok := u.ActiveEditor(); !ok {
		return
	}
	u.popup = popupState{PopupList: uiview.PopupList{Kind: uiview.PopupGotoLine}}
	u.popup.Query.SingleLine, u.popup.Query.Submit = true, true
}

func (u *UI) layoutGotoLine(gtx layout.Context) {
	p := &u.popup
	st, _, ok := u.ActiveEditor()
	if !ok || st.Buf == nil {
		u.Escape()
		return
	}
	if !p.Focused {
		p.Focused = true
		gtx.Execute(key.FocusCmd{Tag: &p.Query})
	}
	for {
		ev, ok := gtx.Event(key.Filter{Focus: &p.Query, Name: key.NameEscape})
		if !ok {
			break
		}
		if e, ok := ev.(key.Event); ok && e.State == key.Press {
			u.Escape()
			return
		}
	}
	for {
		ev, ok := p.Query.Update(gtx)
		if !ok {
			break
		}
		if _, ok := ev.(widget.SubmitEvent); !ok {
			continue
		}
		text := strings.TrimSpace(p.Query.Text())
		lineS, colS, _ := strings.Cut(text, ":")
		line, err := strconv.Atoi(strings.TrimSpace(lineS))
		if err != nil || line < 1 {
			p.gotoLineWrong = text != ""
			continue
		}
		col := 0
		if c, err := strconv.Atoi(strings.TrimSpace(colS)); err == nil && c > 1 {
			col = c - 1
		}
		from := st.Caret()
		line = min(line, st.Buf.LineCount())
		st.GoTo(buffer.Pos{Line: line - 1, Col: col})
		if tab, ok := u.state.ActiveTab(); ok {
			u.sink.Push(core.NavJump{TabID: tab.ID, FromLine: from.Line + 1, FromCol: from.Col, Line: line, Col: col})
		}
		u.popup = popupState{}
		u.focusArea = uiview.AreaPane
		gtx.Execute(key.FocusCmd{Tag: &st.Tag})
		return
	}
	u.ListPopup(gtx, kit.ListPopup{
		ID:  "popup:gotoline",
		Tag: &p.Tag,
		Head: func(gtx layout.Context) layout.Dimensions {
			hint := fmt.Sprintf("Go to a line, or line:column. You are on %d of %d.", st.Caret().Line+1, st.Buf.LineCount())
			return u.ListField(gtx, u.icons.Search, u.Area("field:gotoline", kit.ListEditor(u.Editor(&p.Query, hint))))
		},
		Rows: func(gtx layout.Context) layout.Dimensions {
			if !p.gotoLineWrong {
				return layout.Dimensions{}
			}
			return u.ListEmpty(gtx, "gotoline:wrong", "Type a line number, like 120 or 120:8.", "")
		},
	})
}
