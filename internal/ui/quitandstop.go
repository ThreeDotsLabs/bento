package ui

import (
	"slices"
	"strings"
	"time"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

const QuitAndStopID = "quit-and-stop-all-agents"

func (u *UI) AskQuitAndStopAgents(stop func(everywhere bool)) {
	u.AskQuitAndStop(func(everywhere, _ bool) { stop(everywhere) })
}

func (u *UI) AskQuitAndStop(stop func(everywhere, afterMoves bool)) {
	agents := u.state.KeptAgents()
	kept := u.state.KeptPanes()
	shells := len(kept) - len(agents)
	busy := 0
	for _, p := range kept {
		if _, ok := u.state.AgentForPane(p.ID); !ok && p.Cmd != nil {
			busy++
		}
	}
	remote := u.state.RemEnvAgents()
	var rows []uiview.ConfirmRow
	working := 0
	add := func(ag core.Agent, where string) {
		what := "idle"
		switch ag.Status {
		case core.Working:
			what, working = "working", working+1
		case core.Blocked:
			what, working = "waiting for you", working+1
		case core.Done:
			what = "done"
		}
		name := u.state.AgentTitle(ag.ID)
		if wt, ok := u.state.Worktree(ag.WorktreeID); ok {
			name += " in " + wt.DisplayName()
		}
		rows = append(rows, uiview.ConfirmRow{Id: string(ag.ID), Name: name + where, What: what})
	}
	for _, ag := range agents {
		add(ag, "")
	}
	run, waits := u.quitHoldsNow()
	holdsFirst := func(everywhere bool) func() {
		return func() {
			if len(u.movesInFlight()) == 0 {
				stop(everywhere, true)
				return
			}
			u.waitHolds(false, func() { stop(everywhere, true) })
		}
	}
	if len(remote) == 0 {
		if working == 0 && busy == 0 {
			if len(run) == 0 {
				stop(false, true)
				return
			}
			u.askHolds(false, holdsFirst(false), func() { stop(false, false) })
			return
		}
		title := "Stop " + kit.Plural(len(agents), "agent", "agents") + " and quit bento?"
		action := "Stop " + kit.Plural(len(agents), "Agent", "Agents") + " and Quit"
		if len(agents) == 0 {
			title = "Stop " + kit.Plural(shells, "shell tab", "shell tabs") + " and quit bento?"
			action = "Stop " + kit.Plural(shells, "Shell Tab", "Shell Tabs") + " and Quit"
		}
		u.OpenConfirm(uiview.ConfirmSpec{
			Title:   title,
			Message: "They'd go on after a quit." + lostLine(working, busy) + shellsToo(len(agents), shells) + quitStopHoldsLines(run, waits),
			List:    quitStopHoldRows(rows, agents, run),
			Action:  action,
			Do:      holdsFirst(false),
		})
		return
	}
	var places []string
	for _, ag := range remote {
		where := "a remote environment"
		if wt, ok := u.state.Worktree(ag.WorktreeID); ok {
			if h, ok := u.state.RemEnv(wt.RemEnv); ok {
				where = h.Name
			}
		}
		if !slices.Contains(places, where) {
			places = append(places, where)
		}
		add(ag, " on "+where)
	}
	msg := "Every quit leaves them running." + lostLine(working, busy)
	action := "Stop on This Mac"
	if len(agents) == 0 && shells == 0 {
		action = "Quit"
	}
	u.OpenConfirm(uiview.ConfirmSpec{
		Title:       "Stop agents and quit bento?",
		Message:     msg + shellsToo(len(agents)+len(remote), shells) + quitStopHoldsLines(run, waits),
		List:        quitStopHoldRows(rows, append(agents, remote...), run),
		Action:      action,
		Do:          holdsFirst(false),
		Other:       "Stop Everywhere",
		OtherLine:   "Stop Everywhere stops " + kit.Plural(len(remote), "agent", "agents") + " on " + strings.Join(places, ", ") + " too.",
		OtherDo:     holdsFirst(true),
		OtherBeside: true,
	})
}

func quitStopHoldRows(rows []uiview.ConfirmRow, listed []core.Agent, run []core.QuitHold) []uiview.ConfirmRow {
	for _, h := range run {
		i := -1
		if h.Agent != "" {
			i = slices.IndexFunc(listed, func(l core.Agent) bool { return l.ID == h.Agent })
		}
		if i >= 0 && i < len(rows) {
			rows[i].What = h.What
			continue
		}
		id := string(h.Agent)
		if id == "" {
			id = string(h.ID)
		}
		rows = append(rows, uiview.ConfirmRow{Id: id, Name: h.Name, What: h.What})
	}
	return rows
}

func quitStopHoldsLines(run, waits []core.QuitHold) string {
	var lines []string
	if len(run) > 0 {
		lines = append(lines, holdsFirstLine(run))
	}
	for _, h := range waits {
		lines = append(lines, h.Sentence)
	}
	if len(lines) == 0 {
		return ""
	}
	return "\n" + strings.Join(lines, "\n")
}

func holdsFirstLine(run []core.QuitHold) string {
	noun := run[0].Noun
	for _, h := range run {
		if h.Noun != noun {
			noun = ""
		}
	}
	if noun == "" {
		return "What runs is finished first, then they stop."
	}
	return "A " + noun + " that runs is finished first, then they stop."
}

func lostLine(working, busy int) string {
	switch {
	case working > 0 && busy > 0:
		return " A turn in progress and a running command stop with them and can't be brought back."
	case working > 0:
		return " A turn in progress stops with its agent and can't be brought back."
	case busy > 0:
		return " A running command stops with its shell tab and can't be brought back."
	}
	return ""
}

func shellsToo(agents, shells int) string {
	switch {
	case shells == 0 || agents == 0:
		return ""
	case shells == 1:
		return " 1 shell tab on this Mac and what runs in it stop too."
	}
	return " " + kit.Plural(shells, "shell tab", "shell tabs") + " on this Mac and what runs in them stop too."
}

func (u *UI) layoutStoppingAll(gtx layout.Context) {
	st := u.state.StoppingAll
	if st == nil {
		return
	}
	u.scrim(gtx, gtx.Constraints.Max)
	u.holdKeys(gtx, &u.stoppingKeys)
	title, line := StoppingAllWords(st, u.now)
	u.stoppingAllBox(gtx, title, line)
	u.WakeAt(u.now.Add(time.Second))
}

func StoppingAllWords(st *core.StoppingAll, now time.Time) (title, line string) {
	what, clock := core.WaitWords(core.StepWait{What: "bento is stopping agents and shell tabs", Since: st.Since,
		Done: int64(st.Done), Total: int64(st.Total), Unit: core.WaitItems}, now)
	return "Stopping All Agents", what + " · " + clock
}

func (u *UI) holdKeys(gtx layout.Context, tag event.Tag) {
	for {
		if _, ok := gtx.Event(key.FocusFilter{Target: tag},
			key.Filter{Focus: tag, Name: key.NameTab, Optional: key.ModShift},
			key.Filter{Focus: tag, Name: key.NameSpace, Optional: key.ModShift},
			key.Filter{Focus: tag, Name: key.NameReturn, Optional: key.ModShortcut | key.ModShift},
			key.Filter{Focus: tag, Name: key.NameEnter, Optional: key.ModShortcut | key.ModShift},
			key.Filter{Focus: tag, Name: key.NameUpArrow},
			key.Filter{Focus: tag, Name: key.NameDownArrow},
			key.Filter{Focus: tag, Name: key.NameLeftArrow},
			key.Filter{Focus: tag, Name: key.NameRightArrow},
		); !ok {
			break
		}
	}
	area := clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops)
	event.Op(gtx.Ops, tag)
	area.Pop()
	u.NoTabStop(tag)
	if !gtx.Source.Focused(tag) {
		gtx.Execute(key.FocusCmd{Tag: tag})
	}
}

func (u *UI) stoppingAllBox(gtx layout.Context, title, line string) layout.Dimensions {
	win := gtx.Constraints.Max
	paint.FillShape(gtx.Ops, theme.Overlay, clip.Rect{Max: win}.Op())
	return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return u.Surface(gtx, gtx.Dp(8), func(gtx layout.Context) layout.Dimensions {
			return layout.UniformInset(theme.Pad*2).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(u.Spinner(theme.StatusColor(core.Working))),
							kit.Hspace(theme.Pad),
							layout.Rigid(kit.LabelledBox("stopping:title", u.Label(theme.FontUIBold, theme.TextSize, theme.Text, title).Layout)),
						)
					}),
					kit.Vspace(theme.PadSmall),
					layout.Rigid(kit.LabelledBox("stopping:line", u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, line).Layout)),
				)
			})
		})
	})
}
