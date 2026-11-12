package ui

import (
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

func (u *UI) treeSel(host string) (*string, []treeRow) {
	if host == u.windowFileHost().key {
		return &u.filesSelFile, u.files.rows(u)
	}
	return &u.spacesSelFile, u.spaces.rows(u)
}

func (u *UI) deleteTreeSelection() bool {
	var sel, host string
	switch u.focusArea {
	case areaFiles:
		sel, host = u.filesSelFile, u.windowFileHost().key
	case areaSpaces:
		sel, host = u.spacesSelFile, u.spacesFileHost(false, 0).key
	default:
		return false
	}
	wt, p, ok := strings.Cut(sel, "\x00")
	if !ok || p == "" {
		return false
	}
	u.deleteTreeRow(host, core.ID(wt), p)
	return true
}

func (u *UI) deleteTreeRow(host string, wt core.ID, p string) {
	del := func() {
		sel, rows := u.treeSel(host)
		if *sel == dirKey(wt, p) {
			*sel = neighbourRow(rows, wt, p)
		}
	}
	what := "file"
	if u.isTreeDir(wt, p) {
		what = "directory"
	}
	u.askDelete(wt, []string{p}, what, del, nil)
}

func neighbourRow(rows []treeRow, wt core.ID, p string) string {
	i := fileCursor(rows, dirKey(wt, p))
	if i < 0 {
		return ""
	}
	usable := func(r treeRow) bool {
		f := r.file
		return f != nil && r.worktree != nil && r.worktree.ID == wt && !f.loading && !f.filter && !f.foot && !core.Under(f.path, p)
	}
	for _, r := range rows[i+1:] {
		if usable(r) {
			return dirKey(wt, r.file.path)
		}
	}
	for j := i - 1; j >= 0; j-- {
		if usable(rows[j]) {
			return dirKey(wt, rows[j].file.path)
		}
	}
	return ""
}
