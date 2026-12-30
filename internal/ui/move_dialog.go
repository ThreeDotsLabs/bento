package ui

import (
	"fmt"
	"image"
	"path"
	"slices"
	"sort"
	"strconv"
	"strings"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/review"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

const (
	moveDialogWidth  = 980
	moveDialogHeight = 540
	moveTreeWidth    = 400
)

type moveForm struct {
	wt       core.ID
	only     []string
	inited   bool
	unticked map[string]bool
	folded   map[string]bool
	selected string
	rows     map[string]*mcRowState
	list     widget.List
	diff     widget.List
	filter   widget.Editor
	all      widget.Clickable
	none     widget.Clickable
	asCommit widget.Clickable
	agent    widget.Bool
	into     bool
	target   core.ID
	targets  widget.List
	picks    map[core.ID]*widget.Clickable
	choose   bool
	hot      string
	treeKeys int
	cursor   string
}

type mcRowState struct {
	click, tick, fold widget.Clickable
}

type mcRow struct {
	id, label string
	depth     int
	dir       bool
	files     []gitdiff.File
	folded    bool
}

func (u *UI) openMoveChanges(wt core.Worktree, only []string) {
	d := &dialogState{kind: uiview.DialogMoveChanges, target: wt.ID}
	for _, ed := range []*widget.Editor{&d.name, &d.base.Ed, &d.mc.filter} {
		ed.SingleLine, ed.Submit = true, true
	}
	d.mc = moveForm{wt: wt.ID, only: only, unticked: map[string]bool{}, folded: map[string]bool{}, rows: map[string]*mcRowState{}, filter: d.mc.filter}
	d.mc.list.Axis, d.mc.diff.Axis = layout.Vertical, layout.Vertical
	d.mc.agent.Value = true
	u.dialog = d
	if sp, _, ok := u.moveSource(&d.mc); ok && u.repos != nil && sp.Path != "" {
		dir := uiview.ExpandHomeUI(u.Home(), sp.Path)
		facts, known, landed := u.askRepo(dir)
		if known {
			d.base.Options = facts.all
		}
		if !landed {
			d.repoDir = dir
		}
	}
	d.base.SetText(wt.Branch)
}

func (u *UI) takeMoveRepoLanded(d *dialogState) {
	if d.repoDir == "" {
		return
	}
	if facts, landed := u.repoLanded(d.repoDir); landed {
		d.base.Options, d.repoDir = facts.all, ""
	}
}

func (u *UI) moveSource(f *moveForm) (core.Space, core.Worktree, bool) {
	for _, sp := range u.state.Spaces {
		for _, wt := range sp.Worktrees {
			if wt.ID == f.wt {
				return sp, wt, true
			}
		}
	}
	return core.Space{}, core.Worktree{}, false
}

func (u *UI) moveFiles(f *moveForm) ([]gitdiff.File, bool) {
	if u.changes == nil {
		return nil, false
	}
	ch, ok := u.changes.Changes(f.wt)
	if !ok {
		return nil, false
	}
	if !f.inited {
		f.inited = true
		if f.only != nil {
			for _, file := range ch.Files {
				f.unticked[file.Path] = !slices.Contains(f.only, file.Path)
			}
		}
		for _, file := range ch.Files {
			if !f.unticked[file.Path] {
				f.selected = file.Path
				break
			}
		}
	}
	return ch.Files, true
}

func (f *moveForm) ticked(files []gitdiff.File) []gitdiff.File {
	var out []gitdiff.File
	for _, file := range files {
		if !f.unticked[file.Path] {
			out = append(out, file)
		}
	}
	return out
}

func (f *moveForm) tickOf(files []gitdiff.File) (all, some bool) {
	n := len(f.ticked(files))
	return n > 0 && n == len(files), n > 0 && n < len(files)
}

func (f *moveForm) setTicked(files []gitdiff.File, on bool) {
	for _, file := range files {
		f.unticked[file.Path] = !on
	}
}

func (f *moveForm) buildRows(files []gitdiff.File) []mcRow {
	if q := strings.ToLower(strings.TrimSpace(f.filter.Text())); q != "" {
		files = slices.DeleteFunc(slices.Clone(files), func(file gitdiff.File) bool {
			return !strings.Contains(strings.ToLower(file.Path), q)
		})
	}
	rows := []mcRow{{id: "group:Changes", label: "Changes", dir: true, files: files, folded: f.folded["group:Changes"]}}
	if rows[0].folded {
		return rows
	}
	return append(rows, f.dirRows(files, "", 1)...)
}

func (f *moveForm) dirRows(files []gitdiff.File, prefix string, depth int) []mcRow {
	var dirs []string
	under := map[string][]gitdiff.File{}
	var leaves []gitdiff.File
	for _, file := range files {
		rest := strings.TrimPrefix(file.Path, prefix)
		seg, _, nested := strings.Cut(rest, "/")
		if !nested {
			leaves = append(leaves, file)
			continue
		}
		if _, ok := under[seg]; !ok {
			dirs = append(dirs, seg)
		}
		under[seg] = append(under[seg], file)
	}
	sort.Strings(dirs)
	var rows []mcRow
	for _, seg := range dirs {
		sub := under[seg]
		dir := prefix + seg + "/"
		for {
			next, ok := soleFolder(sub, dir)
			if !ok {
				break
			}
			dir = next
		}
		id := "dir:" + dir
		row := mcRow{id: id, label: strings.TrimSuffix(strings.TrimPrefix(dir, prefix), "/"), depth: depth, dir: true, files: sub, folded: f.folded[id]}
		rows = append(rows, row)
		if !row.folded {
			rows = append(rows, f.dirRows(sub, dir, depth+1)...)
		}
	}
	for _, file := range leaves {
		rows = append(rows, mcRow{id: "file:" + file.Path, label: path.Base(file.Path), depth: depth, files: []gitdiff.File{file}})
	}
	return rows
}

func soleFolder(files []gitdiff.File, dir string) (string, bool) {
	sole := ""
	for _, file := range files {
		seg, _, nested := strings.Cut(strings.TrimPrefix(file.Path, dir), "/")
		if !nested || sole != "" && seg != sole {
			return "", false
		}
		sole = seg
	}
	return dir + sole + "/", sole != ""
}

func (u *UI) moveNameError(d *dialogState) string {
	name := strings.TrimSpace(d.name.Text())
	if name == "" {
		return ""
	}
	taken := slices.Contains(d.base.Options, name)
	if sp, _, ok := u.moveSource(&d.mc); ok {
		taken = taken || slices.ContainsFunc(sp.Worktrees, func(w core.Worktree) bool { return w.Branch == name })
	}
	if taken {
		return fmt.Sprintf("A branch named %s already exists.", name)
	}
	return ""
}

func (u *UI) moveNotReadyWhy(d *dialogState) string {
	files, ok := u.moveFiles(&d.mc)
	switch {
	case !ok:
		return "The changes are still being read"
	case len(d.mc.ticked(files)) == 0:
		return "Tick the files to move first"
	case d.mc.into && d.mc.target == "":
		return "Choose the worktree they go to first"
	case d.mc.into:
		return "Reading what that worktree has changed"
	case strings.TrimSpace(d.name.Text()) == "":
		return "Name the new branch first"
	}
	if why := u.moveNameError(d); why != "" {
		return why
	}
	return "Move can't run yet"
}

func (u *UI) moveReady(d *dialogState) bool {
	if d.mc.into {
		return u.moveIntoReady(d)
	}
	files, ok := u.moveFiles(&d.mc)
	return ok && len(d.mc.ticked(files)) > 0 && strings.TrimSpace(d.name.Text()) != "" && u.moveNameError(d) == ""
}

func (u *UI) moveOKLabel(d *dialogState) string {
	if u.moveIntoConflicts(d) {
		return "Move with Conflicts"
	}
	files, _ := u.moveFiles(&d.mc)
	if n := len(d.mc.ticked(files)); n > 0 {
		return "Move " + pluralTitle(n, "File", "Files")
	}
	return "Move"
}

func pluralTitle(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return strconv.Itoa(n) + " " + many
}

func (u *UI) submitMove() bool {
	d := u.dialog
	if !u.moveReady(d) {
		return false
	}
	_, wt, ok := u.moveSource(&d.mc)
	if !ok {
		return true
	}
	files, _ := u.moveFiles(&d.mc)
	var paths []string
	for _, file := range d.mc.ticked(files) {
		paths = append(paths, file.Path)
	}
	if d.mc.into {
		u.sink.Push(core.MoveChanges{WorktreeID: wt.ID, Paths: paths, Into: d.mc.target, Conflicts: u.moveIntoConflicts(d)})
		return true
	}
	base := strings.TrimSpace(d.base.Ed.Text())
	if base == wt.Branch {
		base = ""
	}
	u.sink.Push(core.MoveChanges{WorktreeID: wt.ID, Paths: paths, Branch: strings.TrimSpace(d.name.Text()), Base: base, OpenAgent: d.mc.agent.Value})
	return true
}

func (u *UI) moveBody(gtx layout.Context) layout.Dimensions {
	d := u.dialog
	u.takeMoveRepoLanded(d)
	f := &d.mc
	_, wt, ok := u.moveSource(f)
	if !ok {
		return u.Label(theme.FontUI, theme.TextSize, theme.TextDim, "The worktree is gone.").Layout(gtx)
	}
	files, loaded := u.moveFiles(f)
	if f.all.Clicked(gtx) {
		f.setTicked(files, true)
	}
	if f.none.Clicked(gtx) {
		f.setTicked(files, false)
	}
	if f.asCommit.Clicked(gtx) {
		for _, file := range files {
			f.unticked[file.Path] = !review.Ticked(wt.Changes, file)
		}
	}
	for {
		if _, ok := f.filter.Update(gtx); !ok {
			break
		}
	}
	h := min(gtx.Dp(moveDialogHeight), gtx.Constraints.Max.Y)
	gtx.Constraints.Min.Y, gtx.Constraints.Max.Y = h, h
	left := min(gtx.Dp(moveTreeWidth), gtx.Constraints.Max.X/2)
	return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X, gtx.Constraints.Max.X = left, left
			return u.moveLeft(gtx, d, wt, files, loaded)
		}),
		kit.Hspace(12),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return u.movePreview(gtx, f, files)
		}),
	)
}

