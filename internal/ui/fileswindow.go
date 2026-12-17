package ui

import (
	"time"

	"image"
	"path"
	"path/filepath"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type filesView struct {
	list           widget.List
	tracked        string
	scrollTo       bool
	kept           bool
	search, locate kit.ActionClick
	add            kit.ActionClick
	spare          menus.Menu
	refreshed      map[core.ID]time.Time
	retry, copyErr widget.Clickable
	selSeen        [2]selSeen
	hide           filesHide
}

func (u *UI) activeWorktreeRow() (*core.Space, int, *core.Worktree, bool) {
	id := u.state.ActiveWorktreeID
	if wt, ok := u.DockWorktree(); ok {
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

func (v *filesView) rows(u *UI) []uiview.TreeRow {
	sp, idx, wt, ok := u.activeWorktreeRow()
	if !ok {
		return nil
	}
	f := u.projectFilter("files", wt.ID)
	if u.hidesUnchanged() && !sp.NoGit {
		return u.changedFileRows(nil, sp, idx, wt, f)
	}
	if f.Active() {
		return u.FilteredFileRows(nil, sp, idx, wt, f)
	}
	return u.AllFileRows(nil, sp, idx, wt)
}

func (v *filesView) layout(u *UI) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		sp, _, wt, ok := u.activeWorktreeRow()
		var sub layout.Widget
		if ok {
			sub = u.Area("files:worktree", u.Label(theme.FontMono, theme.TextSizeSmall, theme.TextDim, "· "+sp.Name+" / "+wt.DisplayName()).Layout)
		}
		var flt *uiview.TreeFilter
		if ok {
			flt = u.projectFilter("files", wt.ID)
			if v.search.Clicked(gtx) {
				u.ShareClick(keymap.FilterFiles)
				u.focusArea, u.lastToolWindow = uiview.AreaFiles, uiview.TwFiles
				flt.Show()
			}
			if v.locate.Clicked(gtx) {
				u.ShareClick(keymap.SelectOpenedFile)
				u.selectOpenedFile(gtx)
			}
			if v.add.Clicked(gtx) {
				u.ShareClick(keymap.NewInTree)
				u.focusArea, u.lastToolWindow = uiview.AreaFiles, uiview.TwFiles
				u.newInTree()
			}
		}
		toolbar := func(gtx layout.Context) layout.Dimensions {
			if flt == nil {
				return layout.Dimensions{}
			}
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.ButtonTip(gtx, "files:new", "New…", &v.add, keymap.NewInTree, kit.TipBelow, func(gtx layout.Context) layout.Dimensions {
						return u.IconButton(gtx, &v.add.Clickable, "files:new", u.icons.Add, false, 22)
					})
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return v.hideButton(u, gtx, sp, wt, 22)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.ButtonTip(gtx, "files:locate", "Select Opened File", &v.locate, keymap.SelectOpenedFile, kit.TipBelow, func(gtx layout.Context) layout.Dimensions {
						return u.IconButton(gtx, &v.locate.Clickable, "files:locate", u.icons.Locate, false, 22)
					})
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.ButtonTip(gtx, "files:filter", "Filter Files", &v.search, keymap.FilterFiles, kit.TipBelow, func(gtx layout.Context) layout.Dimensions {
						return u.IconButton(gtx, &v.search.Clickable, "files:filter", u.icons.Search, flt.Open, 22)
					})
				}),
			)
		}
		return u.ToolWindowSub(gtx, "Worktree", sub, uiview.AreaFiles, toolbar, func(gtx layout.Context) layout.Dimensions {
			if !ok {
				return u.EmptyHint(gtx, "No worktree open.")
			}
			return u.layoutFilesStatus(gtx, *wt, func(gtx layout.Context) layout.Dimensions {
				return v.layoutBody(u, gtx, sp, wt, flt)
			})
		})
	}
}

