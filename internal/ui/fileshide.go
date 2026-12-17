package ui

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/shipview"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

const filesHoldRelease = 300 * time.Millisecond

type filesHide struct {
	button       widget.Clickable
	menu         menus.Menu
	tip          kit.Tooltip
	showAll      widget.Clickable
	hover        uiview.HoverState
	keyAt        time.Time
	holding      bool
	holdUntil    time.Time
	held         map[string]bool
	heldWt       core.ID
	untrackedWt  core.ID
	untrackedVer uint64
	untracked    []string
	lastRows     []string
}

func (u *UI) hidesUnchanged() bool { return u.state.Settings.FilesHideUnchanged }

func changedKind(k gitdiff.Kind) bool {
	switch k {
	case gitdiff.Modified, gitdiff.Renamed, gitdiff.Unmerged, gitdiff.Added, gitdiff.Untracked:
		return true
	}
	return false
}

func (u *UI) changedPaths(wt core.ID) (map[string]bool, bool) {
	if u.changes == nil {
		return nil, false
	}
	ch, ok := u.changes.Changes(wt)
	if !ok {
		return nil, false
	}
	out := map[string]bool{}
	for _, f := range ch.Files {
		if changedKind(f.Kind) && !strings.HasSuffix(f.Path, "/") {
			out[f.Path] = true
		}
	}
	for _, p := range u.listUntracked(wt) {
		out[p] = true
	}
	return out, true
}

func (u *UI) listUntracked(wt core.ID) []string {
	if u.editorSrc == nil {
		return nil
	}
	paths, version, ok := u.editorSrc.FileList(wt)
	if !ok {
		return nil
	}
	h := &u.files.hide
	if h.untrackedWt == wt && h.untrackedVer == version && h.untracked != nil {
		return h.untracked
	}
	out := []string{}
	for _, p := range paths {
		if u.editorSrc.Untracked(wt, p) {
			out = append(out, p)
		}
	}
	h.untrackedWt, h.untrackedVer, h.untracked = wt, version, out
	return out
}

func (u *UI) listTotal(wt core.ID) int {
	if u.editorSrc == nil {
		return -1
	}
	paths, _, ok := u.editorSrc.FileList(wt)
	if !ok {
		return -1
	}
	return len(paths)
}

func (u *UI) shownChanged(wt core.ID) (map[string]bool, bool) {
	changed, ok := u.changedPaths(wt)
	if !ok {
		return nil, false
	}
	h := &u.files.hide
	if h.holding && h.heldWt == wt {
		for p := range h.held {
			changed[p] = true
		}
	}
	if p := u.frontFile(); p != "" && u.state.ActiveWorktreeID == wt {
		changed[p] = true
	}
	return changed, true
}

func (u *UI) changedFileRows(rows []uiview.TreeRow, sp *core.Space, idx int, wt *core.Worktree, f *uiview.TreeFilter) []uiview.TreeRow {
	shown, sok := u.shownChanged(wt.ID)
	if !sok {
		return rows
	}
	t, ok := u.FileTreeOf(wt.ID)
	if !ok {
		return append(rows, uiview.TreeRow{Space: sp, Index: idx, Worktree: wt, File: &uiview.FileRow{Loading: true}})
	}
	f.Sync()
	active := f.Active()
	dirs := map[string]bool{}
	for p := range shown {
		if active && !f.Match(p) {
			delete(shown, p)
			continue
		}
		for dir := parentDir(p); dir != ""; dir = parentDir(dir) {
			dirs[dir] = true
		}
	}
	marks := func(p, name string) []int {
		if !active {
			return nil
		}
		return f.Marks(p, name)
	}
	var walk func(dir string, depth int)
	walk = func(dir string, depth int) {
		for _, e := range t.Children[dir] {
			switch {
			case e.Dir && dirs[e.Path]:
				open := !u.ChangedFolds[uiview.DirKey(wt.ID, e.Path)]
				rows = append(rows, uiview.TreeRow{Space: sp, Index: idx, Worktree: wt, File: &uiview.FileRow{Path: e.Path, Name: e.Name, Dir: true, Depth: depth, ForcedOpen: open, OwnFold: true, Marks: marks(e.Path, e.Name)}})
				if open {
					walk(e.Path, depth+1)
				}
			case !e.Dir && !e.Ignored && shown[e.Path]:
				rows = append(rows, uiview.TreeRow{Space: sp, Index: idx, Worktree: wt, File: &uiview.FileRow{Path: e.Path, Name: e.Name, Depth: depth, Marks: marks(e.Path, e.Name)}})
			}
		}
	}
	walk("", 0)
	return rows
}

func (u *UI) changedCount(wt core.ID, f *uiview.TreeFilter) (int, bool) {
	changed, ok := u.changedPaths(wt)
	if !ok {
		return 0, false
	}
	f.Sync()
	n := 0
	for p := range changed {
		if !f.Active() || f.Match(p) {
			n++
		}
	}
	return n, true
}

func (v *filesView) updateHold(u *UI, gtx layout.Context, wt core.ID) {
	h := &v.hide
	if !u.hidesUnchanged() {
		h.holding, h.held = false, nil
		return
	}
	if h.hover.Inside || (u.focusArea == uiview.AreaFiles && gtx.Now.Sub(h.keyAt) < filesHoldRelease) {
		h.holdUntil = gtx.Now.Add(filesHoldRelease)
	}
	switch {
	case gtx.Now.Before(h.holdUntil) && !h.holding:
		h.holding, h.heldWt, h.held = true, wt, map[string]bool{}
		for _, p := range h.lastRows {
			h.held[p] = true
		}
	case !gtx.Now.Before(h.holdUntil):
		h.holding, h.held = false, nil
	}
	if h.holding && !h.hover.Inside {
		u.WakeAt(h.holdUntil)
	}
}

