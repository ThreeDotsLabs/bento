package ui

import (
	"fmt"
	"strings"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

const agentsSelOwner = "agents"

type agentsSelection struct {
	treeSelection
	made bool
	tab  core.ID
	end  string
	drop widget.Clickable
}

func (u *UI) shownTab() core.ID {
	tab, ok := u.state.ActiveTab()
	if !ok {
		return ""
	}
	return tab.ID
}

func (u *UI) leadAgent() string {
	ag, _, ok := u.activeAgent()
	if !ok {
		return ""
	}
	return string(ag.ID)
}

func (u *UI) dropAgentsSelection() {
	s := &u.agentsSel
	s.reset(agentsSelOwner, "")
	s.made, s.tab, s.end = false, "", ""
}

func (u *UI) listedAgents() []string {
	var ids []string
	for _, r := range u.agents.rows(u) {
		if r.agent != nil {
			ids = append(ids, string(r.agent.ID))
		}
	}
	return ids
}

func (u *UI) settleAgentsSelection() {
	s := &u.agentsSel
	if !s.made {
		return
	}
	if s.tab != u.shownTab() {
		u.dropAgentsSelection()
		return
	}
	listed := map[string]bool{}
	for _, id := range u.listedAgents() {
		listed[id] = true
	}
	for id := range s.rows {
		if !listed[id] {
			delete(s.rows, id)
		}
	}
	if len(s.rows) == 0 {
		u.dropAgentsSelection()
	}
}

func (u *UI) selectedAgents() []core.Agent {
	u.settleAgentsSelection()
	if !u.agentsSel.active(agentsSelOwner) {
		return nil
	}
	var out []core.Agent
	for _, r := range u.agents.rows(u) {
		if r.agent != nil && u.agentsSel.rows[string(r.agent.ID)] {
			out = append(out, *r.agent)
		}
	}
	return out
}

func (u *UI) agentsSelClick(ag core.Agent, mods key.Modifiers) bool {
	s := &u.agentsSel
	id := string(ag.ID)
	switch {
	case mods.Contain(key.ModShortcut):
		u.settleAgentsSelection()
		s.toggle(agentsSelOwner, u.leadAgent(), id)
	case mods.Contain(key.ModShift):
		u.settleAgentsSelection()
		s.extend(agentsSelOwner, u.leadAgent(), u.listedAgents(), id)
	default:
		u.dropAgentsSelection()
		return false
	}
	s.made, s.tab, s.end = true, u.shownTab(), id
	u.settleAgentsSelection()
	return true
}

func (u *UI) agentRowInput(gtx layout.Context, st *rowState, ag *core.Agent, resume bool) {
	resumed := resume && st.resume.Clicked(gtx)
	if resumed {
		u.sink.Push(core.ResumeInterrupted{AgentID: ag.ID})
	}
	ov := u.overviewPanel() != nil
	cpu := ov && st.cpu.Clicked(gtx)
	if cpu {
		u.showCPUUse(string(ag.PaneID))
	}
	cl, clicked := st.click.Update(gtx)
	mods, pressed := u.pressedNow(gtx, &st.click)
	sel := func(mods key.Modifiers) {
		switch {
		case u.agentsSelClick(*ag, mods):
		case ov:
			u.overview.board.selectTile(u, ag.PaneID)
		default:
			u.sink.Push(core.FocusAgent{ID: ag.ID})
		}
		u.focusToolWindow(gtx, twAgents)
	}
	switch {
	case resumed:
	case pressed && !(resume && st.resume.Hovered()) && !u.rename.active(renamePane, ag.PaneID):
		sel(mods)
	case clicked && !endedPress(gtx, &st.click):
		sel(cl.Modifiers)
	}
	if ov && clicked && cl.Modifiers == 0 && !resumed && !cpu && !u.rename.active(renamePane, ag.PaneID) {
		u.overview.openFromPanel(u, ag.PaneID)
	}
}

func (u *UI) agentsSelKey(e key.Event) bool {
	s := &u.agentsSel
	ids := u.listedAgents()
	if len(ids) == 0 {
		return false
	}
	lead := u.leadAgent()
	switch {
	case e.Name == "A" && e.Modifiers == key.ModShortcut:
		s.all(agentsSelOwner, ids)
		s.anchor, s.end = ids[0], ids[len(ids)-1]
	case (e.Name == key.NameUpArrow || e.Name == key.NameDownArrow) && e.Modifiers == key.ModShift:
		u.settleAgentsSelection()
		end := s.end
		if !s.made || end == "" {
			end = lead
		}
		i := indexOfString(ids, end)
		if i < 0 {
			return true
		}
		step := 1
		if e.Name == key.NameUpArrow {
			step = -1
		}
		next := ids[min(max(i+step, 0), len(ids)-1)]
		s.extend(agentsSelOwner, lead, ids, next)
		s.end = next
	default:
		return false
	}
	s.made, s.tab = true, u.shownTab()
	u.settleAgentsSelection()
	return true
}

func (u *UI) agentsSelHeader(gtx layout.Context) layout.Widget {
	s := &u.agentsSel
	if s.drop.Clicked(gtx) {
		u.dropAgentsSelection()
	}
	u.settleAgentsSelection()
	if !s.active(agentsSelOwner) {
		return nil
	}
	text := fmt.Sprintf("· %d selected", len(s.rows))
	sentence := plural(len(s.rows), "agent", "agents") + " selected: Esc or the cross ends the selection"
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.textTip(gtx, "agents:selected", sentence, labelledBox("agents:selected", u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, text).Layout))
			}),
			hspace(theme.PadSmall),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.iconButton(gtx, &s.drop, "agents:clear-selection", u.icons.close, false, 18)
			}),
		)
	}
}