func (u *UI) moveTitle(d *dialogState) string {
	to := "a new worktree"
	if d.mc.into {
		to = "another worktree"
	}
	what := "changes"
	if files, ok := u.moveFiles(&d.mc); ok {
		if n := len(d.mc.ticked(files)); n > 0 {
			what = kit.Plural(n, "file", "files")
		}
	}
	return "Move " + what + " to " + to
}

func (u *UI) moveSays(d *dialogState) string {
	_, wt, ok := u.moveSource(&d.mc)
	if !ok {
		return ""
	}
	return "They leave " + wt.DisplayName() + " and arrive uncommitted."
}

func (u *UI) moveLeft(gtx layout.Context, d *dialogState, wt core.Worktree, files []gitdiff.File, loaded bool) layout.Dimensions {
	f := &d.mc
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if !f.into {
				return u.moveNewForm(gtx, d, wt)
			}
			return u.moveIntoForm(gtx, d, wt, files)
		}),
		kit.Vspace(20),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.moveSummary(gtx, f, wt, files) }),
		kit.Vspace(8),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return u.UIField(gtx, "field:move-filter", &f.filter, "Filter files")
				}),
				kit.Hspace(12),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.LinkSized(gtx, &f.all, "move:all", "All", theme.TextSizeNote)
				}),
				kit.Hspace(10),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.LinkSized(gtx, &f.none, "move:none", "None", theme.TextSizeNote)
				}),
				kit.Hspace(10),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.LinkSized(gtx, &f.asCommit, "move:as-commit", "As ticked in Commit", theme.TextSizeNote)
				}),
			)
		}),
		kit.Vspace(8),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return u.moveFrame(gtx, func(gtx layout.Context) layout.Dimensions {
				switch {
				case !loaded:
					return u.moveEmpty(gtx, "move:loading", "Reading the changes…")
				case len(files) == 0:
					return u.moveEmpty(gtx, "move:empty", "No uncommitted changes")
				}
				rows := f.buildRows(files)
				u.moveTreeKeys(gtx, f, rows)
				rows = f.buildRows(files)
				cur := f.cursorIn(rows)
				keyed := gtx.Source.Focused(&f.treeKeys)
				return kit.AreaWith(gtx, &f.treeKeys, "move-tree", func(gtx layout.Context) layout.Dimensions {
					return u.MaterialList(gtx, &f.list, len(rows), func(gtx layout.Context, i int) layout.Dimensions {
						return u.KeyedRow(gtx, keyed && i == cur, 0, func(gtx layout.Context) layout.Dimensions {
							return u.moveRowLayout(gtx, f, rows[i], !keyed || i == cur)
						})
					})
				})
			})
		}),
	)
}

