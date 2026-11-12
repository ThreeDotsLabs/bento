package ui

import (
	"cmp"
	"fmt"
	"path"
	"slices"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type fileHost struct {
	area   focusArea
	sel    *string
	indent unit.Dp
	key    string
}

func (u *UI) spacesFileHost(inGroup bool, depth int8) fileHost {
	indent := theme.PadSmall + theme.Indent*2 + unit.Dp(depth)*theme.Indent
	if inGroup {
		indent += theme.Indent
	}
	return fileHost{area: areaSpaces, sel: &u.spacesSelFile, indent: indent}
}

func (u *UI) windowFileHost() fileHost {
	return fileHost{area: areaFiles, sel: &u.filesSelFile, indent: theme.Pad, key: "window-"}
}

type fileTree struct {
	version     uint64
	children    map[string][]treeEntry
	files, dirs map[string]bool
	empty       []string
	ignored     map[string]bool
}

type treeEntry struct {
	name    string
	path    string
	dir     bool
	ignored bool
}

func (u *UI) fileTreeOf(wt core.ID) (*fileTree, bool) {
	if u.editorSrc == nil {
		return nil, false
	}
	paths, version, ok := u.editorSrc.FileList(wt)
	if !ok {
		return nil, false
	}
	if u.fileTrees == nil {
		u.fileTrees = map[core.ID]*fileTree{}
	}
	var empty []string
	if src, ok := u.editorSrc.(interface{ EmptyDirs(core.ID) []string }); ok {
		empty = src.EmptyDirs(wt)
	}
	t, have := u.fileTrees[wt]
	if have && t.version == version && t.children != nil && slices.Equal(t.empty, empty) {
		return t, true
	}
	t = &fileTree{version: version, children: map[string][]treeEntry{}, files: map[string]bool{}, dirs: map[string]bool{}, empty: empty, ignored: map[string]bool{}}
	add := func(p string, isDir, ignored bool) {
		dir := ""
		rest := p
		for {
			i := strings.IndexByte(rest, '/')
			if i < 0 && !isDir {
				if !t.files[p] {
					t.files[p] = true
					t.ignored[p] = ignored
					t.children[dir] = append(t.children[dir], treeEntry{name: rest, path: p, ignored: ignored})
				}
				return
			}
			name := rest
			if i >= 0 {
				name = rest[:i]
			}
			sub := name
			if dir != "" {
				sub = dir + "/" + name
			}
			if !t.dirs[sub] {
				t.dirs[sub] = true
				t.ignored[sub] = ignored
				t.children[dir] = append(t.children[dir], treeEntry{name: name, path: sub, dir: true, ignored: ignored})
			}
			if i < 0 {
				return
			}
			dir, rest = sub, rest[i+1:]
		}
	}
	for _, p := range paths {
		add(p, false, false)
	}
	for _, d := range empty {
		add(d, true, false)
	}
	if src, ok := u.editorSrc.(ignoredSource); ok {
		for _, p := range src.IgnoredFiles(wt) {
			dir := strings.HasSuffix(p, "/")
			add(strings.TrimSuffix(p, "/"), dir, true)
		}
	}
	for dir := range t.children {
		es := t.children[dir]
		sort.SliceStable(es, func(i, j int) bool {
			if es[i].dir != es[j].dir {
				return es[i].dir
			}
			return compareNames(es[i].name, es[j].name) < 0
		})
	}
	u.fileTrees[wt] = t
	return t, true
}

func compareNames(a, b string) int {
	x, y := a, b
	for x != "" && y != "" {
		if dx, dy := digitRun(x), digitRun(y); dx > 0 && dy > 0 {
			nx, ny := strings.TrimLeft(x[:dx], "0"), strings.TrimLeft(y[:dy], "0")
			if c := cmp.Compare(len(nx), len(ny)); c != 0 {
				return c
			}
			if c := strings.Compare(nx, ny); c != 0 {
				return c
			}
			x, y = x[dx:], y[dy:]
			continue
		}
		rx, sx := utf8.DecodeRuneInString(x)
		ry, sy := utf8.DecodeRuneInString(y)
		if c := cmp.Compare(unicode.ToLower(rx), unicode.ToLower(ry)); c != 0 {
			return c
		}
		x, y = x[sx:], y[sy:]
	}
	if c := cmp.Compare(len(x), len(y)); c != 0 {
		return c
	}
	return strings.Compare(a, b)
}

func digitRun(s string) int {
	i := 0
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
	}
	return i
}

func (u *UI) loadIgnoredDir(wt core.ID, dir string) {
	if src, ok := u.editorSrc.(ignoredSource); ok {
		src.LoadIgnoredDir(wt, dir)
	}
}

