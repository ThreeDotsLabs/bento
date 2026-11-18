package ui

import (
	"path"
	"strings"
	"unicode/utf8"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (u *UI) StartFileRename(host string, wt core.ID, p string) {
	name := path.Base(p)
	u.StartRename(uiview.RenameFile, core.ID(uiview.DirKey(wt, p)), name)
	u.rename.host = host
	if i := strings.LastIndexByte(name, '.'); i > 0 && !u.isTreeDir(wt, p) {
		u.rename.selectTo = utf8.RuneCountInString(name[:i])
	}
}

func (u *UI) renameTreeSelection() bool {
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
	u.StartFileRename(host, core.ID(wt), p)
	return true
}

func (u *UI) fileRenameError(key core.ID, name string) string {
	wtID, p, _ := strings.Cut(string(key), "\x00")
	if name == "" || name == path.Base(p) {
		return ""
	}
	t, ok := u.FileTreeOf(core.ID(wtID))
	if !ok {
		return ""
	}
	if to := path.Join(path.Dir(p), name); t.Files[to] || t.Dirs[to] {
		return name + " already exists"
	}
	return ""
}

func (u *UI) isTreeDir(wt core.ID, p string) bool {
	t, ok := u.FileTreeOf(wt)
	return ok && t.Dirs[p]
}

func (u *UI) commitFileRename(key core.ID, name string) {
	wtID, p, _ := strings.Cut(string(key), "\x00")
	wt := core.ID(wtID)
	u.SaveAllEditors()
	for _, st := range u.Code.States {
		if st.Wt == wt && (st.Path == p || strings.HasPrefix(st.Path, p+"/")) && st.Dirty() && !st.SavePending {
			u.sink.Push(core.AddNotice{Notice: core.Notice{Title: "Rename waits for a save", Body: "Save or revert " + path.Base(st.Path) + " first."}})
			return
		}
	}
	u.sink.Push(core.RenameFile{WorktreeID: wt, Path: p, Name: name})
	to := path.Join(path.Dir(p), name)
	from := uiview.DirKey(wt, p)
	for _, sel := range []*string{&u.FilesSelFile, &u.SpacesSelFile} {
		if *sel == from {
			*sel = uiview.DirKey(wt, to)
		}
	}
	moved := map[string]bool{}
	for k, open := range u.DirOpen.Open {
		if k == from || strings.HasPrefix(k, from+"/") {
			moved[uiview.DirKey(wt, to)+strings.TrimPrefix(k, from)] = open
		}
	}
	for k, open := range moved {
		u.DirOpen.Set(from+strings.TrimPrefix(k, uiview.DirKey(wt, to)), false)
		u.DirOpen.Set(k, open)
	}
}
