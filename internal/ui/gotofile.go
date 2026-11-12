package ui

import (
	"fmt"
	"path"
	"strconv"
	"strings"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/editor/buffer"
	"github.com/ThreeDotsLabs/bento/internal/search/fuzzy"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

const gotoFileRows = 12

type gotoFileEntry struct {
	path    string
	head    string
	detail  string
	line    int
	col     int
	scratch bool
}

func (u *UI) openGotoFile() {
	wt, ok := u.state.ActiveWorktree()
	if !ok {
		return
	}
	u.openPopup(popupState{kind: popupGotoFile})
	u.popup.query.SingleLine, u.popup.query.Submit = true, true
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
			if st, ok := u.code.states[p.ID]; ok && st.dirty() {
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
		out = append(out, gotoFileEntry{path: paths[r.Index], line: line, col: col})
	}
	return out
}

func (u *UI) layoutGotoFile(gtx layout.Context) {
	p := &u.popup
	wt, ok := u.state.ActiveWorktree()
	if !ok || wt.ID != p.gotoWT {
		u.escape()
		return
	}
	if !p.focused {
		p.focused = true
		gtx.Execute(key.FocusCmd{Tag: &p.query})
	}
	entries := p.gotoEntries
	n := len(entries)
	pickable := func(i int) bool { return i >= 0 && i < n && entries[i].head == "" }
	step := func(delta int) {
		for i := 1; i <= n; i++ {
			next := ((p.selected+delta*i)%n + n) % n
			if pickable(next) {
				p.selected = next
				return
			}
		}
	}
	open := func(pin bool) {
		if !pickable(p.selected) {
			return
		}
		e := entries[p.selected]
		u.popup = popupState{}
		u.sink.Push(core.OpenFile{WorktreeID: wt.ID, Path: e.path, Line: e.line, Col: max(e.col-1, 0), Pin: pin || e.scratch, Scratch: e.scratch})
		u.focusArea = areaPane
		u.refocus = true
	}
	if p.pickNow {
		p.pickNow = false
		open(false)
		return
	}
	for {
		ev, ok := gtx.Event(digitFilters(&p.query,
			key.Filter{Focus: &p.query, Name: key.NameUpArrow},
			key.Filter{Focus: &p.query, Name: key.NameDownArrow},
			key.Filter{Focus: &p.query, Name: key.NameReturn, Optional: key.ModCommand},
			key.Filter{Focus: &p.query, Name: key.NameEscape},
			key.Filter{Focus: &p.query, Name: key.NameTab, Optional: key.ModShift},
		)...)
		if !ok {
			break
		}
		e, ok := ev.(key.Event)
		if !ok || e.State != key.Press {
			continue
		}
		if i := p.digitRow(fieldDigit(e, p.query.Text())); i >= 0 {
			p.selected = i
			open(false)
			return
		}
		switch e.Name {
		case key.NameEscape:
			u.escape()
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
			open(e.Modifiers.Contain(key.ModCommand))
			return
		}
	}
	for {
		ev, ok := p.query.Update(gtx)
		if !ok {
			break
		}
		switch ev.(type) {
		case widget.ChangeEvent:
			p.gotoEntries = u.gotoFileEntries(wt, p.query.Text())
			entries, n = p.gotoEntries, len(p.gotoEntries)
			p.selected = 0
			if !pickable(0) {
				step(1)
			}
			p.scroll = 0
		case widget.SubmitEvent:
			open(false)
			return
		}
	}
	for len(p.clicks) < n {
		p.clicks = append(p.clicks, widget.Clickable{})
	}
	for i := range entries {
		if pickable(i) && p.clicks[i].Clicked(gtx) {
			p.selected = i
			open(false)
			return
		}
	}
	if !pickable(p.selected) {
		step(1)
	}
	p.scroll = scrollToShow(p.scroll, p.selected, gotoFileRows, n)
	sp, _ := u.state.Space(u.state.ActiveSpaceID)
	u.overlay(gtx, layout.N, 120, 640, "popup:gotofile", func(gtx layout.Context) layout.Dimensions {
		defer clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops).Pop()
		event.Op(gtx.Ops, &p.tag)
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 12, Right: 12, Top: 10, Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return smallIconColour(gtx, u.icons.search, theme.IconInline, theme.TextDim)
						}),
						hspace(theme.Pad),
						layout.Flexed(1, u.area("field:gotofile", func(gtx layout.Context) layout.Dimensions {
							return u.editor(&p.query, "Go to File · name, path piece, humps, path:line").Layout(gtx)
						})),
						layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, sp.Name+" / "+wt.DisplayName()).Layout),
					)
				})
			}),
			layout.Rigid(hline(theme.BorderLight)),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if n == 0 {
					msg := "no files match"
					if u.editorSrc != nil {
						if _, _, ok := u.editorSrc.FileList(wt.ID); !ok {
							msg = "listing files…"
						}
					}
					return layout.Inset{Left: 12, Top: 10, Bottom: 10}.Layout(gtx,
						labelled("gotofile:empty", u.label(theme.FontUI, theme.TextSize, theme.TextDim, msg).Layout))
				}
				children := []layout.FlexChild{vspace(4)}
				for i := p.scroll; i < min(p.scroll+gotoFileRows, n); i++ {
					children = append(children, layout.Rigid(u.gotoFileRow(entries, i)))
				}
				children = append(children, vspace(4))
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
			}),
			layout.Rigid(hline(theme.BorderLight)),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				foot := "↑↓ move · ↩ opens · ⌘↩ opens pinned · Esc closes"
				if n > gotoFileRows {
					foot = fmt.Sprintf("file %d of %d · ", p.selected+1, n) + foot
				}
				return layout.Inset{Left: 12, Right: 12, Top: 6, Bottom: 6}.Layout(gtx,
					u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, foot).Layout)
			}),
		)
	})
}

