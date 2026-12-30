package ui

import (
	"image"
	"slices"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/settingsview"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type MoveToastWords struct {
	Title, Sub, Foot string
}

func (u *UI) MoveToastWords(pane core.Pane) MoveToastWords {
	pc, stopped := u.toastContinue(pane)
	agent := string(core.AgentClaude)
	if ag, ok := u.state.AgentForPane(pane.ID); ok && ag.Name != "" {
		agent = ag.Name
	}
	place := strings.TrimPrefix(u.continuePlaceWords(pane, pc), "on ")
	to := place
	if to == "" {
		to = pc.Name
	}
	var w MoveToastWords
	where := pc.Name
	if place != "" {
		where += " on " + place
	}
	if pc.Goes {
		w.Title = "Moving " + agent + " to " + to
		w.Foot = agent + " goes on in a new tab of " + where + ", with this conversation; this tab closes then. Typing waits till then."
	} else {
		w.Title = "Copying " + agent + " to " + to
		w.Foot = "The copy goes on in a new tab of " + where + ", with this conversation; " + agent + " here takes typing again once it runs."
	}
	if pc.Goes && pc.Moves && pc.Along == "" {
		from := u.state.MoveFrom(*pc)
		stop := " Cancel undoes it until its files leave " + from + "."
		if pc.Ended {
			stop = " " + core.MoveCancelLeavesStoppedWords(agent)
		}
		if !u.state.MoveCancels(pane.ID) {
			stop = " " + core.MoveLeavingWords(from)
		}
		w.Foot += stop
		switch st := u.moveNowState(pane, stopped); st {
		case core.MoveNowNone, core.MoveNowStopping:
		case core.MoveNowHeld:
			w.Foot = core.MoveNowHeldFoot(agent, u.state.PlaceName(u.state.MoveToOf(*pc))) + " " + w.Foot
		case core.MoveNowEnding:
			w.Foot = "Nothing moved yet. " + u.state.MoveStopPlace(pane.ID) + " is ending " + agent + "'s program"
			if pc.Cut || u.state.TurnHeld(pane.ID) {
				w.Foot += ": its turn is cut."
			} else {
				w.Foot += "; its turn had ended."
			}
		case core.MoveNowOwnerSilent:
			w.Foot = core.MoveStopFailedFoot(u.state.MoveStopPlace(pane.ID), agent)
		case core.MoveNowOwnerLost:
			w.Foot = "Nothing moved yet."
		default:
			w.Foot = "Nothing moved yet: " + agent + " is on " + from + " as it was."
		}
	}
	if waits := u.moveWaitsFor(pane, pc, stopped); len(waits) > 0 {
		var names, onYou []string
		for _, ag := range waits {
			if w := u.state.MoveWaitOf(&ag); w.Row == core.MoveWaitsOnYou {
				onYou = append(onYou, agentName(ag)+" (it waits for you: "+w.What+")")
				continue
			}
			names = append(names, agentName(ag))
		}
		var all []string
		if len(names) > 0 {
			all = append(all, strings.Join(capped(names, 3), ", ")+"'s turn")
		}
		all = append(all, onYou...)
		w.Foot = "Waits for " + strings.Join(all, ", ") + ": a worktree moves whole, so its files go once every agent in it stopped. Typing waits till then; Cancel stops it."
	}
	if pc.Waits != "" && !stopped {
		w.Foot = pc.Waits + " stopped answering. bento tries again, from where it stopped."
	}
	if host, down := u.moveLinkWaits(pane, pc, stopped); down {
		w.Foot = MoveLinkWords(host, agent)
	}
	if stopped {
		w.Title = core.MoveFailedTitle(agent, to, pc.Goes)
		if pc.Cancelled && pc.Goes {
			w.Title = core.MoveCancelledTitle(agent, to)
		}
		w.Foot = agent + " stays on " + u.state.MoveFrom(*pc) + " as it was, and takes typing again."
		switch {
		case pc.RunsAgain:
			w.Foot = core.MoveRunsAgainWords(agent, u.state.MoveFrom(*pc))
		case pc.Ended || pane.StartErrorStopped:
			w.Foot = core.MoveStoppedForFoot(agent)
		}
	}
	ag, held := u.state.AgentForPane(pane.ID)
	asleepRefused := held && ag.Asleep && u.state.WakeRefused(pane.ID) != ""
	if _, holds := u.state.ContinueHolds(pane.ID); !held || !holds || asleepRefused {
		w.Foot = strings.NewReplacer(" Typing waits till then.", "", " Typing waits till then;", "").Replace(w.Foot)
	}
	who := core.MoveAskedBy(agent, pc.ByHand(), pc.Goes)
	w.Sub = who
	if place != "" {
		w.Sub = "into " + pc.Name + " · " + who
	}
	return w
}

