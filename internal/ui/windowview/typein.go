package windowview

import (
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (v *AgentsView) TypingGoesIn(u *WindowView) (core.Agent, bool) {
	if u.OverviewPanelShown() || u.AgentsSel.Active(AgentsSelOwner) || v.headOn(u) != "" {
		return core.Agent{}, false
	}
	rows := v.Rows(u)
	cur := v.agentsCursor(u, rows)
	if cur < 0 || rows[cur].Agent == nil {
		return core.Agent{}, false
	}
	ag := *rows[cur].Agent
	if uiview.Resumable(u.State(), ag) {
		return core.Agent{}, false
	}
	return ag, true
}

func (u *WindowView) TypeIntoPane(pane core.ID, text string) {
	if u.Term.typedIn == nil {
		u.Term.typedIn = map[core.ID]string{}
	}
	u.Term.typedIn[pane] += text
}

func (u *WindowView) takeTypedIn(pane core.ID) string {
	text := u.Term.typedIn[pane]
	if text != "" {
		delete(u.Term.typedIn, pane)
	}
	return text
}
