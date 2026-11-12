package ui

import (
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"gioui.org/io/clipboard"
	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
)

func (u *UI) spaceMenu(sp core.Space, idx int) []menuItem {
	refresh := core.RefreshWorktrees{SpaceID: sp.ID}
	return []menuItem{
		needsGit(sp, menuItem{id: "new-worktree", label: "New Worktree…", hint: u.hint(keymap.NewWorktree), action: func() { u.openNewWorktree(sp.ID) }}),
		needsGit(sp, menuItem{id: "refresh-worktrees", label: "Refresh Worktrees", disabled: u.commandBusy(refresh), action: func() { u.sink.Push(refresh) }}),
		{id: "rename-space", label: "Rename", hint: u.hint(keymap.RenameSpace), action: func() { u.startRename(renameSpace, sp.ID, sp.Name) }},
		separator(),
		{id: "move-space-up", label: "Move Up", disabled: idx == 0, action: func() { u.sink.Push(core.MoveSpace{ID: sp.ID, Delta: -1}) }},
		{id: "move-space-down", label: "Move Down", disabled: idx == len(u.state.Spaces)-1, action: func() { u.sink.Push(core.MoveSpace{ID: sp.ID, Delta: +1}) }},
		separator(),
		u.spaceSettingsItem("space-settings", sp),
		separator(),
		{id: "close-space", label: "Close Space", hint: u.hint(keymap.DeleteSelected), danger: true, action: func() { u.closeSpace(sp) }},
	}
}

