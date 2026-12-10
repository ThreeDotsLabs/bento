package ui

import (
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
	"slices"
	"strings"
)

func (u *UI) treeSel(host string) (*string, []uiview.TreeRow) {
	if host == u.WindowFileHost().Key {
		return &u.FilesSelFile, u.files.rows(u)
	}
	return &u.SpacesSelFile, u.Spaces.Rows(&u.WindowView)
}

func (u *UI) deleteTreeSelection() bool {
	host, wt, paths, ok := u.treeFiles()
	if ok {
		u.deleteTreePaths(host, wt, paths)
	}
	return ok
}

func (u *UI) deleteTreePaths(host string, wt core.ID, paths []string) {
	del := func() {
		sel, rows := u.treeSel(host)
		for _, p := range paths {
			if k := uiview.DirKey(wt, p); *sel == k || strings.HasPrefix(*sel, k+"/") {
				*sel = neighbourRow(rows, wt, paths[len(paths)-1], paths...)
				break
			}
		}
		u.clearTreeMulti(host)
	}
	u.trashFiles(wt, paths, del, nil)
}

func (u *UI) DeleteTreeRow(host string, wt core.ID, p string) {
	del := func() {
		sel, rows := u.treeSel(host)
		if *sel == uiview.DirKey(wt, p) {
			*sel = neighbourRow(rows, wt, p)
		}
	}
	u.trashFiles(wt, []string{p}, del, nil)
}

func neighbourRow(rows []uiview.TreeRow, wt core.ID, p string, also ...string) string {
	i := uiview.FileCursor(rows, uiview.DirKey(wt, p))
	if i < 0 {
		return ""
	}
	gone := append([]string{p}, also...)
	usable := func(r uiview.TreeRow) bool {
		f := r.File
		return f != nil && r.Worktree != nil && r.Worktree.ID == wt && !f.Loading && !f.Filter && !f.Foot &&
			!slices.ContainsFunc(gone, func(g string) bool { return core.Under(f.Path, g) })
	}
	for _, r := range rows[i+1:] {
		if usable(r) {
			return uiview.DirKey(wt, r.File.Path)
		}
	}
	for j := i - 1; j >= 0; j-- {
		if usable(rows[j]) {
			return uiview.DirKey(wt, rows[j].File.Path)
		}
	}
	return ""
}