func (u *UI) gotoFileRow(entries []gotoFileEntry, i int) layout.Widget {
	p := &u.popup
	e := entries[i]
	if e.head != "" {
		return func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 12, Right: 12, Top: 6, Bottom: 2}.Layout(gtx,
				labelledBox("gotofile:head:"+e.head, u.label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, e.head).Layout))
		}
	}
	dir, base := path.Split(e.path)
	return func(gtx layout.Context) layout.Dimensions {
		return u.clickRow(gtx, &p.clicks[i], "gotofile:"+e.path, i == p.selected, theme.MenuRowHeight, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 12, Right: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					u.rowNumber("gotofile:"+e.path, p.rowKey(i)),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Right: theme.PadSmall}.Layout(gtx, u.fileIcon("gotofile:"+e.path, e.path, theme.IconInline))
					}),
					layout.Rigid(u.label(theme.FontMono, theme.TextSizeMono, theme.Text, base).Layout),
					hspace(theme.Pad),
					layout.Rigid(u.label(theme.FontMono, theme.TextSizeSmall, theme.TextDim, dir).Layout),
					layout.Flexed(1, layout.Spacer{}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						d := e.detail
						if e.line > 0 {
							d = "line " + strconv.Itoa(e.line)
						}
						return u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, d).Layout(gtx)
					}),
				)
			})
		})
	}
}

func (u *UI) openGotoLine() {
	if _, _, ok := u.activeEditor(); !ok {
		return
	}
	u.popup = popupState{kind: popupGotoLine}
	u.popup.query.SingleLine, u.popup.query.Submit = true, true
}

func (u *UI) layoutGotoLine(gtx layout.Context) {
	p := &u.popup
	st, _, ok := u.activeEditor()
	if !ok || st.buf == nil {
		u.escape()
		return
	}
	if !p.focused {
		p.focused = true
		gtx.Execute(key.FocusCmd{Tag: &p.query})
	}
	for {
		ev, ok := gtx.Event(key.Filter{Focus: &p.query, Name: key.NameEscape})
		if !ok {
			break
		}
		if e, ok := ev.(key.Event); ok && e.State == key.Press {
			u.escape()
			return
		}
	}
	for {
		ev, ok := p.query.Update(gtx)
		if !ok {
			break
		}
		if _, ok := ev.(widget.SubmitEvent); !ok {
			continue
		}
		text := strings.TrimSpace(p.query.Text())
		lineS, colS, _ := strings.Cut(text, ":")
		line, err := strconv.Atoi(strings.TrimSpace(lineS))
		if err != nil || line < 1 {
			u.escape()
			return
		}
		col := 0
		if c, err := strconv.Atoi(strings.TrimSpace(colS)); err == nil && c > 1 {
			col = c - 1
		}
		from := st.caret()
		line = min(line, st.buf.LineCount())
		st.setCaret(buffer.Pos{Line: line - 1, Col: col})
		st.pendingReveal, st.pendingCentre = true, true
		if tab, ok := u.state.ActiveTab(); ok {
			u.sink.Push(core.NavJump{TabID: tab.ID, FromLine: from.Line + 1, FromCol: from.Col, Line: line, Col: col})
		}
		u.popup = popupState{}
		u.focusArea = areaPane
		gtx.Execute(key.FocusCmd{Tag: &st.tag})
		return
	}
	u.overlay(gtx, layout.N, 120, 320, "popup:gotoline", func(gtx layout.Context) layout.Dimensions {
		defer clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops).Pop()
		event.Op(gtx.Ops, &p.tag)
		return layout.Inset{Left: 12, Right: 12, Top: 8, Bottom: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(u.label(theme.FontUI, theme.TextSize, theme.TextDim, "Go to line:column").Layout),
				hspace(theme.Pad),
				layout.Flexed(1, u.area("field:gotoline", func(gtx layout.Context) layout.Dimensions {
					return u.editor(&p.query, strconv.Itoa(st.caret().Line+1)).Layout(gtx)
				})),
			)
		})
	})
}
