package ui

import (
	"image"
	"io"
	"path/filepath"
	"slices"
	"strings"

	"gioui.org/io/clipboard"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/io/transfer"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/oswords"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/settingsview"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

const (
	projectRan        = "Where agents ran on this Mac"
	projectLooking    = "Looking for folders where agents ran…"
	projectFieldWrong = "This field takes a git link, an issue or pull request link, or a folder's path that starts with / or ~."
)

type projectFrom int

const (
	projectFromNone projectFrom = iota
	projectFromFound
	projectFromChosen
	projectFromPasted
	projectFromDropped
)

type projectPick struct {
	shown      []projectShown
	list       widget.List
	keyFilters []event.Filter
	from       projectFrom
	seen       string
	next       projectFrom
	drop       int
	pasteTag   int
	pasted     bool
	place      int
	opened     bool
	addOnRead  bool
	adding     bool
}

type projectShown struct {
	folder core.RanFolder
	click  *widget.Clickable
}

func projectChooseKey() key.Filter {
	return key.Filter{Name: "O", Required: keymap.Shortcut()}
}

const projectDropKey = "project-drop"

func (u *UI) projectFolders() ([]core.RanFolder, bool) { return u.state.ProjectFolders() }

func (u *UI) refreshProjectFolders() {
	if r, ok := u.agentSrc.(interface{ RefreshRanFolders() }); ok {
		r.RefreshRanFolders()
	}
}

func (u *UI) projectUpdate(gtx layout.Context, d *dialogState) {
	if words := u.state.InstalledBuiltIns(); len(words) > 1 {
		for _, word := range words {
			u.agentSignedIn(word)
		}
	}
	p := &d.project
	for _, r := range p.shown {
		if r.click.Clicked(gtx) {
			u.projectPickRow(d, r)
		}
	}
	for u.Modal() == "" || u.dialog == d {
		ev, ok := gtx.Event(projectChooseKey())
		if !ok {
			break
		}
		if e, ok := ev.(key.Event); ok && e.State == key.Press && u.pickerWhy() == "" {
			st := u.pathStateOf(&d.path)
			u.pathChoose(&d.path, st, st.opts)
		}
	}
	if u.DraftUsedRoot(gtx, d) {
		p.seen = strings.TrimSpace(d.path.Text())
	}
	u.projectTyped(d)
	u.projectSuggest(d)
	adding, _ := u.DraftAdding(d)
	if p.adding && !adding {
		u.ReadDraftAgain(d)
	}
	p.adding = adding
	if p.addOnRead && !settingsview.DraftReading(d) {
		p.addOnRead = false
		u.projectAdd(d)
	}
	if form, _ := u.projectAsked(); form != d {
		return
	}
	if path, ok := u.TakeFinderDrop(projectDropKey); ok {
		u.projectSet(d, uiview.TildeUI(u.Home(), path), projectFromDropped)
		u.projectAdd(d)
	}
}

func (u *UI) projectPaste(gtx layout.Context, d *dialogState) {
	p := &d.project
	for {
		ev, ok := gtx.Event(
			key.Filter{Focus: &d.path, Name: "V", Required: keymap.Shortcut()},
			key.Filter{Focus: &d.path, Name: keymap.NameInsert, Required: key.ModShift},
			transfer.TargetFilter{Target: &p.pasteTag, Type: "application/text"},
		)
		if !ok {
			return
		}
		switch e := ev.(type) {
		case key.Event:
			if e.State == key.Press && (e.Name != keymap.NameInsert || keymap.InsertEdit(e) == keymap.InsertPaste) {
				gtx.Execute(clipboard.ReadCmd{Tag: &p.pasteTag})
			}
		case transfer.DataEvent:
			r := e.Open()
			b, err := io.ReadAll(io.LimitReader(r, projectPasteMost))
			_ = r.Close()
			text := strings.TrimSpace(string(b))
			if err != nil || text == "" {
				continue
			}
			held := strings.TrimSpace(d.path.Text())
			start, end := d.path.Selection()
			_, issue := core.IssueRefOf(text)
			if held == p.seen && p.from != projectFromPasted && start == end && (issue || settingsview.ProjectFieldTakes(text)) {
				d.path.SetText(text)
				d.path.SetCaret(d.path.Len(), d.path.Len())
			} else {
				d.path.Insert(text)
			}
			p.pasted = true
		}
	}
}

func (u *UI) pasteTagOf(ed *widget.Editor) event.Tag {
	for _, d := range []*dialogState{u.dialog, u.start.draft} {
		if d != nil && ed == &d.path && d.kind == uiview.DialogNewSpace {
			return &d.project.pasteTag
		}
	}
	return ed
}

const projectPasteMost = 8 << 10

func (u *UI) projectTyped(d *dialogState) {
	p := &d.project
	text, from, pasted := strings.TrimSpace(d.path.Text()), p.next, p.pasted
	p.next, p.pasted = projectFromNone, false
	if _, issue := core.IssueRefOf(text); issue && pasted {
		u.projectStartWork(d, text)
		return
	}
	if text == p.seen {
		return
	}
	p.seen, p.from, p.addOnRead = text, from, false
	if from == projectFromNone {
		p.from = projectFromPasted
	}
}

func (p *projectPick) projectChosen(end uiview.ChooseEnd) {
	if end == uiview.ChoosePicked {
		p.next = projectFromChosen
	}
}

func (p *projectPick) digitsPick() bool { return p.seen == "" || p.from == projectFromFound }

func (u *UI) projectPickRow(d *dialogState, r projectShown) {
	u.projectSet(d, uiview.TildeUI(u.Home(), r.folder.Path), projectFromFound)
}

func (u *UI) projectListKeys(gtx layout.Context, d *dialogState) {
	p := &d.project
	u.projectPaste(gtx, d)
	if len(p.shown) == 0 || u.AnyMenuOpen() || u.pathListOpen(&d.path) {
		return
	}
	onScreen := d == u.start.draft
	if onScreen && (u.Modal() != "" || u.focusArea != uiview.AreaPane) {
		return
	}
	filters := p.keyFilters[:0]
	listKeys := func(focus event.Tag) {
		filters = append(filters, key.Filter{Focus: focus, Name: key.NameUpArrow}, key.Filter{Focus: focus, Name: key.NameDownArrow})
		if p.digitsPick() {
			for n := '1'; n <= '9'; n++ {
				filters = append(filters, key.Filter{Focus: focus, Name: key.Name(string(n))})
			}
		}
	}
	listKeys(&d.path)
	if onScreen {
		listKeys(nil)
	}
	focused := -1
	for i, r := range p.shown {
		if gtx.Focused(r.click) {
			focused = i
			listKeys(r.click)
			filters = append(filters, key.Filter{Focus: r.click, Name: key.NameReturn}, key.Filter{Focus: r.click, Name: key.NameEnter})
		}
	}
	p.keyFilters = filters
	for {
		ev, ok := gtx.Event(filters...)
		if !ok {
			return
		}
		e, ok := ev.(key.Event)
		if !ok || e.State != key.Press {
			continue
		}
		on := slices.IndexFunc(p.shown, func(r projectShown) bool { return u.projectPicked(d, r.folder) })
		to, digit := on, false
		switch e.Name {
		case key.NameReturn, key.NameEnter:
			if focused != on {
				u.projectPickRow(d, p.shown[focused])
			}
			u.projectAdd(d)
			continue
		case key.NameUpArrow:
			to = max(on-1, 0)
		case key.NameDownArrow:
			to = min(on+1, len(p.shown)-1)
		default:
			to, digit = uiview.FieldDigit(e, "")-1, true
		}
		if to < 0 || to >= len(p.shown) || to == on && !digit {
			continue
		}
		if digit {
			takeTyped(gtx, &d.path)
		}
		u.projectPickRow(d, p.shown[to])
		if first, n := p.list.Position.First, p.list.Position.Count; to < first {
			p.list.ScrollTo(to)
		} else if to >= first+n-1 {
			p.list.ScrollTo(max(to-n+2, 0))
		}
		if focused >= 0 {
			focused = to
			gtx.Execute(key.FocusCmd{Tag: p.shown[to].click})
		}
	}
}

func takeTyped(gtx layout.Context, ed *widget.Editor) {
	for {
		if _, ok := ed.Update(gtx); !ok {
			return
		}
	}
}

func (u *UI) projectPicked(d *dialogState, f core.RanFolder) bool {
	return uiview.TildeUI(u.Home(), f.Path) == settingsview.DraftFolder(d)
}

func (u *UI) projectSuggest(d *dialogState) {
	if settingsview.DraftSuggested(d) != "" || d.project.seen != "" {
		return
	}
	if folders, _ := u.projectFolders(); len(folders) > 0 {
		u.SuggestDraftFolder(d, uiview.TildeUI(u.Home(), folders[0].Path), folders[0].Guarded)
	}
}

func (u *UI) projectSet(d *dialogState, path string, from projectFrom) {
	p := &d.project
	p.seen, p.from, p.addOnRead = path, from, false
	u.SetDraftFolder(d, path)
}

func projectFieldWrongShown(d *dialogState) bool {
	text := strings.TrimSpace(d.path.Text())
	if _, ok := core.IssueRefOf(text); ok {
		return false
	}
	return text != "" && !settingsview.ProjectFieldTakes(text)
}

func (u *UI) projectStartWork(d *dialogState, link string) {
	d.path.SetText("")
	d.project.seen = ""
	u.StartWorkFrom(link)
}

func (u *UI) projectAdd(d *dialogState) {
	if link := strings.TrimSpace(d.path.Text()); link != "" {
		if _, ok := core.IssueRefOf(link); ok {
			u.projectStartWork(d, link)
			if u.dialog == d {
				u.CloseDialog()
			}
			return
		}
	}
	if sp, wt, ok := u.DraftPlaceThere(d); ok {
		if wt.ID == sp.Worktrees[0].ID {
			u.sink.Push(core.SelectSpace{ID: sp.ID})
		} else {
			u.sink.Push(core.OpenWorktree{ID: wt.ID})
		}
		if u.dialog == d {
			u.CloseDialog()
		}
		return
	}
	if adding, _ := u.DraftAdding(d); adding {
		return
	}
	if u.NewSpaceWhy(d) != "" {
		return
	}
	if settingsview.DraftReading(d) {
		u.ReadDraft(d)
		if settingsview.DraftReading(d) {
			d.project.addOnRead = true
			return
		}
		u.projectAdd(d)
		return
	}
	from := d.project.from
	if d.project.seen == "" {
		from = projectFromFound
	}
	u.CountUse(func(c *reportpb.Usage) {
		f := c.NewSpace.ProjectFrom
		switch from {
		case projectFromFound:
			f.Found++
		case projectFromChosen:
			f.Chosen++
		case projectFromPasted:
			f.Pasted++
		case projectFromDropped:
			f.Dropped++
		}
	})
	u.CreateDraft(d)
}

func (u *UI) projectAddLabel(d *dialogState) string {
	if ref, ok := core.IssueRefOf(strings.TrimSpace(d.path.Text())); ok {
		return "Start Work on " + ref
	}
	if _, long := u.DraftAdding(d); long {
		return u.addingWords(d)
	}
	if sp, wt, ok := u.DraftPlaceThere(d); ok {
		if wt.ID == sp.Worktrees[0].ID {
			return "Open " + sp.Name
		}
		return "Open " + wt.DisplayName()
	}
	return u.DraftCreateLabel(d)
}

func (u *UI) addingWords(d *dialogState) string { return "Adding " + u.NewSpaceName(d) + "…" }

func (u *UI) projectAddWhy(d *dialogState) string {
	if _, _, ok := u.DraftPlaceThere(d); ok {
		return ""
	}
	if _, ok := core.IssueRefOf(strings.TrimSpace(d.path.Text())); ok {
		return ""
	}
	if d.project.addOnRead {
		return projectAddsOnRead
	}
	if _, long := u.DraftAdding(d); long {
		return u.addingWords(d)
	}
	return u.NewSpaceWhy(d)
}

const (
	projectSeeField   = "See under Folder"
	projectAddsOnRead = "Added once it's read"
)

func (u *UI) projectAddBeside(d *dialogState) string {
	why := u.projectAddWhy(d)
	if why != "" && !d.project.addOnRead && settingsview.DraftLineIsTheFields(d) && (d.repoErr != "" || projectFieldWrongShown(d)) {
		return projectSeeField
	}
	return why
}

func (u *UI) projectCard(d *dialogState, rows int) settingsview.FolderCard {
	card := settingsview.FolderCard{
		Chosen: d.project.projectChosen,
		Line:   func() settingsview.DraftLine { return u.projectLine(d) },
	}
	if place := min(u.rowsPlace(d), rows); place > 0 {
		card.Rows = func(gtx layout.Context) layout.Dimensions { return u.projectRows(gtx, d, place) }
	}
	return card
}

func (u *UI) projectLine(d *dialogState) settingsview.DraftLine {
	if projectFieldWrongShown(d) {
		return settingsview.DraftLine{ID: "project:field-takes", Words: projectFieldWrong, Ink: theme.TextDim}
	}
	return u.DraftLineNow(d)
}

const projectRowsMost = 6

func (u *UI) rowsPlace(d *dialogState) int {
	p := &d.project
	folders, known := u.projectFolders()
	want := min(len(folders), projectRowsMost)
	if !known {
		want = projectRowsMost
	}
	if (want == 0 || want > p.place) && p.digitsPick() && !u.projectAimed(d) {
		p.place = want
	}
	return p.place
}

func (u *UI) projectAimed(d *dialogState) bool {
	if d != u.start.draft {
		return d.ok.Hovered() || d.cancel.Hovered() || settingsview.DraftAimed(d)
	}
	v := &u.start
	for _, c := range []*widget.Clickable{&v.add, &v.concierge, &v.watch, &v.settings, &v.startWork} {
		if c.Hovered() {
			return true
		}
	}
	return false
}

func (u *UI) projectRows(gtx layout.Context, d *dialogState, place int) layout.Dimensions {
	p := &d.project
	folders, known := u.projectFolders()
	if p.digitsPick() || len(p.shown) > 0 {
		p.setRows(folders)
	}
	id, words := "project:ran", projectRan
	switch {
	case !known:
		id, words = "project:looking", projectLooking
	case len(p.shown) == 0:
		words = ""
	}
	return layout.Inset{Top: 9, Bottom: 6, Left: 4, Right: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 10, Bottom: 4}.Layout(gtx, u.Area(id, u.NoteColour(oswords.Say(words), theme.TextDim)))
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(projectRowHeight)*place)
				gtx.Constraints = layout.Exact(size)
				if len(p.shown) > 0 {
					u.projectList(gtx, d)
				}
				return layout.Dimensions{Size: size}
			}),
		)
	})
}

