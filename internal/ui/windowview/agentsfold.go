package windowview

import (
	"slices"
	"strconv"

	"gioui.org/io/key"
	"gioui.org/layout"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (v *AgentsView) foldsShown(u *WindowView) bool {
	sb := u.State().Sidebar
	return sb.AgentsGrouped && len(sb.AgentsFolded) > 0 && v.Ask == nil && !u.AgentsFilter().Active()
}

func foldAgentRows(rows []agentRow, folded []core.ID) []agentRow {
	out := make([]agentRow, 0, len(rows))
	head := -1
	for _, r := range rows {
		switch {
		case r.Agent == nil:
			head = -1
			if slices.Contains(folded, r.Space.ID) {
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

func (v *AgentsView) toggleFold(u *WindowView, space core.ID, all bool) {
	sb := u.State().Sidebar
	fold := !sb.AgentsGroupFolded(space)
	switch {
	case all && fold:
		v.foldAll(u)
		return
	case all:
		u.Sink().Push(core.SetAgentsFolded{})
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
	u.Sink().Push(core.SetAgentsFolded{Spaces: next})
}

func (u *WindowView) foldedLead(space core.ID) bool {
	tab, onTab := u.State().ActiveTab()
	ov := u.OverviewPanelShown()
	for i := range u.State().Agents {
		ag := &u.State().Agents[i]
		if ag.SpaceID != space {
			continue
		}
		if ov && u.panelLead(ag) || !ov && onTab && tab.ID == ag.TabID {
			return true
		}
	}
	return false
}

func (v *AgentsView) BesideFolded(u *WindowView, cur func(*core.Agent) bool, step int) (next *core.Agent, known bool) {
	listed := map[core.ID]bool{}
	for _, r := range v.Rows(u) {
		if r.Agent != nil {
			listed[r.Agent.ID] = true
		}
	}
	var all []*core.Agent
	at := -1
	for _, r := range v.OpenRows(u) {
		if r.Agent == nil {
			continue
		}
		if cur(r.Agent) {
			at = len(all)
		}
		all = append(all, r.Agent)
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

func (v *AgentsView) agentGroupRow(u *WindowView, gtx layout.Context, r agentRow) layout.Dimensions {
	sp := r.Space
	st := u.Row("agents-group:" + sp.ID)
	if cl, ok := st.Click.Update(gtx); ok {
		v.toggleFold(u, sp.ID, cl.Modifiers.Contain(key.ModAlt))
	}
	chevron := u.Icons().Expanded
	if r.folded {
		chevron = u.Icons().Collapsed
	}
	lead := r.folded && u.foldedLead(sp.ID)
	return st.Menu.LayoutLazy(u.MenusOf(), gtx, func(gtx layout.Context) layout.Dimensions {
		return u.TreeRowFillAt(gtx, &st.Click, "agents-group:"+r.Header, lead, false, u.FocusArea() == uiview.AreaAgents, theme.RowHeight, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: theme.PadSmall, Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(kit.LabelledBox("agents-group-toggle:"+r.Header, func(gtx layout.Context) layout.Dimensions {
						return uiview.SmallIcon(gtx, chevron, theme.IconChevron)
					})),
					kit.Hspace(theme.PadSmall),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						name := u.Label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, r.Header)
						name.MaxLines = 1
						return uiview.MarkedLabel(name, r.marks.space)(gtx)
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
	}, func() []menus.MenuItem { return v.groupMenu(u, sp) })
}

func (v *AgentsView) foldedRollup(u *WindowView, gtx layout.Context, r agentRow) layout.Dimensions {
	sp := r.Space
	status := u.State().SpaceStatus(sp.ID)
	needs := 0
	for i := range u.State().Agents {
		if ag := &u.State().Agents[i]; ag.SpaceID == sp.ID && agentNeedsYou(u.State().AgentStatus(ag)) {
			needs++
		}
	}
	n := strconv.Itoa(r.n)
	face, ink := theme.FontUI, theme.TextDim
	sentence := kit.Plural(r.n, "agent", "agents") + " in " + sp.Name + ", folded"
	if needs > 0 {
		face, ink = theme.FontUIBold, theme.Text
		sentence += "; " + strconv.Itoa(needs) + " need you"
	}
	sentence += ". Click the header to show them."
	count := kit.LabelledBox("agents-group-count:"+r.Header+":"+n, u.Label(face, theme.TextSizeSmall, ink, n).Layout)
	if needs > 0 {
		count = kit.LabelledBox("agents-group-news:"+r.Header+":"+strconv.Itoa(needs), count)
	}
	return u.TextTip(gtx, "agents-group-count:"+r.Header, sentence, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(u.pulsedDot(status, false, uiview.PulseOf{Space: sp.ID})),
			kit.Hspace(theme.PadSmall+theme.PadSmall/2),
			layout.Rigid(count),
		)
	})
}

func agentNeedsYou(shown core.Status) bool {
	return shown == core.Done || shown == core.Blocked || shown == core.Interrupted
}

func (v *AgentsView) groupMenu(u *WindowView, sp *core.Space) []menus.MenuItem {
	return append([]menus.MenuItem{v.GroupFoldItem(u, sp), menus.Separator()}, v.AllGroupsItems(u)...)
}

func (v *AgentsView) GroupFoldItem(u *WindowView, sp *core.Space) menus.MenuItem {
	label := "Collapse Group"
	if u.State().Sidebar.AgentsGroupFolded(sp.ID) {
		label = "Expand Group"
	}
	id := sp.ID
	return menus.MenuItem{Id: "agents-fold", Label: label, Action: func() { v.toggleFold(u, id, false) }}
}

func (v *AgentsView) AllGroupsItems(u *WindowView) []menus.MenuItem {
	sb := u.State().Sidebar
	allFolded := true
	for _, r := range v.OpenRows(u) {
		if r.Agent == nil && !sb.AgentsGroupFolded(r.Space.ID) {
			allFolded = false
		}
	}
	return []menus.MenuItem{
		{Id: "agents-fold-all", Label: "Collapse All Groups", Disabled: allFolded, Action: func() { v.foldAll(u) }},
		{Id: "agents-open-all", Label: "Expand All Groups", Disabled: len(sb.AgentsFolded) == 0, Action: func() {
			u.Sink().Push(core.SetAgentsFolded{})
		}},
	}
}

func (v *AgentsView) foldAll(u *WindowView) {
	next := slices.Clone(u.State().Sidebar.AgentsFolded)
	for _, r := range v.OpenRows(u) {
		if r.Agent == nil && !slices.Contains(next, r.Space.ID) {
			next = append(next, r.Space.ID)
		}
	}
	slices.Sort(next)
	u.Sink().Push(core.SetAgentsFolded{Spaces: next})
}
