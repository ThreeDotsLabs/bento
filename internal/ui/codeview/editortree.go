package codeview

import (
	"cmp"
	"fmt"
	"gioui.org/op"
	"gioui.org/op/clip"
	"image"
	"path"
	"slices"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (u *CodeView) SpacesFileHost(inGroup bool, depth int8) uiview.FileHost {
	indent := uiview.TreeNameLeft + uiview.TreeShift(depth, inGroup)
	return uiview.FileHost{Area: uiview.AreaSpaces, Sel: u.SpacesSelFileRef(), Indent: indent, ChevronEnd: true}
}

func (u *CodeView) WindowFileHost() uiview.FileHost {
	return uiview.FileHost{Area: uiview.AreaFiles, Sel: &u.FilesSelFile, Indent: theme.Pad, Key: "window-"}
}

func (u *CodeView) FileTreeOf(wt core.ID) (*uiview.FileTree, bool) {
	if u.EditorSrc() == nil {
		return nil, false
	}
	paths, version, ok := u.EditorSrc().FileList(wt)
	if !ok {
		return nil, false
	}
	if u.FileTrees == nil {
		u.FileTrees = map[core.ID]*uiview.FileTree{}
	}
	var empty []string
	if src, ok := u.EditorSrc().(interface{ EmptyDirs(core.ID) []string }); ok {
		empty = src.EmptyDirs(wt)
	}
	t, have := u.FileTrees[wt]
	if have && t.Version == version && t.Children != nil && slices.Equal(t.Empty, empty) {
		return t, true
	}
	t = &uiview.FileTree{Version: version, Children: map[string][]uiview.TreeEntry{}, Files: map[string]bool{}, Dirs: map[string]bool{}, Empty: empty, Ignored: map[string]bool{}}
	add := func(p string, isDir, ignored bool) {
		dir := ""
		rest := p
		for {
			i := strings.IndexByte(rest, '/')
			if i < 0 && !isDir {
				if !t.Files[p] {
					t.Files[p] = true
					t.Ignored[p] = ignored
					t.Children[dir] = append(t.Children[dir], uiview.TreeEntry{Name: rest, Path: p, Ignored: ignored})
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
			if !t.Dirs[sub] {
				t.Dirs[sub] = true
				t.Ignored[sub] = ignored
				t.Children[dir] = append(t.Children[dir], uiview.TreeEntry{Name: name, Path: sub, Dir: true, Ignored: ignored})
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
	if src, ok := u.EditorSrc().(uiview.IgnoredSource); ok {
		for _, p := range src.IgnoredFiles(wt) {
			dir := strings.HasSuffix(p, "/")
			add(strings.TrimSuffix(p, "/"), dir, true)
		}
	}
	for dir := range t.Children {
		es := t.Children[dir]
		sort.SliceStable(es, func(i, j int) bool {
			if es[i].Dir != es[j].Dir {
				return es[i].Dir
			}
			return compareNames(es[i].Name, es[j].Name) < 0
		})
	}
	u.FileTrees[wt] = t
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

func (u *CodeView) loadIgnoredDir(wt core.ID, dir string) {
	if src, ok := u.EditorSrc().(uiview.IgnoredSource); ok {
		src.LoadIgnoredDir(wt, dir)
	}
}

type OpenDirs struct {
	Open map[string]bool
	Gen  uint64
}

func (d *OpenDirs) Is(key string) bool { return d.Open[key] }

func (d *OpenDirs) Set(key string, open bool) {
	if d.Open[key] == open {
		return
	}
	if d.Open == nil {
		d.Open = map[string]bool{}
	}
	if open {
		d.Open[key] = true
	} else {
		delete(d.Open, key)
	}
	d.Gen++
}

type FlatFiles struct {
	tree *uiview.FileTree
	gen  uint64
	rows []uiview.FileRow
}

func (u *CodeView) FileRows(rows []uiview.TreeRow, sp *core.Space, idx int, wt *core.Worktree) []uiview.TreeRow {
	if !u.FilesOpen()[wt.ID] {
		return rows
	}
	f, ok := u.TreeFilters()["spaces:"+string(wt.ID)]
	if !ok || !f.Open {
		return u.AllFileRows(rows, sp, idx, wt)
	}
	rows = append(rows, uiview.TreeRow{Space: sp, Index: idx, Worktree: wt, File: &uiview.FileRow{Filter: true}})
	if !f.Active() {
		return u.AllFileRows(rows, sp, idx, wt)
	}
	rows = u.FilteredFileRows(rows, sp, idx, wt, f)
	return append(rows, uiview.TreeRow{Space: sp, Index: idx, Worktree: wt, File: &uiview.FileRow{Foot: true}})
}

func (u *CodeView) AllFileRows(rows []uiview.TreeRow, sp *core.Space, idx int, wt *core.Worktree) []uiview.TreeRow {
	t, ok := u.FileTreeOf(wt.ID)
	if !ok {
		return append(rows, uiview.TreeRow{Space: sp, Index: idx, Worktree: wt, File: &uiview.FileRow{Loading: true}})
	}
	flat := u.FlatFiles[wt.ID]
	if flat == nil || flat.tree != t || flat.gen != u.DirOpen.Gen {
		flat = &FlatFiles{tree: t, gen: u.DirOpen.Gen}
		var walk func(dir string, depth int)
		walk = func(dir string, depth int) {
			for _, e := range t.Children[dir] {
				flat.rows = append(flat.rows, uiview.FileRow{Path: e.Path, Name: e.Name, Dir: e.Dir, Depth: depth, Ignored: e.Ignored})
				if e.Dir && u.DirOpen.Is(uiview.DirKey(wt.ID, e.Path)) {
					if e.Ignored {
						u.loadIgnoredDir(wt.ID, e.Path)
					}
					walk(e.Path, depth+1)
				}
			}
		}
		walk("", 0)
		if u.FlatFiles == nil {
			u.FlatFiles = map[core.ID]*FlatFiles{}
		}
		u.FlatFiles[wt.ID] = flat
	}
	rows = slices.Grow(rows, len(flat.rows))
	for i := range flat.rows {
		rows = append(rows, uiview.TreeRow{Space: sp, Index: idx, Worktree: wt, File: &flat.rows[i]})
	}
	return rows
}

func (u *CodeView) fileStatus(wt core.ID, p string) gitdiff.Kind {
	if u.Changes() == nil {
		return ""
	}
	ch, ok := u.Changes().Changes(wt)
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

func (u *CodeView) FileStatusForTest(wt core.ID, p string) string { return string(u.fileStatus(wt, p)) }

func (u *CodeView) DirChangedForTest(wt core.ID, dir string) bool { return u.dirChanged(wt, dir) }

func (u *CodeView) FileIgnoredForTest(wt core.ID, p string) bool {
	t, ok := u.FileTreeOf(wt)
	return ok && t.Ignored[p]
}

func statusColour(k gitdiff.Kind) (kit.Colour, bool) {
	switch k {
	case gitdiff.Modified, gitdiff.Renamed, gitdiff.Unmerged:
		return theme.TreeModified, true
	case gitdiff.Added, gitdiff.Untracked:
		return theme.TreeAdded, true
	case gitdiff.Deleted:
		return theme.Danger, true
	}
	return kit.Colour{}, false
}

func (u *CodeView) dirChanged(wt core.ID, dir string) bool {
	if u.Changes() == nil {
		return false
	}
	ch, ok := u.Changes().Changes(wt)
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

func (u *CodeView) ToggleFiles(wt core.ID) {
	u.SetFilesOpen(wt, !u.FilesOpen()[wt])
	if !u.FilesOpen()[wt] && strings.HasPrefix(*u.SpacesSelFileRef(), string(wt)+"\x00") {
		*u.SpacesSelFileRef() = ""
	}
}

func (u *CodeView) toggleRowDir(wt core.ID, f *uiview.FileRow) {
	if !f.OwnFold {
		u.ToggleDir(wt, f.Path)
		return
	}
	if u.ChangedFolds == nil {
		u.ChangedFolds = map[string]bool{}
	}
	k := uiview.DirKey(wt, f.Path)
	if f.ForcedOpen {
		u.ChangedFolds[k] = true
	} else {
		delete(u.ChangedFolds, k)
	}
}

func (u *CodeView) ToggleDir(wt core.ID, dir string) {
	u.DirOpen.Set(uiview.DirKey(wt, dir), !u.DirOpen.Is(uiview.DirKey(wt, dir)))
}

func (u *CodeView) RevealFile(wt core.ID, p string) {
	if !u.FilesOpen()[wt] || path.IsAbs(p) {
		return
	}
	dir := path.Dir(p)
	for dir != "." && dir != "/" {
		u.DirOpen.Set(uiview.DirKey(wt, dir), true)
		dir = path.Dir(dir)
	}
	*u.SpacesSelFileRef() = uiview.DirKey(wt, p)
}

func (u *CodeView) LayoutFileRow(gtx layout.Context, r uiview.TreeRow, h uiview.FileHost) layout.Dimensions {
	wt := r.Worktree
	f := r.File
	indent := h.Indent + theme.Indent*unit.Dp(f.Depth)
	if f.Filter || f.Foot {
		return u.LayoutSpacesFilterRow(gtx, r, h)
	}
	if f.Loading {
		key := h.Key + "files-loading:" + r.Space.Name + "/" + wt.DisplayName()
		return u.UnderLoad(gtx, key+":wait", u.readLoad(wt.ID, "git is listing", "the files", "load/tree"), layout.Inset{Left: indent + theme.Pad, Right: theme.Pad, Bottom: 4}, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: indent + theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.Y = gtx.Dp(theme.RowHeight)
				return layout.W.Layout(gtx, kit.Labelled(key, u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "listing files…").Layout))
			})
		})
	}
	kind := "file"
	if f.Dir {
		kind = "dir"
	}
	id := fmt.Sprintf("%s%s:%s/%s/%s", h.Key, kind, r.Space.Name, wt.DisplayName(), f.Path)
	click, menu := u.RowWidgets(core.ID(h.Key + uiview.DirKey(wt.ID, f.Path)))
	clicked := click.Clicked(gtx)
	mods, pressed := u.PressedNow(gtx, click)
	sel, owner := u.FileSel(h.Key), string(wt.ID)
	chosen := pressed || (clicked && !uiview.EndedPress(gtx, click))
	if chosen && pressed && (mods.Contain(keymap.Shortcut()) || mods.Contain(key.ModShift)) {
		u.extendFileSel(h, wt.ID, f.Path, mods)
		u.FocusToolWindowOf(gtx, h.Area)
		chosen = false
	}
	if chosen {
		sel.Reset(owner, f.Path)
		presses := 1
		if pressed && f.Dir {
			presses = u.FolderPressCount(gtx, id)
		} else if pressed {
			presses = u.PressCount(gtx, id)
		}
		*h.Sel = uiview.DirKey(wt.ID, f.Path)
		switch {
		case f.Dir && presses%2 == 0:
			u.FocusToolWindowOf(gtx, h.Area)
		case f.Dir:
			u.toggleRowDir(wt.ID, f)
			u.FocusToolWindowOf(gtx, h.Area)
		case presses >= 2:
			u.Sink().Push(core.OpenFile{WorktreeID: wt.ID, Path: f.Path, Pin: true})
			u.SetFocusArea(uiview.AreaPane)
			u.SetRefocus()
		default:
			u.openFromTree(core.OpenFile{WorktreeID: wt.ID, Path: f.Path})
			u.FocusToolWindowOf(gtx, h.Area)
		}
	}
	selected := *h.Sel == uiview.DirKey(wt.ID, f.Path)
	nameColour := theme.Text
	var badge string
	if f.Ignored {
		nameColour = theme.TextDim
	} else if f.Dir {
		if u.dirChanged(wt.ID, f.Path) {
			nameColour = theme.TreeModified
		}
	} else if c, ok := statusColour(u.fileStatus(wt.ID, f.Path)); ok {
		nameColour = c
	} else if u.EditorSrc() != nil && u.EditorSrc().Untracked(wt.ID, f.Path) {
		nameColour = theme.TreeAdded
	}
	held, ring, under := u.FileDragRow(h.Key, wt.ID, f.Path)
	cut := u.State().IsCut(wt.ID, f.Path) || held
	if cut {
		nameColour = theme.TextFaint
	}
	open := false
	for _, t := range u.State().EditorTabs(wt.ID) {
		if t.Active().Path == f.Path {
			open = true
		}
	}
	return menu.LayoutLazy(u.MenusOf(), gtx, func(gtx layout.Context) layout.Dimensions {
		row := u.ClickRowInAt
		if multi := sel.Has(owner, f.Path); multi {
			row = func(gtx layout.Context, c *widget.Clickable, id string, lead, focused bool, height unit.Dp, content layout.Widget) layout.Dimensions {
				return u.TreeRowFillAt(gtx, c, id, lead, true, focused, height, content)
			}
		}
		dims := row(gtx, click, id, selected, u.FocusArea() == h.Area, theme.RowHeight, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: indent, Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				chevron := func(gtx layout.Context) layout.Dimensions {
					if !f.Dir {
						return layout.Spacer{Width: theme.IconChevron}.Layout(gtx)
					}
					ic := u.Icons().Collapsed
					if f.ForcedOpen || !f.OwnFold && u.DirOpen.Is(uiview.DirKey(wt.ID, f.Path)) {
						ic = u.Icons().Expanded
					}
					return kit.SmallIconColour(gtx, ic, theme.IconChevron, theme.TextFaint)
				}
				lead, end := chevron, func(layout.Context) layout.Dimensions { return layout.Dimensions{} }
				leadGap, endGap := theme.PadSmall, unit.Dp(0)
				if h.ChevronEnd {
					lead, end = end, chevron
					leadGap, endGap = 0, theme.PadSmall
				}
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(lead),
					kit.Hspace(leadGap),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if cut {
							defer paint.PushOpacity(gtx.Ops, cutOpacity).Pop()
						}
						if f.Dir {
							return kit.SmallIconColour(gtx, u.Icons().Folder, theme.IconInline, theme.TextDim)
						}
						return u.FileIcon(id, f.Path, theme.IconInline)(gtx)
					}),
					kit.Hspace(theme.PadSmall+2),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						if u.RenamingFile(h.Key, core.ID(uiview.DirKey(wt.ID, f.Path))) {
							return u.LayoutRenameEditor(gtx, "rename:"+id)
						}
						return uiview.DrawMarked(gtx, u.Label(theme.FontUI, theme.TextSize, kit.RowInk(gtx, nameColour), f.Name), f.Marks)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if badge == "" {
							return layout.Dimensions{}
						}
						return u.Label(theme.FontUI, theme.TextSizeSmall, kit.RowInk(gtx, nameColour), badge).Layout(gtx)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if f.Dir {
							return layout.Dimensions{}
						}
						return u.TreeFileComments(gtx, wt.ID, f.Path)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if !open {
							return layout.Dimensions{}
						}
						return layout.Inset{Left: theme.PadSmall}.Layout(gtx, u.Label(theme.FontUI, theme.TextSizeSmall, kit.RowInk(gtx, theme.TextDim), "open").Layout)
					}),
					kit.Hspace(endGap),
					layout.Rigid(end),
				)
			})
		})
		dropMark(gtx, dims.Size, ring, under)
		return dims
	}, func() []menus.MenuItem { return u.FileRowMenu(h.Key, *wt, *f) })
}

