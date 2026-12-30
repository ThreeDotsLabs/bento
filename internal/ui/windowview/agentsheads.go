package windowview

import (
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (v *AgentsView) headOn(u *WindowView) core.ID {
	if v.head == "" {
		return ""
	}
	tab, _ := u.State().ActiveTab()
	if tab.ID != v.headTab || !u.State().Sidebar.AgentsGrouped || u.OverviewPanelShown() {
		v.head = ""
	}
	return v.head
}

func agentStop(r agentRow) bool {
	return !r.hiddenRow && !(r.Agent == nil && r.dim)
}

func (v *AgentsView) agentsCursor(u *WindowView, rows []agentRow) int {
	if h := v.headOn(u); h != "" {
		for i, r := range rows {
			if r.Agent == nil && agentStop(r) && r.Space != nil && r.Space.ID == h {
				return i
			}
		}
	}
	tab, ok := u.State().ActiveTab()
	if !ok {
		return -1
	}
	for i, r := range rows {
		if r.Agent != nil && r.Agent.TabID == tab.ID {
			return i
		}
	}
	ag, ok := u.State().AgentForPane(tab.Active().ID)
	if !ok {
		return -1
	}
	for i, r := range rows {
		if r.Agent == nil && r.folded && r.Space != nil && r.Space.ID == ag.SpaceID {
			return i
		}
	}
	return -1
}

func (v *AgentsView) StepAgents(u *WindowView, step int) {
	rows := v.Rows(u)
	if step == 0 {
		v.head = ""
		if v.agentsCursor(u, rows) >= 0 {
			return
		}
		for _, r := range rows {
			if r.Agent != nil && !r.hiddenRow {
				u.Sink().Push(core.FocusAgent{ID: r.Agent.ID})
				return
			}
		}
		return
	}
	cur := v.agentsCursor(u, rows)
	next := -1
	if cur < 0 {
		for i, r := range rows {
			if agentStop(r) {
				next = i
				break
			}
		}
	} else {
		dir, left := 1, step
		if step < 0 {
			dir, left = -1, -step
		}
		for i := cur + dir; i >= 0 && i < len(rows) && left > 0; i += dir {
			if agentStop(rows[i]) {
				next = i
				left--
			}
		}
	}
	if next < 0 || next == cur {
		return
	}
	v.agentsGoTo(u, rows[next])
}

func (v *AgentsView) agentsGoTo(u *WindowView, r agentRow) {
	if r.Agent == nil {
		tab, _ := u.State().ActiveTab()
		v.head, v.headTab, v.revealHead = r.Space.ID, tab.ID, r.Space.ID
		return
	}
	v.head = ""
	tab, _ := u.State().ActiveTab()
	browse := v.run.tab != "" && v.run.tab == tab.ID && v.keyAt.Sub(v.run.at) < core.SeenDelay
	v.run = arrowRun{tab: r.Agent.TabID, at: v.keyAt}
	u.Sink().Push(core.FocusAgent{ID: r.Agent.ID, Browse: browse})
}

type arrowRun struct {
	tab core.ID
	at  time.Time
}

func (v *AgentsView) EndArrowRun() { v.run = arrowRun{} }

const (
	AgentsList = "agents"
	SpacesList = "spaces"
)

func (v *AgentsView) rowButtons(u *WindowView, st *RowState, ag *core.Agent, cursor bool) {
	if u.OverviewPanelShown() || !uiview.ResumesNow(u.State(), *ag) {
		return
	}
	u.ListRowButton(AgentsList, &st.Resume, "Resume", cursor && !u.AgentsSel.Active(AgentsSelOwner))
}

func (v *AgentsView) FoldAgents(u *WindowView, expand, buttons bool) bool {
	rows := v.Rows(u)
	cur := v.agentsCursor(u, rows)
	if cur < 0 {
		return false
	}
	r := rows[cur]
	folded := r.Agent == nil && u.State().Sidebar.AgentsGroupFolded(r.Space.ID)
	switch {
	case r.Agent != nil && expand:
		return buttons && u.EnterRowButtons(AgentsList)
	case r.Agent != nil:
		for i := cur - 1; i >= 0; i-- {
			if rows[i].Agent == nil {
				if agentStop(rows[i]) {
					v.agentsGoTo(u, rows[i])
				}
				break
			}
		}
	case expand && !folded:
		v.StepAgents(u, 1)
	case expand != folded:
	default:
		v.toggleFold(u, r.Space.ID, false)
	}
	return true
}

func (v *AgentsView) HeadOn(u *WindowView) core.ID { return v.headOn(u) }

func (v *AgentsView) HeadMenu(u *WindowView) (core.Space, []menus.MenuItem, bool) {
	h := v.headOn(u)
	if h == "" {
		return core.Space{}, nil, false
	}
	sp, ok := u.State().Space(h)
	if !ok {
		return core.Space{}, nil, false
	}
	return sp, v.groupMenu(u, &sp), true
}