func (u *UI) projectList(gtx layout.Context, d *dialogState) layout.Dimensions {
	p := &d.project
	p.list.Axis = layout.Vertical
	id := "project-rows"
	if d != u.start.draft {
		id = "new-space-rows"
	}
	return u.Area("project:list", func(gtx layout.Context) layout.Dimensions {
		return u.TabList(gtx, id, func(gtx layout.Context) layout.Dimensions {
			return u.MaterialList(gtx, &p.list, len(p.shown), func(gtx layout.Context, i int) layout.Dimensions {
				number, r := "", p.shown[i]
				if p.digitsPick() {
					number = fieldNumberLabel(i+1, "")
				}
				return u.projectRow(gtx, r.click, r.folder, number, u.projectPicked(d, r.folder), projectRowHeight)
			})
		})
	})(gtx)
}

func (p *projectPick) setRows(folders []core.RanFolder) {
	if slices.EqualFunc(p.shown, folders, func(r projectShown, f core.RanFolder) bool { return r.folder == f }) {
		return
	}
	clicks := make(map[string]*widget.Clickable, len(p.shown))
	for _, r := range p.shown {
		clicks[r.folder.Path] = r.click
	}
	p.shown = p.shown[:0]
	for _, f := range folders {
		c := clicks[f.Path]
		if c == nil {
			c = new(widget.Clickable)
		}
		p.shown = append(p.shown, projectShown{folder: f, click: c})
	}
}

