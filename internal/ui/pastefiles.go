package ui

import (
	"path"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
	"github.com/ThreeDotsLabs/bento/internal/ui/windowview"
)

func (u *UI) PasteDir(wt core.ID, p string) string {
	if t, ok := u.FileTreeOf(wt); ok && t.Dirs[p] {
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
	case uiview.AreaFiles:
		sel = u.FilesSelFile
	case uiview.AreaSpaces:
		sel = u.SpacesSelFile
		if sel == "" && !u.SpacesSelWorktree || windowview.IsHiddenSel(sel) {
			return "", "", false
		}
	default:
		return "", "", false
	}
	if wt, p, ok := strings.Cut(sel, "\x00"); ok {
		return core.ID(wt), u.PasteDir(core.ID(wt), p), true
	}
	if sel != "" {
		return "", "", false
	}
	wt, ok := u.DockWorktree()
	return wt.ID, "", ok
}

func (u *UI) PasteFiles(wt core.ID, dir string) {
	u.sink.Push(core.PasteFiles{WorktreeID: wt, Dir: dir})
	if dir != "" && !u.DirOpen.Is(uiview.DirKey(wt, dir)) {
		u.ToggleDir(wt, dir)
	}
}