func (u *UI) moveNewForm(gtx layout.Context, d *dialogState, wt core.Worktree) layout.Dimensions {
	f := &d.mc
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(u.FieldFor("field:branch", "New branch", &d.name, "branch name", kit.FieldCodeAsked)),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			msg := u.moveNameError(d)
			if msg == "" {
				return layout.Dimensions{}
			}
			return layout.Inset{Top: 4}.Layout(gtx, kit.LabelledBox("move:name-error", u.Label(theme.FontUI, theme.TextSizeNote, theme.Danger, msg).Layout))
		}),
		kit.Vspace(8),
		layout.Rigid(u.ComboField("base", "Start from", &d.base, wt.Branch)),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			base := strings.TrimSpace(d.base.Ed.Text())
			if base == "" || base == wt.Branch {
				return layout.Dimensions{}
			}
			l := u.Label(theme.FontUI, theme.TextSizeNote, theme.CheckPending, fmt.Sprintf("Commits in %s that aren't in %s don't come along, and changes made on top of them may not apply.", wt.DisplayName(), base))
			l.MaxLines, l.LineHeightScale = 0, theme.Leading
			return layout.Inset{Top: 4}.Layout(gtx, kit.LabelledBox("move:base-note", l.Layout))
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if u.state.WorktreeStatus(wt.ID) != core.Working {
				return layout.Dimensions{}
			}
			l := u.Label(theme.FontUI, theme.TextSizeNote, theme.CheckPending, fmt.Sprintf("An agent is working in %s. A file it changes during the move stays here too.", wt.DisplayName()))
			l.MaxLines, l.LineHeightScale = 0, theme.Leading
			return layout.Inset{Top: 8}.Layout(gtx, kit.LabelledBox("move:agent-note", l.Layout))
		}),
		kit.Vspace(8),
		layout.Rigid(u.Checkbox("checkbox:move-agent", &f.agent, moveAgentWords)),
	)
}

