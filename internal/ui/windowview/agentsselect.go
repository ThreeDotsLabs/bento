package windowview

import (
	"fmt"
	"strings"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

const AgentsSelOwner = "agents"

type AgentsSelection struct {
	uiview.TreeSelection
	made bool
	tab  core.ID
	end  string
	drop widget.Clickable
}

func (u *WindowView) shownTab() core.ID {
	tab, ok := u.State().ActiveTab()
	if !ok {
		return ""
	}
	return tab.ID
}

func (u *WindowView) leadAgent() string {
	ag, _, ok := u.ActiveAgent()
	if !ok {
		return ""
	}
	return string(ag.ID)
}

func (u *WindowView) DropAgentsSelection() {
	s := &u.AgentsSel
	s.Reset(AgentsSelOwner, "")
	s.made, s.tab, s.end = false, "", ""
}

func (u *WindowView) listedAgents() []string {
	var ids []string
	for _, r := range u.Agents.Rows(u) {
		if r.Agent != nil {
			ids = append(ids, string(r.Agent.ID))
		}
	}
	return ids
}

func (u *WindowView) settleAgentsSelection() {
	s := &u.AgentsSel
	if !s.made {
		return
	}
	if s.tab != u.shownTab() {
		u.DropAgentsSelection()
		return
	}
	listed := map[string]bool{}
	for _, id := range u.listedAgents() {
		listed[id] = true
	}
	for id := range s.Rows {
		if !listed[id] {
			delete(s.Rows, id)
		}
	}
	if len(s.Rows) == 0 {
		u.DropAgentsSelection()
	}
}

func (u *WindowView) SelectedAgents() []core.Agent {
	u.settleAgentsSelection()
	if !u.AgentsSel.Active(AgentsSelOwner) {
		return nil
	}
	var out []core.Agent
	for _, r := range u.Agents.Rows(u) {
		if r.Agent != nil && u.AgentsSel.Rows[string(r.Agent.ID)] {
			out = append(out, *r.Agent)
		}
	}
	return out
}

func (u *WindowView) agentsSelClick(ag core.Agent, mods key.Modifiers) bool {
	s := &u.AgentsSel
	id := string(ag.ID)
	switch {
	case mods.Contain(keymap.Shortcut()):
		u.settleAgentsSelection()
		s.Toggle(AgentsSelOwner, u.leadAgent(), id)
	case mods.Contain(key.ModShift):
		u.settleAgentsSelection()
		s.Extend(AgentsSelOwner, u.leadAgent(), u.listedAgents(), id)
	default:
		u.DropAgentsSelection()
		return false
	}
	s.made, s.tab, s.end = true, u.shownTab(), id
	u.settleAgentsSelection()
	return true
}

func (u *WindowView) agentRowInput(gtx layout.Context, st *RowState, ag *core.Agent, resume bool) {
	resumed := resume && st.Resume.Clicked(gtx)
	if resumed {
		u.Sink().Push(core.ResumeInterrupted{AgentID: ag.ID})
	}
	ov := u.OverviewPanelShown()
	cpu := ov && st.cpuMark.Click.Clicked(gtx)
	if cpu {
		u.ShowCPUUse(string(ag.PaneID))
	}
	cl, clicked := st.Click.Update(gtx)
	mods, pressed := u.PressedNow(gtx, &st.Click)
	sel := func(mods key.Modifiers) {
		switch {
		case u.agentsSelClick(*ag, mods):
		case ov:
			u.Overview.Board.SelectTile(u, ag.PaneID)
		default:
			u.Sink().Push(core.FocusAgent{ID: ag.ID})
		}
		u.FocusToolWindow(gtx, uiview.TwAgents)
	}
	switch {
	case resumed:
	case pressed && !(resume && st.Resume.Hovered()) && !u.Renaming(uiview.RenamePane, ag.PaneID):
		sel(mods)
	case clicked && !uiview.EndedPress(gtx, &st.Click):
		sel(cl.Modifiers)
	}
	if ov && clicked && cl.Modifiers == 0 && !resumed && !cpu && !u.Renaming(uiview.RenamePane, ag.PaneID) {
		u.Overview.openFromPanel(u, ag.PaneID)
	}
}

func (u *WindowView) AgentsSelKey(e key.Event) bool {
	s := &u.AgentsSel
	ids := u.listedAgents()
	if len(ids) == 0 {
		return false
	}
	lead := u.leadAgent()
	switch {
	case e.Name == "A" && e.Modifiers == keymap.Shortcut():
		s.All(AgentsSelOwner, ids)
		s.Anchor, s.end = ids[0], ids[len(ids)-1]
	case (e.Name == key.NameUpArrow || e.Name == key.NameDownArrow) && e.Modifiers == key.ModShift:
		u.settleAgentsSelection()
		end := s.end
		if !s.made || end == "" {
			end = lead
		}
		i := uiview.IndexOfString(ids, end)
		if i < 0 {
			return true
		}
		step := 1
		if e.Name == key.NameUpArrow {
			step = -1
		}
		next := ids[min(max(i+step, 0), len(ids)-1)]
		s.Extend(AgentsSelOwner, lead, ids, next)
		s.end = next
	default:
		return false
	}
	s.made, s.tab = true, u.shownTab()
	u.settleAgentsSelection()
	return true
}

func (u *WindowView) agentsSelHeader(gtx layout.Context) layout.Widget {
	s := &u.AgentsSel
	if s.drop.Clicked(gtx) {
		u.DropAgentsSelection()
	}
	u.settleAgentsSelection()
	if !s.Active(AgentsSelOwner) {
		return nil
	}
	text := fmt.Sprintf("· %d selected", len(s.Rows))
	sentence := kit.Plural(len(s.Rows), "agent", "agents") + " selected: Esc or the cross ends the selection"
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.TextTip(gtx, "agents:selected", sentence, kit.LabelledBox("agents:selected", u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, text).Layout))
			}),
			kit.Hspace(theme.PadSmall),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.IconButton(gtx, &s.drop, "agents:clear-selection", u.Icons().Close, false, 18)
			}),
		)
	}
}

