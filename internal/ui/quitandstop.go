package ui

import (
	"slices"
	"strconv"
	"strings"
	"time"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/asksheet"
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
		what := stopIdle
		switch ag.Status {
		case core.Working:
			what, working = stopWorking, working+1
		case core.Blocked:
			what, working = stopWaiting, working+1
		case core.Done:
			what = stopDone
		}
		name := u.state.AgentTitle(ag.ID)
		if wt, ok := u.state.Worktree(ag.WorktreeID); ok {
			name += " in " + wt.DisplayName()
		}
		rows = append(rows, uiview.ConfirmRow{Id: string(ag.ID), Name: name + where, What: what, Prose: true})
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
		cols, list := stopRows(quitStopHoldRows(rows, agents, run), len(agents), shells)
		u.OpenConfirm(uiview.ConfirmSpec{
			Title:    title,
			Message:  strings.TrimSpace(lostLine(working, busy)+" Quit alone leaves them running.") + quitStopHoldsLines(run, waits),
			Cols:     cols,
			Rows:     list,
			Action:   action,
			Do:       holdsFirst(false),
			Restores: lostLine(working, busy) == "",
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
	msg := strings.TrimSpace(lostLine(working, busy) + " Quit alone leaves them running.")
	action := "Stop on This Mac"
	if len(agents) == 0 && shells == 0 {
		action = "Quit"
	}
	cols, list := stopRows(quitStopHoldRows(rows, append(agents, remote...), run), len(agents)+len(remote), shells)
	u.OpenConfirm(uiview.ConfirmSpec{
		Title:       "Stop agents and quit bento?",
		Message:     msg + quitStopHoldsLines(run, waits),
		Cols:        cols,
		Rows:        list,
		Action:      action,
		Do:          holdsFirst(false),
		Other:       "Stop Everywhere",
		OtherLine:   "Stop Everywhere stops " + kit.Plural(len(remote), "agent", "agents") + " on " + strings.Join(places, ", ") + " too.",
		OtherDo:     holdsFirst(true),
		OtherBeside: true,
		Restores:    lostLine(working, busy) == "",
	})
}

func quitStopHoldRows(rows []uiview.ConfirmRow, listed []core.Agent, run []core.QuitHold) []uiview.ConfirmRow {
	for _, h := range run {
		i := -1
		if h.Agent != "" {
			i = slices.IndexFunc(listed, func(l core.Agent) bool { return l.ID == h.Agent })
		}
		if i >= 0 && i < len(rows) {
			rows[i].What = uiview.UpperFirst(h.What)
			continue
		}
		id := string(h.Agent)
		if id == "" {
			id = string(h.ID)
		}
		rows = append(rows, uiview.ConfirmRow{Id: id, Name: h.Name, What: uiview.UpperFirst(h.What), Prose: true})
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
		return "A turn in progress and a running command are lost for good."
	case working > 0:
		return "A turn in progress is lost for good."
	case busy > 0:
		return "A running command is lost for good."
	}
	return ""
}

const (
	stopWorking = "Working"
	stopWaiting = "Waiting for you"
	stopDone    = "Done"
	stopIdle    = "Idle"
)

func stopRows(rows []uiview.ConfirmRow, agents, shells int) ([]asksheet.Col, []uiview.ConfirmRow) {
	rows, folded := byKind(rows, stopWorking, stopWaiting)
	if shells > 0 && agents > 0 {
		row := uiview.ConfirmRow{Id: "shells", Name: kit.Plural(shells, "shell tab", "shell tabs") + " on this Mac", What: "What runs in them stops too", Prose: true}
		if shells == 1 {
			row.What = "What runs in it stops too"
		}
		if folded {
			row.Name, row.Count, row.Cells = "Shell tabs on this Mac", strconv.Itoa(shells), []asksheet.Cell{}
		}
		rows = append(rows, row)
	}
	if !folded {
		return nil, rows
	}
	return []asksheet.Col{{}}, rows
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
