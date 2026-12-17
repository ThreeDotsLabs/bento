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

	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/newfile"
	"github.com/ThreeDotsLabs/bento/internal/ui/codeview"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
	"github.com/ThreeDotsLabs/bento/internal/ui/windowview"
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
		return "Folder"
	}
	return "Scratch File"
}

func (r newRow) icon() string {
	switch r.what {
	case newKind:
		return "x" + r.kind.Ext
	case newDir:
		return menus.IconDir
	}
	return "x"
}

type newFileState struct {
	wt        core.ID
	dir       string
	area      uiview.FocusArea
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

func (u *UI) newState(area uiview.FocusArea, wt core.ID, dir string) *newFileState {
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

func (u *UI) newTarget() (uiview.FocusArea, core.ID, string, bool) {
	switch u.focusArea {
	case uiview.AreaFiles:
		active, ok := u.DockWorktree()
		if !ok {
			return 0, "", "", false
		}
		if wt, p, cut := strings.Cut(u.FilesSelFile, "\x00"); cut && core.ID(wt) == active.ID && p != "" {
			return uiview.AreaFiles, active.ID, u.PasteDir(active.ID, p), true
		}
		return uiview.AreaFiles, active.ID, "", true
	case uiview.AreaSpaces:
		if wt, p, cut := strings.Cut(u.SpacesSelFile, "\x00"); cut && p != "" && !windowview.IsHiddenSel(u.SpacesSelFile) {
			return uiview.AreaSpaces, core.ID(wt), u.PasteDir(core.ID(wt), p), true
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

func (u *UI) openNewList(area uiview.FocusArea, wt core.ID, dir string) {
	st := u.newState(area, wt, dir)
	st.rows = st.allRows()
	u.popup = popupState{PopupList: uiview.PopupList{Kind: uiview.PopupNew}, newf: st}
	u.popup.Query.SingleLine, u.popup.Query.Submit = true, true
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
	u.popup = popupState{PopupList: uiview.PopupList{Kind: uiview.PopupNewName}, newf: st}
	u.popup.Query.SingleLine, u.popup.Query.Submit = true, true
	if text != "" {
		u.popup.Query.SetText(text)
		n := utf8.RuneCountInString(text)
		u.popup.Query.SetCaret(n, n)
	}
}

func (u *UI) NewMenuItem(area uiview.FocusArea, wt core.ID, dir string) menus.MenuItem {
	st := u.newState(area, wt, dir)
	var sub []menus.MenuItem
	for _, r := range st.allRows() {
		if r.what == newDir {
			continue
		}
		if r.rule {
			sub = append(sub, menus.Separator())
			continue
		}
		it := menus.MenuItem{Id: "new-" + r.id(), Label: r.label(), Icon: r.icon(), Action: func() { u.openNewName(u.newState(area, wt, dir), r, "") }}
		switch r.what {
		case newByName:
			it.Hint = "name.ext"
		case newScratch:
			it.Hint = u.Hint(keymap.NewScratch)
		}
		sub = append(sub, it)
	}
	return menus.MenuItem{Id: "tree-new", Label: "New", Sub: sub}
}

func (u *UI) NewFolderMenuItem(area uiview.FocusArea, wt core.ID, dir string) menus.MenuItem {
	return menus.MenuItem{Id: "tree-new-folder", Label: "New Folder…", Icon: menus.IconDir, Action: func() {
		u.openNewName(u.newState(area, wt, dir), newRow{what: newDir}, "")
	}}
}

func (u *UI) layoutNewList(gtx layout.Context) {
	p := &u.popup
	st := p.newf
	if !p.Focused {
		p.Focused = true
		gtx.Execute(key.FocusCmd{Tag: &p.Query})
	}
	pickable := func(i int) bool { return i >= 0 && i < len(st.rows) && !st.rows[i].rule }
	step := func(delta int) {
		n := len(st.rows)
		for i := 1; i <= n; i++ {
			if next := ((p.Selected+delta*i)%n + n) % n; pickable(next) {
				p.Selected = next
				return
			}
		}
	}
	pick := func() {
		text := strings.TrimSpace(p.Query.Text())
		switch {
		case pickable(p.Selected):
			u.openNewName(st, st.rows[p.Selected], "")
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
			key.Filter{Focus: &p.Query, Name: key.NameUpArrow},
			key.Filter{Focus: &p.Query, Name: key.NameDownArrow},
			key.Filter{Focus: &p.Query, Name: key.NameReturn},
			key.Filter{Focus: &p.Query, Name: key.NameEscape},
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
			u.Escape()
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
		ev, ok := p.Query.Update(gtx)
		if !ok {
			break
		}
		switch ev.(type) {
		case widget.ChangeEvent:
			st.rows = st.filtered(p.Query.Text())
			p.Selected = 0
		case widget.SubmitEvent:
			pick()
			return
		}
	}
	for len(p.Clicks) < len(st.rows) {
		p.Clicks = append(p.Clicks, widget.Clickable{})
	}
	for i := range st.rows {
		if pickable(i) && p.Clicks[i].Clicked(gtx) {
			p.Selected = i
			pick()
			return
		}
	}
	u.Overlay(gtx, layout.N, 120, 340, "popup:new", func(gtx layout.Context) layout.Dimensions {
		defer clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops).Pop()
		event.Op(gtx.Ops, &p.Tag)
		children := []layout.FlexChild{
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 12, Right: 12, Top: 10, Bottom: 6}.Layout(gtx,
					u.Label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, "New in "+u.newDirTitle(st)).Layout)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 12, Right: 12, Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.InputBox(gtx, theme.BorderLight, u.Area("field:new", func(gtx layout.Context) layout.Dimensions {
						return u.Editor(&p.Query, "Kind, or a file name").Layout(gtx)
					}))
				})
			}),
		}
		for i, r := range st.rows {
			if r.rule {
				children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Top: theme.PadSmall, Bottom: theme.PadSmall}.Layout(gtx, kit.Hline(theme.BorderLight))
				}))
				continue
			}
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.newListRow(gtx, &p.Clicks[i], "new:"+r.id(), r.icon(), r.label(), u.newRowDetail(r), i == p.Selected)
			}))
		}
		if len(st.rows) == 0 {
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 12, Right: 12, Top: 4, Bottom: 4}.Layout(gtx,
					kit.LabelledBox("new:by-name", u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, keymap.Spell("↩ creates a file with this name")).Layout))
			}))
		}
		children = append(children,
			kit.Vspace(4),
			layout.Rigid(kit.Hline(theme.BorderLight)),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 12, Right: 12, Top: 6, Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.FootKeysOf(gtx, "new", []kit.FootKey{kit.FootKeyOf("next", "Next", key.NameReturn)})
				})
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
		return u.Hint(keymap.NewScratch)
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
	return u.ClickRow(gtx, c, id, selected, theme.MenuRowHeight, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: 12, Right: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(u.newIcon(id, icon)),
				kit.Hspace(theme.Pad),
				layout.Rigid(u.Label(theme.FontUI, theme.TextSize, theme.Text, label).Layout),
				layout.Flexed(1, layout.Spacer{}.Layout),
				layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, detail).Layout),
			)
		})
	})
}