func (u *UI) MoveToast(gtx layout.Context, pane core.Pane) layout.Dimensions {
	pc, stopped := u.toastContinue(pane)
	w := u.MoveToastWords(pane)
	agentName := string(core.AgentClaude)
	if ag, ok := u.state.AgentForPane(pane.ID); ok && ag.Name != "" {
		agentName = ag.Name
	}
	began := pc.ClockSince()
	if u.moveShow == nil {
		u.moveShow = map[core.ID]*[2]widget.Clickable{}
	}
	show := u.moveShow[pane.ID]
	if show == nil {
		show = new([2]widget.Clickable)
		u.moveShow[pane.ID] = show
	}
	newAg, opened := u.state.AgentForPane(pc.Pane)
	opened = opened && !stopped
	if show[0].Clicked(gtx) && opened {
		u.sink.Push(core.FocusAgent{ID: newAg.ID})
	}
	if show[1].Clicked(gtx) && stopped {
		u.sink.Push(core.DismissContinueStopped{PaneID: pane.ID})
	}
	if u.moveWait == nil {
		u.moveWait = map[core.ID]*[3]widget.Clickable{}
	}
	wait := u.moveWait[pane.ID]
	if wait == nil {
		wait = new([3]widget.Clickable)
		u.moveWait[pane.ID] = wait
	}
	waitsFor := u.moveWaitsFor(pane, pc, stopped)
	if u.moveInterrupt == nil {
		u.moveInterrupt = map[core.ID]*widget.Clickable{}
	}
	interrupt := u.moveInterrupt[pane.ID]
	if interrupt == nil {
		interrupt = new(widget.Clickable)
		u.moveInterrupt[pane.ID] = interrupt
	}
	if len(waitsFor) > 0 && interrupt.Clicked(gtx) {
		for _, ag := range waitsFor {
			u.InterruptAgent(ag)
		}
	}
	waits := pc.Waits != "" && !stopped
	if waits && wait[0].Clicked(gtx) {
		u.sink.Push(core.TryRemEnvStartNow{PaneID: pane.ID})
	}
	if waits && wait[1].Clicked(gtx) {
		u.sink.Push(core.CancelRemEnvStart{PaneID: pane.ID})
	}
	if u.moveGoes == nil {
		u.moveGoes = map[core.ID]*[3]widget.Clickable{}
	}
	goes := u.moveGoes[pane.ID]
	if goes == nil {
		goes = new([3]widget.Clickable)
		u.moveGoes[pane.ID] = goes
	}
	_, linkDown := u.moveLinkWaits(pane, pc, stopped)
	cancels := !stopped && !waits && (u.state.MoveCancels(pane.ID) || pane.MoveStop != nil)
	nowState := u.moveNowState(pane, stopped)
	asks := nowState == core.MoveNowOwnerLost && pane.MoveStop != nil && pane.MoveStop.Watch != core.MoveWatching
	stops := nowState.Offers() || nowState == core.MoveNowOwnerSilent || asks
	if cancels && goes[0].Clicked(gtx) {
		u.sink.Push(core.CancelContinue{PaneID: pane.ID})
	}
	if stops && goes[1].Clicked(gtx) {
		u.sink.Push(core.StopForMove{PaneID: pane.ID})
	}
	if linkDown && pane.ContinueNext != nil && goes[2].Clicked(gtx) {
		u.sink.Push(core.TryMoveLink{PaneID: pane.ID})
	}
	mark := u.Spinner(theme.Accent)
	switch {
	case stopped && pc.Cancelled:
		mark = uiview.SbIcon(u.SbIcons().Cross, theme.TextDim, 18)
	case stopped:
		mark = uiview.SbIcon(u.SbIcons().Cross, settingsview.SbRed(), 18)
	case nowState == core.MoveNowOwnerSilent:
		mark = kit.WaitsDot
	}
	children := []layout.FlexChild{
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min = image.Pt(gtx.Dp(18), gtx.Dp(18))
					return layout.Center.Layout(gtx, mark)
				}),
				kit.Hspace(10),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					l := u.Label(theme.FontUIBold, theme.TextSizeTitle, theme.Text, w.Title)
					l.MaxLines = 2
					return kit.LabelledBox("move-toast-title", l.Layout)(gtx)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if began.IsZero() || stopped {
						return layout.Dimensions{}
					}
					return kit.LabelledBox("move-toast-clock", u.Label(theme.Digits(theme.FontUI), theme.TextSize, theme.Text, settingsview.ClockText(gtx.Now.Sub(began))).Layout)(gtx)
				}),
			)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 28, Top: 2, Bottom: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				l := u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, w.Sub)
				l.MaxLines, l.LineHeightScale = 2, theme.Leading
				return kit.LabelledBox("move-toast-sub", l.Layout)(gtx)
			})
		}),
	}
	steps := pc.Steps
	if nowState == core.MoveNowHeld {
		steps = append(slices.Clone(steps), core.StartStep{Name: core.MoveStopStep(agentName)})
	}
	for i, st := range steps {
		if st.State == core.StepNow && core.IsMoveStopStep(st.Name) {
			st = u.moveStopStepSays(st, pane, nowState, agentName)
		}
		if st.State == core.StepDone {
			st.Name = barStepName(st.Name, agentName)
		}
		if i == len(steps)-1 && !core.IsMoveStopStep(st.Name) {
			st = u.startStepCounted(st, pc.Pane)
		}
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Bottom: 6}.Layout(gtx, u.StartStepRow(st, agentName, nil))
		}))
	}
	children = append(children,
		kit.Vspace(4),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			l := u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, w.Foot)
			l.MaxLines, l.LineHeightScale = 0, theme.Leading
			return kit.LabelledBox("move-toast-foot", l.Layout)(gtx)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if len(waitsFor) == 0 {
				return layout.Dimensions{}
			}
			return toastButtons(gtx, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = 0
				label := "Interrupt " + cmpOr(waitsFor[0].Name, string(core.AgentClaude))
				if len(waitsFor) > 1 {
					label = "Interrupt Them"
				}
				return u.BalloonButton(gtx, interrupt, "interrupt", "move-toast-interrupt", label, false)
			})
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if !waits {
				return layout.Dimensions{}
			}
			return toastButtons(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.X = 0
						return u.BalloonButton(gtx, &wait[0], "try-now", "move-toast-try-now", "Try Now", false)
					}),
					kit.Hspace(8),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.X = 0
						return u.BalloonButton(gtx, &wait[1], "cancel", "move-toast-cancel", "Cancel", false)
					}),
				)
			})
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			var btns []layout.FlexChild
			add := func(c *widget.Clickable, id, label string) {
				if len(btns) > 0 {
					btns = append(btns, kit.Hspace(8))
				}
				btns = append(btns, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = 0
					return u.BalloonButton(gtx, c, id, id, label, false)
				}))
			}
			if nowState == core.MoveNowOwnerSilent {
				add(&goes[1], "move-toast-stop-again", "Try Again")
			}
			if asks {
				btns = append(btns, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = 0
					return u.BalloonButton(gtx, &goes[1], "move", "move-toast-stop-move", "Move", true)
				}))
			}
			if cancels {
				add(&goes[0], "move-toast-move-cancel", "Cancel")
			}
			if nowState.Offers() {
				add(&goes[1], "move-toast-stop", MoveStopLabel(agentName))
			}
			if linkDown && pane.ContinueNext != nil {
				add(&goes[2], "move-toast-link-try", "Try Now")
			}
			if len(btns) == 0 {
				return layout.Dimensions{}
			}
			return toastButtons(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal}.Layout(gtx, btns...)
			})
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if !asks {
				return layout.Dimensions{}
			}
			return layout.Inset{Top: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				l := u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, core.MoveStopGoesOnWords(agentName))
				l.MaxLines, l.LineHeightScale = 0, theme.Leading
				return kit.LabelledBox("move-toast-stop-move-line", l.Layout)(gtx)
			})
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if !opened && !stopped {
				return layout.Dimensions{}
			}
			id, label, primary, click, bid := "move-toast-show", "Show Tab", false, &show[0], "show"
			switch {
			case stopped:
				id, label, click, bid = "move-toast-close", "Close", &show[1], "close"
			case u.grantWaits(newAg.PaneID):
				id, label, primary = "move-toast-question", "Show the Question", true
			}
			return toastButtons(gtx, func(gtx layout.Context) layout.Dimensions {
				if !stopped || pc.Cancelled {
					return u.BalloonButton(gtx, click, bid, id, label, primary)
				}
				fl := core.FeedbackFailure{Kind: core.FailureMove, Sentence: w.Title, Output: w.Foot}
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.FeedbackAbout(gtx, "move:"+string(pane.ID), fl) }),
					kit.Hspace(8),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.BalloonButton(gtx, click, bid, id, label, primary)
					}),
				)
			})
		}),
	)
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func toastButtons(gtx layout.Context, buttons layout.Widget) layout.Dimensions {
	return layout.Inset{Top: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return layout.E.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min = image.Point{}
			return buttons(gtx)
		})
	})
}

