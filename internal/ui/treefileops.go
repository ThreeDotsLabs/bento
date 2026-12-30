package ui

import (
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
	"github.com/ThreeDotsLabs/bento/internal/ui/findview"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (u *UI) treeFiles() (string, core.ID, []string, bool) {
	var sel, host string
	switch u.focusArea {
	case uiview.AreaFiles:
		sel, host = u.FilesSelFile, u.WindowFileHost().Key
	case uiview.AreaSpaces:
		sel, host = u.SpacesSelFile, u.SpacesFileHost(false, 0).Key
	default:
		return "", "", nil, false
	}
	wt, p, ok := strings.Cut(sel, "\x00")
	if !ok || p == "" {
		return "", "", nil, false
	}
	return host, core.ID(wt), u.selectedPaths(host, core.ID(wt), p), true
}

func (u *UI) selectedPaths(host string, wt core.ID, p string) []string {
	paths := []string{p}
	if many := u.treeMulti(host, wt); slices.Contains(many, p) {
		paths = many
	}
	return topmost(paths)
}

func topmost(paths []string) []string {
	var out []string
	for _, p := range paths {
		if !slices.ContainsFunc(paths, func(q string) bool { return q != p && core.Under(p, q) }) {
			out = append(out, p)
		}
	}
	return out
}

func (u *UI) copyTreeSelection(cut bool) bool {
	_, wt, paths, ok := u.treeFiles()
	if ok {
		u.CopyTreeFiles(wt, paths, cut)
	}
	return ok
}

func (u *UI) CopyTreeFiles(wt core.ID, paths []string, cut bool) {
	u.sink.Push(core.CopyTreeFiles{WorktreeID: wt, Paths: paths, Cut: cut})
}

func (u *UI) duplicateTreeSelection() bool {
	_, wt, paths, ok := u.treeFiles()
	if ok {
		u.DuplicateTreeFiles(wt, paths)
	}
	return ok
}

func (u *UI) DuplicateTreeFiles(wt core.ID, paths []string) {
	root, ok := u.worktreeRoot(wt)
	if !ok {
		return
	}
	byDir := map[string][]string{}
	var dirs []string
	for _, p := range paths {
		d := path.Dir(p)
		if d == "." {
			d = ""
		}
		if _, seen := byDir[d]; !seen {
			dirs = append(dirs, d)
		}
		byDir[d] = append(byDir[d], filepath.Join(root, filepath.FromSlash(p)))
	}
	for _, d := range dirs {
		u.sink.Push(core.PasteFiles{WorktreeID: wt, Dir: d, Sources: byDir[d], Mode: core.PasteDuplicate})
	}
}

func (u *UI) moveHere() bool {
	wt, dir, ok := u.pasteTarget()
	if ok {
		u.MoveHere(wt, dir)
	}
	return ok
}

func (u *UI) MoveHere(wt core.ID, dir string) {
	u.sendPaste(core.PasteFiles{WorktreeID: wt, Dir: dir, Move: true})
	u.openPasteDir(wt, dir)
}

func (u *UI) sendPaste(cmd core.PasteFiles) {
	if c := u.state.Cut; c != nil && cmd.Sources == nil {
		u.sendGuarded("moved", c.WorktreeID, c.Paths, nil, []core.Command{cmd})
		return
	}
	u.sink.Push(cmd)
}

func (u *UI) worktreeRoot(wt core.ID) (string, bool) {
	for _, sp := range u.state.Spaces {
		for _, w := range sp.Worktrees {
			if w.ID == wt {
				return uiview.ExpandHomeUI(u.Home(), w.Path), true
			}
		}
	}
	return "", false
}

func (u *UI) endCutInTree() bool {
	if u.state.Cut == nil || u.popup.Kind != uiview.PopupNone || (u.focusArea != uiview.AreaFiles && u.focusArea != uiview.AreaSpaces) {
		return false
	}
	u.sink.Push(core.EndCut{})
	return true
}

func (u *UI) FileOpsItems(host string, wt core.Worktree, p string, dir string) (edit, paths, show []menus.MenuItem) {
	sel := u.selectedPaths(host, wt.ID, p)
	n := len(sel)
	items := func(one string) string {
		if n == 1 {
			return one
		}
		return one + " " + kit.Plural(n, "Item", "Items")
	}
	abs := u.absPaths(wt, sel)
	on := func(op core.FileOp, it menus.MenuItem) menus.MenuItem {
		return greyOnRemEnv(it, u.state.RemEnvFileWhy(op, wt.ID, wt.ID))
	}
	edit = []menus.MenuItem{
		on(core.FileOpCut, menus.MenuItem{Id: "tree-cut", Label: items("Cut"), Hint: u.Hint(keymap.CutTreeFiles), Of: keymap.CutTreeFiles, Action: func() { u.CopyTreeFiles(wt.ID, sel, true) }}),
		on(core.FileOpCopy, menus.MenuItem{Id: "tree-copy", Label: items("Copy"), Hint: u.Hint(keymap.CopyTreeFiles), Of: keymap.CopyTreeFiles, Action: func() { u.CopyTreeFiles(wt.ID, sel, false) }}),
		on(core.FileOpPaste, menus.MenuItem{Id: "tree-paste", Label: "Paste", Hint: u.Hint(keymap.PasteFiles), Of: keymap.PasteFiles, Action: func() { u.PasteFiles(wt.ID, u.PasteDir(wt.ID, p)) }}),
		on(core.FileOpMoveHere, menus.MenuItem{Id: "tree-move-here", Label: "Move Here", Hint: u.Hint(keymap.MoveHere), Of: keymap.MoveHere, Action: func() { u.MoveHere(wt.ID, u.PasteDir(wt.ID, p)) }}),
		on(core.FileOpDuplicate, menus.MenuItem{Id: "tree-duplicate", Label: items("Duplicate"), Hint: u.Hint(keymap.DuplicateTreeFiles), Of: keymap.DuplicateTreeFiles, Action: func() { u.DuplicateTreeFiles(wt.ID, sel) }}),
	}
	copyLabel, absLabel := "Copy Path", "Copy Absolute Path"
	if n > 1 {
		copyLabel, absLabel = "Copy "+kit.Plural(n, "Path", "Paths"), "Copy "+kit.Plural(n, "Absolute Path", "Absolute Paths")
	}
	paths = []menus.MenuItem{
		{Id: "file-copy-path", Label: copyLabel, Action: func() { u.SetPendingCopy(strings.Join(sel, "\n")) }},
		{Id: "file-copy-abs-path", Label: absLabel, Action: func() { u.SetPendingCopy(strings.Join(abs, "\n")) }},
	}
	showLabel := "Show in " + fileManagerName()
	if n > 1 {
		showLabel = "Show " + kit.Plural(n, "Item", "Items") + " in " + fileManagerName()
	}
	show = []menus.MenuItem{
		on(core.FileOpShow, menus.MenuItem{Id: "file-show-finder", Label: showLabel, Action: func() { u.sink.Push(core.ShowInFinder{Paths: abs}) }}),
	}
	return edit, paths, show
}

func (u *UI) absPaths(wt core.Worktree, rel []string) []string {
	abs := make([]string, len(rel))
	if _, remote, ok := remenv.SplitRemEnvPath(wt.Path); ok {
		for i, s := range rel {
			abs[i] = path.Join(remote, s)
		}
		return abs
	}
	root, _ := u.worktreeRoot(wt.ID)
	for i, s := range rel {
		abs[i] = filepath.Join(root, filepath.FromSlash(s))
	}
	return abs
}

func greyOnRemEnv(it menus.MenuItem, why string) menus.MenuItem {
	if why != "" {
		it.Disabled, it.Line, it.Action = true, why, nil
	}
	return it
}

func (u *UI) openPasteDir(wt core.ID, dir string) {
	if dir != "" && !u.DirOpen.Is(uiview.DirKey(wt, dir)) {
		u.ToggleDir(wt, dir)
	}
}

func (u *UI) SelectedCount(host string, wt core.ID, p string) int {
	return len(u.selectedPaths(host, wt, p))
}

func (u *UI) DeleteSelectionItem(host string, wt core.ID, p string) menus.MenuItem {
	sel := u.selectedPaths(host, wt, p)
	label := "Delete"
	if len(sel) > 1 {
		label = "Delete " + kit.Plural(len(sel), "Item", "Items")
	}
	it := menus.MenuItem{Id: "tree-delete", Label: label, Hint: u.Hint(keymap.DeleteTreeFiles), Of: keymap.DeleteTreeFiles, Danger: true, Action: func() { u.deleteTreePaths(host, wt, sel) }}
	return greyOnRemEnv(it, u.state.RemEnvFileWhy(core.FileOpDelete, wt, wt))
}

func (u *UI) OpenSelectionItem(host string, wt core.ID, p string) menus.MenuItem {
	var files []string
	t, _ := u.FileTreeOf(wt)
	for _, s := range u.selectedPaths(host, wt, p) {
		if t == nil || !t.Dirs[s] {
			files = append(files, s)
		}
	}
	why := ""
	if len(files) == 0 {
		why = "only folders selected"
	}
	return menus.MenuItem{Id: "file-open", Label: "Open " + kit.Plural(len(files), "File", "Files"), Action: func() {
		for _, f := range files {
			u.sink.Push(core.OpenFile{WorktreeID: wt, Path: f, Pin: true})
		}
	}}.Unless(why)
}

func (u *UI) findAtTree() findview.FindAt {
	host, wt, paths, ok := u.treeFiles()
	if !ok {
		return findview.FindAt{}
	}
	return u.findInFolders(host, wt, paths)
}

func (u *UI) findInFolders(_ string, wt core.ID, paths []string) findview.FindAt {
	t, ok := u.FileTreeOf(wt)
	if !ok {
		return findview.FindAt{}
	}
	var dirs []string
	for _, p := range paths {
		if t.Dirs[p] {
			dirs = append(dirs, p)
		}
	}
	if len(dirs) == 0 {
		return findview.FindAt{}
	}
	return findview.FindAt{Worktree: wt, Folders: dirs}
}

func (u *UI) FindInFolder(host string, wt core.ID, p string) {
	u.OpenFindAt(u.findInFolders(host, wt, u.selectedPaths(host, wt, p)))
}
