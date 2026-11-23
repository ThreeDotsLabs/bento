package ui

import (
	"image"
	"path"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
	"github.com/ThreeDotsLabs/bento/internal/ui/windowview"
)

const refreshShown = 300 * time.Millisecond

type listErrorSource interface {
	FileListError(wt core.ID) string
}

func (u *UI) RefreshFilesItem(wt core.ID) menus.MenuItem {
	cmd := core.RefreshFiles{WorktreeID: wt}
	if u.CommandBusy(cmd) {
		return menus.MenuItem{Id: "tree-refresh", Label: "Refreshing…", Disabled: true, Line: "Reading the files of " + u.worktreeName(wt) + " now"}
	}
	return menus.MenuItem{Id: "tree-refresh", Label: "Refresh", Action: func() { u.refreshFiles(wt) }}
}

func (u *UI) refreshFiles(wt core.ID) {
	if u.files.refreshed == nil {
		u.files.refreshed = map[core.ID]time.Time{}
	}
	u.files.refreshed[wt] = u.now
	u.sink.Push(core.RefreshFiles{WorktreeID: wt})
}

func (u *UI) worktreeName(wt core.ID) string {
	if w, ok := u.state.Worktree(wt); ok {
		return w.DisplayName()
	}
	return "the worktree"
}

func (u *UI) filesReading(gtx layout.Context, wt core.ID) bool {
	if u.CommandBusy(core.RefreshFiles{WorktreeID: wt}) {
		return true
	}
	at, ok := u.files.refreshed[wt]
	if !ok {
		return false
	}
	until := at.Add(refreshShown)
	if u.now.Before(until) {
		gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(until.Sub(u.now))})
		return true
	}
	delete(u.files.refreshed, wt)
	return false
}

func (u *UI) filesListError(wt core.ID) string {
	if src, ok := u.editorSrc.(listErrorSource); ok {
		return src.FileListError(wt)
	}
	return ""
}

func (u *UI) layoutFilesStatus(gtx layout.Context, wt core.Worktree, body layout.Widget) layout.Dimensions {
	reading := u.filesReading(gtx, wt.ID)
	failed := u.filesListError(wt.ID)
	if failed != "" {
		if u.files.retry.Clicked(gtx) {
			u.refreshFiles(wt.ID)
		}
		if u.files.copyErr.Clicked(gtx) {
			u.SetPendingCopy(failed)
		}
	}
	if !reading && failed == "" {
		return body(gtx)
	}
	var children []layout.FlexChild
	if reading {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: theme.Pad, Right: theme.Pad, Top: theme.PadSmall, Bottom: theme.PadSmall}.Layout(gtx, kit.LabelledBox("files:reading", func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(u.spinnerSmall(theme.TextDim)),
					kit.Hspace(theme.PadSmall),
					layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Reading the files of "+wt.DisplayName()+"…").Layout),
				)
			}))
		}))
	}
	if failed != "" {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: theme.PadSmall, Right: theme.PadSmall, Bottom: theme.PadSmall}.Layout(gtx, kit.LabelledBox("files:read-failed", func(gtx layout.Context) layout.Dimensions {
				return u.layoutReadFailed(gtx, wt, failed)
			}))
		}))
	}
	children = append(children, layout.Flexed(1, body))
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func (u *UI) layoutReadFailed(gtx layout.Context, wt core.Worktree, failed string) layout.Dimensions {
	m := op.Record(gtx.Ops)
	dims := layout.UniformInset(theme.PadSmall).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		out := u.Label(theme.FontMono, theme.TextSizeSmall, theme.TextDim, failed)
		out.MaxLines = 4
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(u.Label(theme.FontUIMedium, theme.TextSizeSmall, theme.Danger, "Couldn't read the files of "+wt.DisplayName()).Layout),
			kit.Vspace(2),
			layout.Rigid(out.Layout),
			kit.Vspace(theme.PadSmall),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.SmallButton(gtx, &u.files.retry, "btn:files-try-again", "Try Again", false)
					}),
					kit.Hspace(theme.PadSmall),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.SmallButton(gtx, &u.files.copyErr, "btn:files-copy-error", "Copy", false)
					}),
				)
			}),
		)
	})
	call := m.Stop()
	rr := gtx.Dp(theme.Radius)
	defer clip.UniformRRect(image.Rectangle{Max: dims.Size}, rr).Push(gtx.Ops).Pop()
	kit.FillRect(gtx, dims.Size, theme.BlockedTint)
	call.Add(gtx.Ops)
	return dims
}

type selSeen struct {
	sel  string
	seen bool
}

func (u *UI) keepTreeSelections() {
	u.keepTreeSelection(&u.FilesSelFile, &u.files.selSeen[0])
	u.keepTreeSelection(&u.SpacesSelFile, &u.files.selSeen[1])
}

func (u *UI) keepTreeSelection(sel *string, seen *selSeen) {
	if seen.sel != *sel {
		*seen = selSeen{sel: *sel}
	}
	if windowview.IsHiddenSel(*sel) {
		return
	}
	w, p, ok := strings.Cut(*sel, "\x00")
	if !ok || p == "" {
		return
	}
	wt := core.ID(w)
	t, ok := u.FileTreeOf(wt)
	if !ok {
		return
	}
	if t.Files[p] || t.Dirs[p] {
		seen.seen = true
		return
	}
	if !seen.seen {
		return
	}
	for d := path.Dir(p); ; d = path.Dir(d) {
		if d == "." {
			*sel = ""
			return
		}
		if t.Dirs[d] {
			*sel = uiview.DirKey(wt, d)
			return
		}
	}
}