func (u *UI) startStepCounted(st core.StartStep, newPane core.ID) core.StartStep {
	if st.State != core.StepNow || st.Total > 0 || st.Size > 0 || newPane == "" || !strings.HasPrefix(st.Name, "Start ") {
		return st
	}
	_, _, p, ok := u.state.Pane(newPane)
	if !ok {
		return st
	}
	steps := settingsview.StartSteps(p)
	done := 0
	for _, s := range steps {
		if s.State == core.StepDone || s.State == core.StepNotHere {
			done++
		}
	}
	if len(steps) > 1 {
		st.Done, st.Total = done, len(steps)
	}
	return st
}

func (u *UI) grantWaits(pane core.ID) bool {
	_, _, p, ok := u.state.Pane(pane)
	return ok && p.Sandbox.Phase == core.PhaseNeedsGrant
}

func (u *UI) toastContinue(pane core.Pane) (pc *core.PendingContinue, stopped bool) {
	if u.state.MoveOnToast(pane.ID) {
		if c, ok := u.state.MoveUnderway(pane.ID); ok {
			return &c, false
		}
	}
	return pane.ContinueStopped, true
}

func (u *UI) moveNowState(pane core.Pane, stopped bool) core.MoveNowState {
	if stopped {
		return core.MoveNowNone
	}
	st := u.state.MoveNowStateOf(pane.ID, u.now)
	switch st {
	case core.MoveNowStopping:
		if pc, ok := u.state.MoveUnderway(pane.ID); ok {
			u.WakeAt(pc.NowSince.Add(core.MoveNowAfter))
		}
	case core.MoveNowNone, core.MoveNowHeld:
	default:
		u.WakeAt(u.now.Add(time.Second))
	}
	return st
}

