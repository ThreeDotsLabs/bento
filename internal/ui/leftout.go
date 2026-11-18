package ui

import (
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/review"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
)

type notCommittedSource interface {
	NotInLastCommit(worktreeID core.ID) map[string]bool
}

func (u *UI) NotCommitted(wt core.ID, p string) bool {
	s, ok := u.changes.(notCommittedSource)
	return ok && s.NotInLastCommit(wt)[p]
}

func (u *UI) leftOutItems(wt core.Worktree, prefix string, files []gitdiff.File) []menus.MenuItem {
	var out, in []string
	for _, f := range files {
		switch {
		case f.Kind != gitdiff.Untracked:
		case review.LeftOut(wt.Changes, f) != "":
			in = append(in, f.Path)
		default:
			out = append(out, f.Path)
		}
	}
	id := func(name string) string {
		if prefix == "" {
			return name
		}
		return prefix + "-" + name
	}
	item := func(name, label string, paths []string, leave bool) menus.MenuItem {
		it := menus.MenuItem{Id: id(name), Label: label, Action: func() {
			u.sink.Push(core.SetLeftOut{WorktreeID: wt.ID, Paths: paths, Out: leave})
		}}
		if len(files) > 1 {
			it.Hint = kit.Plural(len(paths), "new file", "new files")
		}
		return it
	}
	var items []menus.MenuItem
	if len(in) > 0 {
		items = append(items, item("include", "Include", in, false))
	}
	if len(out) > 0 {
		items = append(items, item("leave-out", "Leave Out", out, true))
	}
	return items
}