func (u *CodeView) FileSel(host string) *uiview.TreeSelection {
	if u.FileSels == nil {
		u.FileSels = map[string]*uiview.TreeSelection{}
	}
	s, ok := u.FileSels[host]
	if !ok {
		s = &uiview.TreeSelection{}
		u.FileSels[host] = s
	}
	return s
}

func (u *CodeView) extendFileSel(h uiview.FileHost, wt core.ID, p string, mods key.Modifiers) {
	sel, owner := u.FileSel(h.Key), string(wt)
	lead := ""
	if w, lp, ok := strings.Cut(*h.Sel, "\x00"); ok && core.ID(w) == wt {
		lead = lp
	}
	if lead == "" {
		sel.Reset(owner, p)
		*h.Sel = uiview.DirKey(wt, p)
		return
	}
	if mods.Contain(key.ModShift) {
		sel.Extend(owner, lead, u.TreePaths(h.Key, wt), p)
		return
	}
	sel.Toggle(owner, lead, p)
	switch {
	case sel.Rows[p]:
		*h.Sel = uiview.DirKey(wt, p)
	case lead == p:
		for _, q := range u.TreePaths(h.Key, wt) {
			if sel.Rows[q] {
				*h.Sel = uiview.DirKey(wt, q)
				break
			}
		}
	}
}