func (u *UI) moveStopStepSays(st core.StartStep, pane core.Pane, state core.MoveNowState, agent string) core.StartStep {
	place := u.state.MoveStopPlace(pane.ID)
	switch state {
	case core.MoveNowNoEsc:
		st.Detail, st.Waits = core.MoveEscNotSentWords(agent, pane.MoveNoEscWhy), nil
	case core.MoveNowBackground:
		ag, _ := u.state.AgentForPane(pane.ID)
		st.Detail, st.Waits = core.MoveBackgroundWords(ag.Subagents), nil
	case core.MoveNowNotStopped:
		st.Detail, st.Waits = core.MoveNotStoppedWords, nil
	case core.MoveNowEnding:
		st.Detail = "ending its program"
		if st.Name == core.MoveEndStep(agent) {
			st.Detail = ""
		}
		st.Waits = []core.StepWait{{What: place + " is ending " + agent + "'s program", Who: place, Since: pane.MoveStop.Since}}
	case core.MoveNowOwnerSilent:
		st.Detail, st.Waits = core.MoveStopSays(place, agent, pane.MoveStop.Failed), nil
		st.State, st.Took = core.StepFailed, 0
	case core.MoveNowStopHeld:
		st.Detail = "waits for bento's read before it stops " + agent
		st.Waits = []core.StepWait{{What: core.MoveStopHeldWords(agent, pane.MoveStop.Held), Who: "bento", Since: pane.MoveStop.Since}}
	case core.MoveNowOwnerLost:
		st.Detail, st.Waits = core.MoveStopLostDetail(place, agent, pane.MoveStop.Watch), nil
	}
	return st
}

func (u *UI) moveLinkWaits(pane core.Pane, pc *core.PendingContinue, stopped bool) (string, bool) {
	if stopped || pc == nil || pc.Starting || !pane.RemEnvLinkDown {
		return "", false
	}
	_, wt, _, _ := u.state.Pane(pane.ID)
	return u.state.PlaceName(wt.RemEnv), true
}

func (u *UI) moveWaitsFor(pane core.Pane, pc *core.PendingContinue, stopped bool) []core.Agent {
	if stopped || pc == nil || !pc.Moves || pc.Along != "" || pc.Pane != "" {
		return nil
	}
	var out []core.Agent
	for _, ag := range u.state.Agents {
		if _, _, p, ok := u.state.Pane(ag.PaneID); ok && p.ContinueNext != nil && p.ContinueNext.Along == pane.ID && !p.ContinueNext.Starting {
			out = append(out, ag)
		}
	}
	return out
}