func (v *filesView) layoutBody(u *UI, gtx layout.Context, sp *core.Space, wt *core.Worktree, flt *uiview.TreeFilter) layout.Dimensions {
	if v.hide.showAll.Clicked(gtx) {
		u.sink.Push(core.SetFilesHideUnchanged{On: false})
	}
	v.track(u, wt.ID)
	v.updateHold(u, gtx, wt.ID)
	u.TreeFilterInput(gtx, flt, uiview.TreeFilterNav{
		Step: func(n int) {
			if stepFileMatch(v.rows(u), wt.ID, &u.FilesSelFile, n) {
				v.scrollTo = true
			}
		},
		Open: func() { u.openFileMatch(v.rows(u), wt.ID, &u.FilesSelFile) },
	})
	rows := v.rows(u)
	v.keepSelection(u, rows, wt.ID)
	hiding := u.hidesUnchanged() && !sp.NoGit
	foot := func(gtx layout.Context) layout.Dimensions {
		if !hiding {
			return layout.Dimensions{}
		}
		return v.layoutHideFoot(u, gtx, wt.ID, flt)
	}
	if flt.Open {
		count, none := "", false
		if hiding && flt.Active() {
			if n, ok := u.changedCount(wt.ID, flt); ok {
				count, none = filesWord(n), n == 0
			}
		} else if flt.Active() && flt.Project != nil {
			count, none = projectFilterCount(flt.Project), flt.Project.Total == 0
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.LayoutTreeFilter(gtx, flt, "files", uiview.AreaFiles, count, none)
				})
			}),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				if hiding && len(rows) == 0 {
					return v.layoutHideEmpty(u, gtx, wt.ID, flt)
				}
				if flt.Active() && len(rows) == 0 {
					return u.TreeFilterEmpty(gtx, flt, "files")
				}
				return v.layoutRows(u, gtx, rows, wt.ID)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if hiding {
					return u.TreeFilterFoot(gtx, flt, "files")
				}
				return u.projectFilterFoot(gtx, flt, "files", *wt, theme.Pad)
			}),
			layout.Rigid(foot),
		)
	}
	if hiding && len(rows) == 0 {
		return v.layoutHideEmpty(u, gtx, wt.ID, flt)
	}
	if len(rows) == 0 {
		return u.EmptyHint(gtx, "No files.")
	}
	if hiding {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions { return v.layoutRows(u, gtx, rows, wt.ID) }),
			layout.Rigid(foot),
		)
	}
	return v.layoutRows(u, gtx, rows, wt.ID)
}

func (v *filesView) layoutRows(u *UI, gtx layout.Context, rows []uiview.TreeRow, wt core.ID) layout.Dimensions {
	if v.scrollTo {
		v.scrollTo = false
		if i := uiview.FileCursor(rows, u.FilesSelFile); i >= 0 {
			if p := &v.list.Position; i < p.First || i >= p.First+p.Count-1 {
				p.First, p.Offset = max(i-3, 0), 0
			}
		}
	}
	u.holdTop(gtx, &v.list.List, &u.keep.windowTop, rows)
	h := u.WindowFileHost()
	rowH, area := gtx.Dp(theme.RowHeight), gtx.Constraints.Max
	u.FileDragEvents(gtx, h.Key, uiview.TreeGeo{
		RowAt: func(y int) (uiview.TreeRow, bool) {
			if y < 0 || rowH == 0 {
				return uiview.TreeRow{}, false
			}
			i := (y + v.list.Position.First*rowH + v.list.Position.Offset) / rowH
			if i >= len(rows) {
				return uiview.TreeRow{}, false
			}
			return rows[i], true
		},
		InList: func(p f32.Point) bool { return p.X >= 0 && p.Y >= 0 && p.X < float32(area.X) && p.Y < float32(area.Y) },
		Scroll: func(dy int) { v.list.Position.Offset += dy },
		ListH:  area.Y,
	})
	defer clip.Rect{Max: area}.Push(gtx.Ops).Pop()
	u.FileDragArea(gtx, h.Key)
	defer u.LayoutFileDragChip(gtx, h.Key)
	spare := max(gtx.Constraints.Max.Y-len(rows)*gtx.Dp(theme.RowHeight), 0)
	return v.hide.hover.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return v.layoutList(u, gtx, rows, wt, h, spare)
	})
}

