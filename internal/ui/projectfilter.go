package ui

import (
	"fmt"
	"strings"

	"gioui.org/layout"
	"gioui.org/unit"

	"github.com/ThreeDotsLabs/bento/internal/analytics"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

const projectFilterCap = 200

func (u *UI) projectFilter(host string, wt core.ID) *uiview.TreeFilter {
	return u.TreeFilterFor(host + ":" + string(wt))
}

func (u *UI) projectMatchesOf(f *uiview.TreeFilter, wt core.ID) (*uiview.ProjectMatches, bool) {
	if u.editorSrc == nil {
		return nil, false
	}
	paths, version, ok := u.editorSrc.FileList(wt)
	if !ok {
		return nil, false
	}
	f.Sync()
	if m := f.Project; m != nil && m.Wt == wt && m.Version == version && m.Text == f.Text {
		return m, true
	}
	m := &uiview.ProjectMatches{Wt: wt, Version: version, Text: f.Text, Paths: map[string]bool{}, Dirs: map[string]bool{}}
	match := func(p string) {
		if !f.Match(p) {
			return
		}
		m.Total++
		if len(m.Paths) >= projectFilterCap {
			return
		}
		m.Paths[p] = true
		for dir := parentDir(p); dir != ""; dir = parentDir(dir) {
			m.Dirs[dir] = true
		}
	}
	for _, p := range paths {
		match(p)
	}
	if src, ok := u.editorSrc.(uiview.IgnoredSource); ok {
		for _, p := range src.IgnoredFiles(wt) {
			if !strings.HasSuffix(p, "/") {
				match(p)
			}
		}
	}
	f.Project = m
	return m, true
}

func parentDir(p string) string {
	if i := strings.LastIndexByte(p, '/'); i >= 0 {
		return p[:i]
	}
	return ""
}

func (u *UI) FilteredFileRows(rows []uiview.TreeRow, sp *core.Space, idx int, wt *core.Worktree, f *uiview.TreeFilter) []uiview.TreeRow {
	t, ok := u.FileTreeOf(wt.ID)
	m, mok := u.projectMatchesOf(f, wt.ID)
	if !ok || !mok {
		return append(rows, uiview.TreeRow{Space: sp, Index: idx, Worktree: wt, File: &uiview.FileRow{Loading: true}})
	}
	var walk func(dir string, depth int)
	walk = func(dir string, depth int) {
		for _, e := range t.Children[dir] {
			switch {
			case e.Dir && m.Dirs[e.Path]:
				rows = append(rows, uiview.TreeRow{Space: sp, Index: idx, Worktree: wt, File: &uiview.FileRow{Path: e.Path, Name: e.Name, Dir: true, Depth: depth, ForcedOpen: true, Ignored: e.Ignored, Marks: f.Marks(e.Path, e.Name)}})
				walk(e.Path, depth+1)
			case !e.Dir && m.Paths[e.Path]:
				rows = append(rows, uiview.TreeRow{Space: sp, Index: idx, Worktree: wt, File: &uiview.FileRow{Path: e.Path, Name: e.Name, Depth: depth, Ignored: e.Ignored, Marks: f.Marks(e.Path, e.Name)}})
			}
		}
	}
	walk("", 0)
	return rows
}

func projectFilterCount(m *uiview.ProjectMatches) string {
	if m == nil {
		return ""
	}
	if m.Total > len(m.Paths) {
		return fmt.Sprintf("%d of %d files shown", len(m.Paths), m.Total)
	}
	return kit.Plural(m.Total, "file", "files")
}

func (u *UI) projectFilterFoot(gtx layout.Context, f *uiview.TreeFilter, id string, wt core.Worktree, indent unit.Dp) layout.Dimensions {
	if !f.Active() {
		return layout.Dimensions{}
	}
	m := f.Project
	if f.GotoFile.Clicked(gtx) {
		u.openGotoFileWith(wt, f.Query())
	}
	if f.Contents.Clicked(gtx) {
		u.CountAction(keymap.FindInFiles, analytics.Click)
		kit.SetEditorText(&u.Find.Query, f.Query())
		u.OpenFindInFiles()
	}
	return layout.Inset{Left: indent, Right: theme.Pad, Top: theme.PadSmall, Bottom: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if m == nil || m.Total <= len(m.Paths) {
					return layout.Dimensions{}
				}
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(kit.LabelledBox(fmt.Sprintf("tree-filter-more:%s:%d", id, m.Total-len(m.Paths)), u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, fmt.Sprintf("%d more · ", m.Total-len(m.Paths))).Layout)),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.Link(gtx, &f.GotoFile, "tree-filter-goto:"+id, "Go to File "+u.Hint(keymap.GotoFile))
					}),
				)
			}),
			layout.Flexed(1, layout.Spacer{}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.Link(gtx, &f.Contents, "tree-filter-contents:"+id, "Search contents "+u.Hint(keymap.FindInFiles))
			}),
		)
	})
}

func (u *UI) openGotoFileWith(wt core.Worktree, q string) {
	u.openGotoFile()
	if u.popup.Kind != uiview.PopupGotoFile {
		return
	}
	kit.SetEditorText(&u.popup.Query, q)
	u.popup.gotoEntries = u.gotoFileEntries(wt, q)
}

func stepFileMatch(rows []uiview.TreeRow, wt core.ID, sel *string, step int) bool {
	var files []int
	cur := -1
	for i, r := range rows {
		if r.File == nil || r.File.Dir || r.File.Loading || r.File.Filter || r.Worktree == nil || r.Worktree.ID != wt {
			continue
		}
		if uiview.DirKey(wt, r.File.Path) == *sel {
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
	*sel = uiview.DirKey(wt, rows[files[next]].File.Path)
	return true
}

func (u *UI) openFileMatch(rows []uiview.TreeRow, wt core.ID, sel *string) {
	if !stepFileMatch(rows, wt, sel, 0) {
		return
	}
	if i := uiview.FileCursor(rows, *sel); i >= 0 {
		u.OpenFileRow(rows[i])
	}
}

func (u *UI) LayoutSpacesFilterRow(gtx layout.Context, r uiview.TreeRow, h uiview.FileHost) layout.Dimensions {
	f := u.projectFilter("spaces", r.Worktree.ID)
	id := "spaces:" + r.Space.Name + "/" + r.Worktree.DisplayName()
	if r.File.Foot {
		return u.projectFilterFoot(gtx, f, id, *r.Worktree, h.Indent)
	}
	m := f.Project
	count, none := "", false
	if f.Active() && m != nil {
		count, none = projectFilterCount(m), m.Total == 0
	}
	return layout.Inset{Left: h.Indent - theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return u.LayoutTreeFilter(gtx, f, id, uiview.AreaSpaces, count, none)
	})
}

func (u *UI) SpacesFilterInput(gtx layout.Context) {
	for _, sp := range u.state.Spaces {
		for i := range sp.Worktrees {
			wt := sp.Worktrees[i].ID
			f, ok := u.treeFilters["spaces:"+string(wt)]
			if !ok || !u.filesOpen[wt] {
				continue
			}
			u.TreeFilterInput(gtx, f, uiview.TreeFilterNav{
				Step: func(n int) { stepFileMatch(u.Spaces.Rows(&u.WindowView), wt, &u.SpacesSelFile, n) },
				Open: func() { u.openFileMatch(u.Spaces.Rows(&u.WindowView), wt, &u.SpacesSelFile) },
			})
		}
	}
}
