package windowview

import (
	"image/color"
	"slices"
	"strconv"

	"gioui.org/font"
	"gioui.org/io/key"
	"gioui.org/layout"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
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
	out := rows[:0]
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

const (
	groupTileLeft = theme.Pad + theme.Dot/2 - kit.SpaceTileSide/2
	groupNameGap  = theme.Pad + theme.Dot + theme.Pad - groupTileLeft - kit.SpaceTileSide
)

const groupGap = theme.Pad

func groupGapAbove(rows []agentRow, i int) bool {
	r := rows[i]
	return r.Agent == nil && !r.hiddenRow && i > 0 && rows[i-1].Agent != nil
}

func groupNameLook() (font.Font, color.NRGBA) { return theme.FontUIBold, theme.Text }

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
	head := v.headOn(u)
	lead := head == sp.ID || head == "" && r.folded && u.foldedLead(sp.ID)
	return st.Menu.LayoutLazy(u.MenusOf(), gtx, func(gtx layout.Context) layout.Dimensions {
		return u.TreeRowFillAt(gtx, &st.Click, "agents-group:"+r.Header, lead, false, u.FocusArea() == uiview.AreaAgents, theme.RowHeight, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: groupTileLeft, Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(kit.LabelledBox("agents-group-tile:"+r.Header, func(gtx layout.Context) layout.Dimensions { return u.SpaceTile(gtx, sp.Name) })),
					kit.Hspace(groupNameGap),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						face, ink := groupNameLook()
						name := u.Label(face, theme.TextSizeSmall, kit.RowInk(gtx, ink), r.Header)
						name.MaxLines = 1
						return uiview.MarkedLabel(name, r.marks.Space())(gtx)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if !r.folded {
							return layout.Dimensions{}
						}
						return v.foldedRollup(u, gtx, r)
					}),
					kit.Hspace(theme.PadSmall),
					layout.Rigid(kit.LabelledBox("agents-group-toggle:"+r.Header, func(gtx layout.Context) layout.Dimensions {
						return uiview.SmallIcon(gtx, chevron, theme.IconChevron)
					})),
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
	count := kit.LabelledBox("agents-group-count:"+r.Header+":"+n, u.Label(face, theme.TextSizeSmall, kit.RowInk(gtx, ink), n).Layout)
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
	items := append([]menus.MenuItem{v.GroupFoldItem(u, sp), menus.Separator()}, v.AllGroupsItems(u)...)
	idx := slices.IndexFunc(u.State().Spaces, func(s core.Space) bool { return s.ID == sp.ID })
	if idx < 0 {
		return items
	}
	own := u.SpaceMenu(u.State().Spaces[idx], idx)
	if at := slices.IndexFunc(own, func(m menus.MenuItem) bool { return m.Id == "space-run" }); at >= 0 {
		own = slices.Delete(own, at, at+2)
	}
	return append(append(items, menus.Separator()), own...)
}

func (v *AgentsView) GroupFoldItem(u *WindowView, sp *core.Space) menus.MenuItem {
	label := "Collapse Group"
	if u.State().Sidebar.AgentsGroupFolded(sp.ID) {
		label = "Expand Group"
	}
	id := sp.ID
	return menus.MenuItem{Id: "agents-fold", Label: label, Action: func() { v.toggleFold(u, id, false) }}
}

const noGroups = "The Agents list is empty"

func (v *AgentsView) AllGroupsItems(u *WindowView) []menus.MenuItem {
	sb := u.State().Sidebar
	allFolded, groups := true, 0
	for _, r := range v.OpenRows(u) {
		if r.Agent != nil {
			continue
		}
		groups++
		if !sb.AgentsGroupFolded(r.Space.ID) {
			allFolded = false
		}
	}
	allOpen := len(sb.AgentsFolded) == 0
	foldedWhy, openWhy, none := "", "", ""
	if allFolded {
		foldedWhy = "Every group is folded already"
	}
	if allOpen {
		openWhy = "Every group is open already"
	}
	if groups == 0 {
		none = noGroups
	}
	return []menus.MenuItem{
		{Id: "agents-fold-all", Label: "Collapse All Groups", Hint: u.Hint(keymap.CollapseAll), Of: keymap.CollapseAll, Disabled: allFolded, Line: none, Why: foldedWhy, Action: func() { v.foldAll(u) }},
		{Id: "agents-open-all", Label: "Expand All Groups", Hint: u.Hint(keymap.ExpandAll), Of: keymap.ExpandAll, Disabled: allOpen, Line: none, Why: openWhy, Action: func() {
			u.Sink().Push(core.SetAgentsFolded{})
		}},
	}
}

func (v *AgentsView) FoldAll(u *WindowView, fold bool) {
	switch {
	case !u.State().Sidebar.AgentsGrouped:
	case fold:
		v.foldAll(u)
	case len(u.State().Sidebar.AgentsFolded) > 0:
		u.Sink().Push(core.SetAgentsFolded{})
	}
}

func (v *AgentsView) foldAllButtons(u *WindowView, gtx layout.Context) layout.Dimensions {
	if v.expandAll.Clicked(gtx) {
		u.ShareClick(keymap.ExpandAll)
		v.FoldAll(u, false)
	}
	if v.collapseAll.Clicked(gtx) {
		u.ShareClick(keymap.CollapseAll)
		v.FoldAll(u, true)
	}
	if !u.State().Sidebar.AgentsGrouped {
		return layout.Dimensions{}
	}
	return u.FoldAllButtons(gtx, u.Icons(), "agents", &v.expandAll, &v.collapseAll, 24)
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
