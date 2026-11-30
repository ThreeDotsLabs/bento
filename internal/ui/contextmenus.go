package ui

import (
	"fmt"
	"path/filepath"

	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/shipview"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
	"github.com/ThreeDotsLabs/bento/internal/ui/windowview"
)

func (u *UI) SpaceMenu(sp core.Space, idx int) []menus.MenuItem {
	refresh := core.RefreshWorktrees{SpaceID: sp.ID}
	return []menus.MenuItem{
		shipview.NeedsGit(sp, menus.MenuItem{Id: "new-worktree", Label: "New Worktree…", Hint: u.Hint(keymap.NewWorktree), Of: keymap.NewWorktree, Action: func() { u.openNewWorktree(sp.ID) }}),
		shipview.NeedsGit(sp, menus.MenuItem{Id: "refresh-worktrees", Label: "Refresh Worktrees", Disabled: u.CommandBusy(refresh), Action: func() { u.sink.Push(refresh) }}),
		{Id: "rename-space", Label: "Rename", Hint: u.Hint(keymap.RenameSpace), Of: keymap.RenameSpace, Action: func() { u.StartRename(uiview.RenameSpace, sp.ID, sp.Name) }},
		menus.Separator(),
		u.spaceMoveItem("move-space-up", "Move Up", keymap.MoveSpaceUp, sp, -1),
		u.spaceMoveItem("move-space-down", "Move Down", keymap.MoveSpaceDown, sp, +1),
		menus.Separator(),
		u.placeBudgetItem("space-budget", core.BudgetOwner{Kind: core.BudgetOfSpace, ID: sp.ID}),
		u.spaceSettingsItem("space-settings", sp),
		u.addRemoteItem(sp),
		menus.Separator(),
		{Id: "close-space", Label: "Close Space", Hint: u.Hint(keymap.DeleteSelected), Of: keymap.DeleteSelected, Danger: true, Action: func() { u.closeSpace(sp) }},
	}
}

func (u *UI) LooserLines(picked core.Sandbox) []string {
	var out []string
	for _, o := range []sandbox.Option{sandbox.OptFiles, sandbox.OptHome, sandbox.OptNetwork} {
		if c := sandbox.Availability(picked.Type, o); c.Avail == sandbox.NotAvailable {
			out = append(out, "· "+o.Name()+": "+c.Text)
		}
	}
	if len(out) == 0 {
		out = append(out, "· bento's own tools reach every space, as they do outside a sandbox")
	}
	return out
}

func (u *UI) newAgentTabIn(sp core.Space, wt core.Worktree) (menus.MenuItem, bool) {
	var sub []menus.MenuItem
	for _, t := range core.SandboxTypes {
		if !u.SandboxTypeOffered(t, sp.Sandbox.Type) {
			continue
		}
		can, why, _ := u.TypeState(t)
		if w := sandboxBetaWord(t); w != "" {
			why = w + " · " + why
		}
		if t == sp.Sandbox.Type {
			why = "the space's · " + why
		}
		pick := t
		item := menus.MenuItem{
			Id: "new-agent-tab-in:" + t.Key(), Label: t.Name(), Hint: why,
			Disabled: !can,
			Action:   func() { u.OpenAgentTab(sp, wt, "", &pick) },
		}
		if why, planned := u.SandboxPlannedFor(sp, t); planned {
			item.Disabled, item.Hint = true, why
		}
		sub = append(sub, item)
	}
	return menus.MenuItem{Id: "new-agent-tab-in", Label: u.NewAgentTabLabel(sp) + " in", Sub: sub}, len(sub) > 0
}