func (u *UI) newIcon(id, icon string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		if icon == menus.IconDir {
			return kit.SmallIconColour(gtx, u.icons.Folder, theme.IconInline, theme.TextDim)
		}
		return u.FileIcon(id, icon, theme.IconInline)(gtx)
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
	t, ok := u.FileTreeOf(st.wt)
	if !ok {
		c.create, c.note = true, "Creates "+p
		return c
	}
	var missing []string
	for d := path.Dir(p); d != "."; d = path.Dir(d) {
		switch {
		case t.Files[d]:
			c.err = path.Base(d) + " is a file, not a directory"
			return c
		case !t.Dirs[d]:
			missing = append(missing, d)
		}
	}
	name := path.Base(p)
	switch {
	case req.IsDir && t.Dirs[p]:
		c.open, c.err = true, name+keymap.Spell(" already exists · ↩ selects it")
		return c
	case req.IsDir && t.Files[p]:
		c.err = name + " is a file"
		return c
	case !req.IsDir && t.Files[p]:
		c.open, c.err = true, name+keymap.Spell(" already exists · ↩ opens it")
		return c
	case !req.IsDir && t.Dirs[p]:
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
		if !isDir {
			u.CountUse(func(c *reportpb.Usage) { c.Editor.FileCreatedInTree++ })
		}
		u.sink.Push(core.CreateFile{WorktreeID: st.wt, Path: c.path, Dir: isDir, Template: tpl})
	} else if !isDir {
		u.sink.Push(core.OpenFile{WorktreeID: st.wt, Path: c.path, Pin: true})
	}
	for d := path.Dir(c.path); d != "."; d = path.Dir(d) {
		u.DirOpen.Set(uiview.DirKey(st.wt, d), true)
	}
	sel := &u.FilesSelFile
	if st.area == uiview.AreaSpaces {
		sel = &u.SpacesSelFile
	}
	*sel = uiview.DirKey(st.wt, c.path)
	u.files.scrollTo = true
	u.popup = popupState{}
	if isDir {
		u.DirOpen.Set(uiview.DirKey(st.wt, c.path), true)
		u.FocusToolWindow(gtx, windowOfArea(st.area))
		return
	}
	u.focusArea = uiview.AreaPane
	u.askRefocus()
}