func (u *WindowView) agentPath(ag core.Agent) string {
	sp, ok := u.State().Space(ag.SpaceID)
	if !ok {
		return ""
	}
	for _, wt := range sp.Worktrees {
		if wt.ID == ag.WorktreeID && wt.Path != "" {
			return wt.Path
		}
	}
	return sp.Path
}

func (u *WindowView) AgentPaths(sel []core.Agent) string {
	var paths []string
	seen := map[string]bool{}
	for _, ag := range sel {
		if p := u.agentPath(ag); p != "" && !seen[p] {
			seen[p] = true
			paths = append(paths, p)
		}
	}
	return strings.Join(paths, "\n")
}

func (u *WindowView) CloseAgents(sel []core.Agent) {
	ids := make([]core.ID, 0, len(sel))
	for _, ag := range sel {
		ids = append(ids, ag.ID)
	}
	u.Sink().Push(core.KillAgents{IDs: ids})
}

func (u *WindowView) MarkUnread(sel []core.Agent) {
	for _, ag := range sel {
		if ag.Status == core.Idle {
			u.Sink().Push(core.MarkUnread{AgentID: ag.ID})
		}
	}
}

func (u *WindowView) agentsSelectionMenu() []menus.MenuItem {
	sel := u.SelectedAgents()
	n := len(sel)
	var cut []core.Agent
	read := 0
	for _, ag := range sel {
		if uiview.Resumable(ag) {
			cut = append(cut, ag)
		}
		if ag.Status == core.Idle {
			read++
		}
	}
	items := []menus.MenuItem{{Id: "agents-count", Label: fmt.Sprintf("%d Agents", n), Disabled: true}}
	if read > 0 {
		items = append(items, menus.MenuItem{Id: "agents-mark-unread", Label: "Mark as Unread", Hint: uiview.Some(read, n, u.Hint(keymap.MarkAgentUnread), "agents"), Action: func() { u.MarkUnread(sel) }}, menus.Separator())
	}
	if len(cut) > 0 {
		items = append(items,
			menus.MenuItem{Id: "agents-resume", Label: "Resume", Hint: uiview.Some(len(cut), n, "", "agents"), Action: func() {
				for _, ag := range cut {
					u.Sink().Push(core.ResumeInterrupted{AgentID: ag.ID})
				}
			}},
			menus.MenuItem{Id: "agents-mark-idle", Label: "Mark as Idle", Hint: uiview.Some(len(cut), n, "", "agents"), Action: func() {
				for _, ag := range cut {
					u.Sink().Push(core.DismissInterrupted{AgentID: ag.ID})
				}
			}},
			menus.Separator(),
		)
	}
	var restart []core.ID
	for _, ag := range sel {
		if _, _, p, ok := u.State().Pane(ag.PaneID); ok && !p.StartUnderway() {
			restart = append(restart, ag.PaneID)
		}
	}
	if len(restart) > 0 {
		items = append(items, menus.MenuItem{Id: "agents-restart", Label: "Restart " + kit.Plural(len(restart), "Agent", "Agents"), Hint: uiview.Some(len(restart), n, u.Hint(keymap.AgentsRestart), "agents"), Action: func() {
			u.Restart(restart, core.PendingRestart{})
		}}, menus.Separator())
	}
	return append(items,
		menus.MenuItem{Id: "agents-close", Label: "Close " + kit.Plural(n, "Agent", "Agents"), Hint: u.Hint(keymap.KillAgent), Of: keymap.KillAgent, Action: func() { u.CloseAgents(sel) }},
		menus.Separator(),
		menus.MenuItem{Id: "agents-copy-paths", Label: "Copy Paths", Hint: u.Hint(keymap.CopyAgentPath), Of: keymap.CopyAgentPath, Action: func() { u.SetPendingCopy(u.AgentPaths(sel)) }},
	)
}
