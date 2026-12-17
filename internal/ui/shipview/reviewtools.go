package shipview

import (
	"gioui.org/layout"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
)

func (v *PullsView) id() string {
	if v.Tab {
		return "commit-tab"
	}
	if v.Branch {
		return "branch"
	}
	return "pulls"
}

func (v *PullsView) FilterID() string { return v.id() }

func (v *PullsView) handleTreeTools(u *ShipView, gtx layout.Context) {
	if v.searchBtn.Clicked(gtx) && v.fileFilter != nil {
		u.ShareClick(keymap.FilterFiles)
		u.SetFocusArea(v.Area())
		u.SetLastToolWindow(v.Window())
		v.fileFilter.Show()
	}
	if v.expandAll.Clicked(gtx) && len(v.Rows) > 0 {
		u.ShareClick(keymap.ExpandAll)
		v.FoldAll(false)
	}
	if v.collapseAll.Clicked(gtx) && len(v.Rows) > 0 {
		u.ShareClick(keymap.CollapseAll)
		v.FoldAll(true)
	}
}

func (v *PullsView) treeTools(u *ShipView) []layout.FlexChild {
	id := v.id()
	return []layout.FlexChild{
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if v.FilesFrame < v.Frame-1 || v.fileFilter == nil {
				return layout.Dimensions{}
			}
			return u.ActionTip(gtx, id+":filter", "Filter Files", keymap.FilterFiles, kit.TipBelow, func(gtx layout.Context) layout.Dimensions {
				return u.IconButton(gtx, u.For(&v.searchBtn, keymap.FilterFiles), id+":filter", u.Icons().Search, v.fileFilter.Open, 22)
			})
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.FoldAllButtons(gtx, u.Icons(), id, &v.expandAll, &v.collapseAll, 22)
		}),
	}
}