func (f *moveForm) cursorIn(rows []mcRow) int {
	for _, id := range []string{f.cursor, "file:" + f.selected} {
		for i, r := range rows {
			if r.id == id {
				return i
			}
		}
	}
	return 0
}

func (u *UI) moveTreeKeys(gtx layout.Context, f *moveForm, rows []mcRow) {
	tag := &f.treeKeys
	for {
		ev, ok := gtx.Event(
			key.FocusFilter{Target: tag},
			key.Filter{Focus: tag, Name: key.NameUpArrow},
			key.Filter{Focus: tag, Name: key.NameDownArrow},
			key.Filter{Focus: tag, Name: key.NameLeftArrow},
			key.Filter{Focus: tag, Name: key.NameRightArrow},
			key.Filter{Focus: tag, Name: key.NameSpace},
		)
		if !ok {
			return
		}
		e, ok := ev.(key.Event)
		if !ok || e.State != key.Press || len(rows) == 0 {
			continue
		}
		at := f.cursorIn(rows)
		r := rows[at]
		switch e.Name {
		case key.NameUpArrow, key.NameDownArrow:
			to := at + 1
			if e.Name == key.NameUpArrow {
				to = at - 1
			}
			if to < 0 || to >= len(rows) {
				continue
			}
			r = rows[to]
			f.cursor = r.id
			if !r.dir {
				f.selected = r.files[0].Path
			}
			switch p := f.list.Position; {
			case to < p.First:
				f.list.ScrollTo(to)
			case p.Count > 1 && to >= p.First+p.Count-1:
				f.list.ScrollTo(to - p.Count + 2)
			}
		case key.NameSpace:
			all, _ := f.tickOf(r.files)
			f.setTicked(r.files, !all)
		case key.NameLeftArrow, key.NameRightArrow:
			if r.dir {
				f.folded[r.id] = e.Name == key.NameLeftArrow
				f.cursor = r.id
				return
			}
		}
		f.cursor = r.id
	}
}

