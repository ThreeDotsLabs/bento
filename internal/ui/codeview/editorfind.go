package codeview

import (
	"fmt"
	"image"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/editor/buffer"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/findview"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

func (v *EditorPane) OpenFind(u *CodeView, gtx layout.Context, st *EditorState, replace bool) {
	if st.Buf == nil {
		return
	}
	st.replace = replace
	if sel := st.Sels[min(st.Primary, len(st.Sels)-1)]; !sel.Range().Empty() && sel.Range().Start.Line == sel.Range().End.Line {
		st.Find.Query.SetText(st.Buf.Slice(sel.Range()))
	}
	st.Find.OpenBar(gtx)
	st.Find.OwnCount = true
	st.replaceWith.SingleLine, st.replaceWith.Submit = true, true
	st.Matches, st.seek = nil, true
}

func (v *EditorPane) refreshMatches(u *CodeView, st *EditorState) {
	f := &st.Find
	q := f.Query.Text()
	opts := u.FindOpts()
	if q == f.Last && opts == f.LastOpts && st.matchVer == st.Buf.Version() && (st.Matches != nil || q == "") {
		return
	}
	asked := q != f.Last || opts != f.LastOpts || st.seek
	st.seek = false
	f.Last, f.LastOpts = q, opts
	st.matchVer = st.Buf.Version()
	if st.Matches = st.Matches[:0]; st.Matches == nil {
		st.Matches = []editorMatch{}
	}
	f.Err = ""
	if q == "" {
		f.Finder = nil
		return
	}
	fd, err := findview.CompileFind(q, opts)
	if err != nil {
		f.Err = err.Error()
		f.Finder = nil
		return
	}
	f.Finder = fd
	for i := range st.Buf.LineCount() {
		for _, m := range fd.Line(st.Buf.Line(i)) {
			st.Matches = append(st.Matches, editorMatch{r: buffer.Range{Start: buffer.Pos{Line: i, Col: m.Start}, End: buffer.Pos{Line: i, Col: m.End}}})
		}
	}
	f.Cur = 0
	c := st.Caret()
	for i, m := range st.Matches {
		if !m.r.Start.Less(c) {
			f.Cur = i
			break
		}
	}
	if asked && len(st.Matches) > 0 {
		v.showMatch(st, f.Cur)
	}
}

func (v *EditorPane) showMatch(st *EditorState, i int) {
	if i < 0 || i >= len(st.Matches) {
		return
	}
	m := st.Matches[i]
	st.Sels = []buffer.Selection{{Anchor: m.r.Start, Head: m.r.End, Goal: -1}}
	st.Primary = 0
	st.PendingReveal = true
	if st.liveOn() {
		st.live.jump(false)
		return
	}
	st.revealInDoc(m.r.Start.Line + 1)
}

func (v *EditorPane) stepFind(u *CodeView, gtx layout.Context, st *EditorState, by int) {
	if st.Buf == nil {
		return
	}
	if !st.Find.Open {
		st.Find.OpenBar(gtx)
		st.Find.OwnCount = true
	}
	v.refreshMatches(u, st)
	n := len(st.Matches)
	if n == 0 {
		return
	}
	st.Find.Cur = ((st.Find.Cur+by)%n + n) % n
	v.showMatch(st, st.Find.Cur)
}

func (v *EditorPane) replaceCurrent(u *CodeView, gtx layout.Context, st *EditorState) {
	v.refreshMatches(u, st)
	if len(st.Matches) == 0 || st.Find.Cur >= len(st.Matches) {
		return
	}
	m := st.Matches[st.Find.Cur]
	st.Sels = []buffer.Selection{{Anchor: m.r.Start, Head: m.r.End, Goal: -1}}
	st.Primary = 0
	v.applyEdits(u, st, []buffer.Edit{{Range: m.r, Text: st.replaceWith.Text()}}, buffer.KindOther, gtx.Now)
	end := buffer.MapPos(m.r.End, []buffer.Edit{{Range: m.r, Text: st.replaceWith.Text()}}, buffer.Left)
	st.SetCaret(end)
	st.Buf.SetSelectionsAfter(st.Sels)
	st.Matches, st.seek = nil, true
	v.refreshMatches(u, st)
}

func (v *EditorPane) replaceAll(u *CodeView, gtx layout.Context, st *EditorState) {
	v.refreshMatches(u, st)
	if len(st.Matches) == 0 {
		return
	}
	edits := make([]buffer.Edit, len(st.Matches))
	for i, m := range st.Matches {
		edits[i] = buffer.Edit{Range: m.r, Text: st.replaceWith.Text()}
	}
	c := st.Caret()
	v.applyEdits(u, st, edits, buffer.KindOther, gtx.Now)
	st.SetCaret(buffer.MapPos(c, edits, buffer.Left))
	st.Buf.SetSelectionsAfter(st.Sels)
	st.Matches, st.seek = nil, true
}

func (v *EditorPane) layoutFindBar(u *CodeView, gtx layout.Context, st *EditorState) layout.Dimensions {
	f := &st.Find
	if !f.Open {
		return layout.Dimensions{}
	}
	if st.Buf == nil {
		return layout.Dimensions{}
	}
	for {
		ev, ok := gtx.Event(
			key.Filter{Focus: &f.Query, Name: key.NameReturn, Optional: key.ModShift},
			key.Filter{Focus: &f.Query, Name: key.NameEscape},
			key.Filter{Focus: &st.replaceWith, Name: key.NameReturn, Optional: key.ModShift | keymap.Shortcut()},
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
			f.Open = false
			st.Matches = nil
			gtx.Execute(key.FocusCmd{Tag: &st.Tag})
			return layout.Dimensions{}
		case key.NameReturn:
			if gtx.Focused(&st.replaceWith) {
				if e.Modifiers.Contain(keymap.Shortcut()) {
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
	if st.Rendered {
		st.replace = false
	}
	step, changed, closed := u.FindBarInput(gtx, f)
	if closed {
		st.Matches = nil
		gtx.Execute(key.FocusCmd{Tag: &st.Tag})
		return layout.Dimensions{}
	}
	if changed {
		st.Matches = nil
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
	n := len(st.Matches)
	count := "0 results"
	switch {
	case f.Err != "":
		count = "bad pattern"
	case n > 0:
		count = fmt.Sprintf("%d of %d results", f.Cur+1, n)
	}
	bar := func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				ic := u.Icons().Collapsed
				if st.replace {
					ic = u.Icons().Expanded
				}
				if st.Rendered {
					return layout.Dimensions{Size: image.Pt(gtx.Dp(22), 0)}
				}
				return u.IconButton(gtx, &st.toggleReplace, "editor-find:replace-toggle", ic, false, 22)
			}),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return u.LayoutFindBar(gtx, f, "editor-find", "Search")
			}),
			kit.Hspace(theme.Pad),
			layout.Rigid(kit.LabelledBox("editor-find:count", u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, count).Layout)),
			kit.Hspace(theme.Pad),
		)
	}
	if !st.replace {
		return u.Surface(gtx, 0, bar)
	}
	return u.Surface(gtx, 0, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(bar),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 30, Right: theme.PadSmall, Top: 2, Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							return u.fieldBox(gtx, &st.replaceWith, "editor-find:replace", "Replace")
						}),
						kit.Hspace(theme.Pad),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.Button(gtx, &st.replaceBtn, "editor-find:replace-one", "Replace", false)
						}),
						kit.Hspace(theme.PadSmall),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.Button(gtx, &st.replaceAllBtn, "editor-find:replace-all", "Replace all", false)
						}),
					)
				})
			}),
		)
	})
}

func (u *CodeView) fieldBox(gtx layout.Context, ed *widget.Editor, id, hint string) layout.Dimensions {
	return layout.Background{}.Layout(gtx,
		func(gtx layout.Context) layout.Dimensions {
			size := gtx.Constraints.Min
			u.FieldFace(gtx, size, theme.BorderLight)
			return layout.Dimensions{Size: size}
		},
		func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: theme.Pad, Right: theme.Pad, Top: 4, Bottom: 4}.Layout(gtx, u.Area("field:"+id, func(gtx layout.Context) layout.Dimensions {
				return u.Editor(ed, hint).Layout(gtx)
			}))
		},
	)
}

func (st *EditorState) PositionText() string {
	c := st.Caret()
	extra := ""
	if len(st.Sels) > 1 {
		extra = fmt.Sprintf(" · %d carets", len(st.Sels))
	} else if r := st.Sels[min(st.Primary, len(st.Sels)-1)].Range(); !r.Empty() {
		if n := r.End.Line - r.Start.Line + 1; n > 1 {
			extra = fmt.Sprintf(" · %d lines", n)
		}
	}
	return fmt.Sprintf("%d:%d%s", c.Line+1, c.Col+1, extra)
}
