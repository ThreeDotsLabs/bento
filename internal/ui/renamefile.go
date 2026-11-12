package ui

import (
	"path"
	"strings"
	"unicode/utf8"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

func (u *UI) startFileRename(host string, wt core.ID, p string) {
	name := path.Base(p)
	u.startRename(renameFile, core.ID(dirKey(wt, p)), name)
	u.rename.host = host
	if i := strings.LastIndexByte(name, '.'); i > 0 && !u.isTreeDir(wt, p) {
		u.rename.selectTo = utf8.RuneCountInString(name[:i])
	}
}

func (u *UI) renameTreeSelection() bool {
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
	u.startFileRename(host, core.ID(wt), p)
	return true
}

func (u *UI) fileRenameError(key core.ID, name string) string {
	wtID, p, _ := strings.Cut(string(key), "\x00")
	if name == "" || name == path.Base(p) {
		return ""
	}
	t, ok := u.fileTreeOf(core.ID(wtID))
	if !ok {
		return ""
	}
	if to := path.Join(path.Dir(p), name); t.files[to] || t.dirs[to] {
		return name + " already exists"
	}
	return ""
}

func (u *UI) isTreeDir(wt core.ID, p string) bool {
	t, ok := u.fileTreeOf(wt)
	return ok && t.dirs[p]
}

func (u *UI) commitFileRename(key core.ID, name string) {
	wtID, p, _ := strings.Cut(string(key), "\x00")
	wt := core.ID(wtID)
	u.saveAllEditors()
	for _, st := range u.code.states {
		if st.wt == wt && (st.path == p || strings.HasPrefix(st.path, p+"/")) && st.dirty() && !st.savePending {
			u.sink.Push(core.AddNotice{Notice: core.Notice{Title: "Rename waits for a save", Body: "Save or revert " + path.Base(st.path) + " first."}})
			return
		}
	}
	u.sink.Push(core.RenameFile{WorktreeID: wt, Path: p, Name: name})
	to := path.Join(path.Dir(p), name)
	from := dirKey(wt, p)
	for _, sel := range []*string{&u.filesSelFile, &u.spacesSelFile} {
		if *sel == from {
			*sel = dirKey(wt, to)
		}
	}
	moved := map[string]bool{}
	for k, open := range u.dirOpen.open {
		if k == from || strings.HasPrefix(k, from+"/") {
			moved[dirKey(wt, to)+strings.TrimPrefix(k, from)] = open
		}
	}
	for k, open := range moved {
		u.dirOpen.set(from+strings.TrimPrefix(k, dirKey(wt, to)), false)
		u.dirOpen.set(k, open)
	}
}
