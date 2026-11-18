package ui

import (
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (u *UI) treeSel(host string) (*string, []uiview.TreeRow) {
	if host == u.WindowFileHost().Key {
		return &u.FilesSelFile, u.files.rows(u)
	}
	return &u.SpacesSelFile, u.Spaces.Rows(&u.WindowView)
}

func (u *UI) deleteTreeSelection() bool {
	var sel, host string
	switch u.focusArea {
	case uiview.AreaFiles:
		sel, host = u.FilesSelFile, u.WindowFileHost().Key
	case uiview.AreaSpaces:
		sel, host = u.SpacesSelFile, u.SpacesFileHost(false, 0).Key
	default:
		return false
	}
	wt, p, ok := strings.Cut(sel, "\x00")
	if !ok || p == "" {
		return false
	}
	u.DeleteTreeRow(host, core.ID(wt), p)
	return true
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

func neighbourRow(rows []uiview.TreeRow, wt core.ID, p string) string {
	i := uiview.FileCursor(rows, uiview.DirKey(wt, p))
	if i < 0 {
		return ""
	}
	usable := func(r uiview.TreeRow) bool {
		f := r.File
		return f != nil && r.Worktree != nil && r.Worktree.ID == wt && !f.Loading && !f.Filter && !f.Foot && !core.Under(f.Path, p)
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
