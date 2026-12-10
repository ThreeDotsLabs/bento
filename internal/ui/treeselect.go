package ui

import (
	"path"

	"gioui.org/io/key"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (u *UI) TreePaths(host string, wt core.ID) []string {
	_, rows := u.treeSel(host)
	var out []string
	for _, r := range rows {
		if f := r.File; f != nil && r.Worktree != nil && r.Worktree.ID == wt && !f.Loading && !f.Filter && !f.Foot {
			out = append(out, f.Path)
		}
	}
	return out
}

func (u *UI) treeMulti(host string, wt core.ID) []string {
	sel := u.FileSel(host)
	if !sel.Active(string(wt)) {
		return nil
	}
	var out []string
	for _, p := range u.TreePaths(host, wt) {
		if sel.Rows[p] {
			out = append(out, p)
		}
	}
	if len(out) < 2 {
		return nil
	}
	return out
}

func (u *UI) clearTreeMulti(host string) { u.FileSel(host).Clear() }

func (u *UI) SelectForMenu(host string, wt core.ID, p string) {
	sel, _ := u.treeSel(host)
	if many := u.treeMulti(host, wt); len(many) > 0 {
		for _, m := range many {
			if m == p {
				return
			}
		}
	}
	u.FileSel(host).Reset(string(wt), p)
	*sel = uiview.DirKey(wt, p)
}

func (u *UI) treeSelKey(host string, e key.Event) bool {
	selKey, _ := u.treeSel(host)
	wt, p, ok := splitDirKey(*selKey)
	if !ok {
		return false
	}
	sel, owner, paths := u.FileSel(host), string(wt), u.TreePaths(host, wt)
	switch {
	case e.Name == "A" && e.Modifiers == keymap.Shortcut():
		sel.All(owner, paths)
		if sel.Anchor == "" {
			sel.Anchor = p
		}
	case (e.Name == key.NameUpArrow || e.Name == key.NameDownArrow) && e.Modifiers == key.ModShift:
		end := p
		if sel.Active(owner) && sel.Anchor != "" {
			end = farEnd(sel, paths)
		}
		i := uiview.IndexOfString(paths, end)
		if i < 0 {
			return true
		}
		step := 1
		if e.Name == key.NameUpArrow {
			step = -1
		}
		next := min(max(i+step, 0), len(paths)-1)
		if !sel.Active(owner) {
			sel.Reset(owner, p)
		}
		sel.Extend(owner, p, paths, paths[next])
		*selKey = uiview.DirKey(wt, paths[next])
	default:
		return false
	}
	return true
}

func farEnd(sel *uiview.TreeSelection, paths []string) string {
	a := uiview.IndexOfString(paths, sel.Anchor)
	first, last := -1, -1
	for i, p := range paths {
		if sel.Rows[p] {
			if first < 0 {
				first = i
			}
			last = i
		}
	}
	if first < 0 {
		return sel.Anchor
	}
	if a == first {
		return paths[last]
	}
	return paths[first]
}

func splitDirKey(k string) (core.ID, string, bool) {
	for i := 0; i < len(k); i++ {
		if k[i] == 0 {
			if i+1 < len(k) {
				return core.ID(k[:i]), k[i+1:], true
			}
			return "", "", false
		}
	}
	return "", "", false
}

func (u *UI) selectPasted() {
	if u.pastedSeen == nil {
		u.pastedSeen = map[core.ID]bool{}
		for _, n := range u.state.Notices {
			u.pastedSeen[n.ID] = true
		}
		return
	}
	for _, n := range u.state.Notices {
		if n.Kind != core.PasteNoticeKind || u.pastedSeen[n.ID] || len(n.Actions) == 0 {
			continue
		}
		u.pastedSeen[n.ID] = true
		undo, ok := n.Actions[0].Cmd.(core.UndoPaste)
		if !ok || len(undo.Files) == 0 {
			continue
		}
		host := u.WindowFileHost().Key
		if u.focusArea == uiview.AreaSpaces {
			host = u.SpacesFileHost(false, 0).Key
		}
		sel, _ := u.treeSel(host)
		wt := undo.WorktreeID
		var paths []string
		for _, f := range undo.Files {
			paths = append(paths, f.To)
			for d := path.Dir(f.To); d != "."; d = path.Dir(d) {
				if !u.DirOpen.Is(uiview.DirKey(wt, d)) {
					u.ToggleDir(wt, d)
				}
			}
		}
		*sel = uiview.DirKey(wt, paths[0])
		fs := u.FileSel(host)
		fs.Reset(string(wt), paths[0])
		if len(paths) > 1 {
			fs.Rows = map[string]bool{}
			for _, p := range paths {
				fs.Rows[p] = true
			}
		}
		if host == u.WindowFileHost().Key {
			u.files.scrollTo = true
		}
	}
}