func dropMark(gtx layout.Context, size image.Point, ring, under bool) {
	if !ring && !under {
		return
	}
	r := image.Rectangle{Max: size}
	tint := theme.Accent
	tint.A = 0x14
	if ring {
		tint.A = 0x24
	}
	paint.FillShape(gtx.Ops, tint, clip.Rect(r).Op())
	if ring {
		paint.FillShape(gtx.Ops, theme.Accent, clip.Stroke{Path: clip.Rect(r).Path(), Width: float32(gtx.Dp(1))}.Op())
	}
}

const cutOpacity = 0.45

func (u *CodeView) FoldFileRow(r uiview.TreeRow, expand bool, sel *string) bool {
	wt, f := r.Worktree.ID, r.File
	if f.Loading {
		return expand
	}
	open := f.Dir && u.DirOpen.Is(uiview.DirKey(wt, f.Path))
	if f.OwnFold {
		open = f.ForcedOpen
	}
	switch {
	case f.Dir && expand && !open:
		u.toggleRowDir(wt, f)
	case f.Dir && expand:
		if t, ok := u.FileTreeOf(wt); ok && len(t.Children[f.Path]) > 0 {
			*sel = uiview.DirKey(wt, t.Children[f.Path][0].Path)
		}
	case expand:
	case open:
		u.toggleRowDir(wt, f)
	default:
		parent := path.Dir(f.Path)
		if parent == "." {
			return false
		}
		*sel = uiview.DirKey(wt, parent)
	}
	return true
}

