package windowview

import (
	"image"
	"image/color"
	"strconv"
	"strings"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op/paint"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type agentsHide struct {
	hidden        map[core.ID]bool
	idle, working bool
	open          bool
	count         hiddenCount
}

func (h *agentsHide) stale(sb core.Sidebar) bool {
	return h.hidden == nil || h.idle != sb.AgentsHideIdle || h.working != sb.AgentsHideWorking
}

func (h *agentsHide) take(u *WindowView) {
	sb := u.State().Sidebar
	h.idle, h.working = sb.AgentsHideIdle, sb.AgentsHideWorking
	if h.hidden == nil {
		h.hidden = map[core.ID]bool{}
	}
	clear(h.hidden)
	for i := range u.State().Agents {
		ag := &u.State().Agents[i]
		h.hidden[ag.ID] = u.hidesAgentNow(ag)
	}
}

func (h *agentsHide) behind(u *WindowView) bool {
	for i := range u.State().Agents {
		ag := &u.State().Agents[i]
		if hidden, ok := h.hidden[ag.ID]; ok && hidden != u.hidesAgentNow(ag) {
			return true
		}
	}
	return false
}

func (h *agentsHide) hides(u *WindowView, ag *core.Agent) bool {
	if hidden, ok := h.hidden[ag.ID]; ok {
		return hidden
	}
	return u.hidesAgentNow(ag)
}

func (u *WindowView) hidesAgentNow(ag *core.Agent) bool {
	if sb := u.State().Sidebar; !sb.AgentsHideIdle && !sb.AgentsHideWorking {
		return false
	}
	if !u.State().Sidebar.HidesStatus(u.State().AgentStatus(ag)) {
		return false
	}
	if u.OverviewPanelShown() {
		return !u.panelLead(ag)
	}
	return u.shownTab() == "" || u.shownTab() != ag.TabID
}

func (v *AgentsView) hidingByState(u *WindowView) bool {
	sb := u.State().Sidebar
	return (sb.AgentsHideIdle || sb.AgentsHideWorking) && v.Ask == nil && !u.AgentsFilter().Active()
}

func (v *AgentsView) stateRows(u *WindowView, rows []agentRow) (shown, hidden []agentRow) {
	if !v.hidingByState(u) {
		return rows, nil
	}
	shown = make([]agentRow, 0, len(rows))
	header := -1
	for i, r := range rows {
		if r.Agent == nil {
			header = i
			continue
		}
		if v.hide.hides(u, r.Agent) {
			hidden = append(hidden, r)
			continue
		}
		if header >= 0 {
			shown = append(shown, rows[header])
			header = -1
		}
		shown = append(shown, r)
	}
	return shown, hidden
}

type hiddenCount struct{ idle, working int }

func countHidden(s *core.State, hidden []agentRow) hiddenCount {
	var n hiddenCount
	for _, r := range hidden {
		if s.AgentStatus(r.Agent) == core.Working {
			n.working++
		} else {
			n.idle++
		}
	}
	return n
}

func (n hiddenCount) words() string {
	switch {
	case n.working == 0:
		return strconv.Itoa(n.idle) + " idle " + plural(n.idle)
	case n.idle == 0:
		return strconv.Itoa(n.working) + " working " + plural(n.working)
	}
	return strconv.Itoa(n.idle) + " idle, " + strconv.Itoa(n.working) + " working"
}

func plural(n int) string {
	if n == 1 {
		return "agent"
	}
	return "agents"
}

func (v *AgentsView) hiddenSection(u *WindowView, hidden []agentRow) []agentRow {
	if len(hidden) == 0 {
		return nil
	}
	v.hide.count = countHidden(u.State(), hidden)
	out := []agentRow{{hiddenRow: true}}
	if !v.hide.open {
		return out
	}
	grouped := u.State().Sidebar.AgentsGrouped
	var space core.ID
	for _, r := range hidden {
		if grouped && r.Space.ID != space {
			space = r.Space.ID
			out = append(out, agentRow{Header: r.Space.Name, Space: r.Space, dim: true})
		}
		r.dim = true
		out = append(out, r)
	}
	return out
}

