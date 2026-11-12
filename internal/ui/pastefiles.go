package ui

import (
	"path"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

func (u *UI) pasteDir(wt core.ID, p string) string {
	if t, ok := u.fileTreeOf(wt); ok && t.dirs[p] {
		return p
	}
	if d := path.Dir(p); d != "." {
		return d
	}
	return ""
}

func (u *UI) pasteTarget() (core.ID, string, bool) {
	var sel string
	switch u.focusArea {
	case areaFiles:
		sel = u.filesSelFile
	case areaSpaces:
		sel = u.spacesSelFile
		if sel == "" && !u.spacesSelWorktree || isHiddenSel(sel) {
			return "", "", false
		}
	default:
		return "", "", false
	}
	if wt, p, ok := strings.Cut(sel, "\x00"); ok {
		return core.ID(wt), u.pasteDir(core.ID(wt), p), true
	}
	if sel != "" {
		return "", "", false
	}
	wt, ok := u.dockWorktree()
	return wt.ID, "", ok
}

func (u *UI) pasteFiles(wt core.ID, dir string) {
	u.sink.Push(core.PasteFiles{WorktreeID: wt, Dir: dir})
	if dir != "" && !u.dirOpen.is(dirKey(wt, dir)) {
		u.toggleDir(wt, dir)
	}
}
