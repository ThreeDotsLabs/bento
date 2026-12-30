package ui

import (
	"cmp"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
)

func pressEntry(items []menus.MenuItem, id, name, why string) (run func(), no core.Notice) {
	if it, ok := menus.Find(items, id); ok && !it.Disabled && it.Action != nil {
		return it.Action, core.Notice{}
	}
	return nil, core.Notice{Title: name, Body: why}
}

func (u *UI) commitGitKey(a keymap.Action, wt core.Worktree) (run func(), no core.Notice) {
	files := u.SelectedCommitFiles(wt)
	switch a {
	case keymap.AddToGit:
		return pressEntry(u.GitItems(wt, "", files), "add-to-git", "Add to Git", "No unversioned file selected in the Commit tree")
	case keymap.KeepOnDisk:
		return pressEntry(u.GitItems(wt, "", files), "keep-on-disk", "Keep on Disk", "No new file selected in the Commit tree: Keep on Disk only applies to files added to Git.")
	}
	var paths []string
	for _, f := range files {
		if f.Kind == gitdiff.Untracked {
			paths = append(paths, f.Path)
		}
	}
	id, name := "add-to-gitignore", "Add to .gitignore"
	if a == keymap.IgnoreForMe {
		id, name = "ignore-for-me", "Ignore for Me"
	}
	var items []menus.MenuItem
	if len(paths) > 0 {
		items = u.IgnoreItems(wt, paths)
	}
	return pressEntry(items, id, name, "No unversioned file selected in the Commit tree: only a file git doesn't track yet is ignored")
}

func (u *UI) MoveToAccountItem(ag core.Agent) menus.MenuItem {
	item := menus.MenuItem{Id: "agent-move-account", Label: "Move to Account…", Hint: u.Hint(keymap.MoveToAccount), Of: keymap.MoveToAccount}
	if !u.state.CanMoveAccount(ag.PaneID) {
		kind := u.state.AgentTypeName(core.AgentKindOfName(ag.Name))
		item.Disabled, item.Line = true, "No other "+kind+" account: add one in Settings › Accounts"
		if u.state.OpencodePane(ag.PaneID) {
			item.Line = "No other key for its models: add one in Settings › Accounts"
		}
		return item
	}
	item.Action = func() {
		u.sink.Push(core.FocusAgent{ID: ag.ID})
		u.OpenUsagePopup()
	}
	return item
}

func (u *UI) moveToAccountKey() (run func(), no core.Notice) {
	const name = "Move to Account"
	if len(u.SelectedAgents()) > 0 {
		return func() { u.OpenSelectionAccounts() }, core.Notice{}
	}
	ag, _, ok := u.ActiveAgent()
	if !ok {
		return nil, core.Notice{Title: name, Body: NoAgentInView}
	}
	item := u.MoveToAccountItem(ag)
	return pressEntry([]menus.MenuItem{item}, item.Id, name, item.Line)
}

func (u *UI) removeWhenMergedKey(sp core.Space, wt core.Worktree) (run func(), no core.Notice) {
	const name = "Remove When Merged"
	switch w := wt.RemoveOnMerge; {
	case wt.Removing:
		return nil, core.Notice{Title: name, Body: beingRemoved(wt)}
	case w != nil:
		return nil, core.Notice{Title: name, Body: wt.DisplayName() + " goes when " + w.WaitWords() + " already: Keep It in its menu calls it off"}
	}
	item := u.RemoveWhenMergedItem(sp, wt)
	return pressEntry([]menus.MenuItem{item}, item.Id, name, item.Line)
}

func (u *UI) updateKey(a keymap.Action, sp core.Space, wt core.Worktree) (run func(), no core.Notice) {
	if a == keymap.Update {
		return u.updateRowKey(sp, wt)
	}
	fb, _ := u.FreshnessOf(wt.ID)
	byKey := map[keymap.Action]struct{ id, name, why string }{
		keymap.PullBranch:    {"fresh-pull-branch", "Pull origin/" + wt.Branch, wt.DisplayName() + " has no branch of its own to pull: " + u.UpdateRow(sp, wt).Label + " updates the base's checkout"},
		keymap.MergeIntoBase: {"fresh-ff-base", "Merge into " + cmp.Or(fb.Base, "main"), wt.DisplayName() + " is the base's own checkout: there is no other branch to merge into it"},
		keymap.FetchMain:     {"fresh-fetch", "Fetch", "bento reads no freshness for this window"},
	}[a]
	items := u.freshMenuItems(sp, wt)
	if it, ok := menus.Find(items, byKey.id); ok && it.Disabled {
		remEnvWhy := ""
		if a == keymap.MergeIntoBase {
			_, remEnvWhy, _ = u.state.BaseCheckoutFor(sp, wt, cmp.Or(fb.Base, "main"))
		}
		byKey.why = cmp.Or(remEnvWhy, it.Line, byKey.why)
	}
	return pressEntry(items, byKey.id, byKey.name, byKey.why)
}

func (u *UI) updateRowKey(sp core.Space, wt core.Worktree) (run func(), no core.Notice) {
	unread := core.Notice{Title: "Update from Main", Body: "bento reads no freshness for this window"}
	if sel := u.SelectedWorktrees(); len(sel) > 0 {
		item, ok := u.SelectionUpdateItem(sel)
		if !ok {
			return nil, unread
		}
		return pressEntry([]menus.MenuItem{item}, item.Id, item.Label, "Nothing to update: "+item.Hint)
	}
	if u.fresh == nil {
		return nil, unread
	}
	item := u.updateItem(sp, wt)
	return pressEntry([]menus.MenuItem{item}, item.Id, item.Label, item.Line)
}
