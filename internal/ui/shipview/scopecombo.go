package shipview

import (
	"gioui.org/layout"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/github"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (v *PullsView) layoutScopeRow(u *ShipView, gtx layout.Context, wt core.Worktree, src uiview.FileSource, d github.Detail) layout.Dimensions {
	if !u.HasScopeCombo(wt, src) {
		return layout.Dimensions{}
	}
	return layout.Inset{Left: theme.Pad, Right: theme.Pad, Top: theme.PadSmall, Bottom: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.LayoutScopeChip(gtx, &v.scope, "scope-chip", wt, src, d)
			}),
			layout.Flexed(1, layout.Spacer{}.Layout),
		)
	})
}