func dirKey(wt core.ID, dir string) string { return string(wt) + "\x00" + dir }

type openDirs struct {
	open map[string]bool
	gen  uint64
}

func (d *openDirs) is(key string) bool { return d.open[key] }

func (d *openDirs) set(key string, open bool) {
	if d.open[key] == open {
		return
	}
	if d.open == nil {
		d.open = map[string]bool{}
	}
	if open {
		d.open[key] = true
	} else {
		delete(d.open, key)
	}
	d.gen++
}

type flatFiles struct {
	tree *fileTree
	gen  uint64
	rows []fileRow
}

func (u *UI) fileRows(rows []treeRow, sp *core.Space, idx int, wt *core.Worktree) []treeRow {
	if !u.filesOpen[wt.ID] {
		return rows
	}
	f, ok := u.treeFilters["spaces:"+string(wt.ID)]
	if !ok || !f.open {
		return u.allFileRows(rows, sp, idx, wt)
	}
	rows = append(rows, treeRow{space: sp, index: idx, worktree: wt, file: &fileRow{filter: true}})
	if !f.active() {
		return u.allFileRows(rows, sp, idx, wt)
	}
	rows = u.filteredFileRows(rows, sp, idx, wt, f)
	return append(rows, treeRow{space: sp, index: idx, worktree: wt, file: &fileRow{foot: true}})
}

func (u *UI) allFileRows(rows []treeRow, sp *core.Space, idx int, wt *core.Worktree) []treeRow {
	t, ok := u.fileTreeOf(wt.ID)
	if !ok {
		return append(rows, treeRow{space: sp, index: idx, worktree: wt, file: &fileRow{loading: true}})
	}
	flat := u.flatFiles[wt.ID]
	if flat == nil || flat.tree != t || flat.gen != u.dirOpen.gen {
		flat = &flatFiles{tree: t, gen: u.dirOpen.gen}
		var walk func(dir string, depth int)
		walk = func(dir string, depth int) {
			for _, e := range t.children[dir] {
				flat.rows = append(flat.rows, fileRow{path: e.path, name: e.name, dir: e.dir, depth: depth, ignored: e.ignored})
				if e.dir && u.dirOpen.is(dirKey(wt.ID, e.path)) {
					if e.ignored {
						u.loadIgnoredDir(wt.ID, e.path)
					}
					walk(e.path, depth+1)
				}
			}
		}
		walk("", 0)
		if u.flatFiles == nil {
			u.flatFiles = map[core.ID]*flatFiles{}
		}
		u.flatFiles[wt.ID] = flat
	}
	rows = slices.Grow(rows, len(flat.rows))
	for i := range flat.rows {
		rows = append(rows, treeRow{space: sp, index: idx, worktree: wt, file: &flat.rows[i]})
	}
	return rows
}

type fileRow struct {
	path         string
	name         string
	dir          bool
	depth        int
	loading      bool
	ignored      bool
	forcedOpen   bool
	marks        []int
	filter, foot bool
}

func (u *UI) fileStatus(wt core.ID, p string) gitdiff.Kind {
	if u.changes == nil {
		return ""
	}
	ch, ok := u.changes.Changes(wt)
	if !ok {
		return ""
	}
	for _, f := range ch.Files {
		if f.Path == p {
			return f.Kind
		}
	}
	return ""
}

func (u *UI) FileStatusForTest(wt core.ID, p string) string { return string(u.fileStatus(wt, p)) }
func (u *UI) DirChangedForTest(wt core.ID, dir string) bool { return u.dirChanged(wt, dir) }

func (u *UI) FileIgnoredForTest(wt core.ID, p string) bool {
	t, ok := u.fileTreeOf(wt)
	return ok && t.ignored[p]
}

func statusColour(k gitdiff.Kind) (colour, bool) {
	switch k {
	case gitdiff.Modified, gitdiff.Renamed, gitdiff.Unmerged:
		return theme.TreeModified, true
	case gitdiff.Added, gitdiff.Untracked:
		return theme.TreeAdded, true
	case gitdiff.Deleted:
		return theme.Danger, true
	}
	return colour{}, false
}

func (u *UI) dirChanged(wt core.ID, dir string) bool {
	if u.changes == nil {
		return false
	}
	ch, ok := u.changes.Changes(wt)
	if !ok {
		return false
	}
	prefix := dir + "/"
	for _, f := range ch.Files {
		if strings.HasPrefix(f.Path, prefix) {
			return true
		}
	}
	return false
}

