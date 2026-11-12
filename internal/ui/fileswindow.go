package ui

import (
	"image"
	"path"
	"path/filepath"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type filesView struct {
	list           widget.List
	tracked        string
	scrollTo       bool
	kept           bool
	search, locate widget.Clickable
	add            widget.Clickable
	spare          menu
}

func (u *UI) activeWorktreeRow() (*core.Space, int, *core.Worktree, bool) {
	id := u.state.ActiveWorktreeID
	if wt, ok := u.dockWorktree(); ok {
		id = wt.ID
	}
	for idx := range u.state.Spaces {
		sp := &u.state.Spaces[idx]
		for i := range sp.Worktrees {
			if sp.Worktrees[i].ID == id {
				return sp, idx, &sp.Worktrees[i], true
			}
		}
	}
	return nil, 0, nil, false
}

func (v *filesView) rows(u *UI) []treeRow {
	sp, idx, wt, ok := u.activeWorktreeRow()
	if !ok {
		return nil
	}
	if f := u.projectFilter("files", wt.ID); f.active() {
		return u.filteredFileRows(nil, sp, idx, wt, f)
	}
	return u.allFileRows(nil, sp, idx, wt)
}

func (v *filesView) layout(u *UI) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		sp, _, wt, ok := u.activeWorktreeRow()
		var sub layout.Widget
		if ok {
			sub = u.area("files:worktree", u.label(theme.FontMono, theme.TextSizeSmall, theme.TextDim, "· "+sp.Name+" / "+wt.DisplayName()).Layout)
		}
		var flt *treeFilter
		if ok {
			flt = u.projectFilter("files", wt.ID)
			if v.search.Clicked(gtx) {
				u.focusArea, u.lastToolWindow = areaFiles, twFiles
				flt.show()
			}
			if v.locate.Clicked(gtx) {
				u.selectOpenedFile(gtx)
			}
			if v.add.Clicked(gtx) {
				u.focusArea, u.lastToolWindow = areaFiles, twFiles
				u.newInTree()
			}
		}
		toolbar := func(gtx layout.Context) layout.Dimensions {
			if flt == nil {
				return layout.Dimensions{}
			}
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.actionTip(gtx, "files:new", "New…", keymap.NewInTree, tipBelow, func(gtx layout.Context) layout.Dimensions {
						return u.iconButton(gtx, &v.add, "files:new", u.icons.add, false, 22)
					})
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.actionTip(gtx, "files:locate", "Select Opened File", keymap.SelectOpenedFile, tipBelow, func(gtx layout.Context) layout.Dimensions {
						return u.iconButton(gtx, &v.locate, "files:locate", u.icons.locate, false, 22)
					})
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.actionTip(gtx, "files:filter", "Filter Files", keymap.FilterFiles, tipBelow, func(gtx layout.Context) layout.Dimensions {
						return u.iconButton(gtx, &v.search, "files:filter", u.icons.search, flt.open, 22)
					})
				}),
			)
		}
		return u.toolWindowSub(gtx, "Worktree", sub, areaFiles, toolbar, func(gtx layout.Context) layout.Dimensions {
			if !ok {
				return u.emptyHint(gtx, "No worktree open.")
			}
			v.track(u, wt.ID)
			u.treeFilterInput(gtx, flt, treeFilterNav{
				step: func(n int) {
					if stepFileMatch(v.rows(u), wt.ID, &u.filesSelFile, n) {
						v.scrollTo = true
					}
				},
				open: func() { u.openFileMatch(v.rows(u), wt.ID, &u.filesSelFile) },
			})
			rows := v.rows(u)
			if flt.open {
				count, none := "", false
				if flt.active() && flt.project != nil {
					count, none = projectFilterCount(flt.project), flt.project.total == 0
				}
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Top: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return u.layoutTreeFilter(gtx, flt, "files", areaFiles, count, none)
						})
					}),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						if flt.active() && len(rows) == 0 {
							return u.treeFilterEmpty(gtx, flt, "files")
						}
						return v.layoutRows(u, gtx, rows, wt.ID)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.projectFilterFoot(gtx, flt, "files", *wt, theme.Pad)
					}),
				)
			}
			if len(rows) == 0 {
				return u.emptyHint(gtx, "No files.")
			}
			return v.layoutRows(u, gtx, rows, wt.ID)
		})
	}
}