func (v *filesView) layoutList(u *UI, gtx layout.Context, rows []uiview.TreeRow, wt core.ID, h uiview.FileHost, spare int) layout.Dimensions {
	return kit.LayoutList(gtx, &v.list.List, len(rows)+1, func(gtx layout.Context, i int) layout.Dimensions {
		if i < len(rows) {
			return u.LayoutFileRow(gtx, rows[i], h)
		}
		return v.spare.LayoutLazy(&u.Menus, gtx, kit.Labelled("files:spare", func(gtx layout.Context) layout.Dimensions {
			return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, spare)}
		}), func() []menus.MenuItem { return u.filesSpareMenu(wt) })
	})
}

func (u *UI) filesSpareMenu(wt core.ID) []menus.MenuItem {
	return []menus.MenuItem{
		u.NewMenuItem(uiview.AreaFiles, wt, ""),
		u.NewFolderMenuItem(uiview.AreaFiles, wt, ""),
		greyOnRemEnv(menus.MenuItem{Id: "tree-paste", Label: "Paste", Hint: u.Hint(keymap.PasteFiles), Of: keymap.PasteFiles, Action: func() { u.PasteFiles(wt, "") }}, u.state.RemEnvFileWhy(core.FileOpPaste, "", wt)),
		menus.Separator(),
		u.RefreshFilesItem(wt),
	}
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
		if _, sel, tree := u.TreeSourceFor(wt); tree {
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
		u.DirOpen.Set(uiview.DirKey(wt, dir), true)
		delete(u.ChangedFolds, uiview.DirKey(wt, dir))
	}
	u.FilesSelFile = uiview.DirKey(wt, p)
	v.scrollTo = true
}

func (u *UI) selectOpenedFile(gtx layout.Context) {
	if !u.docks.shown(uiview.TwFiles) {
		u.ShowToolWindow(uiview.TwFiles)
	}
	u.FocusToolWindow(gtx, uiview.TwFiles)
	if wt, ok := u.DockWorktree(); ok {
		if f := u.projectFilter("files", wt.ID); f.Open {
			f.Close()
		}
	}
	u.files.tracked = ""
}

func (u *UI) stepFiles(step int) {
	rows := u.files.rows(u)
	i := uiview.FileCursor(rows, u.FilesSelFile)
	next := min(max(i+step, 0), len(rows)-1)
	if i < 0 {
		next = 0
	}
	stop := func(n int) bool { return rows[n].File != nil && !rows[n].File.Loading }
	dir := 1
	if step < 0 {
		dir = -1
	}
	for next >= 0 && next != i && !stop(next) && next-dir >= 0 && next-dir < len(rows) {
		next -= dir
	}
	if next >= 0 && next != i && stop(next) {
		u.FilesSelFile = uiview.DirKey(rows[next].Worktree.ID, rows[next].File.Path)
		u.files.scrollTo = true
	}
}

func (u *UI) navigateFiles(e key.Event) bool {
	host := u.WindowFileHost().Key
	if e.Modifiers != 0 {
		return u.treeSelKey(host, e)
	}
	if e.Name == key.NameUpArrow || e.Name == key.NameDownArrow {
		u.clearTreeMulti(host)
	}
	rows := u.files.rows(u)
	i := uiview.FileCursor(rows, u.FilesSelFile)
	switch e.Name {
	case key.NameUpArrow:
		u.stepFiles(-1)
	case key.NameDownArrow:
		u.stepFiles(1)
	case key.NameLeftArrow, key.NameRightArrow:
		if i >= 0 && e.Name == key.NameRightArrow && rows[i].File.OwnFold && rows[i].File.ForcedOpen {
			u.stepFiles(1)
		} else if i >= 0 {
			u.FoldFileRow(rows[i], e.Name == key.NameRightArrow, &u.FilesSelFile)
			u.files.scrollTo = true
		}
	case key.NameReturn:
		if i < 0 || !u.OpenFileRow(rows[i]) {
			u.focusArea = uiview.AreaPane
			u.main.focusedTab = ""
		}
	default:
		return false
	}
	return true
}
