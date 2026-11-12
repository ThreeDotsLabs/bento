package ui

import (
	"image"
	"path"
	"strings"
	"unicode/utf8"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/newfile"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type newWhat int

const (
	newKind newWhat = iota
	newByName
	newDir
	newScratch
)

type newRow struct {
	what newWhat
	kind newfile.Kind
	rule bool
}

func (r newRow) id() string {
	switch r.what {
	case newKind:
		return "kind:" + r.kind.Ext
	case newByName:
		return "file"
	case newDir:
		return "dir"
	}
	return "scratch"
}

func (r newRow) label() string {
	switch r.what {
	case newKind:
		return r.kind.Label
	case newByName:
		return "File by Name…"
	case newDir:
		return "Directory"
	}
	return "Scratch File"
}

func (r newRow) icon() string {
	switch r.what {
	case newKind:
		return "x" + r.kind.Ext
	case newDir:
		return iconDir
	}
	return "x"
}

type newFileState struct {
	wt        core.ID
	dir       string
	area      focusArea
	kinds     []newfile.Kind
	exts      []string
	rows      []newRow
	row       newRow
	tpls      []newfile.Template
	tpl       int
	tplClicks []widget.Clickable
}

type newMemo struct {
	wt      core.ID
	dir     string
	version uint64
	kinds   []newfile.Kind
	exts    []string
	ok      bool
}

func (u *UI) newState(area focusArea, wt core.ID, dir string) *newFileState {
	st := &newFileState{wt: wt, dir: dir, area: area}
	if u.editorSrc == nil {
		return st
	}
	paths, version, ok := u.editorSrc.FileList(wt)
	if !ok {
		return st
	}
	m := &u.newMemo
	if !m.ok || m.wt != wt || m.dir != dir || m.version != version {
		*m = newMemo{wt: wt, dir: dir, version: version, ok: true,
			kinds: newfile.Kinds(paths, dir),
			exts:  append(newfile.Extensions(paths), newfile.Common...)}
	}
	st.kinds, st.exts = m.kinds, m.exts
	return st
}

func (st *newFileState) allRows() []newRow {
	rows := make([]newRow, 0, len(st.kinds)+4)
	for _, k := range st.kinds {
		rows = append(rows, newRow{what: newKind, kind: k})
	}
	if len(rows) > 0 {
		rows = append(rows, newRow{rule: true})
	}
	return append(rows, newRow{what: newByName}, newRow{what: newDir}, newRow{what: newScratch})
}

func (st *newFileState) filtered(q string) []newRow {
	q = strings.ToLower(strings.TrimSpace(q))
	if q == "" {
		return st.allRows()
	}
	var rows []newRow
	for _, r := range st.allRows() {
		if !r.rule && strings.HasPrefix(strings.ToLower(r.label()), q) {
			rows = append(rows, r)
		}
	}
	return rows
}

func (u *UI) newDirTitle(st *newFileState) string {
	if st.dir != "" {
		return st.dir + "/"
	}
	for _, sp := range u.state.Spaces {
		for _, w := range sp.Worktrees {
			if w.ID == st.wt {
				return w.DisplayName()
			}
		}
	}
	return "the worktree"
}

func (u *UI) newTarget() (focusArea, core.ID, string, bool) {
	switch u.focusArea {
	case areaFiles:
		active, ok := u.dockWorktree()
		if !ok {
			return 0, "", "", false
		}
		if wt, p, cut := strings.Cut(u.filesSelFile, "\x00"); cut && core.ID(wt) == active.ID && p != "" {
			return areaFiles, active.ID, u.pasteDir(active.ID, p), true
		}
		return areaFiles, active.ID, "", true
	case areaSpaces:
		if wt, p, cut := strings.Cut(u.spacesSelFile, "\x00"); cut && p != "" && !isHiddenSel(u.spacesSelFile) {
			return areaSpaces, core.ID(wt), u.pasteDir(core.ID(wt), p), true
		}
	}
	return 0, "", "", false
}

func (u *UI) newInTree() bool {
	area, wt, dir, ok := u.newTarget()
	if ok {
		u.openNewList(area, wt, dir)
	}
	return ok
}

func (u *UI) openNewList(area focusArea, wt core.ID, dir string) {
	st := u.newState(area, wt, dir)
	st.rows = st.allRows()
	u.popup = popupState{kind: popupNew, newf: st}
	u.popup.query.SingleLine, u.popup.query.Submit = true, true
}

func (u *UI) openNewName(st *newFileState, row newRow, text string) {
	if row.what == newScratch {
		u.newScratchFile()
		return
	}
	st.row, st.tpl, st.tpls = row, 0, nil
	if row.what == newKind {
		st.tpls = newfile.Templates(row.kind.Ext)
	}
	st.tplClicks = make([]widget.Clickable, len(st.tpls))
	u.popup = popupState{kind: popupNewName, newf: st}
	u.popup.query.SingleLine, u.popup.query.Submit = true, true
	if text != "" {
		u.popup.query.SetText(text)
		n := utf8.RuneCountInString(text)
		u.popup.query.SetCaret(n, n)
	}
}

func (u *UI) newMenuItem(area focusArea, wt core.ID, dir string) menuItem {
	st := u.newState(area, wt, dir)
	var sub []menuItem
	for _, r := range st.allRows() {
		if r.rule {
			sub = append(sub, separator())
			continue
		}
		it := menuItem{id: "new-" + r.id(), label: r.label(), icon: r.icon(), action: func() { u.openNewName(u.newState(area, wt, dir), r, "") }}
		switch r.what {
		case newByName:
			it.hint = "name.ext"
		case newScratch:
			it.hint = u.hint(keymap.NewScratch)
		}
		sub = append(sub, it)
	}
	return menuItem{id: "tree-new", label: "New", sub: sub}
}

func areaOfHost(host string) focusArea {
	if host == "window-" {
		return areaFiles
	}
	return areaSpaces
}

func (u *UI) layoutNewList(gtx layout.Context) {
	p := &u.popup
	st := p.newf
	if !p.focused {
		p.focused = true
		gtx.Execute(key.FocusCmd{Tag: &p.query})
	}
	pickable := func(i int) bool { return i >= 0 && i < len(st.rows) && !st.rows[i].rule }
	step := func(delta int) {
		n := len(st.rows)
		for i := 1; i <= n; i++ {
			if next := ((p.selected+delta*i)%n + n) % n; pickable(next) {
				p.selected = next
				return
			}
		}
	}
	pick := func() {
		text := strings.TrimSpace(p.query.Text())
		switch {
		case pickable(p.selected):
			u.openNewName(st, st.rows[p.selected], "")
		case text != "":
			st.row = newRow{what: newByName}
			if c := u.checkNew(st, text); c.create {
				u.commitNew(gtx, st, c)
			} else {
				u.openNewName(st, st.row, text)
			}
		}
	}
	for {
		ev, ok := gtx.Event(
			key.Filter{Focus: &p.query, Name: key.NameUpArrow},
			key.Filter{Focus: &p.query, Name: key.NameDownArrow},
			key.Filter{Focus: &p.query, Name: key.NameReturn},
			key.Filter{Focus: &p.query, Name: key.NameEscape},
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
			u.escape()
			return
		case key.NameDownArrow:
			step(1)
		case key.NameUpArrow:
			step(-1)
		case key.NameReturn:
			pick()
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
			st.rows = st.filtered(p.query.Text())
			p.selected = 0
		case widget.SubmitEvent:
			pick()
			return
		}
	}
	for len(p.clicks) < len(st.rows) {
		p.clicks = append(p.clicks, widget.Clickable{})
	}
	for i := range st.rows {
		if pickable(i) && p.clicks[i].Clicked(gtx) {
			p.selected = i
			pick()
			return
		}
	}
	u.overlay(gtx, layout.N, 120, 340, "popup:new", func(gtx layout.Context) layout.Dimensions {
		defer clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops).Pop()
		event.Op(gtx.Ops, &p.tag)
		children := []layout.FlexChild{
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 12, Right: 12, Top: 10, Bottom: 6}.Layout(gtx,
					u.label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, "New in "+u.newDirTitle(st)).Layout)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 12, Right: 12, Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.inputBox(gtx, theme.BorderLight, theme.Bg, u.area("field:new", func(gtx layout.Context) layout.Dimensions {
						return u.editor(&p.query, "Kind, or a file name").Layout(gtx)
					}))
				})
			}),
		}
		for i, r := range st.rows {
			if r.rule {
				children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Top: theme.PadSmall, Bottom: theme.PadSmall}.Layout(gtx, hline(theme.BorderLight))
				}))
				continue
			}
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.newListRow(gtx, &p.clicks[i], "new:"+r.id(), r.icon(), r.label(), u.newRowDetail(r), i == p.selected)
			}))
		}
		if len(st.rows) == 0 {
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 12, Right: 12, Top: 4, Bottom: 4}.Layout(gtx,
					labelledBox("new:by-name", u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "↩ creates a file with this name").Layout))
			}))
		}
		children = append(children,
			vspace(4),
			layout.Rigid(hline(theme.BorderLight)),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 12, Right: 12, Top: 6, Bottom: 6}.Layout(gtx,
					u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "type to filter · ↑↓ · ↩ next · Esc closes").Layout)
			}),
		)
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	})
}