func (u *UI) moveSummary(gtx layout.Context, f *moveForm, wt core.Worktree, files []gitdiff.File) layout.Dimensions {
	ticked := f.ticked(files)
	added, deleted := 0, 0
	for _, file := range ticked {
		added, deleted = added+max(file.Added, 0), deleted+max(file.Deleted, 0)
	}
	stay := kit.Plural(len(files)-len(ticked), "file stays", "files stay") + " in " + wt.DisplayName()
	switch {
	case len(ticked) == 0:
		stay = "Nothing is ticked"
	case len(ticked) == len(files):
		stay = wt.DisplayName() + " will be clean"
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
		layout.Rigid(kit.LabelledBox("move:count", u.Label(theme.FontUIBold, theme.TextSize, theme.Text, fmt.Sprintf("%d of %s", len(ticked), kit.Plural(len(files), "file", "files"))).Layout)),
		kit.Hspace(8),
		layout.Rigid(u.Stats(added, deleted)),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return layout.E.Layout(gtx, kit.LabelledBox("move:stay", u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, stay).Layout))
		}),
	)
}

func (u *UI) moveFrame(gtx layout.Context, w layout.Widget) layout.Dimensions {
	size := gtx.Constraints.Max
	kit.GroupFace(gtx, size)
	defer clip.UniformRRect(image.Rectangle{Max: size}, gtx.Dp(theme.RadiusGroup)).Push(gtx.Ops).Pop()
	gtx.Constraints = layout.Exact(size)
	w(gtx)
	return layout.Dimensions{Size: size}
}

func (u *UI) moveEmpty(gtx layout.Context, id, text string) layout.Dimensions {
	return layout.Center.Layout(gtx, kit.LabelledBox(id, u.Label(theme.FontUI, theme.TextSize, theme.TextDim, text).Layout))
}

