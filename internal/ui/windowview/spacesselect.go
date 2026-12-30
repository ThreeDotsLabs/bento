package windowview

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/asksheet"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type SpacesSelection struct {
	uiview.TreeSelection
	lead core.ID
	end  string
	drop widget.Clickable
}

func (u *WindowView) DropSpacesSelection() {
	s := &u.SpacesSel
	s.Reset(uiview.SpacesSelOwner, "")
	s.lead, s.end = "", ""
}

func (u *WindowView) settleSpacesSelection() {
	s := &u.SpacesSel
	if s.Rows == nil {
		return
	}
	if s.lead != u.State().ActiveWorktreeID {
		u.DropSpacesSelection()
		return
	}
	alive := map[string]bool{}
	for _, id := range u.selectableWorktrees("") {
		alive[id] = true
	}
	for id := range s.Rows {
		if !alive[id] {
			delete(s.Rows, id)
		}
	}
	if len(s.Rows) < 2 {
		u.DropSpacesSelection()
	}
}

func (u *WindowView) SelectedWorktrees() []uiview.Selected {
	u.settleSpacesSelection()
	if !u.SpacesSel.Active(uiview.SpacesSelOwner) {
		return nil
	}
	var out []uiview.Selected
	for _, sp := range u.State().Spaces {
		for _, wt := range sp.Worktrees {
			if u.SpacesSel.Rows[string(wt.ID)] {
				out = append(out, uiview.Selected{Sp: sp, Wt: wt})
			}
		}
	}
	return out
}

func (u *WindowView) selectableWorktrees(space core.ID) []string {
	var ids []string
	for _, r := range u.Spaces.Rows(u) {
		if r.Worktree == nil || r.File != nil || r.Said || r.Worktree.Removing {
			continue
		}
		if space != "" && r.Space.ID != space {
			continue
		}
		ids = append(ids, string(r.Worktree.ID))
	}
	return ids
}

func (u *WindowView) spacesSelClick(wt core.Worktree, mods key.Modifiers) bool {
	s := &u.SpacesSel
	lead := string(u.State().ActiveWorktreeID)
	id := string(wt.ID)
	switch {
	case mods.Contain(keymap.Shortcut()):
		u.settleSpacesSelection()
		s.Toggle(uiview.SpacesSelOwner, lead, id)
	case mods.Contain(key.ModShift):
		u.settleSpacesSelection()
		s.Extend(uiview.SpacesSelOwner, lead, u.selectableWorktrees(""), id)
	default:
		u.DropSpacesSelection()
		return false
	}
	s.lead, s.end = u.State().ActiveWorktreeID, id
	u.SpacesSelWorktree, u.SpacesSelFile = true, ""
	u.settleSpacesSelection()
	return true
}

func (u *WindowView) SpacesSelKey(e key.Event) bool {
	if u.SpacesSelFile != "" || u.State().ActiveWorktreeID == "" {
		return false
	}
	s := &u.SpacesSel
	lead := string(u.State().ActiveWorktreeID)
	switch {
	case e.Name == "A" && e.Modifiers == keymap.Shortcut():
		ids := u.selectableWorktrees(u.State().ActiveSpaceID)
		if len(ids) == 0 {
			return true
		}
		s.All(uiview.SpacesSelOwner, ids)
		s.Anchor, s.end = lead, ids[len(ids)-1]
	case (e.Name == key.NameUpArrow || e.Name == key.NameDownArrow) && e.Modifiers == key.ModShift:
		u.settleSpacesSelection()
		ids := u.selectableWorktrees("")
		end := s.end
		if !s.Active(uiview.SpacesSelOwner) || end == "" {
			end = lead
		}
		i := uiview.IndexOfString(ids, end)
		if i < 0 {
			return true
		}
		step := 1
		if e.Name == key.NameUpArrow {
			step = -1
		}
		next := ids[min(max(i+step, 0), len(ids)-1)]
		s.Extend(uiview.SpacesSelOwner, lead, ids, next)
		s.end = next
	default:
		return false
	}
	s.lead = u.State().ActiveWorktreeID
	u.SpacesSelWorktree = true
	u.settleSpacesSelection()
	return true
}