func (u *CodeView) openFromTree(cmd core.OpenFile) {
	u.CountUse(func(c *reportpb.Usage) { c.Editor.FileOpenedFrom.FileTree++ })
	u.Sink().Push(cmd)
}

func (u *CodeView) OpenFileRow(r uiview.TreeRow) bool {
	f := r.File
	switch {
	case f == nil || f.Loading || f.Filter || f.Foot:
		return false
	case f.Dir:
		u.ToggleDir(r.Worktree.ID, f.Path)
		return true
	}
	u.openFromTree(core.OpenFile{WorktreeID: r.Worktree.ID, Path: f.Path})
	u.SetFocusArea(uiview.AreaPane)
	u.SetRefocus()
	return true
}

func (u *CodeView) FileRowMenu(host string, wt core.Worktree, f uiview.FileRow) []menus.MenuItem {
	u.SelectForMenu(host, wt.ID, f.Path)
	edit, paths, show := u.FileOpsItems(host, wt, f.Path, u.PasteDir(wt.ID, f.Path))
	many := u.SelectedCount(host, wt.ID, f.Path) > 1
	one := func(it menus.MenuItem, _ string) menus.MenuItem {
		if many {
			it.Disabled = true
		}
		return it
	}
	rename := one(menus.MenuItem{Id: "tree-rename", Label: "Rename", Hint: u.Hint(keymap.RenameFile), Of: keymap.RenameFile, Action: func() { u.StartFileRename(host, wt.ID, f.Path) }}, "Rename takes one row")
	del := u.DeleteSelectionItem(host, wt.ID, f.Path)
	create := u.NewMenuItem(areaOfRemEnv(host), wt.ID, u.PasteDir(wt.ID, f.Path))
	folder := u.NewFolderMenuItem(areaOfRemEnv(host), wt.ID, u.PasteDir(wt.ID, f.Path))
	refresh := u.RefreshFilesItem(wt.ID)
	items := []menus.MenuItem{create, folder, menus.Separator()}
	if !f.Dir {
		open := menus.MenuItem{Id: "file-open", Label: "Open", Action: func() { u.openFromTree(core.OpenFile{WorktreeID: wt.ID, Path: f.Path}) }}
		if many {
			open = u.OpenSelectionItem(host, wt.ID, f.Path)
		}
		items = append(items,
			open,
			one(menus.MenuItem{Id: "file-open-tab", Label: "Open in New Tab", Action: func() { u.openFromTree(core.OpenFile{WorktreeID: wt.ID, Path: f.Path, Pin: true}) }}, "Open in New Tab takes one row"),
			one(onMac(menus.MenuItem{Id: "file-system-editor", Label: "Open in System Editor", Action: func() { u.Sink().Push(core.OpenInSystemEditor{Path: path.Join(wt.Path, f.Path)}) }}, u.State().OnRemEnvWhy(wt.Path)), "Open in System Editor takes one row"),
			menus.Separator())
	}
	items = append(items, edit...)
	items = append(items, menus.Separator())
	items = append(items, paths...)
	items = append(items, menus.Separator())
	items = append(items, show...)
	if f.Dir {
		find := menus.MenuItem{Id: "find-in-folder", Label: "Find in Folder…", Hint: u.Hint(keymap.FindInFiles), Of: keymap.FindInFiles, Action: func() { u.FindInFolder(host, wt.ID, f.Path) }}
		items = append(items, one(u.FinderItem(wt, f.Path), "Open in Finder takes one row"), find)
	}
	items = append(items, one(u.ShellHereItem(wt, shellDir(f)), "New Shell Tab Here takes one row"), menus.Separator(), rename, refresh, menus.Separator(), del)
	return menus.OneWhy(items)
}

