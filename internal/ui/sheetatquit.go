package ui

import (
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (u *UI) SheetAtQuit() core.KeepSheetAtQuit {
	f := u.popup.task
	if f == nil || f.cont != nil || f.started || u.popup.Kind != uiview.PopupNewTab {
		return core.KeepSheetAtQuit{}
	}
	s := &core.SheetAtQuit{Request: u.taskRequest(f), Draft: f.draft, Again: f.again, Edited: f.edited, Back: f.given.on}
	if f.cancelled != nil {
		s.Cancelled = f.cancelled.foot
	}
	if p := f.proposal; p != nil && !p.gone && p.at < len(p.rows) {
		s.ProposalCard, s.ProposalRow = p.card, p.rows[p.at]
	}
	return core.KeepSheetAtQuit{Sheet: s}
}

func (u *UI) loadSheetAtQuit(state *core.State) {
	kept := state.SheetAtQuit
	if kept != nil {
		r := kept.Request
		u.sheetAgain.waiting = append(u.sheetAgain.waiting, waitingSheet{key: sheetAgainKey(r.SpaceID, r.Branch), branch: r.Branch, atQuit: kept})
	}
	for i := range state.Spaces {
		sp := &state.Spaces[i]
		r := sp.CancelledStart
		if r == nil || kept != nil && kept.Request.SpaceID == sp.ID {
			continue
		}
		req := *r
		u.sheetAgain.waiting = append(u.sheetAgain.waiting, waitingSheet{key: sheetAgainKey(sp.ID, req.Branch), branch: req.Branch, start: &req, foot: state.CancelledStartFoot(req)})
	}
}

func (u *UI) openSheetAtQuit(s *core.SheetAtQuit) {
	u.sink.Push(core.KeepSheetAtQuit{})
	r := s.Request
	sp, ok := u.state.Space(r.SpaceID)
	if !ok || sp.NoGit || len(sp.Worktrees) == 0 {
		return
	}
	if u.openProposalAtQuit(s, sp) {
		return
	}
	u.openSheetOf(r.SpaceID, "")
	f := u.popup.task
	if f == nil {
		return
	}
	if r.Parent != "" {
		if wt, ok := u.state.Worktree(r.Parent); ok {
			f.from = wt
		}
	}
	u.fillFromStart(f, sp, r)
	f.draft, f.again, f.edited, f.given.on = s.Draft, s.Again, s.Edited, s.Back
	if r.Existing || r.FromDefault {
		f.base.SetText(f.baseDefault)
	}
	if s.Cancelled != "" {
		u.cancelledOn(f, sp, r, s.Cancelled)
	}
}

func (u *UI) cancelledOn(f *taskField, sp core.Space, r core.NewWorktree, foot string) {
	f.cancelled = &startCancelled{foot: foot}
	if d := strings.TrimSpace(sp.TaskDraft); d != "" && d != strings.TrimSpace(r.Prompt) {
		f.cancelled.draft, f.cancelled.draftImages, f.cancelled.draftAt = sp.TaskDraft, sp.TaskDraftImages, sp.TaskDraftAt
	}
}