func (u *UI) newRowDetail(r newRow) string {
	switch r.what {
	case newByName:
		return "name.ext"
	case newScratch:
		return u.hint(keymap.NewScratch)
	case newDir:
		return ""
	}
	switch r.kind.Tier {
	case newfile.Here:
		return r.kind.Ext + " · in this directory"
	case newfile.Near:
		return r.kind.Ext + " · nearby"
	}
	return r.kind.Ext
}

func (u *UI) newListRow(gtx layout.Context, c *widget.Clickable, id, icon, label, detail string, selected bool) layout.Dimensions {
	return u.clickRow(gtx, c, id, selected, theme.MenuRowHeight, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: 12, Right: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(u.newIcon(id, icon)),
				hspace(theme.Pad),
				layout.Rigid(u.label(theme.FontUI, theme.TextSize, theme.Text, label).Layout),
				layout.Flexed(1, layout.Spacer{}.Layout),
				layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, detail).Layout),
			)
		})
	})
}

func (u *UI) newIcon(id, icon string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		if icon == iconDir {
			return smallIconColour(gtx, u.icons.folder, theme.IconInline, theme.TextDim)
		}
		return u.fileIcon(id, icon, theme.IconInline)(gtx)
	}
}

type newCheck struct {
	path         string
	note, err    string
	create, open bool
}

