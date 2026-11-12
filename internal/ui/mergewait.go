package ui

import (
	"strings"

	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

func (u *UI) mergeWaitMark(gtx layout.Context, space string, wt core.Worktree) layout.Dimensions {
	w := wt.RemoveOnMerge
	if w == nil || wt.Removing {
		return layout.Dimensions{}
	}
	id := "merge-wait:" + space + "/" + wt.DisplayName()
	return layout.Inset{Left: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		t := u.tip(id)
		dims := u.hoverArea(gtx, t, u.area(id, func(gtx layout.Context) layout.Dimensions {
			return smallIconColour(gtx, u.icons.checkPending, 12, theme.TextFaint)
		}))
		if t.showing(gtx.Now) && u.modal() == "" {
			l := u.label(theme.FontUI, theme.TextSizeSmall, theme.Text, mergeWaitTip(*w))
			l.MaxLines = 0
			u.tooltipBox(gtx, "tooltip:"+id, dims.Size, tipRight, 300, l.Layout)
		}
		return dims
	})
}

func mergeWaitTip(w core.MergeRemoval) string {
	by := strings.TrimSpace(w.By)
	if by == "" {
		by = "an agent"
	}
	return "Goes when " + w.WaitWords() + ", as " + by + " asked: only if nothing would be lost then, with Undo. Keep It in its menu calls this off."
}

func (u *UI) keepItItem(wt core.Worktree) (menuItem, bool) {
	w := wt.RemoveOnMerge
	if w == nil {
		return menuItem{}, false
	}
	label := "Keep It (Don't Remove When " + strings.TrimSuffix(w.WaitWords(), " merges") + " Merges)"
	if w.PR == 0 {
		label = "Keep It (Don't Remove When It Merges)"
	}
	return menuItem{id: "keep-worktree", label: label, action: func() { u.sink.Push(core.KeepWorktree{ID: wt.ID, User: true}) }}, true
}