func (u *UI) moveRowLayout(gtx layout.Context, f *moveForm, r mcRow, lit bool) layout.Dimensions {
	st, ok := f.rows[r.id]
	if !ok {
		st = &mcRowState{}
		f.rows[r.id] = st
	}
	all, some := f.tickOf(r.files)
	ticked, folded := st.tick.Clicked(gtx), st.fold.Clicked(gtx)
	_, clicked := st.click.Update(gtx)
	switch {
	case ticked, clicked && f.choose && !r.dir:
		f.setTicked(r.files, !all)
	case folded, clicked && r.dir:
		f.folded[r.id] = !r.folded
	case clicked:
		f.selected = r.files[0].Path
	}
	selected := !r.dir && f.selected == r.files[0].Path
	if f.choose {
		selected = r.id == f.hot
	}
	return u.TreeRowQuietAt(kit.InOverlay(gtx), &st.click, "move:"+r.id, selected, false, lit, kit.Colour{}, theme.RowHeight, func(gtx layout.Context) layout.Dimensions {
		indent := theme.PadSmall + unit.Dp(r.depth)*theme.Indent
		return layout.Inset{Left: indent, Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			children := []layout.FlexChild{
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					px := gtx.Dp(theme.IconChevron)
					if !r.dir {
						return layout.Dimensions{Size: image.Pt(px, px)}
					}
					ic := u.icons.Expanded
					if r.folded {
						ic = u.icons.Collapsed
					}
					return st.fold.Layout(gtx, kit.Labelled("move-fold:"+r.id, func(gtx layout.Context) layout.Dimensions {
						return uiview.SmallIcon(gtx, ic, theme.IconChevron)
					}))
				}),
				kit.Hspace(theme.PadSmall),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					state := map[bool]string{true: "on", false: "off"}[all]
					if some {
						state = "some"
					}
					tick := u.TickBox(&st.tick, "move-tick:"+r.id+":"+state, all, kit.NoWords("a press on the row selects the file or folds the folder, and ticks it while choosing"))
					tick.Some = some
					return tick.Layout(gtx)
				}),
				kit.Hspace(theme.PadSmall),
			}
			nameFont, nameColour, count := theme.FontUI, theme.Text, ""
			added, deleted := 0, 0
			for _, file := range r.files {
				added, deleted = added+max(file.Added, 0), deleted+max(file.Deleted, 0)
			}
			switch {
			case r.depth == 0:
				nameFont, count = theme.FontUIBold, kit.Plural(len(r.files), "file", "files")
			case r.dir:
				count = kit.Plural(len(r.files), "file", "files")
				children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return kit.SmallIconColour(gtx, u.icons.Folder, theme.IconInline, theme.TextDim)
				}), kit.Hspace(theme.PadSmall))
			default:
				file := r.files[0]
				children = append(children, layout.Rigid(u.FileIcon(file.Path, file.Path, theme.IconInline)), kit.Hspace(theme.PadSmall))
				switch file.Kind {
				case gitdiff.Added, gitdiff.Untracked:
					nameColour = theme.StatusColor(core.Done)
				case gitdiff.Deleted:
					nameColour = theme.Danger
				}
				if !all {
					nameColour = theme.TextDim
				}
			}
			children = append(children,
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							l := u.Label(nameFont, theme.TextSize, nameColour, r.label)
							l.MaxLines = 1
							return l.Layout(gtx)
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if count == "" {
								return layout.Dimensions{}
							}
							return layout.Inset{Left: theme.PadSmall}.Layout(gtx, u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, count).Layout)
						}),
					)
				}),
				kit.Hspace(theme.PadSmall),
				layout.Rigid(u.Stats(added, deleted)),
			)
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
		})
	})
}

type mcLine struct {
	gap  bool
	line gitdiff.Line
}

func (u *UI) movePreview(gtx layout.Context, f *moveForm, files []gitdiff.File) layout.Dimensions {
	return u.moveFrame(gtx, func(gtx layout.Context) layout.Dimensions {
		i := slices.IndexFunc(files, func(file gitdiff.File) bool { return file.Path == f.selected })
		if i < 0 {
			return u.moveEmpty(gtx, "move-diff:none", "Choose a file to see its changes")
		}
		file := files[i]
		d, ok := u.changes.Diff(f.wt, file.Path)
		var lines []mcLine
		for h, hunk := range d.Hunks {
			if h > 0 {
				lines = append(lines, mcLine{gap: true})
			}
			for _, l := range hunk.Lines {
				lines = append(lines, mcLine{line: l})
			}
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 10, Right: 10, Top: 6, Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Flexed(1, kit.LabelledBox("move-diff:"+file.Path, func(gtx layout.Context) layout.Dimensions {
							l := u.Label(theme.FontMono, theme.TextSizeNote, theme.Text, file.Path)
							l.MaxLines = 1
							return l.Layout(gtx)
						})),
						kit.Hspace(8),
						layout.Rigid(u.Stats(max(file.Added, 0), max(file.Deleted, 0))),
					)
				})
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				kit.FillRect(gtx, image.Pt(gtx.Constraints.Max.X, max(gtx.Dp(1), 1)), kit.GroupHair())
				return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, 1)}
			}),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				switch {
				case !ok:
					return u.moveEmpty(gtx, "move-diff:loading", "Reading the diff…")
				case d.Binary || file.Binary:
					return u.moveEmpty(gtx, "move-diff:binary", "Binary file")
				case len(lines) == 0:
					return u.moveEmpty(gtx, "move-diff:empty", "No lines changed")
				}
				return u.MaterialList(gtx, &f.diff, len(lines), func(gtx layout.Context, i int) layout.Dimensions {
					return u.moveLineLayout(gtx, lines[i])
				})
			}),
		)
	})
}

