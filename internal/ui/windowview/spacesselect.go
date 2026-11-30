package windowview

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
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
		if r.Worktree == nil || r.File != nil || r.Worktree.Removing {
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
	sentence := kit.Plural(len(s.Rows), "worktree", "worktrees") + " selected: Esc or the cross ends the selection"
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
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
		Hint: uiview.Some(len(remove), n, u.Hint(keymap.DeleteSelected), "worktrees"), Danger: true,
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
	closeTabs := menus.MenuItem{Id: "selection-close-tabs", Label: "Close All Tabs", Hint: kit.Plural(tabs, "tab", "tabs"), Action: func() {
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
	var update, ask, pull []uiview.Selected
	var agents []core.Agent
	refs := map[string]bool{}
	merged := 0
	for _, s := range sel {
		f, _ := u.FreshnessOf(s.Wt.ID)
		busy := u.AgentWorking(s.Wt.ID)
		switch {
		case f.IsBase && !busy:
			pull = append(pull, s)
		case f.IsBase:
		case f.State() == core.FreshMerged:
			merged++
		default:
			refs[refOf(f)] = true
			if !busy {
				update = append(update, s)
			}
			if ag, ok := u.WorktreeAgent(s.Wt.ID); ok {
				ask = append(ask, s)
				agents = append(agents, ag)
			}
		}
	}
	ref := "main"
	if len(refs) == 1 {
		for r := range refs {
			ref = r
		}
	}
	item := menus.MenuItem{Id: "selection-update", Label: LabelUpdateFrom(ref)}
	if len(update)+len(ask)+len(pull) == 0 {
		item.Disabled, item.Hint = true, "agents are working"
		if merged == n {
			item.Hint = "all are merged"
		}
		return item, true
	}
	run := func(what string, how core.UpdateHow, on []uiview.Selected) func() {
		return func() {
			for _, s := range on {
				u.Sink().Push(core.UpdateFromMain{WorktreeID: s.Wt.ID, How: how, Background: true})
			}
			u.Sink().Push(core.AddNotice{Notice: updateNotice(what, sel, on, u.Now())})
		}
	}
	askLabel := "Ask the Agents to Rebase…"
	if len(ask) == 1 {
		askLabel = LabelAskRebase(agents[0].Name)
	}
	item.Sub = []menus.MenuItem{
		{Id: "selection-rebase", Label: LabelRebase, Hint: uiview.Some(len(update), n, "", "worktrees"), Disabled: len(update) == 0, Action: run("Rebasing", core.UpdateRebase, update)},
		{Id: "selection-merge", Label: LabelMerge, Hint: uiview.Some(len(update), n, "", "worktrees"), Disabled: len(update) == 0, Action: run("Merging "+ref+" into", core.UpdateMerge, update)},
		menus.Separator(),
		{Id: "selection-ask", Label: askLabel, Hint: uiview.Some(len(ask), n, "", "worktrees"), Disabled: len(ask) == 0, Action: func() {
			u.askAllToRebase(ask, agents, askLabel)
		}},
	}
	if len(pull) > 0 {
		item.Sub = append(item.Sub, menus.Separator(),
			menus.MenuItem{Id: "selection-pull", Label: "Pull (fast-forward only)", Hint: uiview.Some(len(pull), n, "", "worktrees"), Action: run("Pulling", core.UpdatePull, pull)})
	}
	return item, true
}

func (u *WindowView) askAllToRebase(on []uiview.Selected, agents []core.Agent, title string) {
	if len(on) == 1 {
		f, _ := u.FreshnessOf(on[0].Wt.ID)
		u.AskRebase(agents[0], on[0].Wt, refOf(f))
		return
	}
	var cmds []core.Command
	for i, s := range on {
		f, _ := u.FreshnessOf(s.Wt.ID)
		cmds = append(cmds, core.QueuePrompt{AgentID: agents[i].ID, Text: RebasePrompt(refOf(f)), At: u.Now()})
	}
	f, _ := u.FreshnessOf(on[0].Wt.ID)
	u.OpenConfirm(uiview.ConfirmSpec{
		Title:   title,
		Message: fmt.Sprintf("bento types this into the tab of each of the %d agents, with its own worktree's base.", len(on)),
		Quote:   "The task each agent gets",
		Quoted:  RebasePrompt(refOf(f)),
		Action:  "Send to " + kit.Plural(len(on), "Agent", "Agents"),
		Safe:    true,
		Cmd:     cmds[0],
		Also:    cmds[1:],
	})
}

func refOf(f core.Freshness) string {
	if f.Ref == "" {
		return "origin/main"
	}
	return f.Ref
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

func (u *WindowView) removeRows(sel []uiview.Selected, stays map[core.ID]bool) []uiview.ConfirmRow {
	spaces := map[core.ID]bool{}
	for _, s := range sel {
		spaces[s.Sp.ID] = true
	}
	var rows []uiview.ConfirmRow
	for i, s := range sel {
		if i == uiview.ConfirmRowsMax {
			rows = append(rows, uiview.ConfirmRow{Id: "more", Name: fmt.Sprintf("and %d more", len(sel)-i), Prose: true})
			break
		}
		name := s.Wt.DisplayName()
		if len(spaces) > 1 {
			name = s.Sp.Name + " › " + name
		}
		row := uiview.ConfirmRow{Id: s.Sp.Name + "/" + s.Wt.DisplayName(), Kind: name}
		switch {
		case stays[s.Wt.ID] && mainCheckout(s.Sp, s.Wt):
			row.Stays, row.Name = true, "the main checkout stays"
		case stays[s.Wt.ID]:
			row.Stays, row.Name = true, "stays: a space keeps one worktree"
		default:
			var loses bool
			row.Name, loses = u.goesWith(s.Wt)
			row.Tick, row.On, row.Lost = true, !loses, loses
			row.Cmd = core.RemoveWorktree{ID: s.Wt.ID, Force: loses, KeepDefaults: true}
		}
		row.Prose = true
		rows = append(rows, row)
	}
	return rows
}

func (u *WindowView) goesWith(wt core.Worktree) (what string, warn bool) {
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
	var tabs []string
	if agents > 0 {
		tabs = append(tabs, kit.Plural(agents, "agent", "agents"))
	}
	if shells > 0 {
		tabs = append(tabs, kit.Plural(shells, "shell", "shells"))
	}
	parts := []string{"no tabs"}
	if len(tabs) > 0 {
		parts = []string{strings.Join(tabs, ", ")}
	} else if len(wt.Tabs) > 0 {
		parts = []string{kit.Plural(len(wt.Tabs), "tab", "tabs")}
	}
	if d, ok := u.DirtyOf(wt.ID); ok && d.Files > 0 {
		parts = append(parts, kit.Plural(d.Files, "uncommitted file", "uncommitted files"))
		warn = true
	}
	if f, ok := u.FreshnessOf(wt.ID); ok && !f.IsBase {
		switch {
		case f.State() == core.FreshMerged:
			parts = append(parts, "merged")
		case f.Ahead > 0:
			parts = append(parts, kit.Plural(f.Ahead, "commit not in main", "commits not in main"))
		}
	}
	return strings.Join(parts, " · "), warn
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
		title = pick(n, "Remove this worktree?", "Remove these worktrees?")
	}
	u.OpenConfirm(uiview.ConfirmSpec{
		Title:   title,
		Message: pick(n, "Its tabs and agents will be closed and the checkout removed from disk.", "Their tabs and agents will be closed and the checkouts removed from disk."),
		Rows:    u.removeRows(sel, stays),
		Count: func(n int) string {
			return pick(n, "Remove 1 Worktree", fmt.Sprintf("Remove %d Worktrees", n))
		},
		None:   "Tick a worktree to remove it.",
		Branch: true,
		Do:     func() { u.SaveBuffers(tabs, ids) },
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
			if r.Stays {
				name = theme.TextFaint
			}
			if r.Warn {
				what = theme.CheckPending
			}
			return layout.Inset{Top: 2, Bottom: 2}.Layout(gtx, kit.LabelledBox("confirm:row:"+r.Id, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
					layout.Rigid(u.Label(theme.FontMono, theme.TextSizeMono, name, r.Name).Layout),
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
