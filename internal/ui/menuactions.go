package ui

import (
	"cmp"
	"path"
	"slices"
	"strings"

	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/analytics"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/localcmd"
	"github.com/ThreeDotsLabs/bento/internal/ui/codeview"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/search"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
	"github.com/ThreeDotsLabs/bento/internal/ui/windowview"
)

type menuCtx struct {
	source, about, target string
	inView                bool
	group                 string
}

func (u *UI) menuActions(gtx layout.Context) []search.SearchItem {
	var rows menuRows
	add := func(c menuCtx, items []menus.MenuItem) {
		for _, it := range flattenMenu(items, "") {
			if spaceSettingsRows[it.Id] || it.Id == "newtab-start-work" {
				continue
			}
			rows.add(c, u.menuRow(c, it))
		}
	}
	view := func(source, about, target string) menuCtx {
		return menuCtx{source: source, about: about, target: target, inView: true, group: "view"}
	}

	for _, k := range u.keyboardRows(gtx) {
		c := view(k.source, k.about, k.target)
		for _, it := range flattenMenu(k.items, "") {
			row := u.menuRow(c, it)
			if alive, target := k.alive, k.target; alive != nil && row.Runs != nil {
				run := row.Runs[0]
				row.Runs = []func(){func() {
					if !alive() {
						u.notifyRefused(uiview.UpperFirst(target) + " is gone")
						return
					}
					run()
				}}
			}
			rows.add(c, row)
		}
	}
	if p, ok := u.scratchSelPath(); ok && u.popup.Origin == uiview.AreaSpaces {
		name := path.Base(p)
		add(view("scratch-row", "scratch "+name, name), u.ScratchMenu(p))
	}
	inTerminal := u.popup.Origin == uiview.AreaTerminal && u.docks.shown(uiview.TwTerminal)
	sp, spOK := u.state.Space(u.state.ActiveSpaceID)
	wt, wtOK := u.state.ActiveWorktree()
	overview := u.OverviewOpen()
	if ag, _, ok := u.boxAgent(); ok && overview {
		if s, w, _, ok := u.state.Pane(ag.PaneID); ok {
			sp, wt, spOK, wtOK = s, w, true, true
		}
	}
	if spOK {
		add(view("space", "space "+sp.Name, sp.Name), u.SpaceMenu(sp, slices.IndexFunc(u.state.Spaces, func(s core.Space) bool { return s.ID == sp.ID })))
	}
	onSpaceRow := u.popup.Origin == uiview.AreaSpaces && !u.SpacesSelWorktree && u.SpacesSelFile == ""
	if spOK && wtOK {
		if !onSpaceRow {
			add(view("worktree", "worktree "+wt.DisplayName(), wt.DisplayName()), u.WorktreeMenu(gtx, sp, wt))
		}
		if tab, ok := u.state.ActiveTab(); ok && !inTerminal && !overview {
			idx := slices.IndexFunc(wt.Tabs, func(t core.Tab) bool { return t.ID == tab.ID })
			at := view("tab", "tab "+tab.Title, uiview.NameOfTab(tab).First)
			add(at, withoutAgentGroup(u.tabMenu(wt, tab, idx)))
			if pane := tab.Active(); pane.ID != "" {
				var t uiview.Terminal
				if u.shells != nil {
					t = u.shells(pane.ID)
				}
				switch {
				case pane.Kind == core.PaneEditor:
					at.source, at.about = "editor", "editor "+tab.Title
					st := u.Code.State(pane.ID)
					add(at, u.Code.MenuItems(&u.CodeView, st, wt))
					if st != nil {
						if ls := u.LangStatus(st); codeview.LangText(ls) != "" {
							add(at, u.LangMenu(st, ls))
						}
					}
				case t != nil:
					at.source, at.about = "terminal", "terminal "+tab.Title
					add(at, withoutAgentGroup(u.TermMenu(gtx, u.Term.State(pane.ID), t, pane)))
				default:
					at.source, at.about = "pane", "pane "+tab.Title
					add(at, u.PaneMenu(pane))
				}
			}
		}
		if u.docks.shown(uiview.TwCommit) {
			add(view("commit", "commit "+wt.DisplayName(), wt.DisplayName()), u.Commit.TreeMenu(&u.ShipView, wt))
		}
	}
	if u.docks.shown(uiview.TwTerminal) {
		c := menuCtx{source: "terminal-window", about: "Terminal window", target: "Terminal window", inView: inTerminal, group: "terminal"}
		if inTerminal {
			c.group = "view"
		}
		add(c, u.terminalMoreMenu())
		if tab, ok := u.state.TerminalTabActive(); ok {
			idx := slices.IndexFunc(u.state.Terminal.Tabs, func(t core.Tab) bool { return t.ID == tab.ID })
			c.source, c.about, c.target = "terminal-tab", "Terminal tab "+tab.Title, "Terminal tab "+tab.Title
			add(c, u.terminalTabMenu(tab, idx))
		}
	}
	if u.OverviewOpen() {
		add(menuCtx{source: "overview", about: "overview board", target: "Overview"}, boardSpaceRows(u.Overview.SpacesMenu(&u.WindowView)))
	}
	if items, n := u.SelectionMenus(); n.Agents > 0 || n.Worktrees > 0 {
		if n.Agents > 0 {
			w := kit.Plural(n.Agents, "agent", "agents") + " selected"
			add(menuCtx{source: "agents-selection", about: w, target: w}, items.Agents)
		}
		if n.Worktrees > 0 {
			w := kit.Plural(n.Worktrees, "worktree", "worktrees") + " selected"
			add(menuCtx{source: "worktrees-selection", about: w, target: w}, items.Worktrees)
		}
	}
	for _, l := range append(u.state.EngineLines(gtx.Now), u.state.ReachLines(gtx.Now)...) {
		add(menuCtx{source: "engine:" + l.Key, about: l.Title, target: l.Title, inView: true, group: "engine:" + l.Key}, windowview.EngineLineMenu(u.WindowView.RunLineCommand, l))
	}
	if ag, name, ok := u.boxAgent(); ok {
		c := view("agent:"+string(ag.ID), "agent "+name, name)
		for _, it := range flattenMenu(u.AgentMenu(ag, name), "") {
			if !spaceSettingsRows[it.Id] {
				rows.add(c, u.menuRow(c, it))
			}
		}
	}
	if u.state.Sidebar.AgentsGrouped {
		for _, r := range u.Agents.OpenRows(&u.WindowView) {
			if r.Agent == nil {
				add(menuCtx{source: "agents-group:" + string(r.Space.ID), about: "agents of " + r.Space.Name, target: "agents of " + r.Space.Name}, []menus.MenuItem{u.Agents.GroupFoldItem(&u.WindowView, r.Space)})
			}
		}
		add(menuCtx{source: "agents-groups", about: "agents list", target: "Agents list"}, u.Agents.AllGroupsItems(&u.WindowView))
	}
	add(menuCtx{source: "spaces-list", about: "spaces list", target: "Spaces list"}, windowview.AllSpacesFoldItems(&u.WindowView))
	for id := range toolWindows {
		if uiview.ToolWindowID(id) != uiview.TwNone && u.toolWindowAvailable(uiview.ToolWindowID(id)) {
			spec := &toolWindows[id]
			add(menuCtx{source: "window:" + spec.key(), about: spec.title + " window", target: spec.title, inView: true, group: "window:" + spec.key()}, searchedWindowMenu(spec.title, u.toolWindowMenu(uiview.ToolWindowID(id))))
		}
	}
	out := rows.items
	for _, sp := range u.state.Spaces {
		if sp.ID == u.state.ActiveSpaceID {
			continue
		}
		out = append(out, search.SearchItem{
			Kind: search.SearchAction, Id: "action:space-settings:" + sp.Name,
			Title: uiview.SpaceSettingsName(sp) + "…", About: "space " + sp.Name + " settings", Detail: sp.Path,
			Runs: []func(){func() { u.OpenSpaceSettings(sp) }},
		})
	}
	var tail menuRows
	tail.items = out
	tail.seen = rows.seen
	add = func(c menuCtx, items []menus.MenuItem) {
		for _, it := range flattenMenu(items, "") {
			tail.add(c, u.menuRow(c, it))
		}
	}
	add(menuCtx{source: "bell", about: "notifications", target: "Notifications"}, u.bellMenu(gtx.Now))
	add(menuCtx{source: "new-tab", about: "new tab " + wt.DisplayName(), target: wt.DisplayName(), inView: true, group: "view"}, u.newTabMenu())
	return tail.items
}

