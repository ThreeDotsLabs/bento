package shipview

import (
	"image"

	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/review"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

const CommitFoldDirsAbove = 300

type CommitTabFiles struct {
	Tree PullsView
	edge shipStepsEdge
}

func commitSrc(oid string) uiview.FileSource { return uiview.FileSource{Commit: oid} }

func (u *ShipView) LayoutCommitFiles(gtx layout.Context, wt core.Worktree, shown gitdiff.CommitShown, diff layout.Widget) layout.Dimensions {
	c := &u.Cm
	v := &c.Tree
	v.Tab = true
	src := commitSrc(shown.OID)
	var ins review.Insights
	if u.Commits() != nil {
		ins, _ = u.Commits().CommitInsights(wt.ID, shown.OID)
	}
	sel := src.Selected(wt)
	v.foldDirs, v.openDir = len(shown.Changes.Files) > CommitFoldDirsAbove, sel
	v.handleSort(u, gtx)
	v.filterInput(u, gtx, wt, src)
	v.buildFiles(u, wt, src, nil, shown.Changes, ins)
	if _, ok := v.byPath[sel]; !ok && len(v.Files) > 0 && gtx.Enabled() {
		u.Sink().Push(src.SelectCmd(wt.ID, v.Files[0].Path, true))
	}
	size := gtx.Constraints.Max
	gtx.Constraints = layout.Exact(size)
	c.edge.update(u, gtx, size.X)
	treeW := u.shipStepsWidth(gtx, size.X)
	defer c.edge.layout(gtx, treeW, size.Y)
	return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints = layout.Exact(image.Pt(treeW, size.Y))
			kit.FillRect(gtx, gtx.Constraints.Max, kit.PaneColumnFill())
			return u.Area("commit-tab:tree", func(gtx layout.Context) layout.Dimensions {
				return v.layoutCommitTree(u, gtx, wt, shown)
			})(gtx)
		}),
		layout.Rigid(uiview.Vline(theme.Border)),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			if len(shown.Changes.Files) == 0 {
				kit.Fill(gtx, theme.Bg)
				return u.EmptyHint(gtx, "This commit changes no files.")
			}
			return diff(gtx)
		}),
	)
}

func (v *PullsView) layoutCommitTree(u *ShipView, gtx layout.Context, wt core.Worktree, shown gitdiff.CommitShown) layout.Dimensions {
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return v.filesRow(u, gtx) }),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return v.filterRow(u, gtx) }),
		layout.Rigid(kit.Hline(theme.Border)),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			switch {
			case len(shown.Changes.Files) == 0:
				return u.EmptyHint(gtx, "No changed files.")
			case v.fileFilter.Active() && len(v.Rows) == 0:
				return u.TreeFilterEmpty(gtx, v.fileFilter, v.FilterID())
			}
			return v.fileList(u, gtx, wt)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return v.filterFoot(u, gtx) }),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.BatchRow(gtx, wt, &u.ShipBatchWidgets().CommitTabRow, v.id()+":batch")
		}),
	)
}

func (u *ShipView) CommitTreeFiles(oid string) []string {
	v := &u.Cm.Tree
	if v.Src.Commit != oid {
		return nil
	}
	out := make([]string, len(v.Files))
	for i, f := range v.Files {
		out[i] = f.Path
	}
	return out
}

func (u *ShipView) StepCommitFile(wt core.Worktree, oid string, step int) {
	files := u.CommitTreeFiles(oid)
	if len(files) == 0 {
		return
	}
	src := commitSrc(oid)
	sel := src.Selected(wt)
	cur := -1
	for i, p := range files {
		if p == sel {
			cur = i
		}
	}
	next := min(max(cur+step, 0), len(files)-1)
	if cur == -1 {
		next = 0
	}
	u.Sink().Push(src.SelectCmd(wt.ID, files[next], true))
}

func (u *ShipView) MarkCommitFileReviewed(wt core.Worktree) {
	v := &u.Cm.Tree
	if v.Src.Commit == "" {
		return
	}
	v.MarkSelectionAndMoveOn(u, wt)
}