func (u *UI) moveLineLayout(gtx layout.Context, l mcLine) layout.Dimensions {
	h := gtx.Dp(18)
	w := gtx.Constraints.Max.X
	gtx.Constraints.Min, gtx.Constraints.Max = image.Pt(w, h), image.Pt(w, h)
	if l.gap {
		kit.FillRect(gtx, image.Pt(w, h), theme.SurfaceRaised)
		return layout.W.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 44}.Layout(gtx, u.Label(theme.FontUI, theme.TextSizeNote, theme.TextFaint, "⋯").Layout)
		})
	}
	no, sign, signColour := l.line.NewNo, " ", theme.TextFaint
	switch l.line.Kind {
	case gitdiff.AddedLine:
		kit.FillRect(gtx, image.Pt(w, h), theme.DiffAddBg)
		sign, signColour = "+", theme.StatusColor(core.Done)
	case gitdiff.Removed:
		kit.FillRect(gtx, image.Pt(w, h), theme.DiffDelBg)
		no, sign, signColour = l.line.OldNo, "−", theme.Danger
	}
	return layout.W.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X, gtx.Constraints.Max.X = gtx.Dp(36), gtx.Dp(36)
				return layout.E.Layout(gtx, u.Label(theme.FontMono, theme.TextSizeNote, theme.TextFaint, strconv.Itoa(no)).Layout)
			}),
			kit.Hspace(6),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Dp(12)
				return u.Label(theme.FontMono, theme.TextSizeNote, signColour, sign).Layout(gtx)
			}),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				lbl := u.Label(theme.FontMono, theme.TextSizeNote, theme.Text, strings.ReplaceAll(l.line.Text, "\t", "    "))
				lbl.MaxLines = 1
				return lbl.Layout(gtx)
			}),
		)
	})
}

func (u *UI) MoveFilesItem(id string, wt core.Worktree, paths []string) menus.MenuItem {
	item := menus.MenuItem{Id: id, Label: "Move to New Worktree…", Action: func() { u.openMoveChanges(wt, paths) }}
	if len(paths) == 0 {
		item = item.Unless("no files")
	}
	if _, running := u.state.RunningMove(wt.ID); running {
		item.Disabled, item.Hint = true, "moving"
	}
	return item
}

func (u *UI) moveMenuItem(wt core.Worktree) menus.MenuItem {
	item := menus.MenuItem{Id: "move-changes", Label: "Move Changes to New Worktree…", Of: keymap.MoveChanges, Local: true, Action: func() { u.openMoveChanges(wt, nil) }}
	if _, running := u.state.RunningMove(wt.ID); running {
		item.Disabled, item.Hint = true, "moving"
		return item
	}
	if d, ok := u.DirtyOf(wt.ID); ok && d.Known && d.Err == "" {
		if d.Files == 0 {
			item.Disabled, item.Hint = true, "no uncommitted changes"
		} else {
			item.Hint = kit.Plural(d.Files, "file", "files")
		}
	}
	return item
}
