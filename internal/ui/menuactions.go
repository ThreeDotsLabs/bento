package ui

import (
	"slices"
	"strings"

	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/search"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
	"github.com/ThreeDotsLabs/bento/internal/ui/windowview"
)

func (u *UI) menuActions(gtx layout.Context) []search.SearchItem {
	out := []search.SearchItem{}
	seen := map[string]bool{}
	add := func(source, about string, items []menus.MenuItem) {
		for _, it := range flattenMenu(items, "") {
			key := strings.ToLower(it.Label + "\x00" + about)
			if seen[key] || spaceSettingsRows[it.Id] || it.Id == "newtab-start-work" {
				continue
			}
			seen[key] = true
			run := it.Action
			out = append(out, search.SearchItem{
				Kind: search.SearchAction, Id: "menu:" + source + ":" + it.Id,
				Title: it.Label, About: about, Detail: strings.TrimSpace(about + "  " + it.Hint),
				Runs: []func(){run},
			})
		}
	}

	sp, spOK := u.state.Space(u.state.ActiveSpaceID)
	if spOK {
		add("space", "space "+sp.Name, u.SpaceMenu(sp, slices.IndexFunc(u.state.Spaces, func(s core.Space) bool { return s.ID == sp.ID })))
	}
	wt, wtOK := u.state.ActiveWorktree()
	if spOK && wtOK {
		add("worktree", "worktree "+wt.DisplayName(), u.WorktreeMenu(gtx, sp, wt))
		if tab, ok := u.state.ActiveTab(); ok {
			idx := slices.IndexFunc(wt.Tabs, func(t core.Tab) bool { return t.ID == tab.ID })
			add("tab", "tab "+tab.Title, withoutAgentGroup(u.tabMenu(wt, tab, idx)))
			if pane := tab.Active(); pane.ID != "" {
				var t uiview.Terminal
				if u.shells != nil {
					t = u.shells(pane.ID)
				}
				switch {
				case pane.Kind == core.PaneEditor:
					add("editor", "editor "+tab.Title, u.Code.MenuItems(&u.CodeView, u.Code.State(pane.ID), wt))
				case t != nil:
					add("terminal", "terminal "+tab.Title, withoutAgentGroup(u.TermMenu(gtx, u.Term.State(pane.ID), t, pane)))
				default:
					add("pane", "pane "+tab.Title, u.PaneMenu(pane))
				}
			}
		}
		add("commit", "commit", u.Commit.TreeMenu(&u.ShipView, wt))
	}
	add("terminal-window", "Terminal window", u.terminalMoreMenu())
	if tab, ok := u.state.TerminalTabActive(); ok {
		idx := slices.IndexFunc(u.state.Terminal.Tabs, func(t core.Tab) bool { return t.ID == tab.ID })
		add("terminal-tab", "Terminal tab "+tab.Title, u.terminalTabMenu(tab, idx))
	}
	add("overview", "overview", u.Overview.SpacesMenu(&u.WindowView))
	if items, n := u.SelectionMenus(); n.Agents > 0 || n.Worktrees > 0 {
		if n.Agents > 0 {
			add("agents-selection", kit.Plural(n.Agents, "agent", "agents")+" selected", items.Agents)
		}
		if n.Worktrees > 0 {
			add("worktrees-selection", kit.Plural(n.Worktrees, "worktree", "worktrees")+" selected", items.Worktrees)
		}
	}
	for _, l := range append(u.state.EngineLines(gtx.Now), u.state.ReachLines(gtx.Now)...) {
		add("engine:"+l.Key, l.Title, windowview.EngineLineMenu(u.WindowView.RunLineCommand, l))
	}
	for _, sp := range u.state.Spaces {
		for _, ag := range u.state.Agents {
			if ag.SpaceID != sp.ID {
				continue
			}
			name := u.AgentTitle(&ag)
			add("agent:"+string(ag.ID), "agent "+name, u.AgentMenu(ag, name))
		}
	}
	if u.state.Sidebar.AgentsGrouped {
		for _, r := range u.Agents.OpenRows(&u.WindowView) {
			if r.Agent == nil {
				add("agents-group:"+string(r.Space.ID), "agents of "+r.Space.Name, []menus.MenuItem{u.Agents.GroupFoldItem(&u.WindowView, r.Space)})
			}
		}
		add("agents-groups", "agents list", u.Agents.AllGroupsItems(&u.WindowView))
	}
	for id := range toolWindows {
		if uiview.ToolWindowID(id) != uiview.TwNone && u.toolWindowAvailable(uiview.ToolWindowID(id)) {
			add("window:"+toolWindows[id].key(), "", u.toolWindowMenu(uiview.ToolWindowID(id)))
		}
	}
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
	add("bell", "notifications", u.bellMenu(gtx.Now))
	add("new-tab", "new tab", u.newTabMenu())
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
			out = append(out, flattenMenu(it.Sub, label)...)
		case it.Disabled || it.Action == nil || it.Label == "":
		default:
			it.Label = label
			out = append(out, it)
		}
	}
	return out
}

var spaceSettingsRows = map[string]bool{"space-settings": true, "worktree-space-settings": true, "agent-space-settings": true, "title-space-settings": true}

func withoutAgentGroup(items []menus.MenuItem) []menus.MenuItem {
	return slices.DeleteFunc(items, func(it menus.MenuItem) bool {
		return windowview.AgentGroupRows[it.Id] || strings.HasPrefix(it.Id, "agent-move-place:")
	})
}
