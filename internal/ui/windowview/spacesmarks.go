package windowview

import (
	"fmt"
	"image"

	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
)

type RowMark struct {
	Click widget.Clickable
	Tip   kit.Tooltip
}

func (u *WindowView) pinnedMark(gtx layout.Context, m *RowMark, id string, hasCard bool, ink layout.Widget) layout.Dimensions {
	if !hasCard {
		return ink(gtx)
	}
	if m.Click.Clicked(gtx) {
		u.PinTip(gtx, &m.Tip)
	}
	u.NoTabStop(&m.Click)
	return u.RowMark(gtx, &m.Click, &m.Tip, id, ink)
}

func (v *SpacesView) markCards(u *WindowView, gtx layout.Context, st *RowState, sp core.Space, wt core.Worktree, hasDirty bool, dirty core.Dirty, hasFresh bool, fresh core.Freshness, hasShare bool, row image.Point) {
	id := sp.Name + "/" + wt.Branch
	if hasDirty && dirty.Err == "" {
		u.RowMarkCard(gtx, &st.dirtyMark.Tip, "dirty:"+id, row, func(gtx layout.Context) layout.Dimensions { return u.DirtyCard(gtx, sp, wt, dirty, &st.dirty) })
	}
	if hasFresh {
		u.RowMarkCard(gtx, &st.freshMark.Tip, "fresh:"+id, row, func(gtx layout.Context) layout.Dimensions { return u.FreshCard(gtx, sp, wt, fresh, &st.fresh) })
	}
	badge, want := u.PrCards(sp.Name, wt, &st.pr)
	if badge != nil {
		pr, _ := u.Pulls().PRForBranch(wt.ID)
		u.RowMarkCard(gtx, &st.pr.Tip, fmt.Sprintf("pr-badge:%s:%d", id, pr.Number), row, badge)
	}
	u.RowMarkCard(gtx, &st.pr.WantTip, "pr-suggest:"+id, row, want)
	if hasShare {
		u.RowMarkCard(gtx, &st.shareTip, "usage:worktree-share:"+id, row, func(gtx layout.Context) layout.Dimensions { return u.WorktreeTooltip(gtx, sp, wt) })
	}
}
