package ui

import (
	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
	"github.com/ThreeDotsLabs/bento/internal/ui/windowview"
)

func (u *UI) AgentMenuItems(ag core.Agent) []menus.MenuItem {
	return u.AgentGroup(ag, windowview.AgentAt{})
}

func (u *UI) SpaceMenuItems(id core.ID) []menus.MenuItem {
	for i := range u.state.Spaces {
		if u.state.Spaces[i].ID == id {
			return u.SpaceMenu(u.state.Spaces[i], i)
		}
	}
	return nil
}

func (u *UI) WorktreeMenuItems(gtx layout.Context, id core.ID) []menus.MenuItem {
	for i := range u.state.Spaces {
		sp := &u.state.Spaces[i]
		for j := range sp.Worktrees {
			if sp.Worktrees[j].ID == id {
				return u.WorktreeMenu(gtx, *sp, sp.Worktrees[j])
			}
		}
	}
	return nil
}

func (u *UI) TabMenus() *menus.Menus { return &u.Menus }

func (u *UI) SheetTop() int { return max(u.tabsBottom, u.bodyTop) }

func (u *UI) CopyText(gtx layout.Context, text string) { uiview.CopyText(gtx, text) }

func (u *UI) OpenWhileSheet() {
	u.ClosePopup()
	u.usageTab.OpenWhileSheet()
}

func (u *UI) layoutUsageTab(gtx layout.Context) layout.Dimensions {
	return u.usageTab.LayoutTab(gtx)
}

func (u *UI) layoutBudgetWhileSheet(gtx layout.Context) {
	u.usageTab.LayoutWhileSheet(gtx)
}
