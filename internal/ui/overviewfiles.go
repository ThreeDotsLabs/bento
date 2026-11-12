package ui

import (
	"image"

	"gioui.org/layout"
	"gioui.org/op"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/review"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type ovFilesW struct {
	round2   core.ID
	ctx      *shipCtx
	ctxFrame uint64
}

func (v *overviewView) shipCtxOf(u *UI, gtx layout.Context, wt core.Worktree, card core.ApprovalCard) *shipCtx {
	f := &v.files
	if f.ctx == nil || f.ctxFrame != u.frameN || f.ctx.card.ID != card.ID || f.ctx.card.Proposal != card.Proposal || f.ctx.wt.ID != wt.ID {
		f.ctx, f.ctxFrame = u.newShipCtx(gtx, wt, card, ""), u.frameN
	}
	return f.ctx
}

func (v *overviewView) filesWorktree(u *UI) (core.Worktree, bool) {
	if !u.overviewInside() || v.cur.kind != ovKindShip || v.frontView() != core.ShipViewChanges {
		return core.Worktree{}, false
	}
	s, ok := v.shownOf(v.curID)
	if !ok || s.wt == nil {
		return core.Worktree{}, false
	}
	return *s.wt, true
}

func (v *overviewView) shipStepBody(u *UI, gtx layout.Context, s *ovShown, size image.Point, view string) layout.Dimensions {
	gtx.Constraints = layout.Exact(size)
	fillRect(gtx, size, theme.Bg)
	if v.newer.ID != "" {
		bar := v.newerBar(u, gtx, s)
		size = image.Pt(size.X, max(size.Y-bar, 0))
		gtx.Constraints = layout.Exact(size)
		defer op.Offset(image.Pt(0, bar)).Push(gtx.Ops).Pop()
	}
	if s.wt == nil || v.cur.card.ID == "" {
		return layout.Dimensions{Size: size}
	}
	if g, _ := v.arrival.guarding(s.it.PaneID, gtx.Now); g {
		gtx = gtx.Disabled()
	}
	h := u.cardWidgets(v.cur.card.ID).home(homeOverviewShip)
	card, _ := u.see(gtx, h, homeOverviewShip, v.cur.card, false)
	c := v.shipCtxOf(u, gtx, *s.wt, card)
	c.behind, c.home = v.newer.ID != "", h
	u.shipClicks(gtx, c)
	if v.files.round2 != "" && v.files.round2 == c.card.ID {
		v.files.round2 = ""
		if p := u.changedSinceReview(c.wt, c.card); p != "" {
			u.shipChangesOf(homeOverviewShip).showLater("ship:draft\x00"+p, "")
		}
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 28, Right: 28, Bottom: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, u.shipHeadLines(c)...)
			})
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.shipNotesBar(gtx, c) }),
		layout.Rigid(hline(theme.Border)),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min = gtx.Constraints.Max
			if c.behind {
				gtx = gtx.Disabled()
			}
			return u.shipViewBody(gtx, c, view)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.sendBackBox(gtx, c) }),
		layout.Rigid(hline(theme.Border)),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.shipFooter(gtx, c) }),
	)
}

func (u *UI) changedSinceReview(wt core.Worktree, card core.ApprovalCard) string {
	if u.changes == nil {
		return ""
	}
	ch, ok := u.changes.Changes(wt.ID)
	if !ok {
		return ""
	}
	var hashes map[string]string
	if in, ok := u.changes.Insights(wt.ID); ok {
		hashes = in.Hashes
	}
	marks := marksByPath(wt.Review.Marks)
	for _, f := range ch.Files {
		if m, ok := marks[f.Path]; ok && review.Ticked(wt.Changes, f) && hashes[f.Path] != "" && m.Hash != hashes[f.Path] {
			return f.Path
		}
	}
	return ""
}

func marksByPath(marks []core.ReviewMark) map[string]core.ReviewMark {
	out := make(map[string]core.ReviewMark, len(marks))
	for _, m := range marks {
		if _, ok := out[m.Path]; !ok {
			out[m.Path] = m
		}
	}
	return out
}

func (v *overviewView) filesAction(u *UI, a keymap.Action) bool {
	wt, ok := v.filesWorktree(u)
	if !ok {
		return false
	}
	return u.shipChangesActionIn(homeOverviewShip, a, wt)
}

func (v *overviewView) keepsInFiles(u *UI, a keymap.Action) bool {
	if _, ok := v.filesWorktree(u); !ok {
		return false
	}
	if info, ok := keymap.Lookup(a); ok && info.Scope == keymap.Diff {
		return true
	}
	return a == keymap.MarkReviewed || a == keymap.FindInPage || a == keymap.EditCopy || a == keymap.EditSelectAll
}
