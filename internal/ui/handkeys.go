package ui

import (
	"cmp"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
)

func (u *UI) pressEntry(items []menus.MenuItem, id, name, why string) {
	if it, ok := menus.Find(items, id); ok && !it.Disabled && it.Action != nil {
		it.Action()
		return
	}
	u.sink.Push(core.AddNotice{Notice: core.Notice{Title: name, Body: why}})
}

func (u *UI) commitGitKey(a keymap.Action, wt core.Worktree) {
	files := u.SelectedCommitFiles(wt)
	switch a {
	case keymap.AddToGit:
		u.pressEntry(u.GitItems(wt, "", files), "add-to-git", "Add to Git", "No unversioned file selected in the Commit tree")
	case keymap.KeepOnDisk:
		u.pressEntry(u.GitItems(wt, "", files), "keep-on-disk", "Keep on Disk", "No new file selected in the Commit tree: an edit to a tracked file can't leave the changes and stay")
	case keymap.AddToGitignore, keymap.IgnoreForMe:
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
		why := "No unversioned file selected in the Commit tree: only a file git doesn't track yet is ignored"
		if len(paths) == 0 {
			u.sink.Push(core.AddNotice{Notice: core.Notice{Title: name, Body: why}})
			return
		}
		u.pressEntry(u.IgnoreItems(wt, paths), id, name, why)
	}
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

func (u *UI) moveToAccountKey() {
	ag, _, ok := u.ActiveAgent()
	if !ok {
		u.sink.Push(core.AddNotice{Notice: core.Notice{Title: "Move to Account", Body: "No agent in view: open an agent's tab first"}})
		return
	}
	item := u.MoveToAccountItem(ag)
	u.pressEntry([]menus.MenuItem{item}, item.Id, "Move to Account", item.Line)
}

func (u *UI) removeWhenMergedKey(sp core.Space, wt core.Worktree) {
	if w := wt.RemoveOnMerge; w != nil {
		u.sink.Push(core.AddNotice{Notice: core.Notice{Title: "Remove When Merged", Body: wt.DisplayName() + " goes when " + w.WaitWords() + " already: Keep It in its menu calls it off"}})
		return
	}
	item := u.RemoveWhenMergedItem(sp, wt)
	u.pressEntry([]menus.MenuItem{item}, item.Id, "Remove When Merged", item.Line)
}

func (u *UI) updateKey(a keymap.Action, sp core.Space, wt core.Worktree) {
	if a == keymap.Update {
		u.updateRowKey(sp, wt)
		return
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
	u.pressEntry(items, byKey.id, byKey.name, byKey.why)
}

func (u *UI) updateRowKey(sp core.Space, wt core.Worktree) {
	if sel := u.SelectedWorktrees(); len(sel) > 0 {
		item, ok := u.SelectionUpdateItem(sel)
		if !ok {
			u.sink.Push(core.AddNotice{Notice: core.Notice{Title: "Update from Main", Body: "bento reads no freshness for this window"}})
			return
		}
		u.pressEntry([]menus.MenuItem{item}, item.Id, item.Label, "Nothing to update: "+item.Hint)
		return
	}
	if u.fresh == nil {
		u.sink.Push(core.AddNotice{Notice: core.Notice{Title: "Update from Main", Body: "bento reads no freshness for this window"}})
		return
	}
	item := u.updateItem(sp, wt)
	u.pressEntry([]menus.MenuItem{item}, item.Id, item.Label, item.Line)
}
