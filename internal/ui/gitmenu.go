package ui

import (
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/shipview"
)

func (u *UI) GitItems(wt core.Worktree, prefix string, files []gitdiff.File) []menus.MenuItem {
	var unversioned, added []string
	for _, f := range files {
		switch f.Kind {
		case gitdiff.Untracked:
			unversioned = append(unversioned, f.Path)
		case gitdiff.Added:
			added = append(added, f.Path)
		}
	}
	id := func(name string) string {
		if prefix == "" {
			return name
		}
		return prefix + "-" + name
	}
	push := func(action core.ChangesActionKind, paths []string) func() {
		return func() { u.sink.Push(core.ChangesAction{WorktreeID: wt.ID, Action: action, Paths: paths}) }
	}
	add := menus.MenuItem{Id: id("add-to-git"), Label: "Add to Git", Hint: u.Hint(keymap.AddToGit), Of: keymap.AddToGit, Action: push(core.ActionTrack, unversioned)}
	keep := menus.MenuItem{Id: id("keep-on-disk"), Label: "Keep on Disk", Hint: u.Hint(keymap.KeepOnDisk), Of: keymap.KeepOnDisk, Action: push(core.ActionUntrack, added)}
	if len(unversioned) == 0 {
		add = add.Unless("no unversioned file")
	}
	if len(added) == 0 {
		keep = keep.Unless("no file added to Git")
	}
	if len(files) > 1 {
		if len(unversioned) > 0 {
			add.Hint = kit.Plural(len(unversioned), "file", "files")
		}
		if len(added) > 0 {
			keep.Hint = kit.Plural(len(added), "new file", "new files")
		}
	}
	return append(u.leftOutItems(wt, prefix, files),
		add,
		menus.MenuItem{Id: id("remove-from-changes"), Label: "Remove from Changes", Sub: []menus.MenuItem{
			{Id: id("rollback"), Label: "Rollback", Hint: u.Hint(keymap.RollbackSelected), Of: keymap.RollbackSelected, Danger: true, Action: func() { u.Rollback(wt, files) }},
			keep,
		}},
		u.DeleteItem(id("delete"), keymap.DeleteFiles, wt.ID, shipview.OnDisk(files), func() { u.DeleteCommitFiles(wt, files) }),
	)
}