func (v *filesView) keepSelection(u *UI, rows []uiview.TreeRow, wt core.ID) {
	h := &v.hide
	paths := make([]string, 0, len(rows))
	for _, r := range rows {
		if r.File != nil && !r.File.Loading {
			paths = append(paths, r.File.Path)
		}
	}
	defer func() { h.lastRows = paths }()
	if !u.hidesUnchanged() || u.FilesSelFile == "" || len(rows) == 0 || uiview.FileCursor(rows, u.FilesSelFile) >= 0 {
		return
	}
	was := -1
	for i, p := range h.lastRows {
		if uiview.DirKey(wt, p) == u.FilesSelFile {
			was = i
		}
	}
	if was < 0 {
		return
	}
	at := min(was, len(paths)-1)
	if at >= 0 {
		u.FilesSelFile = uiview.DirKey(wt, paths[at])
	}
}

func (v *filesView) hideButton(u *UI, gtx layout.Context, sp *core.Space, wt *core.Worktree, size unit.Dp) layout.Dimensions {
	h := &v.hide
	h.menu.Area.Activation = pointer.ButtonPrimary
	h.menu.Area.AbsolutePosition = true
	h.button.Clicked(gtx)
	on := u.hidesUnchanged()
	items := func() []menus.MenuItem {
		hint := ""
		if n, ok := u.changedCount(wt.ID, &uiview.TreeFilter{}); ok {
			if total := u.listTotal(wt.ID); total >= 0 {
				hint = filesWord(max(total-n, 0))
			}
		}
		item := menus.MenuItem{Id: "files-hide-unchanged", Label: "Hide Unchanged Files", Hint: hint, Ticked: on, Action: func() {
			u.sink.Push(core.SetFilesHideUnchanged{On: !on})
		}}
		return []menus.MenuItem{shipview.NeedsGit(*sp, item)}
	}
	return h.menu.LayoutLazy(&u.Menus, gtx, func(gtx layout.Context) layout.Dimensions {
		dims := u.HoverArea(gtx, &h.tip, func(gtx layout.Context) layout.Dimensions {
			return u.IconButton(gtx, &h.button, "files:hide", u.icons.Filter, on || h.menu.Area.Active(), size)
		})
		if h.tip.Showing(gtx.Now) && !h.menu.Area.Active() && u.Modal() == "" {
			u.TooltipBox(gtx, "tooltip:files:hide", dims.Size, kit.TipBelow, 260, u.Label(theme.FontUI, theme.TextSizeSmall, theme.Text, u.filesHideTip(sp, wt)).Layout)
		}
		return dims
	}, items)
}

func (u *UI) filesHideTip(sp *core.Space, wt *core.Worktree) string {
	if sp.NoGit {
		return "Not a git repository"
	}
	if !u.hidesUnchanged() {
		return "Hide files"
	}
	n, ok := u.changedCount(wt.ID, &uiview.TreeFilter{})
	total := u.listTotal(wt.ID)
	if !ok || total < 0 {
		return "Hiding unchanged files"
	}
	hidden := max(total-n, 0)
	word := "files"
	if hidden == 1 {
		word = "file"
	}
	return fmt.Sprintf("Hidden: %s unchanged %s", thousands(hidden), word)
}

func (v *filesView) layoutHideFoot(u *UI, gtx layout.Context, wt core.ID, f *uiview.TreeFilter) layout.Dimensions {
	n, ok := u.changedCount(wt, f)
	total := u.listTotal(wt)
	if !ok || total < 0 {
		return layout.Dimensions{}
	}
	text := fmt.Sprintf("%s of %s", thousands(n), filesWord(total))
	return layout.Inset{Left: theme.Pad, Right: theme.Pad, Top: theme.PadSmall, Bottom: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, kit.LabelledBox("files-hide-count:"+text, u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, text).Layout)),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.Link(gtx, &v.hide.showAll, "files-hide-show-all", "Show All")
			}),
		)
	})
}

func (v *filesView) layoutHideEmpty(u *UI, gtx layout.Context, wt core.ID, f *uiview.TreeFilter) layout.Dimensions {
	text := "No uncommitted changes."
	if _, ok := u.changedPaths(wt); !ok {
		text = "Reading changes…"
	} else if f.Active() {
		text = "No changed file matches “" + f.Query() + "”."
	}
	return layout.Inset{Top: theme.Pad * 2, Left: theme.Pad, Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return layout.N.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = 0
			return v.layoutHideEmptyLines(u, gtx, text)
		})
	})
}

func (v *filesView) layoutHideEmptyLines(u *UI, gtx layout.Context, text string) layout.Dimensions {
	return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(kit.LabelledBox("files-hide-empty:"+text, u.Label(theme.FontUI, theme.TextSize, theme.TextDim, text).Layout)),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.Link(gtx, &v.hide.showAll, "files-hide-show-all", "Show All Files")
			})
		}),
	)
}

func filesWord(n int) string {
	if n == 1 {
		return "1 file"
	}
	return thousands(n) + " files"
}

func thousands(n int) string {
	s := strconv.Itoa(n)
	if n < 0 {
		return "-" + thousands(-n)
	}
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}