func (u *UI) agentPath(ag core.Agent) string {
	sp, ok := u.state.Space(ag.SpaceID)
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

func (u *UI) agentPaths(sel []core.Agent) string {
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

func (u *UI) closeAgents(sel []core.Agent) {
	ids := make([]core.ID, 0, len(sel))
	for _, ag := range sel {
		ids = append(ids, ag.ID)
	}
	u.sink.Push(core.KillAgents{IDs: ids})
}

func (u *UI) markUnread(sel []core.Agent) {
	for _, ag := range sel {
		if ag.Status == core.Idle {
			u.sink.Push(core.MarkUnread{AgentID: ag.ID})
		}
	}
}

func (u *UI) agentsSelectionMenu() []menuItem {
	sel := u.selectedAgents()
	n := len(sel)
	var cut []core.Agent
	read := 0
	for _, ag := range sel {
		if resumable(ag) {
			cut = append(cut, ag)
		}
		if ag.Status == core.Idle {
			read++
		}
	}
	items := []menuItem{{id: "agents-count", label: fmt.Sprintf("%d Agents", n), disabled: true}}
	if read > 0 {
		items = append(items, menuItem{id: "agents-mark-unread", label: "Mark as Unread", hint: some(read, n, u.hint(keymap.MarkAgentUnread), "agents"), action: func() { u.markUnread(sel) }}, separator())
	}
	if len(cut) > 0 {
		items = append(items,
			menuItem{id: "agents-resume", label: "Resume", hint: some(len(cut), n, "", "agents"), action: func() {
				for _, ag := range cut {
					u.sink.Push(core.ResumeInterrupted{AgentID: ag.ID})
				}
			}},
			menuItem{id: "agents-mark-idle", label: "Mark as Idle", hint: some(len(cut), n, "", "agents"), action: func() {
				for _, ag := range cut {
					u.sink.Push(core.DismissInterrupted{AgentID: ag.ID})
				}
			}},
			separator(),
		)
	}
	var restart []core.ID
	for _, ag := range sel {
		if _, _, p, ok := u.state.Pane(ag.PaneID); ok && !p.StartUnderway() {
			restart = append(restart, ag.PaneID)
		}
	}
	if len(restart) > 0 {
		items = append(items, menuItem{id: "agents-restart", label: "Restart " + plural(len(restart), "Agent", "Agents"), hint: some(len(restart), n, u.hint(keymap.AgentsRestart), "agents"), action: func() {
			u.restart(restart, core.PendingRestart{})
		}}, separator())
	}
	return append(items,
		menuItem{id: "agents-close", label: "Close " + plural(n, "Agent", "Agents"), hint: u.hint(keymap.KillAgent), action: func() { u.closeAgents(sel) }},
		separator(),
		menuItem{id: "agents-copy-paths", label: "Copy Paths", hint: u.hint(keymap.CopyAgentPath), action: func() { u.pendingCopy = u.agentPaths(sel) }},
	)
}