func (v *AgentsView) layoutHiddenRow(u *WindowView, gtx layout.Context, r agentRow) layout.Dimensions {
	st := u.Row("agents-hidden")
	if st.Click.Clicked(gtx) {
		v.hide.open = !v.hide.open
		u.FocusToolWindow(gtx, uiview.TwAgents)
	}
	chevron := u.Icons().Collapsed
	if v.hide.open {
		chevron = u.Icons().Expanded
	}
	count := v.hide.count.words()
	return u.ClickRowInAt(gtx, &st.Click, "agents-hidden", false, u.FocusArea() == uiview.AreaAgents, theme.RowHeight, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: theme.RowChevronLeft, Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return uiview.SmallIcon(gtx, chevron, theme.IconChevron) }),
				kit.Hspace(theme.PadSmall),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return kit.SmallIconColour(gtx, u.Icons().EyeOff, 12, theme.TextFaint)
				}),
				kit.Hspace(theme.PadSmall),
				layout.Rigid(u.Label(theme.FontUIMedium, theme.TextSize, theme.TextDim, "Hidden").Layout),
				kit.Hspace(theme.PadSmall),
				layout.Flexed(1, kit.LabelledBox("agents-hidden:"+count, u.Label(theme.FontUI, theme.TextSize, theme.TextDim, count).Layout)),
			)
		})
	})
}

func hiddenSpaceNameLook() (font.Font, color.NRGBA) { return theme.FontUIBold, theme.TextFaint }

func (v *AgentsView) layoutHiddenSpace(u *WindowView, gtx layout.Context, r agentRow) layout.Dimensions {
	return layout.Inset{Left: groupTileLeft, Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints = layout.Exact(image.Pt(gtx.Constraints.Max.X, gtx.Dp(theme.RowHeight)))
		return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			face, ink := hiddenSpaceNameLook()
			tile := func(gtx layout.Context) layout.Dimensions {
				defer paint.PushOpacity(gtx.Ops, 0.4).Pop()
				return u.SpaceTile(gtx, r.Space.Name)
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(tile),
				kit.Hspace(groupNameGap),
				layout.Flexed(1, kit.LabelledBox("agents-hidden-space:"+r.Header, u.Label(face, theme.TextSizeSmall, ink, r.Header).Layout)),
			)
		})
	})
}

func dimmed(gtx layout.Context, w layout.Widget) layout.Dimensions {
	defer paint.PushOpacity(gtx.Ops, 0.6).Pop()
	return w(gtx)
}

func (v *AgentsView) allHiddenLine(u *WindowView, gtx layout.Context, n hiddenCount) layout.Dimensions {
	sb := u.State().Sidebar
	if v.showHidden.Clicked(gtx) {
		if sb.AgentsHideIdle && n.idle > 0 {
			u.Sink().Push(core.SetAgentsHideIdle{On: false})
		}
		if sb.AgentsHideWorking && n.working > 0 {
			u.Sink().Push(core.SetAgentsHideWorking{On: false})
		}
	}
	total := n.idle + n.working
	var states []string
	if n.idle > 0 {
		states = append(states, "idle")
	}
	if n.working > 0 {
		states = append(states, "working")
	}
	all := "All " + strconv.Itoa(total) + " agents are "
	if total == 1 {
		all = "The only agent is "
	}
	text := all + strings.Join(states, " or ")
	link := "Show " + titleCase(states[0]) + " Agents"
	if len(states) > 1 {
		link = "Show All Agents"
	}
	return layout.Inset{Top: theme.Pad, Bottom: theme.PadSmall, Left: theme.Pad, Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(kit.LabelledBox("agents-all-hidden:"+text, u.Label(theme.FontUI, theme.TextSize, theme.TextDim, text).Layout)),
			kit.Vspace(theme.PadSmall),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.Link(gtx, &v.showHidden, "agents:show-hidden", link)
			}),
		)
	})
}

func titleCase(s string) string { return strings.ToUpper(s[:1]) + s[1:] }

func (v *AgentsView) hideItems(u *WindowView) []menus.MenuItem {
	sb := u.State().Sidebar
	var idle, working int
	for i := range u.State().Agents {
		switch u.State().AgentStatus(&u.State().Agents[i]) {
		case core.Idle:
			idle++
		case core.Working:
			working++
		}
	}
	return []menus.MenuItem{
		{Id: "agents-hide-idle", Label: "Hide Idle", Hint: kit.Plural(idle, "agent", "agents"), Ticked: sb.AgentsHideIdle, Action: func() {
			u.Sink().Push(core.SetAgentsHideIdle{On: !sb.AgentsHideIdle})
		}},
		{Id: "agents-hide-working", Label: "Hide Working", Hint: kit.Plural(working, "agent", "agents"), Ticked: sb.AgentsHideWorking, Action: func() {
			u.Sink().Push(core.SetAgentsHideWorking{On: !sb.AgentsHideWorking})
		}},
	}
}

func (v *AgentsView) funnelTip(u *WindowView) string {
	if !v.hidingByState(u) {
		return "Sort, group and hide"
	}
	_, hidden := v.stateRows(u, v.allRows(u))
	if len(hidden) == 0 {
		return "Sort, group and hide"
	}
	return "Hidden: " + countHidden(u.State(), hidden).words()
}