func (u *UI) WorktreeMenu(gtx layout.Context, sp core.Space, wt core.Worktree) []menus.MenuItem {
	if wt.Removing {
		return []menus.MenuItem{
			{Id: "removing-worktree", Label: "Removing…", Disabled: true},
			menus.Separator(),
			{Id: "copy-path", Label: "Copy Path", Hint: u.Hint(keymap.CopyWorktreePath), Of: keymap.CopyWorktreePath, Action: func() { uiview.CopyText(gtx, wt.Path) }},
		}
	}
	if wt.Gone {
		return []menus.MenuItem{
			{Id: "gone-worktree", Label: "Removed outside bento", Disabled: true},
			{Id: "gone-worktree-leaves", Label: "It leaves when its tabs close", Disabled: true},
			{Id: "close-gone-tabs", Label: "Close Its Tabs", Action: func() { u.sink.Push(core.CloseAllTabs{WorktreeID: wt.ID}) }},
			menus.Separator(),
			{Id: "copy-path", Label: "Copy Path", Hint: u.Hint(keymap.CopyWorktreePath), Of: keymap.CopyWorktreePath, Action: func() { uiview.CopyText(gtx, wt.Path) }},
		}
	}
	last := len(sp.Worktrees) == 1
	remove := menus.MenuItem{Id: "remove-worktree", Label: "Remove Worktree", Hint: u.Hint(keymap.DeleteSelected), Of: keymap.DeleteSelected, Disabled: last, Danger: true, Action: func() { u.RemoveWorktree(sp, wt) }}
	if sp.Worktrees[0].ID == wt.ID {
		remove.Disabled, remove.Hint = true, "the main checkout stays"
	}
	remove = shipview.NeedsGit(sp, remove)
	items := []menus.MenuItem{
		{Id: "open-worktree", Label: "Open", Action: func() { u.sink.Push(core.OpenWorktree{ID: wt.ID}) }},
	}
	merged := u.MergedShown(wt.ID)
	if merged {
		items = append(items, remove)
	}
	items = append(items,
		menus.MenuItem{Id: "new-agent-tab", Label: u.NewAgentTabLabel(sp), Hint: u.Hint(keymap.NewAgentTab), Of: keymap.NewAgentTab, Action: func() { u.sink.Push(core.NewTab{WorktreeID: wt.ID, Kind: core.PaneAgent}) }},
		menus.MenuItem{Id: "new-shell-tab", Label: "New Shell Tab", Hint: u.Hint(keymap.NewShellTab), Of: keymap.NewShellTab, Action: func() { u.sink.Push(core.NewTab{WorktreeID: wt.ID, Kind: core.PaneShell}) }},
	)
	if with, ok := u.NewAgentTabWith(sp, wt); ok {
		items = append(items, with)
	}
	if in, ok := u.newAgentTabIn(sp, wt); ok {
		items = append(items, in)
	}
	items = append(items, menus.Separator(), u.runMenuItem(sp, wt))
	items = append(items, menus.Separator())
	items = append(items, shipview.NeedsGitAll(sp, u.PrMenuItems(sp, wt))...)
	if fresh := u.freshMenuItems(sp, wt); len(fresh) > 0 {
		items = append(items, menus.Separator())
		items = append(items, shipview.NeedsGitAll(sp, fresh)...)
	}
	items = append(items, menus.Separator(), shipview.NeedsGit(sp, u.newWorktreeFromHereItem(sp, wt)), shipview.NeedsGit(sp, u.newWorktreeFromItem(sp, wt)), shipview.NeedsGit(sp, u.moveMenuItem(wt)), shipview.NeedsGit(sp, u.moveIntoMenuItem(wt)))
	if !merged {
		items = append(items, menus.Separator(), remove)
	}
	if keep, ok := u.KeepItItem(wt); ok {
		items = append(items, keep)
	} else if !merged {
		items = append(items, shipview.NeedsGit(sp, u.RemoveWhenMergedItem(sp, wt)))
	}
	if sp.Worktrees[0].ID != wt.ID {
		items = append(items, menus.Separator(),
			u.worktreeMoveItem("move-worktree-up", "Move Up", keymap.MoveSpaceUp, sp, wt, -1),
			u.worktreeMoveItem("move-worktree-down", "Move Down", keymap.MoveSpaceDown, sp, wt, +1))
	}
	return append(items,
		menus.Separator(),
		menus.MenuItem{Id: "copy-path", Label: "Copy Path", Hint: u.Hint(keymap.CopyWorktreePath), Of: keymap.CopyWorktreePath, Action: func() { uiview.CopyText(gtx, wt.Path) }},
		u.placeBudgetItem("worktree-budget", core.BudgetOwner{Kind: core.BudgetOfWorktree, ID: wt.ID}),
		u.spaceSettingsItem("worktree-space-settings", sp),
	)
}

func (u *UI) spaceMoveItem(id, label string, a keymap.Action, sp core.Space, dir int) menus.MenuItem {
	why := windowview.SpaceMoveWhy(u.state.Spaces, &sp, dir)
	return menus.MenuItem{Id: id, Label: label, Hint: u.Hint(a), Of: a, Disabled: why != "", Line: why, Action: func() { u.WindowView.MoveSpace(&sp, dir) }}
}

func (u *UI) worktreeMoveItem(id, label string, a keymap.Action, sp core.Space, wt core.Worktree, dir int) menus.MenuItem {
	why := windowview.WorktreeMoveWhy(&sp, &wt, dir)
	return menus.MenuItem{Id: id, Label: label, Hint: u.Hint(a), Of: a, Disabled: why != "", Line: why, Action: func() { u.WindowView.MoveWorktree(&sp, &wt, dir) }}
}

