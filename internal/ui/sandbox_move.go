package ui

import (
	"fmt"
	"time"

	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type moveSpec struct {
	spaceID    core.ID
	from, to   core.SandboxType
	rows       []moveRow
	then       []core.Command
	why        string
	back, form *dialogState
	stay       bool
	keep       widget.Clickable
	stop       bool
	space      string
}

type moveRow struct {
	name, what string
	agent      bool
	status     core.Status
}

func (u *UI) strandedMove(sp core.Space, next core.Sandbox, then []core.Command) (moveSpec, bool) {
	panes := core.StrandedPanes(sp, next)
	if len(panes) == 0 {
		return moveSpec{}, false
	}
	m := moveSpec{spaceID: sp.ID, from: sp.Sandbox.Type, to: next.Type, then: then}
	now := time.Now()
	for _, p := range panes {
		m.rows = append(m.rows, u.moveRowOf(sp, p, now))
	}
	return m, true
}

func (u *UI) moveRowOf(sp core.Space, p core.Pane, now time.Time) moveRow {
	r := moveRow{name: paneWhere(sp, p.ID), agent: p.Kind == core.PaneAgent, what: "shell"}
	if !r.agent {
		return r
	}
	if ag, ok := u.state.AgentForPane(p.ID); ok {
		r.status, r.what = u.state.AgentStatus(&ag), u.activityText(ag, now)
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

func (u *UI) stopVM(spaceID core.ID) {
	if u.sandbox == nil {
		return
	}
	sp, _ := u.state.Space(spaceID)
	panes := core.VMPanes(sp)
	if len(panes) == 0 {
		u.sandbox.StopVM(spaceID)
		return
	}
	m := moveSpec{spaceID: spaceID, from: core.SandboxVM, stop: true, space: sp.Name}
	now := time.Now()
	for _, p := range panes {
		m.rows = append(m.rows, u.moveRowOf(sp, p, now))
	}
	u.askSandboxMove(m, nil, true)
}

func (u *UI) askSandboxMove(m moveSpec, form *dialogState, stay bool) {
	m.back, m.form, m.stay = u.dialog, form, stay
	u.dialog = &dialogState{kind: dialogSandboxMove, target: m.spaceID, move: m}
}

func (u *UI) answerSandboxMove(restart bool) {
	m := u.dialog.move
	if m.stop {
		if u.sandbox != nil {
			u.sandbox.StopVM(m.spaceID)
		}
		u.finishSandboxMove(true)
		return
	}
	for _, c := range m.then {
		u.sink.Push(c)
	}
	if restart {
		u.sink.Push(core.RestartSandboxedPanes{SpaceID: m.spaceID})
	}
	u.finishSandboxMove(true)
}

func (u *UI) cancelSandboxMove() { u.finishSandboxMove(false) }

func (u *UI) finishSandboxMove(saved bool) {
	m := u.dialog.move
	if saved && m.form != nil {
		m.form.sandbox.loaded, m.form.sandbox.grants = m.form.sandbox.sb, nil
		m.form.agent.reload, m.form.review.reload = true, true
	}
	if m.back == nil || m.back.kind == dialogNone || (saved && !m.stay) {
		u.closeDialog()
		return
	}
	m.back.focused = false
	u.dialog = m.back
}

func (m moveSpec) title() string {
	if m.stop {
		return "Stop " + m.space + "'s Private VM?"
	}
	return m.inside() + " still " + verb(len(m.rows)) + " in this space's " + m.from.Name()
}

func (m moveSpec) inside() string {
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
		parts = append(parts, plural(agents, "agent", "agents"))
	}
	if shells > 0 {
		parts = append(parts, plural(shells, "shell", "shells"))
	}
	if len(parts) == 2 {
		return parts[0] + " and " + parts[1]
	}
	return parts[0]
}

func (u *UI) sandboxMoveBody(gtx layout.Context) layout.Dimensions {
	m := &u.dialog.move
	var children []layout.FlexChild
	list := func() layout.Dimensions {
		return u.scrolled(gtx, &u.dialog.bodyList, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
		})
	}
	if m.stop {
		children = append(children, u.para("vm-stop:who", theme.TextDim, capitalise(m.inside())+" "+verb(len(m.rows))+" inside it."), vspace(12))
		for i, r := range m.rows {
			children = append(children, layout.Rigid(u.moveRowWidget(i, r)))
		}
		children = append(children, vspace(8), u.para("vm-stop:what", theme.TextDim,
			"Stopping the VM stops them too: an agent's turn is cut where it is. Nothing starts them again by itself. Restarting a tab starts the VM again, and an agent resumes its session."))
		return list()
	}
	if m.why != "" {
		children = append(children, u.para("sandbox-move:from", theme.TextDim, m.why), vspace(6))
	}
	children = append(children,
		u.para("sandbox-move:why", theme.TextDim, fmt.Sprintf(
			"%s is a machine of its own, and %s cannot see into it. Its tabs have to come out or stay where they are.",
			m.from.Name(), m.to.Name())),
		vspace(12),
	)
	for i, r := range m.rows {
		children = append(children, layout.Rigid(u.moveRowWidget(i, r)))
	}
	children = append(children,
		vspace(14),
		u.para("sandbox-move:restart", theme.TextDim, fmt.Sprintf(
			"Restart them in %s: the agents start again there, resuming their sessions. A shell tab stops and waits with Try Again, so nothing it was running comes back unasked. The %s stops once it is empty.",
			m.to.Name(), m.from.Name())),
		vspace(6),
		u.para("sandbox-move:keep", theme.TextDim, fmt.Sprintf(
			"Keep them running: they stay in the %s and their tabs say what they lack until they restart. New tabs start in %s, and the %s stops by itself once the last of them has finished.",
			m.from.Name(), m.to.Name(), m.from.Name())),
	)
	return list()
}

func (u *UI) moveRowWidget(i int, r moveRow) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return u.area(fmt.Sprintf("sandbox-move-tab:%d", i), func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.dot(gtx, r.status, !r.agent)
					}),
					hspace(8),
					layout.Flexed(1, u.label(theme.FontUI, theme.TextSize, theme.Text, r.name).Layout),
					hspace(8),
					layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, r.what).Layout),
				)
			})(gtx)
		})
	}
}
