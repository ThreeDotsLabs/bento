package ui

import (
	"time"

	"image"
	"path"
	"path/filepath"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/analytics"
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
	search, locate widget.Clickable
	add            widget.Clickable
	spare          menus.Menu
	refreshed      map[core.ID]time.Time
	retry, copyErr widget.Clickable
	selSeen        [2]selSeen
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
	if f := u.projectFilter("files", wt.ID); f.Active() {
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
				u.CountAction(keymap.FilterFiles, analytics.Click)
				u.focusArea, u.lastToolWindow = uiview.AreaFiles, uiview.TwFiles
				flt.Show()
			}
			if v.locate.Clicked(gtx) {
				u.CountAction(keymap.SelectOpenedFile, analytics.Click)
				u.selectOpenedFile(gtx)
			}
			if v.add.Clicked(gtx) {
				u.CountAction(keymap.NewInTree, analytics.Click)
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
					return u.ActionTip(gtx, "files:new", "New…", keymap.NewInTree, kit.TipBelow, func(gtx layout.Context) layout.Dimensions {
						return u.IconButton(gtx, &v.add, "files:new", u.icons.Add, false, 22)
					})
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.ActionTip(gtx, "files:locate", "Select Opened File", keymap.SelectOpenedFile, kit.TipBelow, func(gtx layout.Context) layout.Dimensions {
						return u.IconButton(gtx, &v.locate, "files:locate", u.icons.Locate, false, 22)
					})
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.ActionTip(gtx, "files:filter", "Filter Files", keymap.FilterFiles, kit.TipBelow, func(gtx layout.Context) layout.Dimensions {
						return u.IconButton(gtx, &v.search, "files:filter", u.icons.Search, flt.Open, 22)
					})
				}),
			)
		}
		return u.ToolWindowSub(gtx, "Worktree", sub, uiview.AreaFiles, toolbar, func(gtx layout.Context) layout.Dimensions {
			if !ok {
				return u.EmptyHint(gtx, "No worktree open.")
			}
			return u.layoutFilesStatus(gtx, *wt, func(gtx layout.Context) layout.Dimensions {
				return v.layoutBody(u, gtx, wt, flt)
			})
		})
	}
}

func (v *filesView) layoutBody(u *UI, gtx layout.Context, wt *core.Worktree, flt *uiview.TreeFilter) layout.Dimensions {
	v.track(u, wt.ID)
	u.TreeFilterInput(gtx, flt, uiview.TreeFilterNav{
		Step: func(n int) {
			if stepFileMatch(v.rows(u), wt.ID, &u.FilesSelFile, n) {
				v.scrollTo = true
			}
		},
		Open: func() { u.openFileMatch(v.rows(u), wt.ID, &u.FilesSelFile) },
	})
	rows := v.rows(u)
	if flt.Open {
		count, none := "", false
		if flt.Active() && flt.Project != nil {
			count, none = projectFilterCount(flt.Project), flt.Project.Total == 0
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.LayoutTreeFilter(gtx, flt, "files", uiview.AreaFiles, count, none)
				})
			}),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				if flt.Active() && len(rows) == 0 {
					return u.TreeFilterEmpty(gtx, flt, "files")
				}
				return v.layoutRows(u, gtx, rows, wt.ID)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.projectFilterFoot(gtx, flt, "files", *wt, theme.Pad)
			}),
		)
	}
	if len(rows) == 0 {
		return u.EmptyHint(gtx, "No files.")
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
	spare := max(gtx.Constraints.Max.Y-len(rows)*gtx.Dp(theme.RowHeight), 0)
	return kit.LayoutList(gtx, &v.list.List, len(rows)+1, func(gtx layout.Context, i int) layout.Dimensions {
		if i < len(rows) {
			return u.LayoutFileRow(gtx, rows[i], h)
		}
		return v.spare.LayoutLazy(&u.Menus, gtx, kit.Labelled("files:spare", func(gtx layout.Context) layout.Dimensions {
			return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, spare)}
		}), func() []menus.MenuItem {
			return []menus.MenuItem{
				u.NewMenuItem(uiview.AreaFiles, wt, ""),
				u.NewFolderMenuItem(uiview.AreaFiles, wt, ""),
				{Id: "tree-paste", Label: "Paste", Hint: u.Hint(keymap.PasteFiles), Of: keymap.PasteFiles, Action: func() { u.PasteFiles(wt, "") }},
				menus.Separator(),
				u.RefreshFilesItem(wt),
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

func (u *UI) navigateFiles(e key.Event) bool {
	if e.Modifiers != 0 {
		return false
	}
	rows := u.files.rows(u)
	i := uiview.FileCursor(rows, u.FilesSelFile)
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
		if next >= 0 && next != i && rows[next].File != nil && !rows[next].File.Loading {
			u.FilesSelFile = uiview.DirKey(rows[next].Worktree.ID, rows[next].File.Path)
			u.files.scrollTo = true
		}
	case key.NameLeftArrow, key.NameRightArrow:
		if i >= 0 {
			u.FoldFileRow(rows[i], e.Name == key.NameRightArrow, &u.FilesSelFile)
			u.files.scrollTo = true
		}
	case key.NameReturn:
		if i < 0 || !u.OpenFileRow(rows[i]) {
			u.focusArea = uiview.AreaPane
			u.focusedTab = ""
		}
	default:
		return false
	}
	return true
}