func (u *UI) spaceSettingsItem(id string, sp core.Space) menus.MenuItem {
	item := menus.MenuItem{Id: id, Label: "Space Settings…", Action: func() { u.OpenSpaceSettings(sp) }}
	if sp.ID == u.state.ActiveSpaceID {
		item.Hint = u.Hint(keymap.SpaceSettings)
	}
	return item
}

func (u *UI) newWorktreeFromItem(sp core.Space, wt core.Worktree) menus.MenuItem {
	item := menus.MenuItem{Id: "new-worktree-from", Label: "New Worktree from This Branch…", Action: func() { u.openNewWorktreeFrom(sp.ID, wt.Branch) }}
	if wt.Branch == "" || wt.Branch == "HEAD" {
		item.Disabled, item.Hint = true, "no branch checked out"
	}
	return item
}

func (u *UI) plusMenu() []menus.MenuItem {
	var items []menus.MenuItem
	if sp, ok := u.state.Space(u.state.ActiveSpaceID); ok {
		if wt, ok := u.state.ActiveWorktree(); ok {
			items = append(items,
				menus.MenuItem{Id: "plus:new-agent-tab", Label: u.NewAgentTabLabel(sp), Hint: u.Hint(keymap.NewAgentTab), Of: keymap.NewAgentTab, Action: func() { u.sink.Push(core.NewTab{WorktreeID: wt.ID, Kind: core.PaneAgent}) }},
				menus.MenuItem{Id: "plus:new-shell-tab", Label: "New Shell Tab", Hint: u.Hint(keymap.NewShellTab), Of: keymap.NewShellTab, Action: func() { u.sink.Push(core.NewTab{WorktreeID: wt.ID, Kind: core.PaneShell}) }},
			)
		}
		items = append(items, shipview.NeedsGit(sp, menus.MenuItem{Id: "plus:new-worktree", Label: "New Worktree…", Hint: u.Hint(keymap.NewWorktree), Of: keymap.NewWorktree, Action: func() { u.openNewWorktree(sp.ID) }}), menus.Separator())
	}
	return append(items, menus.MenuItem{Id: "new-space", Label: "New Space…", Hint: u.Hint(keymap.NewSpace), Of: keymap.NewSpace, Action: u.OpenNewSpaceSheet})
}

func (u *UI) SpacesEmptyMenu() []menus.MenuItem {
	return []menus.MenuItem{
		{Id: "new-space", Label: "New Space…", Hint: u.Hint(keymap.NewSpace), Of: keymap.NewSpace, Action: u.OpenNewSpaceSheet},
	}
}

func (u *UI) AgentMenu(ag core.Agent, paneName string) []menus.MenuItem {
	items := []menus.MenuItem{
		{Id: "open-agent", Label: "Open Its Tab", Action: func() { u.LeaveForTab(core.FocusAgent{ID: ag.ID}) }},
		menus.Separator(),
	}
	items = append(items, u.AgentGroup(ag, windowview.AgentAt{
		Rename:       func() { u.StartRename(uiview.RenamePane, ag.PaneID, paneName) },
		RestartChord: keymap.AgentsRestart,
	})...)
	return append(items,
		menus.Separator(),
		menus.MenuItem{Id: "show-cpu-use", Label: "Show CPU Use", Action: func() { u.ShowCPUUse(string(ag.PaneID)) }},
	)
}

