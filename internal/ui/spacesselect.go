package ui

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
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

const spacesSelOwner = "spaces"

type spacesSelection struct {
	treeSelection
	lead core.ID
	end  string
	drop widget.Clickable
}

type selected struct {
	sp core.Space
	wt core.Worktree
}

func (u *UI) dropSpacesSelection() {
	s := &u.spacesSel
	s.reset(spacesSelOwner, "")
	s.lead, s.end = "", ""
}

func (u *UI) settleSpacesSelection() {
	s := &u.spacesSel
	if s.rows == nil {
		return
	}
	if s.lead != u.state.ActiveWorktreeID {
		u.dropSpacesSelection()
		return
	}
	alive := map[string]bool{}
	for _, id := range u.selectableWorktrees("") {
		alive[id] = true
	}
	for id := range s.rows {
		if !alive[id] {
			delete(s.rows, id)
		}
	}
	if len(s.rows) < 2 {
		u.dropSpacesSelection()
	}
}

func (u *UI) selectedWorktrees() []selected {
	u.settleSpacesSelection()
	if !u.spacesSel.active(spacesSelOwner) {
		return nil
	}
	var out []selected
	for _, sp := range u.state.Spaces {
		for _, wt := range sp.Worktrees {
			if u.spacesSel.rows[string(wt.ID)] {
				out = append(out, selected{sp: sp, wt: wt})
			}
		}
	}
	return out
}

func (u *UI) selectableWorktrees(space core.ID) []string {
	var ids []string
	for _, r := range u.spaces.rows(u) {
		if r.worktree == nil || r.file != nil || r.worktree.Removing {
			continue
		}
		if space != "" && r.space.ID != space {
			continue
		}
		ids = append(ids, string(r.worktree.ID))
	}
	return ids
}

func (u *UI) spacesSelClick(wt core.Worktree, mods key.Modifiers) bool {
	s := &u.spacesSel
	lead := string(u.state.ActiveWorktreeID)
	id := string(wt.ID)
	switch {
	case mods.Contain(key.ModShortcut):
		u.settleSpacesSelection()
		s.toggle(spacesSelOwner, lead, id)
	case mods.Contain(key.ModShift):
		u.settleSpacesSelection()
		s.extend(spacesSelOwner, lead, u.selectableWorktrees(""), id)
	default:
		u.dropSpacesSelection()
		return false
	}
	s.lead, s.end = u.state.ActiveWorktreeID, id
	u.spacesSelWorktree, u.spacesSelFile = true, ""
	u.settleSpacesSelection()
	return true
}

func (u *UI) spacesSelKey(e key.Event) bool {
	if u.spacesSelFile != "" || u.state.ActiveWorktreeID == "" {
		return false
	}
	s := &u.spacesSel
	lead := string(u.state.ActiveWorktreeID)
	switch {
	case e.Name == "A" && e.Modifiers == key.ModShortcut:
		ids := u.selectableWorktrees(u.state.ActiveSpaceID)
		if len(ids) == 0 {
			return true
		}
		s.all(spacesSelOwner, ids)
		s.anchor, s.end = lead, ids[len(ids)-1]
	case (e.Name == key.NameUpArrow || e.Name == key.NameDownArrow) && e.Modifiers == key.ModShift:
		u.settleSpacesSelection()
		ids := u.selectableWorktrees("")
		end := s.end
		if !s.active(spacesSelOwner) || end == "" {
			end = lead
		}
		i := indexOfString(ids, end)
		if i < 0 {
			return true
		}
		step := 1
		if e.Name == key.NameUpArrow {
			step = -1
		}
		next := ids[min(max(i+step, 0), len(ids)-1)]
		s.extend(spacesSelOwner, lead, ids, next)
		s.end = next
	default:
		return false
	}
	s.lead = u.state.ActiveWorktreeID
	u.spacesSelWorktree = true
	u.settleSpacesSelection()
	return true
}

func (u *UI) spacesSelHeader(gtx layout.Context) layout.Widget {
	s := &u.spacesSel
	if s.drop.Clicked(gtx) {
		u.dropSpacesSelection()
	}
	u.settleSpacesSelection()
	if !s.active(spacesSelOwner) {
		return nil
	}
	text := fmt.Sprintf("· %d selected", len(s.rows))
	sentence := plural(len(s.rows), "worktree", "worktrees") + " selected: Esc or the cross ends the selection"
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.textTip(gtx, "spaces:selected", sentence, labelledBox("spaces:selected", u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, text).Layout))
			}),
			hspace(theme.PadSmall),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.iconButton(gtx, &s.drop, "spaces:clear-selection", u.icons.close, false, 18)
			}),
		)
	}
}

