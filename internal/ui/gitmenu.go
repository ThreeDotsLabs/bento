package ui

import (
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
)

func (u *UI) gitItems(wt core.Worktree, prefix string, files []gitdiff.File) []menuItem {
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
	add := menuItem{id: id("add-to-git"), label: "Add to Git", disabled: len(unversioned) == 0, action: push(core.ActionTrack, unversioned)}
	keep := menuItem{id: id("keep-on-disk"), label: "Keep on Disk", disabled: len(added) == 0, action: push(core.ActionUntrack, added)}
	if len(files) > 1 {
		if len(unversioned) > 0 {
			add.hint = plural(len(unversioned), "file", "files")
		}
		if len(added) > 0 {
			keep.hint = plural(len(added), "new file", "new files")
		}
	}
	return append(u.leftOutItems(wt, prefix, files),
		add,
		menuItem{id: id("remove-from-changes"), label: "Remove from Changes", sub: []menuItem{
			{id: id("rollback"), label: "Rollback", hint: u.hint(keymap.RollbackSelected), danger: true, action: func() { u.rollback(wt, files) }},
			keep,
		}},
		u.deleteItem(id("delete"), keymap.DeleteFiles, onDisk(files), func() { u.deleteCommitFiles(wt, files) }),
	)
}