func (u *UI) layoutNewName(gtx layout.Context) {
	p := &u.popup
	st := p.newf
	if !p.Focused {
		p.Focused = true
		gtx.Execute(key.FocusCmd{Tag: &p.Query})
	}
	byName := st.row.what == newByName
	ghost := func() string {
		typed := p.Query.Text()
		if start, end := p.Query.Selection(); !byName || start != end || start != utf8.RuneCountInString(typed) {
			return ""
		}
		return newfile.Complete(typed, st.exts)
	}
	for {
		ev, ok := gtx.Event(
			key.Filter{Focus: &p.Query, Name: key.NameUpArrow},
			key.Filter{Focus: &p.Query, Name: key.NameDownArrow},
			key.Filter{Focus: &p.Query, Name: key.NameTab},
			key.Filter{Focus: &p.Query, Name: key.NameEscape},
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
			u.Escape()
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
				text := p.Query.Text() + g
				p.Query.SetText(text)
				n := utf8.RuneCountInString(text)
				p.Query.SetCaret(n, n)
			}
		}
	}
	submit := false
	for {
		ev, ok := p.Query.Update(gtx)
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
	typed, rest := p.Query.Text(), ghost()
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
		title, hint = "New Folder", "Name"
	}
	icon := st.row.icon()
	if byName && c.path != "" {
		icon = c.path
	}
	lang := ""
	if byName && c.path != "" {
		if l := codeview.LanguageName(c.path); l != "Plain text" || path.Ext(c.path) != "" {
			lang = l
		}
	}
	border := theme.Accent
	if c.err != "" {
		border = theme.Danger
	}
	u.Overlay(gtx, layout.N, 120, 400, "popup:new-name", func(gtx layout.Context) layout.Dimensions {
		defer clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops).Pop()
		event.Op(gtx.Ops, &p.Tag)
		children := []layout.FlexChild{
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: 12, Bottom: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Constraints.Max.X
					return layout.Center.Layout(gtx, kit.LabelledBox("new-name:title", u.Label(theme.FontUIMedium, theme.TextSize, theme.Text, title).Layout))
				})
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 12, Right: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.InputBox(gtx, border, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(u.newIcon("new-name", icon)),
							kit.Hspace(theme.PadSmall+2),
							layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
								return u.newNameField(gtx, &p.Query, hint, typed, rest)
							}),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								if lang == "" {
									return layout.Dimensions{}
								}
								return layout.Inset{Left: theme.Pad}.Layout(gtx, kit.LabelledBox("new-name:language", u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, lang).Layout))
							}),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								if rest == "" {
									return layout.Dimensions{}
								}
								return layout.Inset{Left: theme.Pad}.Layout(gtx, u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Tab").Layout)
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
				l := u.Label(theme.FontUI, theme.TextSizeSmall, colour, text)
				l.MaxLines = 1
				return layout.Inset{Left: 12, Right: 12, Top: 6, Bottom: 10}.Layout(gtx, kit.LabelledBox(id, l.Layout))
			}),
		}
		if len(st.tpls) > 0 {
			children = append(children, layout.Rigid(kit.Hline(theme.BorderLight)), kit.Vspace(4))
			for i, tpl := range st.tpls {
				children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.newListRow(gtx, &st.tplClicks[i], "new-tpl:"+tpl.Label, icon, tpl.Label, tpl.Detail, i == st.tpl)
				}))
			}
			children = append(children, kit.Vspace(4))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	})
}

func (u *UI) newNameField(gtx layout.Context, ed *widget.Editor, hint, typed, ghost string) layout.Dimensions {
	dims := u.Area("field:new-name", func(gtx layout.Context) layout.Dimensions {
		return u.Editor(ed, hint).Layout(gtx)
	})(gtx)
	if ghost == "" {
		return dims
	}
	measure := gtx
	measure.Constraints = layout.Constraints{Max: image.Pt(1<<20, dims.Size.Y)}
	m := op.Record(gtx.Ops)
	w := material.Label(u.Th.Theme, u.Th.TextSize, typed).Layout(measure).Size.X
	m.Stop()
	w += gtx.Dp(2)
	if w >= dims.Size.X {
		return dims
	}
	defer op.Offset(image.Pt(w, 0)).Push(gtx.Ops).Pop()
	g := material.Label(u.Th.Theme, u.Th.TextSize, ghost)
	g.Color = theme.TextFaint
	g.MaxLines = 1
	ggtx := gtx
	ggtx.Constraints = layout.Constraints{Max: image.Pt(dims.Size.X-w, dims.Size.Y)}
	kit.LabelledBox("new-name:ghost", g.Layout)(ggtx)
	return dims
}
