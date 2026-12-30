package ui

import (
	"fmt"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (u *UI) askRemoveFromBento(wts []core.Worktree) {
	if len(wts) == 0 {
		return
	}
	u.OpenConfirm(fromBentoQuestion(u.state, wts, u.UnsavedIn, u.removeInIt))
}

func (u *UI) allFromBento(sel []uiview.Selected) ([]core.Worktree, bool) {
	var wts []core.Worktree
	for _, s := range sel {
		if !u.state.RemEnvGone(s.Wt) || s.Wt.Removing {
			return nil, false
		}
		wts = append(wts, s.Wt)
	}
	return wts, len(wts) > 0
}

func fromBentoQuestion(st *core.State, wts []core.Worktree, unsaved func(core.ID) []string, inIt func(core.Worktree) []string) uiview.ConfirmSpec {
	place := st.RemEnvLeftName(wts[0])
	for _, wt := range wts[1:] {
		if st.RemEnvLeftName(wt) != place {
			place = "their remote environments"
		}
	}
	var names []string
	var ids []core.ID
	var open, lost []string
	for _, wt := range wts {
		names = append(names, wt.DisplayName())
		ids = append(ids, wt.ID)
		open = append(open, inIt(wt)...)
		lost = append(lost, unsaved(wt.ID)...)
	}
	spec := uiview.ConfirmSpec{Action: "Remove From Bento", Plain: true}
	if len(open) > 0 {
		lines, lineIDs := askLines("open", open, func(s string) string { return s })
		spec.Rows = append(spec.Rows, uiview.ConfirmRow{Id: "in-it", Kind: "In it", Lines: lines, LineIds: lineIDs,
			What: "closes here; it ended with " + place, Prose: true})
	}
	if says := core.WaitingGoesSays(st.WaitingIn(wts...), map[bool]string{true: "the worktree", false: "the worktrees"}[len(wts) == 1]); says != "" {
		spec.Rows = append(spec.Rows, waitingRow(says))
	}
	if len(lost) > 0 {
		lines, lineIDs := askLines("unsaved", lost, func(s string) string { return s })
		spec.Rows = append(spec.Rows, uiview.ConfirmRow{Id: "unsaved", Kind: "Unsaved", Lost: true, Lines: lines, LineIds: lineIDs,
			What: fmt.Sprintf("%s · lost: bento can't write %s to %s", counted(len(lost), "file", "files"), itThem(len(lost)), place)})
		spec.Plain = false
	}
	if len(wts) == 1 {
		wt := wts[0]
		name := wt.DisplayName()
		spec.Title = fmt.Sprintf("Remove %s from bento?", name)
		spec.Message = fmt.Sprintf("%s is no longer in bento, so nothing can reach %s again. %s", place, name, core.FromBentoStays(wt.Branch, place))
		spec.Cmd = core.RemoveWorktree{ID: wt.ID, FromBentoOnly: true, KeepDefaults: true}
		return spec
	}
	spec.Title = fmt.Sprintf("Remove %d worktrees from bento?", len(wts))
	spec.Message = fmt.Sprintf("%s is no longer in bento, so nothing can reach %s again. Their folders and branches stay on %s.", place, MoveNowNames(names), place)
	if len(names) > 3 {
		spec.Rows = append([]uiview.ConfirmRow{{Id: "worktrees", Name: kit.Plural(len(names), "worktree", "worktrees"), Names: names, Prose: true}}, spec.Rows...)
	}
	spec.Cmd = core.RemoveWorktrees{IDs: ids, FromBentoOnly: true}
	return spec
}

func itThem(n int) string {
	if n == 1 {
		return "it"
	}
	return "them"
}