type menuRows struct {
	items []search.SearchItem
	seen  map[string]int
}

func (r *menuRows) add(c menuCtx, it search.SearchItem) {
	if r.seen == nil {
		r.seen = map[string]int{}
	}
	key := strings.ToLower(it.Title + "\x00" + c.about)
	if c.inView && it.Of != "" {
		key = "of:" + string(it.Of) + "\x00" + cmp.Or(c.group, c.source)
	}
	if i, ok := r.seen[key]; ok {
		if r.items[i].Off && !it.Off {
			r.items[i] = it
		}
		return
	}
	r.seen[key] = len(r.items)
	r.items = append(r.items, it)
}

var actionNames = func() map[keymap.Action]string {
	names := make(map[keymap.Action]string, len(keymap.Actions))
	for _, info := range keymap.Actions {
		names[info.ID] = info.Label
	}
	return names
}()

func (u *UI) menuRow(c menuCtx, it menus.MenuItem) search.SearchItem {
	if it.Of == keymap.ShipStart {
		it.Disabled, it.Line = it.Disabled && it.Line == "", ""
	}
	hint := it.Hint
	if hint == "" && it.Of != "" {
		hint = u.Hint(it.Of)
	}
	detail := c.target
	row := search.SearchItem{
		Kind: search.SearchAction, Id: "menu:" + c.source + ":" + it.Id,
		Title: it.Label, About: strings.TrimSpace(c.about + " " + agentRowWords[it.Id]),
		Of: it.Of, InView: c.inView, Ticked: it.Ticked,
	}
	if it.Disabled {
		why := cmp.Or(it.Line, it.Why)
		if why == "" && it.Hint != u.Hint(it.Of) {
			why = it.Hint
		}
		if why == "" && c.inView && it.Of != "" {
			why = u.ActionWhy(it.Of)
		}
		if size := uiview.DefaultSizeWhy(u.state, it.Of); size != "" {
			why, detail = size, ""
		}
		row.Off, row.Why = true, uiview.UpperFirst(why)
		if why != "" {
			detail += ": " + why
		}
	} else if hint != "" {
		row.Keys = hint
	}
	row.Detail = strings.TrimPrefix(detail, ": ")
	if c.inView && it.Of != "" {
		row.Covers = it.Of
	}
	if name := actionNames[it.Of]; name != it.Label {
		row.Name = name
	}
	if run, of, local := it.Action, it.Of, it.Local; run != nil {
		row.Runs = []func(){func() {
			run()
			switch {
			case of != "" && local:
				u.CountByHand(of)
			case of != "":
				u.CountAction(of, analytics.FindAction)
			}
		}}
	}
	return row
}

