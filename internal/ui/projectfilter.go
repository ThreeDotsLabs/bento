package ui

import (
	"fmt"
	"strings"

	"gioui.org/layout"
	"gioui.org/unit"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

const projectFilterCap = 200

type projectMatches struct {
	wt      core.ID
	version uint64
	text    string
	paths   map[string]bool
	dirs    map[string]bool
	total   int
}

func (u *UI) projectFilter(host string, wt core.ID) *treeFilter {
	return u.treeFilterFor(host + ":" + string(wt))
}

func (u *UI) projectMatchesOf(f *treeFilter, wt core.ID) (*projectMatches, bool) {
	if u.editorSrc == nil {
		return nil, false
	}
	paths, version, ok := u.editorSrc.FileList(wt)
	if !ok {
		return nil, false
	}
	f.sync()
	if m := f.project; m != nil && m.wt == wt && m.version == version && m.text == f.text {
		return m, true
	}
	m := &projectMatches{wt: wt, version: version, text: f.text, paths: map[string]bool{}, dirs: map[string]bool{}}
	match := func(p string) {
		if !f.match(p) {
			return
		}
		m.total++
		if len(m.paths) >= projectFilterCap {
			return
		}
		m.paths[p] = true
		for dir := parentDir(p); dir != ""; dir = parentDir(dir) {
			m.dirs[dir] = true
		}
	}
	for _, p := range paths {
		match(p)
	}
	if src, ok := u.editorSrc.(ignoredSource); ok {
		for _, p := range src.IgnoredFiles(wt) {
			if !strings.HasSuffix(p, "/") {
				match(p)
			}
		}
	}
	f.project = m
	return m, true
}

func parentDir(p string) string {
	if i := strings.LastIndexByte(p, '/'); i >= 0 {
		return p[:i]
	}
	return ""
}

func (u *UI) filteredFileRows(rows []treeRow, sp *core.Space, idx int, wt *core.Worktree, f *treeFilter) []treeRow {
	t, ok := u.fileTreeOf(wt.ID)
	m, mok := u.projectMatchesOf(f, wt.ID)
	if !ok || !mok {
		return append(rows, treeRow{space: sp, index: idx, worktree: wt, file: &fileRow{loading: true}})
	}
	var walk func(dir string, depth int)
	walk = func(dir string, depth int) {
		for _, e := range t.children[dir] {
			switch {
			case e.dir && m.dirs[e.path]:
				rows = append(rows, treeRow{space: sp, index: idx, worktree: wt, file: &fileRow{path: e.path, name: e.name, dir: true, depth: depth, forcedOpen: true, ignored: e.ignored, marks: f.marks(e.path, e.name)}})
				walk(e.path, depth+1)
			case !e.dir && m.paths[e.path]:
				rows = append(rows, treeRow{space: sp, index: idx, worktree: wt, file: &fileRow{path: e.path, name: e.name, depth: depth, ignored: e.ignored, marks: f.marks(e.path, e.name)}})
			}
		}
	}
	walk("", 0)
	return rows
}

func projectFilterCount(m *projectMatches) string {
	if m == nil {
		return ""
	}
	if m.total > len(m.paths) {
		return fmt.Sprintf("%d of %d files shown", len(m.paths), m.total)
	}
	return plural(m.total, "file", "files")
}

func (u *UI) projectFilterFoot(gtx layout.Context, f *treeFilter, id string, wt core.Worktree, indent unit.Dp) layout.Dimensions {
	if !f.active() {
		return layout.Dimensions{}
	}
	m := f.project
	if f.gotoFile.Clicked(gtx) {
		u.openGotoFileWith(wt, f.query())
	}
	if f.contents.Clicked(gtx) {
		setEditorText(&u.find.query, f.query())
		u.openFindInFiles()
	}
	return layout.Inset{Left: indent, Right: theme.Pad, Top: theme.PadSmall, Bottom: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if m == nil || m.total <= len(m.paths) {
					return layout.Dimensions{}
				}
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(labelledBox(fmt.Sprintf("tree-filter-more:%s:%d", id, m.total-len(m.paths)), u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, fmt.Sprintf("%d more · ", m.total-len(m.paths))).Layout)),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.link(gtx, &f.gotoFile, "tree-filter-goto:"+id, "Go to File "+u.hint(keymap.GotoFile))
					}),
				)
			}),
			layout.Flexed(1, layout.Spacer{}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.link(gtx, &f.contents, "tree-filter-contents:"+id, "Search contents "+u.hint(keymap.FindInFiles))
			}),
		)
	})
}

func (u *UI) openGotoFileWith(wt core.Worktree, q string) {
	u.openGotoFile()
	if u.popup.kind != popupGotoFile {
		return
	}
	setEditorText(&u.popup.query, q)
	u.popup.gotoEntries = u.gotoFileEntries(wt, q)
}

func stepFileMatch(rows []treeRow, wt core.ID, sel *string, step int) bool {
	var files []int
	cur := -1
	for i, r := range rows {
		if r.file == nil || r.file.dir || r.file.loading || r.file.filter || r.worktree == nil || r.worktree.ID != wt {
			continue
		}
		if dirKey(wt, r.file.path) == *sel {
			cur = len(files)
		}
		files = append(files, i)
	}
	if len(files) == 0 {
		return false
	}
	next := cur + step
	if cur < 0 {
		next = 0
		if step < 0 {
			next = len(files) - 1
		}
	}
	next = min(max(next, 0), len(files)-1)
	*sel = dirKey(wt, rows[files[next]].file.path)
	return true
}

func (u *UI) openFileMatch(rows []treeRow, wt core.ID, sel *string) {
	if !stepFileMatch(rows, wt, sel, 0) {
		return
	}
	if i := fileCursor(rows, *sel); i >= 0 {
		u.openFileRow(rows[i])
	}
}

func (u *UI) layoutSpacesFilterRow(gtx layout.Context, r treeRow, h fileHost) layout.Dimensions {
	f := u.projectFilter("spaces", r.worktree.ID)
	id := "spaces:" + r.space.Name + "/" + r.worktree.DisplayName()
	if r.file.foot {
		return u.projectFilterFoot(gtx, f, id, *r.worktree, h.indent)
	}
	m := f.project
	count, none := "", false
	if f.active() && m != nil {
		count, none = projectFilterCount(m), m.total == 0
	}
	return layout.Inset{Left: h.indent - theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return u.layoutTreeFilter(gtx, f, id, areaSpaces, count, none)
	})
}

func (u *UI) spacesFilterInput(gtx layout.Context) {
	for _, sp := range u.state.Spaces {
		for i := range sp.Worktrees {
			wt := sp.Worktrees[i].ID
			f, ok := u.treeFilters["spaces:"+string(wt)]
			if !ok || !u.filesOpen[wt] {
				continue
			}
			u.treeFilterInput(gtx, f, treeFilterNav{
				step: func(n int) { stepFileMatch(u.spaces.rows(u), wt, &u.spacesSelFile, n) },
				open: func() { u.openFileMatch(u.spaces.rows(u), wt, &u.spacesSelFile) },
			})
		}
	}
}