func (u *UI) checkNew(st *newFileState, typed string) newCheck {
	req := newfile.Request{Dir: st.dir, Typed: typed, IsDir: st.row.what == newDir}
	if st.row.what == newKind {
		req.Ext = st.row.kind.Ext
		req.Test = st.tpl < len(st.tpls) && st.tpls[st.tpl].ID == newfile.GoTest
	}
	p, err := req.Path()
	switch {
	case err == newfile.ErrEmpty:
		return newCheck{}
	case err != nil:
		return newCheck{err: err.Error()}
	}
	c := newCheck{path: p}
	t, ok := u.fileTreeOf(st.wt)
	if !ok {
		c.create, c.note = true, "Creates "+p
		return c
	}
	var missing []string
	for d := path.Dir(p); d != "."; d = path.Dir(d) {
		switch {
		case t.files[d]:
			c.err = path.Base(d) + " is a file, not a directory"
			return c
		case !t.dirs[d]:
			missing = append(missing, d)
		}
	}
	name := path.Base(p)
	switch {
	case req.IsDir && t.dirs[p]:
		c.open, c.err = true, name+" already exists · ↩ selects it"
		return c
	case req.IsDir && t.files[p]:
		c.err = name + " is a file"
		return c
	case !req.IsDir && t.files[p]:
		c.open, c.err = true, name+" already exists · ↩ opens it"
		return c
	case !req.IsDir && t.dirs[p]:
		c.err = name + " is a directory"
		return c
	}
	c.create = true
	c.note = "Creates " + p
	if req.IsDir {
		c.note += "/"
	}
	switch n := len(missing); {
	case n == 1:
		c.note += " · new directory " + path.Base(missing[0]) + "/"
	case n > 1:
		top := missing[n-1]
		c.note += " · new directories " + path.Base(top) + strings.TrimPrefix(missing[0], top) + "/"
	}
	return c
}