func (u *UI) toggleFiles(wt core.ID) {
	u.setFilesOpen(wt, !u.filesOpen[wt])
	if !u.filesOpen[wt] && strings.HasPrefix(u.spacesSelFile, string(wt)+"\x00") {
		u.spacesSelFile = ""
	}
}

func (u *UI) toggleDir(wt core.ID, dir string) {
	u.dirOpen.set(dirKey(wt, dir), !u.dirOpen.is(dirKey(wt, dir)))
}

func (u *UI) revealFile(wt core.ID, p string) {
	if !u.filesOpen[wt] || path.IsAbs(p) {
		return
	}
	dir := path.Dir(p)
	for dir != "." && dir != "/" {
		u.dirOpen.set(dirKey(wt, dir), true)
		dir = path.Dir(dir)
	}
	u.spacesSelFile = dirKey(wt, p)
}

func (u *UI) layoutFileRow(gtx layout.Context, r treeRow, h fileHost) layout.Dimensions {
	wt := r.worktree
	f := r.file
	indent := h.indent + theme.Indent*unit.Dp(f.depth)
	if f.filter || f.foot {
		return u.layoutSpacesFilterRow(gtx, r, h)
	}
	if f.loading {
		return layout.Inset{Left: indent + theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.Y = gtx.Dp(theme.RowHeight)
			return layout.W.Layout(gtx, labelled(h.key+"files-loading:"+r.space.Name+"/"+wt.DisplayName(), u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "listing files…").Layout))
		})
	}
	kind := "file"
	if f.dir {
		kind = "dir"
	}
	id := fmt.Sprintf("%s%s:%s/%s/%s", h.key, kind, r.space.Name, wt.DisplayName(), f.path)
	st := u.row(core.ID(h.key + dirKey(wt.ID, f.path)))
	clicked := st.click.Clicked(gtx)
	_, pressed := u.pressedNow(gtx, &st.click)
	if pressed || (clicked && !endedPress(gtx, &st.click)) {
		presses := 1
		if pressed {
			presses = u.pressCount(gtx, id)
		}
		*h.sel = dirKey(wt.ID, f.path)
		switch {
		case f.dir && presses%2 == 0:
			u.focusToolWindow(gtx, windowOfArea(h.area))
		case f.dir:
			u.toggleDir(wt.ID, f.path)
			u.focusToolWindow(gtx, windowOfArea(h.area))
		case presses >= 2:
			u.sink.Push(core.OpenFile{WorktreeID: wt.ID, Path: f.path, Pin: true})
			u.focusArea = areaPane
			u.refocus = true
		default:
			u.sink.Push(core.OpenFile{WorktreeID: wt.ID, Path: f.path})
			u.focusToolWindow(gtx, windowOfArea(h.area))
		}
	}
	selected := *h.sel == dirKey(wt.ID, f.path)
	nameColour := theme.Text
	var badge string
	if f.ignored {
		nameColour = theme.TextDim
	} else if f.dir {
		if u.dirChanged(wt.ID, f.path) {
			nameColour = theme.TreeModified
		}
	} else if c, ok := statusColour(u.fileStatus(wt.ID, f.path)); ok {
		nameColour = c
	} else if u.editorSrc != nil && u.editorSrc.Untracked(wt.ID, f.path) {
		nameColour = theme.TreeAdded
	}
	open := false
	for _, t := range u.state.EditorTabs(wt.ID) {
		if t.Active().Path == f.path {
			open = true
		}
	}
	return st.menu.layoutLazy(u, gtx, func(gtx layout.Context) layout.Dimensions {
		return u.clickRowIn(gtx, &st.click, id, selected, h.area, theme.RowHeight, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: indent, Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if !f.dir {
							return layout.Spacer{Width: theme.IconChevron}.Layout(gtx)
						}
						ic := u.icons.collapsed
						if u.dirOpen.is(dirKey(wt.ID, f.path)) || f.forcedOpen {
							ic = u.icons.expanded
						}
						return smallIconColour(gtx, ic, theme.IconChevron, theme.TextFaint)
					}),
					hspace(theme.PadSmall),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if f.dir {
							return smallIconColour(gtx, u.icons.folder, theme.IconInline, theme.TextDim)
						}
						return u.fileIcon(id, f.path, theme.IconInline)(gtx)
					}),
					hspace(theme.PadSmall+2),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						if u.rename.active(renameFile, core.ID(dirKey(wt.ID, f.path))) && u.rename.host == h.key {
							return u.rename.editor(u, gtx, "rename:"+id)
						}
						return drawMarked(gtx, u.label(theme.FontUI, theme.TextSize, nameColour, f.name), f.marks)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if badge == "" {
							return layout.Dimensions{}
						}
						return u.label(theme.FontUI, theme.TextSizeSmall, nameColour, badge).Layout(gtx)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if f.dir {
							return layout.Dimensions{}
						}
						return u.treeFileComments(gtx, wt.ID, f.path)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if !open {
							return layout.Dimensions{}
						}
						return layout.Inset{Left: theme.PadSmall}.Layout(gtx, u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "open").Layout)
					}),
				)
			})
		})
	}, func() []menuItem { return u.fileRowMenu(h.key, *wt, *f) })
}

