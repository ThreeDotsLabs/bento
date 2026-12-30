package shipview

import (
	"fmt"
	"strings"

	"gioui.org/layout"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/forge"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (u *ShipView) MergeWaitMark(gtx layout.Context, space string, wt core.Worktree) layout.Dimensions {
	w := wt.RemoveOnMerge
	if w == nil || wt.Removing {
		return layout.Dimensions{}
	}
	id := "merge-wait:" + space + "/" + wt.DisplayName()
	return layout.Inset{Left: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		t := u.Tip(id)
		dims := u.HoverArea(gtx, t, u.Area(id, func(gtx layout.Context) layout.Dimensions {
			return kit.SmallIconColour(gtx, u.Icons().CheckPending, 12, theme.TextFaint)
		}))
		if t.Showing(gtx.Now) && u.Modal() == "" {
			l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.Text, MergeWaitTip(*w))
			l.MaxLines = 0
			u.TooltipBox(gtx, "tooltip:"+id, dims.Size, kit.TipRight, 300, l.Layout)
		}
		return dims
	})
}

func MergeWaitTip(w core.MergeRemoval) string {
	return "Removes when " + w.WaitWords() + ", requested by " + mergeWaitAsker(w) + " (only if clean, with Undo). Use Keep It to cancel."
}

func (u *ShipView) RemoveWhenMergedItem(sp core.Space, wt core.Worktree) menus.MenuItem {
	item := menus.MenuItem{Id: "remove-when-merged", Label: "Remove When Merged", Hint: u.Hint(keymap.RemoveWhenMerged), Of: keymap.RemoveWhenMerged}
	var pr forge.PR
	ok := false
	if u.Pulls() != nil {
		pr, ok = u.Pulls().PRForBranch(wt.ID)
	}
	switch {
	case len(sp.Worktrees) > 0 && sp.Worktrees[0].ID == wt.ID:
		item.Disabled, item.Line = true, uiview.UpperFirst(core.MainCheckoutStays)
	case !ok:
		item.Disabled, item.Line = true, "No open pull request for "+wt.DisplayName()
	case !pr.Open():
		item.Disabled, item.Line = true, fmt.Sprintf("#%d is %s", pr.Number, PrStateWord(pr))
	default:
		item.Label = fmt.Sprintf("Remove When #%d Merges", pr.Number)
		item.Action = func() {
			now := u.Now()
			u.Sink().Push(core.RemoveWhenMerged{ID: wt.ID, By: "you", PR: pr.Number, At: now})
			u.Sink().Push(core.AddNotice{Notice: core.Notice{
				Title: fmt.Sprintf("%s goes when #%d merges", wt.DisplayName(), pr.Number), Body: "Only if nothing would be lost then, with Undo",
				Info: true, Until: now.Add(core.DeleteUndoFor), WorktreeID: wt.ID,
				Actions: []core.NoticeAction{{Label: "Keep It", Cmd: core.KeepWorktree{ID: wt.ID}}},
			}})
		}
	}
	return item
}

func (u *ShipView) KeepItItem(wt core.Worktree) (menus.MenuItem, bool) {
	w := wt.RemoveOnMerge
	if w == nil {
		return menus.MenuItem{}, false
	}
	label := "Keep It (Don't Remove When " + strings.TrimSuffix(w.WaitWords(), " merges") + " Merges)"
	if w.PR == 0 {
		label = "Keep It (Don't Remove When It Merges)"
	}
	return menus.MenuItem{Id: "keep-worktree", Label: label, Line: mergeWaitAsker(*w) + " asked: it goes only if nothing would be lost then, with Undo",
		Action: func() { u.Sink().Push(core.KeepWorktree{ID: wt.ID, User: true}) }}, true
}

func mergeWaitAsker(w core.MergeRemoval) string {
	if by := strings.TrimSpace(w.By); by != "" {
		return by
	}
	return "an agent"
}