func boardSpaceRows(items []menus.MenuItem) []menus.MenuItem {
	out := make([]menus.MenuItem, 0, len(items))
	for _, it := range items {
		if it.Action != nil && it.Sub == nil && it.Label != "" {
			if it.Ticked {
				it.Label = "Hide " + it.Label + " from the Board"
			} else {
				it.Label = "Show " + it.Label + " on the Board"
			}
			it.Ticked = false
		}
		out = append(out, it)
	}
	return out
}

func flattenMenu(items []menus.MenuItem, parent string) []menus.MenuItem {
	var out []menus.MenuItem
	for _, it := range items {
		label := it.Label
		if parent != "" {
			label = parent + " › " + label
		}
		switch {
		case it.Sub != nil:
			for _, sub := range flattenMenu(it.Sub, label) {
				if it.Disabled {
					sub.Disabled, sub.Line, sub.Why, sub.Hint = true, it.Line, it.Why, it.Hint
				}
				out = append(out, sub)
			}
		case it.Label == "" || (it.Action == nil && !it.Disabled) || (it.Disabled && it.Action == nil && it.Hint == "" && it.Of == ""):
		default:
			it.Label = label
			out = append(out, it)
		}
	}
	return out
}

func searchedWindowMenu(title string, items []menus.MenuItem) []menus.MenuItem {
	for i, it := range items {
		if strings.HasPrefix(it.Id, keepInSidebarID) {
			items[i].Label = "Keep " + title + " in Sidebar"
			items[i].Hint = "Off"
			if it.Ticked {
				items[i].Hint = "On"
			}
		}
	}
	return items
}

var spaceSettingsRows = map[string]bool{"space-settings": true, "worktree-space-settings": true, "agent-space-settings": true, "title-space-settings": true}

func withoutAgentGroup(items []menus.MenuItem) []menus.MenuItem {
	return slices.DeleteFunc(items, func(it menus.MenuItem) bool {
		return windowview.AgentGroupRows[it.Id] || strings.HasPrefix(it.Id, "agent-move-place:")
	})
}

var agentRowWords = map[string]string{"agent-restart-sandboxed": "move"}

func (u *UI) namedAgentActs(q string) []search.SearchItem {
	words := search.SearchWords(strings.ToLower(q))
	inView, _, _ := u.boxAgent()
	var out []search.SearchItem
	for _, ag := range u.state.Agents {
		if ag.ID == inView.ID {
			continue
		}
		name := u.AgentTitle(&ag)
		said, rest := 0, 0
		for _, w := range words {
			switch {
			case search.SearchAround[w]:
			case namesWord(w, search.SearchWords(name)):
				said++
			default:
				rest++
			}
		}
		if said == 0 || rest == 0 {
			continue
		}
		where := name
		if sp, ok := u.state.Space(ag.SpaceID); ok {
			where += " · " + sp.Name
		}
		c := menuCtx{source: "agent:" + string(ag.ID), about: "agent " + name, target: where}
		for _, it := range flattenMenu(u.AgentMenu(ag, name), "") {
			if !spaceSettingsRows[it.Id] {
				out = append(out, u.menuRow(c, it))
			}
		}
	}
	return out
}

func namesWord(typed string, name []string) bool {
	for _, n := range name {
		if search.SaysWord(typed, n) >= localcmd.WordStart {
			return true
		}
	}
	return false
}

type keyboardRow struct {
	source, about, target string
	items                 []menus.MenuItem
	alive                 func() bool
}
