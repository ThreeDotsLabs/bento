package settingsview

import (
	"fmt"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type MoveSpec struct {
	spaceID    core.ID
	from, To   core.SandboxType
	rows       []moveRow
	then       []core.Command
	why        string
	back, form SettingsDialog
	stay       bool
	Stop       bool
	space      string
}

type moveRow struct {
	name, what string
	agent      bool
	status     core.Status
}

func (u *SettingsView) strandedMove(sp core.Space, next core.Sandbox, then []core.Command) (MoveSpec, bool) {
	panes := core.StrandedPanes(sp, next)
	if len(panes) == 0 {
		return MoveSpec{}, false
	}
	m := MoveSpec{spaceID: sp.ID, from: sp.Sandbox.Type, To: next.Type, then: then}
	now := time.Now()
	for _, p := range panes {
		m.rows = append(m.rows, u.moveRowOf(sp, p, now))
	}
	return m, true
}

func (u *SettingsView) moveRowOf(sp core.Space, p core.Pane, now time.Time) moveRow {
	r := moveRow{name: paneWhere(sp, p.ID), agent: p.Kind == core.PaneAgent, what: "shell"}
	if !r.agent {
		return r
	}
	if ag, ok := u.State().AgentForPane(p.ID); ok {
		r.status, r.what = u.State().AgentStatus(&ag), u.ActivityText(ag, now)
	}
	return r
}

func paneWhere(sp core.Space, paneID core.ID) string {
	for _, wt := range sp.Worktrees {
		for _, t := range wt.Tabs {
			for _, p := range t.Panes {
				if p.ID == paneID {
					return wt.DisplayName() + " · " + t.Title
				}
			}
		}
	}
	return string(paneID)
}

func (u *SettingsView) stopVM(spaceID core.ID) {
	if u.Sandbox() == nil {
		return
	}
	sp, _ := u.State().Space(spaceID)
	panes := core.VMPanes(sp)
	if len(panes) == 0 {
		u.Sandbox().StopVM(spaceID)
		return
	}
	m := MoveSpec{spaceID: spaceID, from: core.SandboxVM, Stop: true, space: sp.Name}
	now := time.Now()
	for _, p := range panes {
		m.rows = append(m.rows, u.moveRowOf(sp, p, now))
	}
	u.askSandboxMove(m, nil, true)
}

func (u *SettingsView) askSandboxMove(m MoveSpec, form SettingsDialog, stay bool) {
	m.back, m.form, m.stay = u.ShownDialog(), form, stay
	d := u.NewDialog(uiview.DialogSandboxMove, m.spaceID)
	*d.Move() = m
	u.SetDialog(d)
}

func (u *SettingsView) AnswerSandboxMove(restart bool) {
	m := *u.ShownDialog().Move()
	if m.Stop {
		if u.Sandbox() != nil {
			u.Sandbox().StopVM(m.spaceID)
		}
		u.finishSandboxMove(true)
		return
	}
	for _, c := range m.then {
		u.Sink().Push(c)
	}
	if restart {
		u.Sink().Push(core.RestartSandboxedPanes{SpaceID: m.spaceID})
	}
	u.finishSandboxMove(true)
}

func (u *SettingsView) CancelSandboxMove() { u.finishSandboxMove(false) }

func (u *SettingsView) finishSandboxMove(saved bool) {
	m := *u.ShownDialog().Move()
	if saved && m.form != nil {
		m.form.Sandbox().Loaded, m.form.Sandbox().grants = m.form.Sandbox().Sb, nil
		m.form.Agent().reload, m.form.Review().reload = true, true
	}
	if m.back == nil || m.back.Kind() == uiview.DialogNone || (saved && !m.stay) {
		u.CloseDialog()
		return
	}
	m.back.SetFocused(false)
	u.SetDialog(m.back)
}

func (m MoveSpec) Title() string {
	if m.Stop {
		return "Stop " + m.space + "'s Private VM?"
	}
	return m.inside() + " " + verb(len(m.rows)) + " in this space's " + m.from.Name() + ": restart " + them(len(m.rows)) + " in " + m.To.Name() + "?"
}

func them(n int) string {
	if n == 1 {
		return "it"
	}
	return "them"
}

func (m MoveSpec) inside() string {
	agents, shells := 0, 0
	for _, r := range m.rows {
		if r.agent {
			agents++
		} else {
			shells++
		}
	}
	return movedCount(agents, shells)
}

func verb(n int) string {
	if n == 1 {
		return "runs"
	}
	return "run"
}

func movedCount(agents, shells int) string {
	parts := make([]string, 0, 2)
	if agents > 0 {
		parts = append(parts, kit.Plural(agents, "agent", "agents"))
	}
	if shells > 0 {
		parts = append(parts, kit.Plural(shells, "shell", "shells"))
	}
	if len(parts) == 2 {
		return parts[0] + " and " + parts[1]
	}
	return parts[0]
}

func (m MoveSpec) Sheet() uiview.ConfirmSpec {
	c := uiview.ConfirmSpec{Title: m.Title()}
	for i, r := range m.rows {
		kind := "Shell"
		if r.agent {
			kind = "Agent"
		}
		c.Rows = append(c.Rows, uiview.ConfirmRow{Id: fmt.Sprintf("tab:%d", i), Kind: kind, Name: r.name, What: r.what, Prose: true})
	}
	if m.Stop {
		c.Message = "Stopping the VM stops them too: an agent's turn is cut where it is. Nothing starts them again by itself; restarting a tab starts the VM again, and an agent resumes its session."
		c.Action = "Stop the VM"
		return c
	}
	why := fmt.Sprintf("%s is a machine of its own, and %s can't see into it. Restarting them there resumes the agents' sessions; a shell tab stops and waits with Try Again, so nothing it was running comes back unasked.", m.from.Name(), m.To.Name())
	if m.why != "" {
		why = m.why + " " + why
	}
	c.Message, c.Action = why, "Restart Them in "+m.To.Name()
	c.Safe = true
	c.Other = "Keep Them Running Until They Stop"
	c.OtherLine = fmt.Sprintf("They stay in the %s, their tabs saying what they lack. New tabs start in %s, and the %s stops once the last of them has finished.", m.from.Name(), m.To.Name(), m.from.Name())
	return c
}