func (u *UI) tabMenu(wt core.Worktree, tab core.Tab, idx int) []menus.MenuItem {
	sp, _ := u.state.Space(u.state.ActiveSpaceID)
	var group []menus.MenuItem
	if len(tab.Panes) == 1 {
		if ag, ok := u.state.AgentForPane(tab.Panes[0].ID); ok {
			group = append(u.AgentGroup(ag, windowview.AgentAt{}), menus.Separator())
		}
	}
	var prItems []menus.MenuItem
	if len(tab.Panes) == 1 && tab.Panes[0].Kind == core.PanePR {
		if prItems = u.PRTabItems(wt, tab.Panes[0].PR); len(prItems) > 0 {
			prItems = append(prItems, menus.Separator())
		}
	}
	items := []menus.MenuItem{
		{Id: "new-agent-tab", Label: u.NewAgentTabLabel(sp), Hint: u.Hint(keymap.NewAgentTab), Of: keymap.NewAgentTab, Action: func() { u.sink.Push(core.NewTab{WorktreeID: wt.ID, Kind: core.PaneAgent}) }},
		{Id: "new-shell-tab", Label: "New Shell Tab", Hint: u.Hint(keymap.NewShellTab), Of: keymap.NewShellTab, Action: func() { u.newShellTab(wt, tab) }},
	}
	if dir := fileDir(tab); dir != "" {
		items = append(items, menus.MenuItem{Id: "file-new-shell-tab", Label: "New Shell Tab in " + uiview.ShortDir(filepath.ToSlash(dir)) + "/", Action: func() {
			u.sink.Push(core.NewTab{WorktreeID: wt.ID, Kind: core.PaneShell, Dir: filepath.Join(wt.Path, dir)})
			u.focusArea = uiview.AreaPane
		}})
	}
	if with, ok := u.NewAgentTabWith(sp, wt); ok {
		items = append(items, with)
	}
	if in, ok := u.newAgentTabIn(sp, wt); ok {
		items = append(items, in)
	}
	if group == nil {
		items = append(items, menus.Separator(),
			menus.MenuItem{Id: "rename-tab", Label: "Rename", Hint: u.Hint(keymap.RenameTab), Of: keymap.RenameTab, Action: func() { u.StartRename(uiview.RenameTab, tab.ID, tab.Title) }})
		if p, ok := shellFailure(tab); ok {
			items = append(items, menus.MenuItem{Id: "mark-shell-unread", Label: "Mark as Unread", Disabled: p.Ended.Unread, Action: func() { u.sink.Push(core.MarkShellUnread{PaneID: p.ID}) }})
		}
	}
	items = append(items, []menus.MenuItem{
		menus.Separator(),
		{Id: "move-tab-left", Label: "Move Left", Hint: u.Hint(keymap.MoveTabLeft), Of: keymap.MoveTabLeft, Disabled: idx == 0, Action: func() { u.sink.Push(core.MoveTab{ID: tab.ID, Delta: -1}) }},
		{Id: "move-tab-right", Label: "Move Right", Hint: u.Hint(keymap.MoveTabRight), Of: keymap.MoveTabRight, Disabled: idx == len(wt.Tabs)-1, Action: func() { u.sink.Push(core.MoveTab{ID: tab.ID, Delta: +1}) }},
		menus.Separator(),
	}...)
	switch n := len(tab.Panes); {
	case group != nil:
	case n > 1:
		items = append(items,
			menus.MenuItem{Id: "close-pane", Label: "Close Pane", Hint: u.Hint(keymap.CloseTab), Of: keymap.CloseTab, Action: func() { u.sink.Push(core.ClosePane{PaneID: tab.Active().ID}) }},
			menus.MenuItem{Id: "close-tab", Label: fmt.Sprintf("Close Tab (%d panes)", n), Action: func() { u.CloseTab(tab) }},
		)
	default:
		items = append(items, menus.MenuItem{Id: "close-tab", Label: "Close", Hint: u.Hint(keymap.CloseTab), Of: keymap.CloseTab, Action: func() { u.CloseTab(tab) }})
	}
	items = append(items,
		menus.MenuItem{Id: "close-other-tabs", Label: "Close Others", Disabled: len(wt.Tabs) == 1, Action: func() { u.CloseOtherTabs(wt, tab) }},
		menus.MenuItem{Id: "close-all-tabs", Label: "Close All", Hint: u.Hint(keymap.CloseAllTabs), Of: keymap.CloseAllTabs, Action: func() { u.CloseAllTabs(wt) }},
	)
	return append(append(group, prItems...), items...)
}

func (u *UI) spaceSwitcherMenu() []menus.MenuItem {
	items := make([]menus.MenuItem, 0, len(u.state.Spaces)+2)
	for i, sp := range u.state.Spaces {
		hint := ""
		if i < len(keymap.SelectSpaceActions) {
			hint = u.Hint(keymap.SelectSpaceActions[i])
		}
		items = append(items, menus.MenuItem{Id: "switch-space:" + sp.Name, Label: sp.Name, Hint: hint, Action: func() { u.sink.Push(core.SelectSpace{ID: sp.ID}) }})
	}
	items = append(items, menus.Separator(), menus.MenuItem{Id: "new-space", Label: "New Space…", Hint: u.Hint(keymap.NewSpace), Of: keymap.NewSpace, Action: u.OpenNewSpaceSheet})
	if sp, ok := u.state.Space(u.state.ActiveSpaceID); ok {
		items = append(items, menus.Separator(), menus.MenuItem{Id: "title-space-settings", Label: uiview.SpaceSettingsName(sp) + "…", Hint: u.Hint(keymap.SpaceSettings), Of: keymap.SpaceSettings, Action: func() { u.OpenSpaceSettings(sp) }})
	}
	return items
}