func mainCheckout(sp core.Space, wt core.Worktree) bool {
	return filepath.Clean(wt.Path) == filepath.Clean(sp.Path)
}

func removable(sel []selected) (remove, stay []selected) {
	going := map[core.ID]int{}
	for _, s := range sel {
		if !mainCheckout(s.sp, s.wt) {
			going[s.sp.ID]++
		}
	}
	for _, s := range sel {
		left := 0
		for _, wt := range s.sp.Worktrees {
			if !wt.Removing {
				left++
			}
		}
		if mainCheckout(s.sp, s.wt) {
			stay = append(stay, s)
			continue
		}
		if going[s.sp.ID] >= left {
			going[s.sp.ID]--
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

func some(k, n int, hint, many string) string {
	if k == n {
		return hint
	}
	return fmt.Sprintf("%d of %d %s", k, n, many)
}

func (u *UI) selectionMenu() []menuItem {
	sel := u.selectedWorktrees()
	n := len(sel)
	remove, _ := removable(sel)
	removeItem := menuItem{
		id: "selection-remove", label: fmt.Sprintf("Remove %s…", plural(len(remove), "Worktree", "Worktrees")),
		hint: some(len(remove), n, u.hint(keymap.DeleteSelected), "worktrees"), danger: true,
		action: func() { u.confirmRemoveWorktrees("", sel) },
	}
	if len(remove) == 0 {
		removeItem.label, removeItem.hint, removeItem.disabled = "Remove Worktrees…", "none can be removed", true
	}
	items := []menuItem{{id: "selection-count", label: fmt.Sprintf("%d Worktrees", n), disabled: true}}
	allMerged := true
	for _, s := range sel {
		allMerged = allMerged && u.mergedShown(s.wt.ID)
	}
	if allMerged {
		items = append(items, removeItem, separator())
	}
	items = append(items,
		u.newAgentTabInEach(sel),
		menuItem{id: "selection-new-shell-tab", label: "New Shell Tab in Each", action: func() { u.newTabInEach(sel, core.PaneShell) }},
	)
	if update, ok := u.selectionUpdateItem(sel); ok {
		items = append(items, separator(), update)
	}
	tabs := 0
	var withTabs []core.ID
	var closing []core.Tab
	for _, s := range sel {
		if len(s.wt.Tabs) > 0 {
			tabs += len(s.wt.Tabs)
			withTabs = append(withTabs, s.wt.ID)
			closing = append(closing, s.wt.Tabs...)
		}
	}
	closeTabs := menuItem{id: "selection-close-tabs", label: "Close All Tabs", hint: plural(tabs, "tab", "tabs"), action: func() {
		u.closeTabs(closing, core.CloseTabsIn{WorktreeIDs: withTabs})
	}}
	if tabs == 0 {
		closeTabs.hint, closeTabs.disabled = "none has a tab", true
	}
	items = append(items, separator(), closeTabs)
	if !allMerged {
		items = append(items, removeItem)
	}
	return append(items, separator(),
		menuItem{id: "selection-copy-paths", label: "Copy Paths", hint: u.hint(keymap.CopyWorktreePath), action: func() { u.pendingCopy = worktreePaths(sel) }},
	)
}

func worktreePaths(sel []selected) string {
	paths := make([]string, 0, len(sel))
	for _, s := range sel {
		paths = append(paths, s.wt.Path)
	}
	return strings.Join(paths, "\n")
}

func (u *UI) newTabInEach(sel []selected, kind core.PaneKind) {
	for _, s := range sel {
		u.sink.Push(core.NewTab{WorktreeID: s.wt.ID, Kind: kind, Background: true})
	}
}

func (u *UI) selectionUpdateItem(sel []selected) (menuItem, bool) {
	if u.fresh == nil {
		return menuItem{}, false
	}
	n := len(sel)
	var update, ask, pull []selected
	var agents []core.Agent
	refs := map[string]bool{}
	merged := 0
	for _, s := range sel {
		f, _ := u.freshnessOf(s.wt.ID)
		busy := u.agentWorking(s.wt.ID)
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
			if ag, ok := u.worktreeAgent(s.wt.ID); ok {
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
	item := menuItem{id: "selection-update", label: labelUpdateFrom(ref)}
	if len(update)+len(ask)+len(pull) == 0 {
		item.disabled, item.hint = true, "agents are working"
		if merged == n {
			item.hint = "all are merged"
		}
		return item, true
	}
	run := func(what string, how core.UpdateHow, on []selected) func() {
		return func() {
			for _, s := range on {
				u.sink.Push(core.UpdateFromMain{WorktreeID: s.wt.ID, How: how, Background: true})
			}
			u.sink.Push(core.AddNotice{Notice: updateNotice(what, sel, on, u.now)})
		}
	}
	askLabel := "Ask the Agents to Rebase…"
	if len(ask) == 1 {
		askLabel = labelAskRebase(agents[0].Name)
	}
	item.sub = []menuItem{
		{id: "selection-rebase", label: labelRebase, hint: some(len(update), n, "", "worktrees"), disabled: len(update) == 0, action: run("Rebasing", core.UpdateRebase, update)},
		{id: "selection-merge", label: labelMerge, hint: some(len(update), n, "", "worktrees"), disabled: len(update) == 0, action: run("Merging "+ref+" into", core.UpdateMerge, update)},
		separator(),
		{id: "selection-ask", label: askLabel, hint: some(len(ask), n, "", "worktrees"), disabled: len(ask) == 0, action: func() {
			u.askAllToRebase(ask, agents, askLabel)
		}},
	}
	if len(pull) > 0 {
		item.sub = append(item.sub, separator(),
			menuItem{id: "selection-pull", label: "Pull (fast-forward only)", hint: some(len(pull), n, "", "worktrees"), action: run("Pulling", core.UpdatePull, pull)})
	}
	return item, true
}

func (u *UI) askAllToRebase(on []selected, agents []core.Agent, title string) {
	if len(on) == 1 {
		f, _ := u.freshnessOf(on[0].wt.ID)
		u.askRebase(agents[0], on[0].wt, refOf(f))
		return
	}
	var cmds []core.Command
	for i, s := range on {
		f, _ := u.freshnessOf(s.wt.ID)
		cmds = append(cmds, core.QueuePrompt{AgentID: agents[i].ID, Text: rebasePrompt(refOf(f)), At: u.now})
	}
	f, _ := u.freshnessOf(on[0].wt.ID)
	u.openConfirm(confirmSpec{
		title:   title,
		message: fmt.Sprintf("bento types this into the tab of each of the %d agents, with its own worktree's base.", len(on)),
		quote:   "The task each agent gets",
		quoted:  rebasePrompt(refOf(f)),
		action:  "Send to " + plural(len(on), "Agent", "Agents"),
		safe:    true,
		cmd:     cmds[0],
		also:    cmds[1:],
	})
}

func refOf(f core.Freshness) string {
	if f.Ref == "" {
		return "origin/main"
	}
	return f.Ref
}

func updateNotice(what string, sel, on []selected, now time.Time) core.Notice {
	started := map[core.ID]bool{}
	for _, s := range on {
		started[s.wt.ID] = true
	}
	var skipped []string
	for _, s := range sel {
		if !started[s.wt.ID] {
			skipped = append(skipped, s.wt.DisplayName())
		}
	}
	body := "Each runs in a task tab of its worktree; one that fails stays open there."
	if len(skipped) > 0 {
		body = "Not updated: " + strings.Join(skipped, ", ") + ". " + body
	}
	return core.Notice{
		Title: fmt.Sprintf("%s %s", what, plural(len(on), "worktree", "worktrees")),
		Body:  body, Info: true, Until: now.Add(10 * time.Second),
	}
}

type confirmRow struct {
	head  bool
	id    string
	name  string
	what  string
	stays bool
	warn  bool
}

const confirmRowsMax = 14

func (u *UI) removeRows(sel []selected, stays map[core.ID]bool) []confirmRow {
	spaces := map[core.ID]bool{}
	for _, s := range sel {
		spaces[s.sp.ID] = true
	}
	var rows []confirmRow
	var last core.ID
	for i, s := range sel {
		if i == confirmRowsMax {
			rows = append(rows, confirmRow{id: "more", name: fmt.Sprintf("and %d more", len(sel)-i)})
			break
		}
		if len(spaces) > 1 && s.sp.ID != last {
			rows = append(rows, confirmRow{head: true, id: "space:" + s.sp.Name, name: s.sp.Name})
			last = s.sp.ID
		}
		row := confirmRow{id: s.sp.Name + "/" + s.wt.DisplayName(), name: s.wt.DisplayName()}
		switch {
		case stays[s.wt.ID] && mainCheckout(s.sp, s.wt):
			row.stays, row.what = true, "the main checkout stays"
		case stays[s.wt.ID]:
			row.stays, row.what = true, "stays: a space keeps one worktree"
		default:
			row.what, row.warn = u.goesWith(s.wt)
		}
		rows = append(rows, row)
	}
	return rows
}

func (u *UI) goesWith(wt core.Worktree) (what string, warn bool) {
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
		tabs = append(tabs, plural(agents, "agent", "agents"))
	}
	if shells > 0 {
		tabs = append(tabs, plural(shells, "shell", "shells"))
	}
	parts := []string{"no tabs"}
	if len(tabs) > 0 {
		parts = []string{strings.Join(tabs, ", ")}
	} else if len(wt.Tabs) > 0 {
		parts = []string{plural(len(wt.Tabs), "tab", "tabs")}
	}
	if d, ok := u.dirtyOf(wt.ID); ok && d.Files > 0 {
		parts = append(parts, plural(d.Files, "uncommitted file", "uncommitted files"))
		warn = true
	}
	if f, ok := u.freshnessOf(wt.ID); ok && !f.IsBase {
		switch {
		case f.State() == core.FreshMerged:
			parts = append(parts, "merged")
		case f.Ahead > 0:
			parts = append(parts, plural(f.Ahead, "commit not in main", "commits not in main"))
		}
	}
	return strings.Join(parts, " · "), warn
}

func (u *UI) dirtyRemoveNotes(remove []selected, force bool) string {
	var dirty []string
	for _, s := range remove {
		if d, ok := u.dirtyOf(s.wt.ID); ok && d.Files > 0 {
			dirty = append(dirty, fmt.Sprintf("%s (%d)", s.wt.DisplayName(), d.Files))
		}
	}
	if len(dirty) == 0 {
		return ""
	}
	names := strings.Join(dirty, ", ")
	if force {
		return "Uncommitted files will be deleted in " + names + "."
	}
	note := "Uncommitted files in " + names + ". Without Force a worktree with uncommitted files is not removed and none of its tabs are closed"
	if len(dirty) == len(remove) {
		return note + "."
	}
	return note + "; the others are removed."
}

func (u *UI) confirmRemoveWorktrees(title string, sel []selected) {
	remove, stay := removable(sel)
	if len(remove) == 0 {
		return
	}
	stays := map[core.ID]bool{}
	for _, s := range stay {
		stays[s.wt.ID] = true
	}
	cmds := make([]core.Command, 0, len(remove))
	var tabs []core.Tab
	var ids []core.ID
	for _, s := range remove {
		cmds = append(cmds, core.RemoveWorktree{ID: s.wt.ID})
		tabs = append(tabs, s.wt.Tabs...)
		ids = append(ids, s.wt.ID)
	}
	u.letChildrenGo(ids...)
	if u.unansweredAmong(tabs, ids) {
		return
	}
	n := len(remove)
	if title == "" {
		title = pick(n, "Remove Worktree", fmt.Sprintf("Remove %d Worktrees", n))
	}
	u.openConfirm(confirmSpec{
		title:    title,
		message:  pick(n, "Its tabs and agents will be closed and the checkout removed from disk.", "Their tabs and agents will be closed and the checkouts removed from disk."),
		list:     u.removeRows(sel, stays),
		note:     func(force bool) string { return u.dirtyRemoveNotes(remove, force) },
		action:   pick(n, "Remove", fmt.Sprintf("Remove %d Worktrees", n)),
		do:       func() { u.saveBuffers(tabs, ids) },
		cmd:      cmds[0],
		also:     cmds[1:],
		worktree: true,
	})
}

func (u *UI) confirmList(gtx layout.Context, rows []confirmRow) layout.Dimensions {
	children := make([]layout.FlexChild, 0, len(rows))
	for _, r := range rows {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if r.head {
				return layout.Inset{Top: 6, Bottom: 2}.Layout(gtx, labelledBox("confirm:"+r.id, u.label(theme.FontUIBold, theme.TextSizeSmall, theme.TextDim, r.name).Layout))
			}
			name, what := theme.Text, theme.TextDim
			if r.stays {
				name = theme.TextFaint
			}
			if r.warn {
				what = theme.CheckPending
			}
			return layout.Inset{Top: 2, Bottom: 2}.Layout(gtx, labelledBox("confirm:row:"+r.id, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
					layout.Rigid(u.label(theme.FontMono, theme.TextSizeMono, name, r.name).Layout),
					hspace(12),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						l := u.label(theme.FontUI, theme.TextSizeSmall, what, r.what)
						l.MaxLines = 0
						return labelledBox("confirm:what:"+r.id, l.Layout)(gtx)
					}),
				)
			}))
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}