func (u *UI) commitNew(gtx layout.Context, st *newFileState, c newCheck) {
	if !c.create && !c.open {
		return
	}
	isDir := st.row.what == newDir
	if c.create {
		tpl := ""
		if st.row.what == newKind && st.tpl < len(st.tpls) {
			tpl = st.tpls[st.tpl].ID
		}
		u.sink.Push(core.CreateFile{WorktreeID: st.wt, Path: c.path, Dir: isDir, Template: tpl})
	} else if !isDir {
		u.sink.Push(core.OpenFile{WorktreeID: st.wt, Path: c.path, Pin: true})
	}
	for d := path.Dir(c.path); d != "."; d = path.Dir(d) {
		u.dirOpen.set(dirKey(st.wt, d), true)
	}
	sel := &u.filesSelFile
	if st.area == areaSpaces {
		sel = &u.spacesSelFile
	}
	*sel = dirKey(st.wt, c.path)
	u.files.scrollTo = true
	u.popup = popupState{}
	if isDir {
		u.dirOpen.set(dirKey(st.wt, c.path), true)
		u.focusToolWindow(gtx, windowOfArea(st.area))
		return
	}
	u.focusArea = areaPane
	u.refocus = true
}

func (u *UI) layoutNewName(gtx layout.Context) {
	p := &u.popup
	st := p.newf
	if !p.focused {
		p.focused = true
		gtx.Execute(key.FocusCmd{Tag: &p.query})
	}
	byName := st.row.what == newByName
	ghost := func() string {
		typed := p.query.Text()
		if start, end := p.query.Selection(); !byName || start != end || start != utf8.RuneCountInString(typed) {
			return ""
		}
		return newfile.Complete(typed, st.exts)
	}
	for {
		ev, ok := gtx.Event(
			key.Filter{Focus: &p.query, Name: key.NameUpArrow},
			key.Filter{Focus: &p.query, Name: key.NameDownArrow},
			key.Filter{Focus: &p.query, Name: key.NameTab},
			key.Filter{Focus: &p.query, Name: key.NameEscape},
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
			u.escape()
			return
		case key.NameDownArrow:
			if n := len(st.tpls); n > 0 {
				st.tpl = (st.tpl + 1) % n
			}
		case key.NameUpArrow:
			if n := len(st.tpls); n > 0 {
				st.tpl = (st.tpl - 1 + n) % n
			}
		case key.NameTab:
			if g := ghost(); g != "" {
				text := p.query.Text() + g
				p.query.SetText(text)
				n := utf8.RuneCountInString(text)
				p.query.SetCaret(n, n)
			}
		}
	}
	submit := false
	for {
		ev, ok := p.query.Update(gtx)
		if !ok {
			break
		}
		if _, ok := ev.(widget.SubmitEvent); ok {
			submit = true
		}
	}
	for i := range st.tplClicks {
		if st.tplClicks[i].Clicked(gtx) {
			st.tpl, submit = i, true
		}
	}
	typed, rest := p.query.Text(), ghost()
	c := u.checkNew(st, typed)
	if submit {
		if c.create || c.open {
			u.commitNew(gtx, st, c)
			return
		}
	}

	title, hint := "New File", "name.ext, Makefile, dir/name.ext"
	switch st.row.what {
	case newKind:
		title, hint = "New "+st.row.kind.Label, "Name"
	case newDir:
		title, hint = "New Directory", "Name"
	}
	icon := st.row.icon()
	if byName && c.path != "" {
		icon = c.path
	}
	lang := ""
	if byName && c.path != "" {
		if l := languageName(c.path); l != "Plain text" || path.Ext(c.path) != "" {
			lang = l
		}
	}
	border := theme.Accent
	if c.err != "" {
		border = theme.Danger
	}
	u.overlay(gtx, layout.N, 120, 400, "popup:new-name", func(gtx layout.Context) layout.Dimensions {
		defer clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops).Pop()
		event.Op(gtx.Ops, &p.tag)
		children := []layout.FlexChild{
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: 12, Bottom: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Constraints.Max.X
					return layout.Center.Layout(gtx, labelledBox("new-name:title", u.label(theme.FontUIMedium, theme.TextSize, theme.Text, title).Layout))
				})
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 12, Right: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.inputBox(gtx, border, theme.Bg, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(u.newIcon("new-name", icon)),
							hspace(theme.PadSmall+2),
							layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
								return u.newNameField(gtx, &p.query, hint, typed, rest)
							}),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								if lang == "" {
									return layout.Dimensions{}
								}
								return layout.Inset{Left: theme.Pad}.Layout(gtx, labelledBox("new-name:language", u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, lang).Layout))
							}),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								if rest == "" {
									return layout.Dimensions{}
								}
								return layout.Inset{Left: theme.Pad}.Layout(gtx, u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Tab").Layout)
							}),
						)
					})
				})
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				text, colour, id := c.note, theme.TextDim, "new-name:path"
				if c.err != "" {
					text, colour, id = c.err, theme.Danger, "new-name:error"
				}
				if text == "" {
					return layout.Spacer{Height: 10}.Layout(gtx)
				}
				l := u.label(theme.FontUI, theme.TextSizeSmall, colour, text)
				l.MaxLines = 1
				return layout.Inset{Left: 12, Right: 12, Top: 6, Bottom: 10}.Layout(gtx, labelledBox(id, l.Layout))
			}),
		}
		if len(st.tpls) > 0 {
			children = append(children, layout.Rigid(hline(theme.BorderLight)), vspace(4))
			for i, tpl := range st.tpls {
				children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.newListRow(gtx, &st.tplClicks[i], "new-tpl:"+tpl.Label, icon, tpl.Label, tpl.Detail, i == st.tpl)
				}))
			}
			children = append(children, vspace(4))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	})
}

func (u *UI) newNameField(gtx layout.Context, ed *widget.Editor, hint, typed, ghost string) layout.Dimensions {
	dims := u.area("field:new-name", func(gtx layout.Context) layout.Dimensions {
		return u.editor(ed, hint).Layout(gtx)
	})(gtx)
	if ghost == "" {
		return dims
	}
	measure := gtx
	measure.Constraints = layout.Constraints{Max: image.Pt(1<<20, dims.Size.Y)}
	m := op.Record(gtx.Ops)
	w := material.Label(u.th.Theme, u.th.TextSize, typed).Layout(measure).Size.X
	m.Stop()
	w += gtx.Dp(2)
	if w >= dims.Size.X {
		return dims
	}
	defer op.Offset(image.Pt(w, 0)).Push(gtx.Ops).Pop()
	g := material.Label(u.th.Theme, u.th.TextSize, ghost)
	g.Color = theme.TextFaint
	g.MaxLines = 1
	ggtx := gtx
	ggtx.Constraints = layout.Constraints{Max: image.Pt(dims.Size.X-w, dims.Size.Y)}
	labelledBox("new-name:ghost", g.Layout)(ggtx)
	return dims
}