func shellDir(f uiview.FileRow) string {
	if f.Dir {
		return f.Path
	}
	if d := path.Dir(f.Path); d != "." {
		return d
	}
	return ""
}

func (u *CodeView) FilesChevron(gtx layout.Context, c *widget.Clickable, sp core.Space, wt core.Worktree, row bool) layout.Dimensions {
	if c.Clicked(gtx) {
		u.ToggleFiles(wt.ID)
	}
	open := u.FilesOpen()[wt.ID]
	ic := u.Icons().Collapsed
	if open {
		ic = u.Icons().Expanded
	}
	shown := row || open || c.Hovered() || gtx.Source.Focused(c)
	name := sp.Name + "/" + wt.DisplayName()
	return u.RingedFold(gtx, c, kit.Labelled("worktree-files:"+name, func(gtx layout.Context) layout.Dimensions {
		if !shown {
			m := op.Record(gtx.Ops)
			dims := kit.SmallIconColour(gtx, ic, theme.IconChevron, theme.TextFaint)
			m.Stop()
			return dims
		}
		return kit.LabelBox(gtx, "worktree-files-chevron:"+name, func(gtx layout.Context) layout.Dimensions {
			return kit.SmallIconColour(gtx, ic, theme.IconChevron, theme.TextFaint)
		})
	}))
}