func (v *filesView) layoutRows(u *UI, gtx layout.Context, rows []treeRow, wt core.ID) layout.Dimensions {
	if v.scrollTo {
		v.scrollTo = false
		if i := fileCursor(rows, u.filesSelFile); i >= 0 {
			if p := &v.list.Position; i < p.First || i >= p.First+p.Count-1 {
				p.First, p.Offset = max(i-3, 0), 0
			}
		}
	}
	u.holdTop(gtx, &v.list.List, &u.keep.windowTop, rows)
	h := u.windowFileHost()
	spare := max(gtx.Constraints.Max.Y-len(rows)*gtx.Dp(theme.RowHeight), 0)
	return layoutList(gtx, &v.list.List, len(rows)+1, func(gtx layout.Context, i int) layout.Dimensions {
		if i < len(rows) {
			return u.layoutFileRow(gtx, rows[i], h)
		}
		return v.spare.layoutLazy(u, gtx, labelled("files:spare", func(gtx layout.Context) layout.Dimensions {
			return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, spare)}
		}), func() []menuItem {
			return []menuItem{
				u.newMenuItem(areaFiles, wt, ""),
				{id: "tree-paste", label: "Paste", hint: u.hint(keymap.PasteFiles), action: func() { u.pasteFiles(wt, "") }},
			}
		})
	})
}

func (u *UI) frontFile() string {
	tab, ok := u.state.ActiveTab()
	if !ok {
		return ""
	}
	switch pane := tab.Active(); pane.Kind {
	case core.PaneEditor:
		if !pane.Scratch {
			return pane.Path
		}
	case core.PaneDiff:
		wt, ok := u.state.ActiveWorktree()
		if !ok {
			return ""
		}
		if _, sel, tree := u.treeSourceFor(wt); tree {
			return sel
		}
		if core.SelectedFile(wt.Changes.Selected) {
			return wt.Changes.Selected
		}
	}
	return ""
}

func (v *filesView) track(u *UI, wt core.ID) {
	p := u.frontFile()
	key := string(wt) + "\x00" + p
	if key == v.tracked {
		return
	}
	v.tracked = key
	if v.kept {
		v.kept = false
		return
	}
	if p == "" || filepath.IsAbs(p) {
		return
	}
	for dir := path.Dir(p); dir != "." && dir != ""; dir = path.Dir(dir) {
		u.dirOpen.set(dirKey(wt, dir), true)
	}
	u.filesSelFile = dirKey(wt, p)
	v.scrollTo = true
}

func (u *UI) selectOpenedFile(gtx layout.Context) {
	if !u.docks.shown(twFiles) {
		u.showToolWindow(twFiles)
	}
	u.focusToolWindow(gtx, twFiles)
	if wt, ok := u.dockWorktree(); ok {
		if f := u.projectFilter("files", wt.ID); f.open {
			f.close()
		}
	}
	u.files.tracked = ""
}

func (u *UI) navigateFiles(e key.Event) bool {
	if e.Modifiers != 0 {
		return false
	}
	rows := u.files.rows(u)
	i := fileCursor(rows, u.filesSelFile)
	switch e.Name {
	case key.NameUpArrow, key.NameDownArrow:
		step := 1
		if e.Name == key.NameUpArrow {
			step = -1
		}
		next := min(max(i+step, 0), len(rows)-1)
		if i < 0 {
			next = 0
		}
		if next >= 0 && next != i && rows[next].file != nil && !rows[next].file.loading {
			u.filesSelFile = dirKey(rows[next].worktree.ID, rows[next].file.path)
			u.files.scrollTo = true
		}
	case key.NameLeftArrow, key.NameRightArrow:
		if i >= 0 {
			u.foldFileRow(rows[i], e.Name == key.NameRightArrow, &u.filesSelFile)
			u.files.scrollTo = true
		}
	case key.NameReturn:
		if i < 0 || !u.openFileRow(rows[i]) {
			u.focusArea = areaPane
			u.focusedTab = ""
		}
	default:
		return false
	}
	return true
}
