package ui

import (
	"fmt"
	"image"
	"strings"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/editor/buffer"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

func (v *editorPane) openFind(u *UI, gtx layout.Context, st *editorState, replace bool) {
	if st.buf == nil {
		return
	}
	st.replace = replace
	if sel := st.sels[min(st.primary, len(st.sels)-1)]; !sel.Range().Empty() && sel.Range().Start.Line == sel.Range().End.Line {
		st.find.query.SetText(st.buf.Slice(sel.Range()))
	}
	st.find.openBar(gtx)
	st.find.ownCount = true
	st.replaceWith.SingleLine, st.replaceWith.Submit = true, true
	st.matches = nil
}

func (v *editorPane) refreshMatches(u *UI, st *editorState) {
	f := &st.find
	q := f.query.Text()
	opts := u.findOpts()
	if q == f.last && opts == f.lastOpts && st.matchVer == st.buf.Version() && (st.matches != nil || q == "") {
		return
	}
	f.last, f.lastOpts = q, opts
	st.matchVer = st.buf.Version()
	st.matches = st.matches[:0]
	f.err = ""
	if q == "" {
		f.finder = nil
		return
	}
	fd, err := compileFind(q, opts)
	if err != nil {
		f.err = err.Error()
		f.finder = nil
		return
	}
	f.finder = fd
	for i := range st.buf.LineCount() {
		for _, m := range fd.line(st.buf.Line(i)) {
			st.matches = append(st.matches, editorMatch{r: buffer.Range{Start: buffer.Pos{Line: i, Col: m.start}, End: buffer.Pos{Line: i, Col: m.end}}})
		}
	}
	f.cur = 0
	c := st.caret()
	for i, m := range st.matches {
		if !m.r.Start.Less(c) {
			f.cur = i
			break
		}
	}
	if len(st.matches) > 0 {
		v.showMatch(st, f.cur)
	}
}

func (v *editorPane) showMatch(st *editorState, i int) {
	if i < 0 || i >= len(st.matches) {
		return
	}
	m := st.matches[i]
	st.sels = []buffer.Selection{{Anchor: m.r.Start, Head: m.r.End, Goal: -1}}
	st.primary = 0
	st.pendingReveal = true
	st.revealInDoc(m.r.Start.Line + 1)
}

func (v *editorPane) stepFind(u *UI, gtx layout.Context, st *editorState, by int) {
	if st.buf == nil {
		return
	}
	if !st.find.open {
		st.find.openBar(gtx)
		st.find.ownCount = true
	}
	v.refreshMatches(u, st)
	n := len(st.matches)
	if n == 0 {
		return
	}
	st.find.cur = ((st.find.cur+by)%n + n) % n
	v.showMatch(st, st.find.cur)
}

func (v *editorPane) replaceCurrent(u *UI, gtx layout.Context, st *editorState) {
	v.refreshMatches(u, st)
	if len(st.matches) == 0 || st.find.cur >= len(st.matches) {
		return
	}
	m := st.matches[st.find.cur]
	st.sels = []buffer.Selection{{Anchor: m.r.Start, Head: m.r.End, Goal: -1}}
	st.primary = 0
	v.applyEdits(u, st, []buffer.Edit{{Range: m.r, Text: st.replaceWith.Text()}}, buffer.KindOther, gtx.Now)
	end := buffer.MapPos(m.r.End, []buffer.Edit{{Range: m.r, Text: st.replaceWith.Text()}}, buffer.Left)
	st.setCaret(end)
	st.buf.SetSelectionsAfter(st.sels)
	st.matches = nil
	v.refreshMatches(u, st)
}

func (v *editorPane) replaceAll(u *UI, gtx layout.Context, st *editorState) {
	v.refreshMatches(u, st)
	if len(st.matches) == 0 {
		return
	}
	edits := make([]buffer.Edit, len(st.matches))
	for i, m := range st.matches {
		edits[i] = buffer.Edit{Range: m.r, Text: st.replaceWith.Text()}
	}
	c := st.caret()
	v.applyEdits(u, st, edits, buffer.KindOther, gtx.Now)
	st.setCaret(buffer.MapPos(c, edits, buffer.Left))
	st.buf.SetSelectionsAfter(st.sels)
	st.matches = nil
}

func (v *editorPane) layoutFindBar(u *UI, gtx layout.Context, st *editorState) layout.Dimensions {
	f := &st.find
	if !f.open {
		return layout.Dimensions{}
	}
	if st.buf == nil {
		return layout.Dimensions{}
	}
	for {
		ev, ok := gtx.Event(
			key.Filter{Focus: &f.query, Name: key.NameReturn, Optional: key.ModShift},
			key.Filter{Focus: &f.query, Name: key.NameEscape},
			key.Filter{Focus: &st.replaceWith, Name: key.NameReturn, Optional: key.ModShift | key.ModCommand},
			key.Filter{Focus: &st.replaceWith, Name: key.NameEscape},
		)
		if !ok {
			break
		}
		e, ok := ev.(key.Event)
		if !ok || e.State != key.Press {
			continue
		}
		switch e.Name {
		case key.NameEscape:
			f.open = false
			st.matches = nil
			gtx.Execute(key.FocusCmd{Tag: &st.tag})
			return layout.Dimensions{}
		case key.NameReturn:
			if gtx.Focused(&st.replaceWith) {
				if e.Modifiers.Contain(key.ModCommand) {
					v.replaceAll(u, gtx, st)
				} else {
					v.replaceCurrent(u, gtx, st)
				}
				continue
			}
			if e.Modifiers.Contain(key.ModShift) {
				v.stepFind(u, gtx, st, -1)
			} else {
				v.stepFind(u, gtx, st, 1)
			}
		}
	}
	if st.rendered {
		st.replace = false
	}
	step, changed, closed := u.findBarInput(gtx, f)
	if closed {
		st.matches = nil
		gtx.Execute(key.FocusCmd{Tag: &st.tag})
		return layout.Dimensions{}
	}
	if changed {
		st.matches = nil
	}
	v.refreshMatches(u, st)
	if step != 0 {
		v.stepFind(u, gtx, st, step)
	}
	if st.replaceBtn.Clicked(gtx) {
		v.replaceCurrent(u, gtx, st)
	}
	if st.replaceAllBtn.Clicked(gtx) {
		v.replaceAll(u, gtx, st)
	}
	if st.toggleReplace.Clicked(gtx) {
		st.replace = !st.replace
	}
	n := len(st.matches)
	count := "0 results"
	switch {
	case f.err != "":
		count = "bad pattern"
	case n > 0:
		count = fmt.Sprintf("%d of %d results", f.cur+1, n)
	}
	bar := func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				ic := u.icons.collapsed
				if st.replace {
					ic = u.icons.expanded
				}
				if st.rendered {
					return layout.Dimensions{Size: image.Pt(gtx.Dp(22), 0)}
				}
				return u.iconButton(gtx, &st.toggleReplace, "editor-find:replace-toggle", ic, false, 22)
			}),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return u.layoutFindBar(gtx, f, "editor-find", "Search")
			}),
			hspace(theme.Pad),
			layout.Rigid(labelledBox("editor-find:count", u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, count).Layout)),
			hspace(theme.Pad),
		)
	}
	if !st.replace {
		return u.surface(gtx, 0, bar)
	}
	return u.surface(gtx, 0, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(bar),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 30, Right: theme.PadSmall, Top: 2, Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							return u.fieldBox(gtx, &st.replaceWith, "editor-find:replace", "Replace")
						}),
						hspace(theme.Pad),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.button(gtx, &st.replaceBtn, "editor-find:replace-one", "Replace", false)
						}),
						hspace(theme.PadSmall),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.button(gtx, &st.replaceAllBtn, "editor-find:replace-all", "Replace all", false)
						}),
					)
				})
			}),
		)
	})
}

func (u *UI) fieldBox(gtx layout.Context, ed *widget.Editor, id, hint string) layout.Dimensions {
	return layout.Background{}.Layout(gtx,
		func(gtx layout.Context) layout.Dimensions {
			fillRoundRect(gtx, gtx.Constraints.Min, theme.Bg, gtx.Dp(theme.Radius))
			return layout.Dimensions{Size: gtx.Constraints.Min}
		},
		func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: theme.Pad, Right: theme.Pad, Top: 4, Bottom: 4}.Layout(gtx, u.area("field:"+id, func(gtx layout.Context) layout.Dimensions {
				return u.editor(ed, hint).Layout(gtx)
			}))
		},
	)
}

func (st *editorState) positionText() string {
	c := st.caret()
	extra := ""
	if len(st.sels) > 1 {
		extra = fmt.Sprintf(" · %d carets", len(st.sels))
	} else if r := st.sels[min(st.primary, len(st.sels)-1)].Range(); !r.Empty() {
		n := len(strings.Split(st.buf.Slice(r), "\n"))
		if n > 1 {
			extra = fmt.Sprintf(" · %d lines", n)
		}
	}
	return fmt.Sprintf("%d:%d%s", c.Line+1, c.Col+1, extra)
}