func (u *UI) projectRow(gtx layout.Context, c *widget.Clickable, f core.RanFolder, number string, on bool, h unit.Dp) layout.Dimensions {
	id := "project-row:" + filepath.Base(f.Path)
	return u.ClickRow(gtx, c, id, on, h, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: 10, Right: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				u.RowNumber(id, number),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(u.Label(theme.FontUIMedium, theme.TextSize, theme.Text, filepath.Base(f.Path)).Layout),
						layout.Rigid(u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, uiview.TildeUI(u.Home(), f.Path)).Layout),
					)
				}),
				kit.Hspace(12),
				layout.Rigid(u.Label(theme.FontUI, theme.TextSizeNote, theme.TextFaint, f.Agent.Name()+" · "+agoWords(u.now.Sub(f.At), f.At)).Layout),
			)
		})
	})
}

func (u *UI) projectDropArea(gtx layout.Context, d *dialogState, w layout.Widget) layout.Dimensions {
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &d.project.drop, Kinds: pointer.Enter | pointer.Move | pointer.Leave | pointer.Cancel})
		if !ok {
			break
		}
		if e, ok := ev.(pointer.Event); ok {
			u.FinderOverField(projectDropKey, e.Kind != pointer.Leave && e.Kind != pointer.Cancel)
		}
	}
	defer clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops).Pop()
	event.Op(gtx.Ops, &d.project.drop)
	return w(gtx)
}

func (u *UI) projectCountShown() {
	noAgent := u.noAgentProgram()
	installed := 0
	for _, f := range u.state.AgentsFound {
		if f.Installed() {
			installed++
		}
	}
	pick := u.state.ProjectAgent("")
	signedOut := pick.Known() && u.pickSignedOut(pick.Word)
	u.CountUse(func(c *reportpb.Usage) {
		s := c.NewSpace.ProjectScreen
		switch {
		case noAgent:
			s.NoAgent++
		case signedOut:
			s.NotSignedIn++
		case installed > 1:
			s.SeveralAgents++
		default:
			s.OneAgent++
		}
	})
}

const projectRowHeight = 44

func (u *UI) newSpaceBody(gtx layout.Context, d *dialogState) layout.Dimensions {
	if !d.project.opened {
		d.project.opened = true
		u.refreshProjectFolders()
	}
	u.projectUpdate(gtx, d)
	if u.dialog != d {
		return layout.Dimensions{}
	}
	return u.projectDropArea(gtx, d, func(gtx layout.Context) layout.Dimensions {
		return u.NewSpaceSheet(gtx, d, u.projectCard(d, projectRowsMost))
	})
}
