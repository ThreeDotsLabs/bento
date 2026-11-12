package ui

import (
	"slices"
	"strings"

	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

func (u *UI) menuActions(gtx layout.Context) []searchItem {
	out := []searchItem{}
	seen := map[string]bool{}
	add := func(source, about string, items []menuItem) {
		for _, it := range flattenMenu(items, "") {
			key := strings.ToLower(it.label + "\x00" + about)
			if seen[key] || spaceSettingsRows[it.id] || it.id == "newtab-start-work" {
				continue
			}
			seen[key] = true
			run := it.action
			out = append(out, searchItem{
				kind: searchAction, id: "menu:" + source + ":" + it.id,
				title: it.label, about: about, detail: strings.TrimSpace(about + "  " + it.hint),
				runs: []func(){run},
			})
		}
	}

	sp, spOK := u.state.Space(u.state.ActiveSpaceID)
	if spOK {
		add("space", "space "+sp.Name, u.spaceMenu(sp, slices.IndexFunc(u.state.Spaces, func(s core.Space) bool { return s.ID == sp.ID })))
	}
	wt, wtOK := u.state.ActiveWorktree()
	if spOK && wtOK {
		add("worktree", "worktree "+wt.DisplayName(), u.worktreeMenu(gtx, sp, wt))
		if tab, ok := u.state.ActiveTab(); ok {
			idx := slices.IndexFunc(wt.Tabs, func(t core.Tab) bool { return t.ID == tab.ID })
			add("tab", "tab "+tab.Title, withoutAgentGroup(u.tabMenu(wt, tab, idx)))
			if pane := tab.Active(); pane.ID != "" {
				var t Terminal
				if u.shells != nil {
					t = u.shells(pane.ID)
				}
				switch {
				case pane.Kind == core.PaneEditor:
					add("editor", "editor "+tab.Title, u.code.menuItems(u, u.code.state(pane.ID), wt))
				case t != nil:
					add("terminal", "terminal "+tab.Title, withoutAgentGroup(u.termMenu(gtx, u.term.state(pane.ID), t, pane)))
				default:
					add("pane", "pane "+tab.Title, u.paneMenu(pane))
				}
			}
		}
		add("commit", "commit", u.commit.treeMenu(u, wt))
	}
	if u.beta(core.BetaOverview) {
		add("overview", "overview", u.overview.spacesMenu(u))
	}
	for _, sp := range u.state.Spaces {
		for _, ag := range u.state.Agents {
			if ag.SpaceID != sp.ID {
				continue
			}
			name := u.agentTitle(&ag)
			add("agent:"+string(ag.ID), "agent "+name, u.agentMenu(ag, name))
		}
	}
	if u.state.Sidebar.AgentsGrouped {
		for _, r := range u.agents.openRows(u) {
			if r.agent == nil {
				add("agents-group:"+string(r.space.ID), "agents of "+r.space.Name, []menuItem{u.agents.groupFoldItem(u, r.space)})
			}
		}
		add("agents-groups", "agents list", u.agents.allGroupsItems(u))
	}
	for id := range toolWindows {
		if toolWindowID(id) != twNone && u.toolWindowAvailable(toolWindowID(id)) {
			add("window:"+toolWindows[id].key(), "", u.toolWindowMenu(toolWindowID(id)))
		}
	}
	for _, sp := range u.state.Spaces {
		if sp.ID == u.state.ActiveSpaceID {
			continue
		}
		out = append(out, searchItem{
			kind: searchAction, id: "action:space-settings:" + sp.Name,
			title: spaceSettingsName(sp) + "…", about: "space " + sp.Name + " settings", detail: sp.Path,
			runs: []func(){func() { u.openSpaceSettings(sp) }},
		})
	}
	add("bell", "notifications", u.bellMenu(gtx.Now))
	add("new-tab", "new tab", u.newTabMenu())
	return out
}

func flattenMenu(items []menuItem, parent string) []menuItem {
	var out []menuItem
	for _, it := range items {
		label := it.label
		if parent != "" {
			label = parent + " › " + label
		}
		switch {
		case it.sub != nil:
			out = append(out, flattenMenu(it.sub, label)...)
		case it.disabled || it.action == nil || it.label == "":
		default:
			it.label = label
			out = append(out, it)
		}
	}
	return out
}

var spaceSettingsRows = map[string]bool{"space-settings": true, "worktree-space-settings": true, "agent-space-settings": true, "title-space-settings": true}

func withoutAgentGroup(items []menuItem) []menuItem {
	return slices.DeleteFunc(items, func(it menuItem) bool { return agentGroupRows[it.id] })
}
