package shipview

import (
	"gioui.org/layout"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

const BranchTitle = "Branch"

func (v *PullsView) LayoutBranch(u *ShipView) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		v.Frame++
		uiview.SweepRowStates(v.states, v.Frame)
		wt, hasWT := u.DockWorktree()
		refreshed := v.refresh.Clicked(gtx)
		if refreshed && hasWT {
			u.ShareClick(keymap.RefreshPulls)
			u.Sink().Push(core.RefreshPRs{WorktreeID: wt.ID})
		}
		side := core.SideChanges
		if hasWT {
			side = u.BranchSide(wt)
		}
		tools := v
		if hasWT && wt.PR.Branch.History.OpenFrom(side) != "" {
			tools = &u.Log.Commit.Tree
		}
		tools.handleTreeTools(u, gtx)
		listShown := side == core.SideHistory && wt.PR.Branch.History.Open == ""
		if refreshed && hasWT && side == core.SideHistory && u.Logs() != nil {
			u.Logs().RetryLog(wt.ID)
		}
		toolbar := func(gtx layout.Context) layout.Dimensions {
			children := tools.treeTools(u)
			if listShown {
				children = []layout.FlexChild{layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.historyTools(gtx, wt) })}
			}
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.ActionTip(gtx, "branch:refresh", "", keymap.RefreshPulls, kit.TipBelow, func(gtx layout.Context) layout.Dimensions {
					busy := false
					if hasWT && u.Branches() != nil {
						_, loaded := u.Branches().BranchInfo(wt.ID)
						busy = !loaded
					}
					return u.RefreshButton(gtx, u.For(&v.refresh, keymap.RefreshPulls), "branch:refresh", busy)
				})
			}))
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
		}
		if sp, ok := u.ActiveNoGit(); ok && hasWT {
			return u.ToolWindow(gtx, BranchTitle, v.Area(), toolbar, func(gtx layout.Context) layout.Dimensions {
				return u.NoGitWindow(gtx, "branch:no-git", sp)
			})
		}
		return u.ToolWindow(gtx, BranchTitle, v.Area(), toolbar, func(gtx layout.Context) layout.Dimensions {
			switch {
			case u.Branches() == nil:
				return u.EmptyHint(gtx, "Git is not connected.")
			case !hasWT:
				return u.EmptyHint(gtx, "Open a worktree to compare its branch.")
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return v.sideSwitch(u, gtx, wt, side) }),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					switch {
					case side == core.SideHistory:
						return v.layoutHistory(u, gtx, wt)
					case wt.PR.Branch.History.ChangesOpen != "":
						return v.layoutWindowCommit(u, gtx, wt, core.SideChanges)
					}
					u.Log.Commit.SeenList(wt.ID, core.SideChanges)
					return v.layoutComparison(u, gtx, wt)
				}),
			)
		})
	}
}

func (v *PullsView) layoutComparison(u *ShipView, gtx layout.Context, wt core.Worktree) layout.Dimensions {
	info, ok := u.Branches().BranchInfo(wt.ID)
	if !ok {
		return u.LoadingHint(gtx, "Comparing "+wt.Branch+" with its base…", u.readLoad(wt.ID, "git is comparing", wt.Branch+" with its base", "load/compare"))
	}
	return v.layoutBranchReview(u, gtx, wt, info)
}
