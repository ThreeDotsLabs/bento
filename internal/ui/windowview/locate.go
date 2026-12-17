package windowview

import (
	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (v *SpacesView) LocateOpened(u *WindowView) {
	space, worktree := u.SpacesAt()
	if space == "" {
		return
	}
	if f := u.NamesFilter(); f.Open {
		f.Close()
	}
	if sp, ok := u.State().Space(space); ok && sp.Collapsed && worktree != "" {
		u.Sink().Push(core.ToggleSpaceCollapsed{ID: space})
	}
	u.DropSpacesSelection()
	u.SpacesSelWorktree = worktree != ""
	u.SpacesSelFile = ""
	v.FollowAgain()
}

func (v *AgentsView) LocateOpened(u *WindowView) {
	tab, ok := u.State().ActiveTab()
	if !ok {
		return
	}
	ag, ok := u.State().AgentForPane(tab.Active().ID)
	if !ok {
		return
	}
	if f := u.AgentsFilter(); f.Open {
		f.Close()
	}
	if u.State().Sidebar.AgentsGroupFolded(ag.SpaceID) {
		v.toggleFold(u, ag.SpaceID, false)
	}
	v.head = ""
	v.FollowAgain()
}

func (v *SpacesView) locateButton(u *WindowView, gtx layout.Context) layout.Dimensions {
	if v.locate.Clicked(gtx) {
		u.ShareClick(keymap.SelectOpenedFile)
		u.FocusToolWindow(gtx, uiview.TwSpaces)
		v.LocateOpened(u)
	}
	return u.ButtonTip(gtx, "spaces:locate", "Select Opened Worktree", &v.locate, keymap.SelectOpenedFile, kit.TipBelow, func(gtx layout.Context) layout.Dimensions {
		return u.IconButton(gtx, &v.locate.Clickable, "spaces:locate", u.Icons().Locate, false, 24)
	})
}

func (v *AgentsView) locateButton(u *WindowView, gtx layout.Context) layout.Dimensions {
	if v.locate.Clicked(gtx) {
		u.ShareClick(keymap.SelectOpenedFile)
		u.FocusToolWindow(gtx, uiview.TwAgents)
		v.LocateOpened(u)
	}
	return u.ButtonTip(gtx, "agents:locate", "Select Opened Agent", &v.locate, keymap.SelectOpenedFile, kit.TipBelow, func(gtx layout.Context) layout.Dimensions {
		return u.IconButton(gtx, &v.locate.Clickable, "agents:locate", u.Icons().Locate, false, 24)
	})
}
