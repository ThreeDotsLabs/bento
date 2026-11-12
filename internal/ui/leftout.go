package ui

import (
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/review"
)

type notCommittedSource interface {
	NotInLastCommit(worktreeID core.ID) map[string]bool
}

func (u *UI) notCommitted(wt core.ID, p string) bool {
	s, ok := u.changes.(notCommittedSource)
	return ok && s.NotInLastCommit(wt)[p]
}

const notCommittedTag = "not in the last commit"

func leftOutTag(why review.LeftOutReason, size int64) string {
	if why == review.LeftLarge {
		return byteCount(size)
	}
	return string(why)
}

func (u *UI) leftOutItems(wt core.Worktree, prefix string, files []gitdiff.File) []menuItem {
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
	item := func(name, label string, paths []string, leave bool) menuItem {
		it := menuItem{id: id(name), label: label, action: func() {
			u.sink.Push(core.SetLeftOut{WorktreeID: wt.ID, Paths: paths, Out: leave})
		}}
		if len(files) > 1 {
			it.hint = plural(len(paths), "new file", "new files")
		}
		return it
	}
	var items []menuItem
	if len(in) > 0 {
		items = append(items, item("include", "Include", in, false))
	}
	if len(out) > 0 {
		items = append(items, item("leave-out", "Leave Out", out, true))
	}
	return items
}
