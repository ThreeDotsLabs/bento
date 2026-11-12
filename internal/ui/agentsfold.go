package ui

import (
	"slices"
	"strconv"

	"gioui.org/io/key"
	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

func (v *agentsView) foldsShown(u *UI) bool {
	sb := u.state.Sidebar
	return sb.AgentsGrouped && len(sb.AgentsFolded) > 0 && v.ask == nil && !u.agentsFilter().active()
}

func foldAgentRows(rows []agentRow, folded []core.ID) []agentRow {
	out := make([]agentRow, 0, len(rows))
	head := -1
	for _, r := range rows {
		switch {
		case r.agent == nil:
			head = -1
			if slices.Contains(folded, r.space.ID) {
				r.folded = true
				head = len(out)
			}
			out = append(out, r)
		case head >= 0:
			out[head].n++
		default:
			out = append(out, r)
		}
	}
	return out
}

func (v *agentsView) toggleFold(u *UI, space core.ID, all bool) {
	sb := u.state.Sidebar
	fold := !sb.AgentsGroupFolded(space)
	switch {
	case all && fold:
		v.foldAll(u)
		return
	case all:
		u.sink.Push(core.SetAgentsFolded{})
		return
	}
	var next []core.ID
	if fold {
		next = append(slices.Clone(sb.AgentsFolded), space)
	} else {
		for _, id := range sb.AgentsFolded {
			if id != space {
				next = append(next, id)
			}
		}
	}
	slices.Sort(next)
	u.sink.Push(core.SetAgentsFolded{Spaces: next})
}

func (u *UI) foldedLead(space core.ID) bool {
	tab, onTab := u.state.ActiveTab()
	ov := u.overviewPanel() != nil
	for i := range u.state.Agents {
		ag := &u.state.Agents[i]
		if ag.SpaceID != space {
			continue
		}
		if ov && u.panelLead(ag) || !ov && onTab && tab.ID == ag.TabID {
			return true
		}
	}
	return false
}

func (v *agentsView) besideFolded(u *UI, cur func(*core.Agent) bool, step int) (next *core.Agent, known bool) {
	listed := map[core.ID]bool{}
	for _, r := range v.rows(u) {
		if r.agent != nil {
			listed[r.agent.ID] = true
		}
	}
	var all []*core.Agent
	at := -1
	for _, r := range v.openRows(u) {
		if r.agent == nil {
			continue
		}
		if cur(r.agent) {
			at = len(all)
		}
		all = append(all, r.agent)
	}
	if at < 0 {
		return nil, false
	}
	for i := at + step; i >= 0 && i < len(all); i += step {
		if listed[all[i].ID] {
			return all[i], true
		}
	}
	return nil, true
}

func (v *agentsView) agentGroupRow(u *UI, gtx layout.Context, r agentRow) layout.Dimensions {
	sp := r.space
	st := u.row("agents-group:" + sp.ID)
	if cl, ok := st.click.Update(gtx); ok {
		v.toggleFold(u, sp.ID, cl.Modifiers.Contain(key.ModAlt))
	}
	chevron := u.icons.expanded
	if r.folded {
		chevron = u.icons.collapsed
	}
	lead := r.folded && u.foldedLead(sp.ID)
	return st.menu.layoutLazy(u, gtx, func(gtx layout.Context) layout.Dimensions {
		return u.treeRowFill(gtx, &st.click, "agents-group:"+r.header, lead, false, areaAgents, theme.RowHeight, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: theme.PadSmall, Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(labelledBox("agents-group-toggle:"+r.header, func(gtx layout.Context) layout.Dimensions {
						return smallIcon(gtx, chevron, theme.IconChevron)
					})),
					hspace(theme.PadSmall),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						name := u.label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, r.header)
						name.MaxLines = 1
						return markedLabel(name, r.marks.space)(gtx)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if !r.folded {
							return layout.Dimensions{}
						}
						return v.foldedRollup(u, gtx, r)
					}),
				)
			})
		})
	}, func() []menuItem { return v.groupMenu(u, sp) })
}

func (v *agentsView) foldedRollup(u *UI, gtx layout.Context, r agentRow) layout.Dimensions {
	sp := r.space
	status := u.state.SpaceStatus(sp.ID)
	needs := 0
	for i := range u.state.Agents {
		if ag := &u.state.Agents[i]; ag.SpaceID == sp.ID && agentNeedsYou(u.state.AgentStatus(ag)) {
			needs++
		}
	}
	n := strconv.Itoa(r.n)
	face, ink := theme.FontUI, theme.TextDim
	sentence := plural(r.n, "agent", "agents") + " in " + sp.Name + ", folded"
	if needs > 0 {
		face, ink = theme.FontUIBold, theme.Text
		sentence += "; " + strconv.Itoa(needs) + " need you"
	}
	sentence += ". Click the header to show them."
	count := labelledBox("agents-group-count:"+r.header+":"+n, u.label(face, theme.TextSizeSmall, ink, n).Layout)
	if needs > 0 {
		count = labelledBox("agents-group-news:"+r.header+":"+strconv.Itoa(needs), count)
	}
	return u.textTip(gtx, "agents-group-count:"+r.header, sentence, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(u.pulsedDotWidget(status, false, u.spacePulse(sp.ID, status))),
			hspace(theme.PadSmall+theme.PadSmall/2),
			layout.Rigid(count),
		)
	})
}

func agentNeedsYou(shown core.Status) bool {
	return shown == core.Done || shown == core.Blocked || shown == core.Interrupted
}

func (v *agentsView) groupMenu(u *UI, sp *core.Space) []menuItem {
	return append([]menuItem{v.groupFoldItem(u, sp), separator()}, v.allGroupsItems(u)...)
}

func (v *agentsView) groupFoldItem(u *UI, sp *core.Space) menuItem {
	label := "Collapse Group"
	if u.state.Sidebar.AgentsGroupFolded(sp.ID) {
		label = "Expand Group"
	}
	id := sp.ID
	return menuItem{id: "agents-fold", label: label, action: func() { v.toggleFold(u, id, false) }}
}

func (v *agentsView) allGroupsItems(u *UI) []menuItem {
	sb := u.state.Sidebar
	allFolded := true
	for _, r := range v.openRows(u) {
		if r.agent == nil && !sb.AgentsGroupFolded(r.space.ID) {
			allFolded = false
		}
	}
	return []menuItem{
		{id: "agents-fold-all", label: "Collapse All Groups", disabled: allFolded, action: func() { v.foldAll(u) }},
		{id: "agents-open-all", label: "Expand All Groups", disabled: len(sb.AgentsFolded) == 0, action: func() {
			u.sink.Push(core.SetAgentsFolded{})
		}},
	}
}

func (v *agentsView) foldAll(u *UI) {
	next := slices.Clone(u.state.Sidebar.AgentsFolded)
	for _, r := range v.openRows(u) {
		if r.agent == nil && !slices.Contains(next, r.space.ID) {
			next = append(next, r.space.ID)
		}
	}
	slices.Sort(next)
	u.sink.Push(core.SetAgentsFolded{Spaces: next})
}
