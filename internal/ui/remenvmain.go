package ui

import (
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
)

func (u *UI) remEnvMainItems(wt core.Worktree) []menus.MenuItem {
	d, mainsRow, ok := u.state.RemEnvMainRow(wt.ID)
	if !ok {
		return nil
	}
	place := u.state.MachineName(wt.RemEnv)
	var items []menus.MenuItem
	if d.OnlyAhead() {
		items = append(items, menus.MenuItem{Id: "remenv-main-bring", Label: core.BringMainMenuLabel(d), Hint: u.Hint(keymap.BringMainHere), Of: keymap.BringMainHere,
			Line:   core.BringMainMenuLine(d, place),
			Action: func() { u.sink.Push(core.BringRemEnvMain{WorktreeID: wt.ID}) }})
	}
	items = append(items, menus.MenuItem{Id: "remenv-main-use", Label: core.UseMacMainMenuLabel(d, place, mainsRow), Hint: u.Hint(keymap.UseMacMainThere), Of: keymap.UseMacMainThere,
		Line:   core.UseMacMainLine(d, place),
		Action: func() { u.sink.Push(core.UseMacMainThere{WorktreeID: wt.ID}) }})
	why := ""
	if f, ok := u.state.Reached(wt.RemEnv); ok && f.Shown() && f.Phase != core.ReachBack || u.state.PlaceSilentWhy(wt.ID) != "" {
		why = place + " doesn't answer: bento can't read or move main there now"
	}
	if why != "" {
		for i := range items {
			items[i].Disabled, items[i].Hint, items[i].Line = true, "", why
		}
	}
	return items
}

func (u *UI) remEnvMainRowOf(sp core.Space, active core.Worktree) (core.Worktree, bool) {
	if _, _, ok := u.state.RemEnvMainRow(active.ID); ok {
		return active, true
	}
	for _, w := range sp.Worktrees {
		if _, _, ok := u.state.RemEnvMainRow(w.ID); ok {
			return w, true
		}
	}
	return core.Worktree{}, false
}

func (u *UI) remEnvMainKey(a keymap.Action, sp core.Space, active core.Worktree) (run func(), no core.Notice) {
	id, name := "remenv-main-bring", "Bring Main from the Remote Environment to This Mac"
	if a == keymap.UseMacMainThere {
		id, name = "remenv-main-use", "Use This Mac's Main on the Remote Environment"
	}
	wt, ok := u.remEnvMainRowOf(sp, active)
	if !ok {
		return pressEntry(nil, id, name, "main differs from This Mac's on no remote environment of "+sp.Name)
	}
	branch := "main"
	if d, _, ok := u.state.RemEnvMainRow(wt.ID); ok && d.Branch != "" {
		branch = d.Branch
	}
	why := core.RemEnvMainBringRefused(branch, u.state.MachineName(wt.RemEnv))
	return pressEntry(u.remEnvMainItems(wt), id, name, why)
}