func (u *UI) foldFileRow(r treeRow, expand bool, sel *string) bool {
	wt, f := r.worktree.ID, r.file
	if f.loading {
		return expand
	}
	open := f.dir && u.dirOpen.is(dirKey(wt, f.path))
	switch {
	case f.dir && expand && !open:
		u.toggleDir(wt, f.path)
	case f.dir && expand:
		if t, ok := u.fileTreeOf(wt); ok && len(t.children[f.path]) > 0 {
			*sel = dirKey(wt, t.children[f.path][0].path)
		}
	case expand:
	case open:
		u.toggleDir(wt, f.path)
	default:
		parent := path.Dir(f.path)
		if parent == "." {
			return false
		}
		*sel = dirKey(wt, parent)
	}
	return true
}

func (u *UI) openFileRow(r treeRow) bool {
	f := r.file
	switch {
	case f == nil || f.loading || f.filter || f.foot:
		return false
	case f.dir:
		u.toggleDir(r.worktree.ID, f.path)
		return true
	}
	u.sink.Push(core.OpenFile{WorktreeID: r.worktree.ID, Path: f.path})
	u.focusArea = areaPane
	u.refocus = true
	return true
}

func fileCursor(rows []treeRow, sel string) int {
	for i, r := range rows {
		if r.file != nil && r.worktree != nil && dirKey(r.worktree.ID, r.file.path) == sel {
			return i
		}
	}
	return -1
}

func (u *UI) fileRowMenu(host string, wt core.Worktree, f fileRow) []menuItem {
	rename := menuItem{id: "tree-rename", label: "Rename", hint: u.hint(keymap.RenameFile), action: func() { u.startFileRename(host, wt.ID, f.path) }}
	delLabel := "Delete…"
	if u.state.Settings.Editor.DeleteNoConfirm {
		delLabel = "Delete"
	}
	del := menuItem{id: "tree-delete", label: delLabel, hint: u.hint(keymap.DeleteTreeFiles), danger: true, action: func() { u.deleteTreeRow(host, wt.ID, f.path) }}
	paste := menuItem{id: "tree-paste", label: "Paste", hint: u.hint(keymap.PasteFiles), action: func() { u.pasteFiles(wt.ID, u.pasteDir(wt.ID, f.path)) }}
	create := u.newMenuItem(areaOfHost(host), wt.ID, u.pasteDir(wt.ID, f.path))
	if f.dir {
		return []menuItem{
			create,
			separator(),
			u.shellHereItem(wt, f.path),
			u.finderItem(wt, f.path),
			{id: "dir-copy-path", label: "Copy Path", action: func() { u.pendingCopy = f.path }},
			rename,
			paste,
			separator(),
			del,
		}
	}
	return []menuItem{
		create,
		separator(),
		{id: "file-open", label: "Open", action: func() { u.sink.Push(core.OpenFile{WorktreeID: wt.ID, Path: f.path}) }},
		{id: "file-open-tab", label: "Open in New Tab", action: func() { u.sink.Push(core.OpenFile{WorktreeID: wt.ID, Path: f.path, Pin: true}) }},
		{id: "file-copy-path", label: "Copy Path", action: func() { u.pendingCopy = f.path }},
		rename,
		{id: "file-system-editor", label: "Open in System Editor", action: func() { u.sink.Push(core.OpenInSystemEditor{Path: path.Join(wt.Path, f.path)}) }},
		paste,
		separator(),
		del,
	}
}

func (u *UI) filesChevron(gtx layout.Context, c *widget.Clickable, sp core.Space, wt core.Worktree) layout.Dimensions {
	if c.Clicked(gtx) {
		u.toggleFiles(wt.ID)
	}
	ic := u.icons.collapsed
	if u.filesOpen[wt.ID] {
		ic = u.icons.expanded
	}
	return c.Layout(gtx, labelled("worktree-files:"+sp.Name+"/"+wt.DisplayName(), func(gtx layout.Context) layout.Dimensions {
		return smallIconColour(gtx, ic, theme.IconChevron, theme.TextFaint)
	}))
}
