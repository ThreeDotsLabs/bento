package ui

import (
	"image"

	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

func comingOf(n *core.Notice, sp *core.Space) bool {
	if n.Kind != core.CreateKind || n.SpaceID != sp.ID || n.Progress == nil || !n.Progress.Running {
		return false
	}
	for i := range sp.Worktrees {
		if sp.Worktrees[i].Branch == n.Branch {
			return false
		}
	}
	return true
}

func (u *UI) comingWorktrees(sp *core.Space) int {
	n := 0
	for i := range u.state.Notices {
		if comingOf(&u.state.Notices[i], sp) {
			n++
		}
	}
	return n
}

func (u *UI) comingRows(rows []treeRow, sp *core.Space, idx int) []treeRow {
	for i := range u.state.Notices {
		if comingOf(&u.state.Notices[i], sp) {
			rows = append(rows, treeRow{space: sp, index: idx, coming: true, n: int32(i)})
		}
	}
	return rows
}

func (v *spacesView) layoutComingRow(u *UI, gtx layout.Context, r treeRow) layout.Dimensions {
	if int(r.n) >= len(u.state.Notices) || !comingOf(&u.state.Notices[r.n], r.space) {
		return layout.Dimensions{}
	}
	n := u.state.Notices[r.n]
	st := u.row(n.ID)
	name := r.space.Name + "/" + n.Branch
	gtx.Constraints = layout.Exact(image.Pt(gtx.Constraints.Max.X, gtx.Dp(theme.RowHeight)))
	return u.area("worktree-creating:"+name, func(gtx layout.Context) layout.Dimensions {
		return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return v.comingRow(u, gtx, st, n, name)
		})
	})(gtx)
}

func (v *spacesView) comingRow(u *UI, gtx layout.Context, st *rowState, n core.Notice, name string) layout.Dimensions {
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		hspace(theme.PadSmall+theme.Indent),
		hspace(theme.IconChevron),
		hspace(theme.PadSmall),
		layout.Rigid(u.dotWidget(core.Idle, true)),
		hspace(theme.Pad),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			branch := u.label(theme.FontUI, theme.TextSize, theme.TextDim, n.Branch)
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
				layout.Flexed(1, branch.Layout),
				hspace(theme.PadSmall),
				layout.Rigid(u.label(theme.FontUI, theme.TextSizeNote, theme.TextDim, "creating").Layout),
				hspace(theme.PadSmall),
			)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			dims := u.hoverArea(gtx, &st.pushTip, func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Right: theme.PadSmall}.Layout(gtx, labelledBox("create-spinner:"+name, u.loader(theme.StatusColor(core.Working), loaderSmall)))
			})
			if st.pushTip.showing(gtx.Now) && u.modal() == "" {
				u.tooltipBox(gtx, "tooltip:create:"+name, dims.Size, tipRight, 360, u.label(theme.FontUI, theme.TextSizeSmall, theme.Text, pushLine(n, gtx.Now)).Layout)
			}
			return dims
		}),
		hspace(theme.Pad),
	)
}