func (u *WindowView) spacesSelHeader(gtx layout.Context) layout.Widget {
	s := &u.SpacesSel
	if s.drop.Clicked(gtx) {
		u.DropSpacesSelection()
	}
	u.settleSpacesSelection()
	if !s.Active(uiview.SpacesSelOwner) {
		return nil
	}
	text := fmt.Sprintf("· %d selected", len(s.Rows))
	sentence := kit.Plural(len(s.Rows), "worktree", "worktrees") + " selected (Esc to clear)"
	return func(gtx layout.Context) layout.Dimensions {
		gap := gtx.Dp(theme.PadSmall)
		cross := gtx.Dp(18)
		textMax := max(0, gtx.Constraints.Max.X-gap-cross)
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, textMax)
				return u.TextTip(gtx, "spaces:selected", sentence, kit.LabelledBox("spaces:selected", u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, text).Layout))
			}),
			kit.Hspace(theme.PadSmall),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.IconButton(gtx, &s.drop, "spaces:clear-selection", u.Icons().Close, false, 18)
			}),
		)
	}
}

func mainCheckout(sp core.Space, wt core.Worktree) bool {
	return filepath.Clean(wt.Path) == filepath.Clean(sp.Path)
}

func removable(sel []uiview.Selected) (remove, stay []uiview.Selected) {
	going := map[core.ID]int{}
	for _, s := range sel {
		if !mainCheckout(s.Sp, s.Wt) {
			going[s.Sp.ID]++
		}
	}
	for _, s := range sel {
		left := 0
		for _, wt := range s.Sp.Worktrees {
			if !wt.Removing {
				left++
			}
		}
		if mainCheckout(s.Sp, s.Wt) {
			stay = append(stay, s)
			continue
		}
		if going[s.Sp.ID] >= left {
			going[s.Sp.ID]--
			stay = append(stay, s)
			continue
		}
		remove = append(remove, s)
	}
	return remove, stay
}

