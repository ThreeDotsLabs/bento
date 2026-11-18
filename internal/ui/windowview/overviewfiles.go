package windowview

import (
	"image"

	"gioui.org/layout"
	"gioui.org/op"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/review"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type ovFilesW struct {
	round2 core.ID
	ship   OvShipFrame
}

type OvShipFrame struct {
	Ctx   any
	Frame uint64
}

func (v *OverviewView) FilesWorktree(u *WindowView) (core.Worktree, bool) {
	if !u.OverviewInside() || v.Cur.kind != ovKindShip || v.FrontView() != core.ShipViewChanges {
		return core.Worktree{}, false
	}
	s, ok := v.ShownOf(v.CurID)
	if !ok || s.wt == nil {
		return core.Worktree{}, false
	}
	return *s.wt, true
}

func (v *OverviewView) shipStepBody(u *WindowView, gtx layout.Context, s *OvShown, size image.Point, view string) layout.Dimensions {
	gtx.Constraints = layout.Exact(size)
	kit.FillRect(gtx, size, theme.Bg)
	if v.newer.ID != "" {
		bar := v.newerBar(u, gtx, s)
		size = image.Pt(size.X, max(size.Y-bar, 0))
		gtx.Constraints = layout.Exact(size)
		defer op.Offset(image.Pt(0, bar)).Push(gtx.Ops).Pop()
	}
	if s.wt == nil || v.Cur.Card.ID == "" {
		return layout.Dimensions{Size: size}
	}
	if g, _ := v.Arrival.Guarding(s.It.PaneID, gtx.Now); g {
		gtx = gtx.Disabled()
	}
	wt, card := u.OverviewShipSee(gtx, &v.files.ship, *s.wt, v.Cur.Card, v.newer.ID != "")
	if v.files.round2 != "" && v.files.round2 == card.ID {
		v.files.round2 = ""
		if p := u.changedSinceReview(wt, card); p != "" {
			u.ShowShipFileLater(uiview.HomeOverviewShip, "ship:draft\x00"+p)
		}
	}
	if v.shipPRShows(u) {
		p := v.Cur.pr
		ps := u.PrSendFor(s.wt.ID, v.prFieldFrom(u, v.Cur))
		v.prFootClicks(u, gtx, s, p, ps)
		return u.OverviewShipLayout(gtx, &v.files.ship, view,
			func(gtx layout.Context) layout.Dimensions {
				return v.shipPRPart(u, gtx, s, ps, size.Y*3/5)
			},
			func(gtx layout.Context) layout.Dimensions { return v.prFoot(u, gtx, s, ps) },
		)
	}
	return u.OverviewShipLayout(gtx, &v.files.ship, view, nil, nil)
}

func (u *WindowView) changedSinceReview(wt core.Worktree, card core.ApprovalCard) string {
	if u.Changes() == nil {
		return ""
	}
	ch, ok := u.Changes().Changes(wt.ID)
	if !ok {
		return ""
	}
	var hashes map[string]string
	if in, ok := u.Changes().Insights(wt.ID); ok {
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

func (v *OverviewView) FilesAction(u *WindowView, a keymap.Action) bool {
	wt, ok := v.FilesWorktree(u)
	if !ok {
		return false
	}
	return u.ShipChangesActionIn(uiview.HomeOverviewShip, a, wt)
}

func (v *OverviewView) KeepsInFiles(u *WindowView, a keymap.Action) bool {
	if _, ok := v.FilesWorktree(u); !ok {
		return false
	}
	if info, ok := keymap.Lookup(a); ok && info.Scope == keymap.Diff {
		return true
	}
	return a == keymap.MarkReviewed || a == keymap.FindInPage || a == keymap.EditCopy || a == keymap.EditSelectAll
}