func (u *UI) looserLines(picked core.Sandbox) []string {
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

func (u *UI) newAgentTabIn(sp core.Space, wt core.Worktree) (menuItem, bool) {
	var sub []menuItem
	for _, t := range core.SandboxTypes {
		if !u.sandboxTypeOffered(t, sp.Sandbox.Type) {
			continue
		}
		can, why, _ := u.typeState(t)
		if w := sandboxBetaWord(t); w != "" {
			why = w + " · " + why
		}
		pick := t
		item := menuItem{
			id: "new-agent-tab-in:" + t.Key(), label: t.Name(), hint: why,
			disabled: !can, ticked: t == sp.Sandbox.Type, tickSlot: true,
			action: func() { u.openAgentTab(sp, wt, "", &pick) },
		}
		if why, planned := u.sandboxPlannedFor(sp, t); planned {
			item.disabled, item.hint = true, why
		}
		sub = append(sub, item)
	}
	return menuItem{id: "new-agent-tab-in", label: u.newAgentTabLabel(sp) + " in", sub: sub}, len(sub) > 0
}

func (u *UI) worktreeMenu(gtx layout.Context, sp core.Space, wt core.Worktree) []menuItem {
	if wt.Removing {
		return []menuItem{
			{id: "removing-worktree", label: "Removing…", disabled: true},
			separator(),
			{id: "copy-path", label: "Copy Path", hint: u.hint(keymap.CopyWorktreePath), action: func() { copyText(gtx, wt.Path) }},
		}
	}
	last := len(sp.Worktrees) == 1
	remove := menuItem{id: "remove-worktree", label: "Remove Worktree", hint: u.hint(keymap.DeleteSelected), disabled: last, danger: true, action: func() { u.removeWorktree(sp, wt) }}
	if sp.Worktrees[0].ID == wt.ID {
		remove.disabled, remove.hint = true, "the main checkout stays"
	}
	remove = needsGit(sp, remove)
	items := []menuItem{
		{id: "open-worktree", label: "Open", action: func() { u.sink.Push(core.OpenWorktree{ID: wt.ID}) }},
	}
	merged := u.mergedShown(wt.ID)
	if merged {
		items = append(items, remove)
	}
	items = append(items,
		menuItem{id: "new-agent-tab", label: u.newAgentTabLabel(sp), hint: u.hint(keymap.NewAgentTab), action: func() { u.sink.Push(core.NewTab{WorktreeID: wt.ID, Kind: core.PaneAgent}) }},
		menuItem{id: "new-shell-tab", label: "New Shell Tab", hint: u.hint(keymap.NewShellTab), action: func() { u.sink.Push(core.NewTab{WorktreeID: wt.ID, Kind: core.PaneShell}) }},
	)
	if with, ok := u.newAgentTabWith(sp, wt); ok {
		items = append(items, with)
	}
	if in, ok := u.newAgentTabIn(sp, wt); ok {
		items = append(items, in)
	}
	items = append(items, separator(), u.runMenuItem(sp, wt))
	items = append(items, separator())
	items = append(items, needsGitAll(sp, u.prMenuItems(sp, wt))...)
	if fresh := u.freshMenuItems(sp, wt); len(fresh) > 0 {
		items = append(items, separator())
		items = append(items, needsGitAll(sp, fresh)...)
	}
	items = append(items, separator(), needsGit(sp, u.newWorktreeFromHereItem(sp, wt)), needsGit(sp, u.newWorktreeFromItem(sp, wt)), needsGit(sp, u.moveMenuItem(wt)), needsGit(sp, u.moveIntoMenuItem(wt)))
	if !merged {
		items = append(items, separator(), remove)
	}
	if keep, ok := u.keepItItem(wt); ok {
		items = append(items, keep)
	}
	return append(items,
		separator(),
		menuItem{id: "copy-path", label: "Copy Path", hint: u.hint(keymap.CopyWorktreePath), action: func() { copyText(gtx, wt.Path) }},
		u.spaceSettingsItem("worktree-space-settings", sp),
	)
}

func (u *UI) spaceSettingsItem(id string, sp core.Space) menuItem {
	item := menuItem{id: id, label: "Space Settings…", action: func() { u.openSpaceSettings(sp) }}
	if sp.ID == u.state.ActiveSpaceID {
		item.hint = u.hint(keymap.SpaceSettings)
	}
	return item
}

func (u *UI) newWorktreeFromItem(sp core.Space, wt core.Worktree) menuItem {
	item := menuItem{id: "new-worktree-from", label: "New Worktree from This Branch…", action: func() { u.openNewWorktreeFrom(sp.ID, wt.Branch) }}
	if wt.Branch == "" || wt.Branch == "HEAD" {
		item.disabled, item.hint = true, "no branch checked out"
	}
	return item
}

func (u *UI) plusMenu() []menuItem {
	var items []menuItem
	if sp, ok := u.state.Space(u.state.ActiveSpaceID); ok {
		if wt, ok := u.state.ActiveWorktree(); ok {
			items = append(items,
				menuItem{id: "plus:new-agent-tab", label: u.newAgentTabLabel(sp), hint: u.hint(keymap.NewAgentTab), action: func() { u.sink.Push(core.NewTab{WorktreeID: wt.ID, Kind: core.PaneAgent}) }},
				menuItem{id: "plus:new-shell-tab", label: "New Shell Tab", hint: u.hint(keymap.NewShellTab), action: func() { u.sink.Push(core.NewTab{WorktreeID: wt.ID, Kind: core.PaneShell}) }},
			)
		}
		items = append(items, needsGit(sp, menuItem{id: "plus:new-worktree", label: "New Worktree…", hint: u.hint(keymap.NewWorktree), action: func() { u.openNewWorktree(sp.ID) }}), separator())
	}
	return append(items, menuItem{id: "new-space", label: "New Space…", hint: u.hint(keymap.NewSpace), action: u.openNewSpace})
}

func (u *UI) spacesEmptyMenu() []menuItem {
	return []menuItem{
		{id: "new-space", label: "New Space…", hint: u.hint(keymap.NewSpace), action: u.openNewSpace},
	}
}

func (u *UI) agentMenu(ag core.Agent, paneName string) []menuItem {
	items := []menuItem{
		{id: "open-agent", label: "Open Its Tab", action: func() { u.leaveForTab(core.FocusAgent{ID: ag.ID}) }},
		separator(),
	}
	items = append(items, u.agentGroup(ag, agentAt{
		rename:       func() { u.startRename(renamePane, ag.PaneID, paneName) },
		restartChord: keymap.AgentsRestart,
	})...)
	return append(items,
		separator(),
		menuItem{id: "show-cpu-use", label: "Show CPU Use", action: func() { u.showCPUUse(string(ag.PaneID)) }},
	)
}

func (u *UI) tabMenu(wt core.Worktree, tab core.Tab, idx int) []menuItem {
	sp, _ := u.state.Space(u.state.ActiveSpaceID)
	var group []menuItem
	if len(tab.Panes) == 1 {
		if ag, ok := u.state.AgentForPane(tab.Panes[0].ID); ok {
			group = append(u.agentGroup(ag, agentAt{}), separator())
		}
	}
	items := []menuItem{
		{id: "new-agent-tab", label: u.newAgentTabLabel(sp), hint: u.hint(keymap.NewAgentTab), action: func() { u.sink.Push(core.NewTab{WorktreeID: wt.ID, Kind: core.PaneAgent}) }},
		{id: "new-shell-tab", label: "New Shell Tab", hint: u.hint(keymap.NewShellTab), action: func() { u.newShellTab(wt, tab) }},
	}
	if dir := fileDir(tab); dir != "" {
		items = append(items, menuItem{id: "file-new-shell-tab", label: "New Shell Tab in " + shortDir(filepath.ToSlash(dir)) + "/", action: func() {
			u.sink.Push(core.NewTab{WorktreeID: wt.ID, Kind: core.PaneShell, Dir: filepath.Join(wt.Path, dir)})
			u.focusArea = areaPane
		}})
	}
	if with, ok := u.newAgentTabWith(sp, wt); ok {
		items = append(items, with)
	}
	if in, ok := u.newAgentTabIn(sp, wt); ok {
		items = append(items, in)
	}
	if group == nil {
		items = append(items, separator(),
			menuItem{id: "rename-tab", label: "Rename", hint: u.hint(keymap.RenameTab), action: func() { u.startRename(renameTab, tab.ID, tab.Title) }})
		if p, ok := shellFailure(tab); ok {
			items = append(items, menuItem{id: "mark-shell-unread", label: "Mark as Unread", disabled: p.Ended.Unread, action: func() { u.sink.Push(core.MarkShellUnread{PaneID: p.ID}) }})
		}
	}
	items = append(items, []menuItem{
		separator(),
		{id: "move-tab-left", label: "Move Left", hint: u.hint(keymap.MoveTabLeft), disabled: idx == 0, action: func() { u.sink.Push(core.MoveTab{ID: tab.ID, Delta: -1}) }},
		{id: "move-tab-right", label: "Move Right", hint: u.hint(keymap.MoveTabRight), disabled: idx == len(wt.Tabs)-1, action: func() { u.sink.Push(core.MoveTab{ID: tab.ID, Delta: +1}) }},
		separator(),
	}...)
	switch n := len(tab.Panes); {
	case group != nil:
	case n > 1:
		items = append(items,
			menuItem{id: "close-pane", label: "Close Pane", hint: u.hint(keymap.CloseTab), action: func() { u.sink.Push(core.ClosePane{PaneID: tab.Active().ID}) }},
			menuItem{id: "close-tab", label: fmt.Sprintf("Close Tab (%d panes)", n), action: func() { u.closeTab(tab) }},
		)
	default:
		items = append(items, menuItem{id: "close-tab", label: "Close", hint: u.hint(keymap.CloseTab), action: func() { u.closeTab(tab) }})
	}
	items = append(items,
		menuItem{id: "close-other-tabs", label: "Close Others", disabled: len(wt.Tabs) == 1, action: func() { u.closeOtherTabs(wt, tab) }},
		menuItem{id: "close-all-tabs", label: "Close All", hint: u.hint(keymap.CloseAllTabs), action: func() { u.closeAllTabs(wt) }},
	)
	return append(group, items...)
}

func (u *UI) spaceSwitcherMenu() []menuItem {
	items := make([]menuItem, 0, len(u.state.Spaces)+2)
	for i, sp := range u.state.Spaces {
		hint := ""
		if i < len(keymap.SelectSpaceActions) {
			hint = u.hint(keymap.SelectSpaceActions[i])
		}
		items = append(items, menuItem{id: "switch-space:" + sp.Name, label: sp.Name, hint: hint, action: func() { u.sink.Push(core.SelectSpace{ID: sp.ID}) }})
	}
	items = append(items, separator(), menuItem{id: "new-space", label: "New Space…", hint: u.hint(keymap.NewSpace), action: u.openNewSpace})
	if sp, ok := u.state.Space(u.state.ActiveSpaceID); ok {
		items = append(items, separator(), menuItem{id: "title-space-settings", label: spaceSettingsName(sp) + "…", hint: u.hint(keymap.SpaceSettings), action: func() { u.openSpaceSettings(sp) }})
	}
	return items
}

func copyText(gtx layout.Context, s string) {
	gtx.Execute(clipboard.WriteCmd{Type: "text/plain", Data: io.NopCloser(strings.NewReader(s))})
}