func pick(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

func (u *WindowView) selectionMenu() []menus.MenuItem {
	sel := u.SelectedWorktrees()
	n := len(sel)
	remove, _ := removable(sel)
	removeItem := menus.MenuItem{
		Id: "selection-remove", Label: fmt.Sprintf("Remove %s…", kit.Plural(len(remove), "Worktree", "Worktrees")),
		Hint: uiview.Some(len(remove), n, u.Hint(keymap.DeleteSelected), "worktrees"), Of: keymap.DeleteSelected, Local: true, Danger: true,
		Action: func() { u.ConfirmRemoveWorktrees("", sel) },
	}
	if len(remove) == 0 {
		removeItem.Label, removeItem.Hint, removeItem.Disabled = "Remove Worktrees…", "none can be removed", true
	}
	items := []menus.MenuItem{{Id: "selection-count", Label: fmt.Sprintf("%d Worktrees", n), Disabled: true}}
	allMerged := true
	for _, s := range sel {
		allMerged = allMerged && u.MergedShown(s.Wt.ID)
	}
	if allMerged {
		items = append(items, removeItem, menus.Separator())
	}
	items = append(items,
		u.newAgentTabInEach(sel),
		menus.MenuItem{Id: "selection-new-shell-tab", Label: "New Shell Tab in Each", Action: func() { u.newTabInEach(sel, core.PaneShell) }},
	)
	if update, ok := u.SelectionUpdateItem(sel); ok {
		items = append(items, menus.Separator(), update)
	}
	tabs := 0
	var withTabs []core.ID
	var closing []core.Tab
	for _, s := range sel {
		if len(s.Wt.Tabs) > 0 {
			tabs += len(s.Wt.Tabs)
			withTabs = append(withTabs, s.Wt.ID)
			closing = append(closing, s.Wt.Tabs...)
		}
	}
	closeTabs := menus.MenuItem{Id: "selection-close-tabs", Label: "Close All Tabs", Of: keymap.CloseAllTabs, Local: true, Hint: kit.Plural(tabs, "tab", "tabs"), Action: func() {
		u.CloseTabs(closing, core.CloseTabsIn{WorktreeIDs: withTabs})
	}}
	if tabs == 0 {
		closeTabs.Hint, closeTabs.Disabled = "none has a tab", true
	}
	items = append(items, menus.Separator(), closeTabs)
	if !allMerged {
		items = append(items, removeItem)
	}
	return append(items, menus.Separator(),
		menus.MenuItem{Id: "selection-copy-paths", Label: "Copy Paths", Hint: u.Hint(keymap.CopyWorktreePath), Of: keymap.CopyWorktreePath, Action: func() { u.SetPendingCopy(WorktreePaths(sel)) }},
	)
}

func WorktreePaths(sel []uiview.Selected) string {
	paths := make([]string, 0, len(sel))
	for _, s := range sel {
		paths = append(paths, s.Wt.Path)
	}
	return strings.Join(paths, "\n")
}

func (u *WindowView) newTabInEach(sel []uiview.Selected, kind core.PaneKind) {
	for _, s := range sel {
		u.Sink().Push(core.NewTab{WorktreeID: s.Wt.ID, Kind: kind, Background: true})
	}
}

func (u *WindowView) SelectionUpdateItem(sel []uiview.Selected) (menus.MenuItem, bool) {
	if !u.HasFreshnessSource() {
		return menus.MenuItem{}, false
	}
	n := len(sel)
	var update []uiview.Selected
	refs := map[string]bool{}
	merged, conflicts := 0, 0
	agent := ""
	for _, s := range sel {
		f, _ := u.FreshnessOf(s.Wt.ID)
		if f.State() == core.FreshMerged {
			merged++
			continue
		}
		refs[core.UpdateRef(f)] = true
		r := u.UpdateRow(s.Sp, s.Wt)
		switch {
		case f.Open != "":
		case r.Act == core.UpdateActAgent:
			conflicts++
			if agent == "" {
				agent, _ = u.SpaceAgent(s.Sp)
			}
		case !r.Greyed && r.Act != core.UpdateActNone:
			update = append(update, s)
		}
	}
	ref := "main"
	if len(refs) == 1 {
		for r := range refs {
			ref = r
		}
	}
	item := menus.MenuItem{Id: "selection-update", Label: LabelUpdateFrom(ref), Hint: u.Hint(keymap.Update), Of: keymap.Update}
	var hint []string
	if len(update) > 0 && len(update) < n {
		hint = append(hint, uiview.Some(len(update), n, "", "worktrees"))
	}
	if conflicts > 0 {
		need := "need"
		if conflicts == 1 {
			need = "needs"
		}
		hint = append(hint, fmt.Sprintf("%d %s %s", conflicts, need, agent))
	}
	if len(update) == 0 {
		item.Disabled = true
		switch {
		case merged == n:
			hint = []string{"all are merged"}
		case conflicts == 0:
			hint = []string{"none has anything to take"}
		}
	}
	if len(hint) > 0 {
		item.Hint = strings.Join(hint, " · ")
	}
	if item.Disabled {
		return item, true
	}
	if working := u.workingLine(update); working != "" {
		item.Line, item.Caution = working, true
	}
	item.Action = func() {
		for _, s := range update {
			u.Sink().Push(core.UpdateFromMain{WorktreeID: s.Wt.ID, How: core.UpdateAuto, Background: true})
		}
		u.Sink().Push(core.AddNotice{Notice: updateNotice("Updating", sel, update, u.Now())})
	}
	return item, true
}

func (u *WindowView) workingLine(on []uiview.Selected) string {
	var first core.WorkingAgent
	var where string
	n := 0
	for _, s := range on {
		if w, ok := u.State().WorkingIn(s.Wt.ID, ""); ok {
			if n == 0 {
				first, where = w, s.Wt.DisplayName()
			}
			n++
		}
	}
	switch n {
	case 0:
		return ""
	case 1:
		return first.In(where, 0)
	}
	return fmt.Sprintf("agents are working in %d of them: files change under them", n)
}

func updateNotice(what string, sel, on []uiview.Selected, now time.Time) core.Notice {
	started := map[core.ID]bool{}
	for _, s := range on {
		started[s.Wt.ID] = true
	}
	var skipped []string
	for _, s := range sel {
		if !started[s.Wt.ID] {
			skipped = append(skipped, s.Wt.DisplayName())
		}
	}
	body := "Each runs in a task tab of its worktree; one that fails stays open there."
	if len(skipped) > 0 {
		body = "Not updated: " + strings.Join(skipped, ", ") + ". " + body
	}
	return core.Notice{
		Title: fmt.Sprintf("%s %s", what, kit.Plural(len(on), "worktree", "worktrees")),
		Body:  body, Info: true, Until: now.Add(10 * time.Second),
	}
}

var removeCols = []asksheet.Col{{Head: "Worktree"}, {Head: "Agents", W: 96}, {Head: "Uncommitted", W: 96}, {Head: "Not in main", W: 84}}

func (u *WindowView) removeRows(sel []uiview.Selected, stays map[core.ID]bool) []uiview.ConfirmRow {
	var rows []uiview.ConfirmRow
	for _, s := range sel {
		row := uiview.ConfirmRow{Id: s.Sp.Name + "/" + s.Wt.DisplayName(), Name: s.Wt.DisplayName(), Prose: true,
			What: s.Sp.Name + ", on " + u.State().PlaceName(s.Wt.RemEnv)}
		stay := ""
		switch {
		case stays[s.Wt.ID] && mainCheckout(s.Sp, s.Wt):
			stay = "The main checkout stays."
		case stays[s.Wt.ID]:
			stay = "Stays: a space keeps one worktree."
		case u.State().MoveHolds(s.Wt.ID) != "":
			stay = "Stays: " + u.State().MoveHolds(s.Wt.ID) + "."
		case u.State().PlaceSilentWhy(s.Wt.ID) != "":
			stay = "Stays: " + u.State().PlaceSilentWhy(s.Wt.ID) + "."
		}
		if stay != "" {
			row.Stays, row.What, row.Cells = true, stay, []asksheet.Cell{}
			rows = append(rows, row)
			continue
		}
		var unread bool
		row.Cells, row.Lost, unread = u.goesWith(s.Wt)
		if says := core.WaitingGoesSays(u.State().WaitingIn(s.Wt), "it"); says != "" {
			row.What, row.Lost = row.What+". "+uiview.UpperFirst(says)+".", true
		}
		row.Tick, row.On = true, !unread
		row.Cmd = core.RemoveWorktree{ID: s.Wt.ID, KeepDefaults: true, Undoable: true}
		rows = append(rows, row)
	}
	return rows
}

func (u *WindowView) goesWith(wt core.Worktree) (cells []asksheet.Cell, loses, unread bool) {
	none := asksheet.Cell{Text: "none", Dim: true}
	agents, shells := 0, 0
	for _, t := range wt.Tabs {
		for _, p := range t.Panes {
			switch p.Kind {
			case core.PaneAgent:
				agents++
			case core.PaneShell:
				shells++
			}
		}
	}
	tabs := none
	switch {
	case agents > 0 && shells > 0:
		tabs = asksheet.Cell{Text: fmt.Sprintf("%d, and %s", agents, pick(shells, "a shell", kit.Plural(shells, "shell", "shells")))}
	case agents > 0:
		tabs = asksheet.Cell{Text: fmt.Sprint(agents)}
	case shells > 0:
		tabs = asksheet.Cell{Text: kit.Plural(shells, "shell", "shells")}
	case len(wt.Tabs) > 0:
		tabs = asksheet.Cell{Text: kit.Plural(len(wt.Tabs), "tab", "tabs"), Dim: true}
	}
	files := none
	switch d, ok := u.DirtyRead(wt.ID); {
	case !ok:
		files, unread = asksheet.Cell{Text: "Reading…", Dim: true}, true
	case d.Files > 0:
		files, loses = asksheet.Cell{Text: kit.Plural(d.Files, "file", "files"), Lost: true}, true
	}
	commits := none
	if f, ok := u.FreshnessOf(wt.ID); ok && !f.IsBase {
		switch {
		case f.State() == core.FreshMerged:
			commits = asksheet.Cell{Text: "merged", Dim: true}
		case f.Ahead > 0:
			commits = asksheet.Cell{Text: kit.Plural(f.Ahead, "commit", "commits")}
		}
	}
	return []asksheet.Cell{tabs, files, commits}, loses, unread
}

func (u *WindowView) ConfirmRemoveWorktrees(title string, sel []uiview.Selected) {
	remove, stay := removable(sel)
	if len(remove) == 0 {
		return
	}
	stays := map[core.ID]bool{}
	for _, s := range stay {
		stays[s.Wt.ID] = true
	}
	var tabs []core.Tab
	var ids []core.ID
	for _, s := range remove {
		tabs = append(tabs, s.Wt.Tabs...)
		ids = append(ids, s.Wt.ID)
	}
	u.LetChildrenGo(ids...)
	if u.UnansweredAmong(tabs, ids) {
		return
	}
	n := len(remove)
	if title == "" {
		title = pick(n, "Remove "+remove[0].Wt.DisplayName()+"?", fmt.Sprintf("Remove %d worktrees?", n))
	} else {
		title = title[:1] + strings.ToLower(title[1:]) + "?"
	}
	rows := u.removeRows(sel, stays)
	message := pick(n, "Its files wait 7 days in Removed Worktrees. Its tabs close.", "Their files wait 7 days in Removed Worktrees. Their tabs close.")
	if slices.ContainsFunc(rows, func(r uiview.ConfirmRow) bool { return r.Lost }) {
		message += " bento asks again about one with uncommitted files."
	}
	u.OpenConfirm(uiview.ConfirmSpec{
		Title:   title,
		Message: message,
		Cols:    removeCols,
		Rows:    rows,
		Live:    func() []uiview.ConfirmRow { return u.removeRows(sel, stays) },
		Wide:    true,
		Count: func(n int) string {
			return map[bool]string{true: "Remove 1 Worktree", false: fmt.Sprintf("Remove %d Worktrees", n)}[n == 1]
		},
		Action:      "Remove Worktrees",
		None:        "Tick a worktree to remove it.",
		Restores:    true,
		Branch:      true,
		BranchUnder: "Restore brings them back with the files.",
		Do:          func() { u.SaveBuffers(tabs, ids) },
	})
}

func (u *WindowView) ConfirmList(gtx layout.Context, rows []uiview.ConfirmRow) layout.Dimensions {
	children := make([]layout.FlexChild, 0, len(rows))
	for _, r := range rows {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if r.Head {
				return layout.Inset{Top: 6, Bottom: 2}.Layout(gtx, kit.LabelledBox("confirm:"+r.Id, u.Label(theme.FontUIBold, theme.TextSizeSmall, theme.TextDim, r.Name).Layout))
			}
			name, what := theme.Text, theme.TextDim
			face, size := theme.FontMono, theme.TextSizeMono
			if r.Prose {
				face, size = theme.FontUI, theme.TextSize
			}
			if r.Stays {
				name = theme.TextFaint
			}
			if r.Warn {
				what = theme.CheckPending
			}
			return layout.Inset{Top: 2, Bottom: 2}.Layout(gtx, kit.LabelledBox("confirm:row:"+r.Id, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
					layout.Rigid(u.Label(face, size, name, r.Name).Layout),
					kit.Hspace(12),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						l := u.Label(theme.FontUI, theme.TextSizeSmall, what, r.What)
						l.MaxLines = 0
						return kit.LabelledBox("confirm:what:"+r.Id, l.Layout)(gtx)
					}),
				)
			}))
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}
