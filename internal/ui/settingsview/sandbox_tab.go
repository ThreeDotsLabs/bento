package settingsview

import (
	"fmt"
	"image"
	"io"
	"strconv"
	"strings"
	"time"

	"gioui.org/io/clipboard"
	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/detect"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (u *SettingsView) SandboxTabOf(pane core.ID) *uiview.SandboxTab {
	if u.SbTabs == nil {
		u.SbTabs = map[core.ID]*uiview.SandboxTab{}
	}
	t, ok := u.SbTabs[pane]
	if !ok {
		t = &uiview.SandboxTab{}
		t.LogList.Axis = layout.Vertical
		u.SbTabs[pane] = t
	}
	return t
}

func (u *SettingsView) paneSandbox(sp core.Space, p core.Pane) core.Sandbox {
	return sandbox.ForPane(sp, p, u.State().Sandboxing.UsualNetwork)
}

func (u *SettingsView) PaneRuns(pane core.Pane) (r uiview.PaneRun) {
	ps := pane.Sandbox
	sp, wt, p, ok := u.State().Pane(pane.ID)
	if !ok {
		return r
	}
	r.Sp, r.Wt, r.Sb = sp, wt, u.paneSandbox(sp, p)
	if !r.Sb.On() && !ps.Unsandboxed {
		r.Shown = ps.SkipsPermissions
		return r
	}
	if !ps.Unsandboxed && ps.Phase != core.PhaseRunning {
		return r
	}
	r.Picked, r.Shown = sandbox.PickedByPane(sp, p), true
	return r
}

func (u *SettingsView) SandboxBar(gtx layout.Context, pane core.Pane, r *uiview.PaneRun) uiview.SlotView {
	sp, sb := r.Sp, r.Sb
	st := u.SandboxTabOf(pane.ID)
	if st.Chip.Clicked(gtx) {
		u.OpenAgentInfo(pane.ID)
	}
	name, amber, facts := uiview.SandboxName(pane, r)
	if acc, ok := u.tabAccount(pane.ID); ok {
		name += " · " + acc.Name
	}
	v := uiview.SlotView{
		Strip: "sandbox:" + string(pane.ID), Accent: theme.BorderLight,
		Icon: u.SbIcons().Types[sb.Type], IconInk: theme.TextDim,
		TextID: "sandbox-chip:" + string(pane.ID), Text: name, Ink: theme.Text, Note: facts,
	}
	if amber {
		v.Accent, v.IconInk, v.Ink = uiview.SbAmber(), uiview.SbAmber(), uiview.SbAmber()
	}
	if len(pane.Sandbox.Amber) > 0 {
		v.NoteInk = uiview.SbAmber()
	}
	v.Press, v.Opened = &st.Chip, u.InfoShownFor(pane.ID)
	if state := u.PaneNotRunning(pane); state != "" {
		v.Note = uiview.JoinNonEmpty(" · ", state, v.Note)
	}
	if !sb.On() && !pane.Sandbox.Unsandboxed {
		v.Icon = u.SbIcons().Types[core.SandboxNone]
		v.Actions = []uiview.StripAction{{Id: "btn:sandbox-settings", Label: "Space Settings…", Do: func() { u.OpenSpaceSettingsOn(sp, uiview.SpaceTabSandbox) }}}
	}
	return v
}

func (u *SettingsView) NetworkBar(pane core.Pane, r *uiview.PaneRun) uiview.SlotView {
	sp, ps := r.Sp, pane.Sandbox
	text, allow, open := uiview.BlockedOffer(sp, ps)
	v := uiview.SlotView{Strip: "network:" + string(pane.ID), Accent: uiview.SbAmber(), TextID: "sandbox-blocked:" + string(ps.Type), Text: text, Ink: theme.Text}
	if b, ok := pane.BlockOf(core.BlockAddress); ok && b.Told {
		if ag, ok := u.State().AgentForPane(pane.ID); ok {
			v.Note = ToldWords(pane, b, ag, true)
		}
	}
	if allow != "" {
		v.Actions = append(v.Actions, uiview.StripAction{Id: "btn:blocked-allow", Label: "Allow " + allow + " for This Space",
			Tip: "Agents of " + sp.Name + " reach " + allow + " from their sandbox, nothing else on your network or Mac; from each tab's next start, until you take it back in " + sp.Name + " Settings › Sandbox.",
			Do:  func() { u.Sink().Push(core.LoosenSpaceNetwork{SpaceID: sp.ID, Allow: allow}) }})
	}
	if open {
		v.Actions = append(v.Actions, uiview.StripAction{Id: "btn:blocked-open", Label: "Switch This Space to Open",
			Tip: "Agents of " + sp.Name + " reach any host: services on your Mac and on your network; from each tab's next start, until you switch it back in " + sp.Name + " Settings › Sandbox › Network.",
			Do:  func() { u.Sink().Push(core.LoosenSpaceNetwork{SpaceID: sp.ID}) }})
	}
	if len(v.Actions) == 0 {
		if ag, ok := u.State().AgentForPane(pane.ID); ok {
			if act, ok := u.RestartLacksAction(pane, ag); ok {
				v.Actions = append(v.Actions, act)
			}
		}
	}
	return v
}

func (u *SettingsView) WithNetworkShut(gtx layout.Context, v uiview.SlotView, pane core.Pane) uiview.SlotView {
	c, id := u.BlockShut(pane.ID, "network")
	if c.Clicked(gtx) && !u.AskDeafFor(pane.ID, gtx.Now) {
		u.NoteNetworkShut(pane.ID, uiview.BlockedTotal(pane))
	}
	v.Shut, v.ShutID = c, id
	return v
}

func (u *SettingsView) SandboxState(gtx layout.Context, pane core.Pane) layout.Dimensions {
	return u.sandboxState(gtx, pane, false)
}

func (u *SettingsView) StartToast(gtx layout.Context, pane core.Pane) layout.Dimensions {
	return u.sandboxState(gtx, pane, true)
}

func (u *SettingsView) sandboxState(gtx layout.Context, pane core.Pane, panel bool) layout.Dimensions {
	ps := pane.Sandbox
	st := u.SandboxTabOf(pane.ID)
	sp, wt, _, _ := u.State().Pane(pane.ID)
	agentPane := pane.Kind == core.PaneAgent
	if st.Anyway.Clicked(gtx) && agentPane {
		u.Sink().Push(core.StartUnsandboxedOnce{PaneID: pane.ID})
	}
	if st.Retry.Clicked(gtx) {
		u.Sink().Push(core.RestartPane{PaneID: pane.ID})
	}
	if st.Engine.Clicked(gtx) && u.Sandbox() != nil {
		u.Sandbox().OpenEngine(ps.EngineDown)
	}
	if st.Disk.Cont.Clicked(gtx) && u.Sandbox() != nil {
		u.Sandbox().ContinueVMFull(pane.ID)
	}
	atImage := failedAtImage(ps)
	if st.Settings.Clicked(gtx) {
		switch {
		case atImage:
			u.OpenSpaceSettingsOn(sp, uiview.SpaceTabImage)
		case ps.Phase == core.PhaseNeedsGrant:
			u.OpenSpaceSettingsOn(sp, uiview.SpaceTabScripts)
		default:
			u.OpenSpaceSettingsOn(sp, uiview.SpaceTabSandbox)
		}
	}
	if st.Info.Clicked(gtx) {
		u.OpenAgentInfo(pane.ID)
	}
	if st.ShowLog.Clicked(gtx) {
		st.LogOpen = !st.LogOpen
	}
	if st.Cancel.Clicked(gtx) {
		u.Sink().Push(core.CancelSandboxStart{PaneID: pane.ID})
	}
	if st.StartNow.Clicked(gtx) && pane.Starting.Waiting() {
		u.Sink().Push(core.StartNow{PaneID: pane.ID})
	}
	refused := u.State().PaneScriptsRefused(pane.ID)
	var buttons []layout.FlexChild
	add := func(c *widget.Clickable, id, label string, primary bool) {
		buttons = append(buttons, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Right: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.Button(gtx, c, id, label, primary)
			})
		}))
	}
	logButton := func() {
		if ps.Log != "" {
			add(&st.ShowLog, "btn:sandbox-log", map[bool]string{false: "Show the Whole Log", true: "Hide the Log"}[st.LogOpen], false)
		}
	}
	var children []layout.FlexChild
	switch {
	case ps.Phase == core.PhaseNeedsGrant:
		return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(760))
			return layout.UniformInset(24).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, u.sandboxAskChild(pane, sp, refused))
			})
		})
	case ps.Phase == core.PhaseBlocked:
		children = u.startHeader(pane, sp, wt, ps)
		if ps.VMDiskFull {
			children = append(children, u.vmDiskFix(gtx, &st.Disk, sp, pane)...)
		}
		if ps.EngineDown != "" && detect.App(ps.EngineDown) != "" {
			add(&st.Engine, "btn:sandbox-open-engine", "Start "+ps.EngineDown, true)
		}
		add(&st.Retry, "btn:sandbox-retry", "Try Again", ps.EngineDown == "" && !ps.VMDiskFull)
		if ps.VMDiskEarly {
			add(&st.Disk.Cont, "btn:vm-continue-full", "Continue Anyway", false)
		}
		logButton()
		if atImage {
			add(&st.Settings, "btn:sandbox-open-image", "Open Image and Tools", false)
		} else {
			add(&st.Settings, "btn:sandbox-settings", "Space Settings…", false)
		}
		if agentPane {
			add(&st.Info, "btn:start-get-info:"+string(pane.ID), strings.TrimSpace("Get Info  "+u.Hint(keymap.AgentInfo)), false)
		}
		buttons = append(buttons, layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return layout.Dimensions{Size: image.Pt(gtx.Constraints.Min.X, 0)}
		}))
		if agentPane {
			add(&st.Anyway, "btn:sandbox-start-anyway", "Start Without a Sandbox, This Once", false)
		}
	default:
		children = u.startHeader(pane, sp, wt, ps)
		if pane.Starting.WaitsItsTurn() {
			add(&st.StartNow, "btn:start-now", "Start Now", true)
		}
		logButton()
		if ps.Phase == core.PhasePreparing || ps.Phase == core.PhaseBuilding {
			add(&st.Cancel, "btn:sandbox-cancel", "Cancel", false)
		}
	}
	children = append(children, kit.Vspace(14), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, buttons...)
	}))
	if st.LogOpen && ps.Log != "" {
		children = append(children, kit.Vspace(10), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.Y = gtx.Dp(300)
			lines := strings.Split(ps.Log, "\n")
			return u.Lines(gtx, &st.LogList, len(lines), func(gtx layout.Context, i int) layout.Dimensions {
				return u.Label(theme.FontMono, theme.TextSizeSmall, theme.TextDim, lines[i]).Layout(gtx)
			})
		}))
	}
	inset := layout.UniformInset(24)
	if panel {
		inset = layout.Inset{Top: 16, Bottom: 14, Left: 18, Right: 18}
	}
	body := func(gtx layout.Context) layout.Dimensions {
		return inset.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
		})
	}
	if panel {
		return body(gtx)
	}
	return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(760))
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return body(gtx)
	})
}

func (u *SettingsView) startHeader(pane core.Pane, sp core.Space, wt core.Worktree, ps core.PaneSandbox) []layout.FlexChild {
	blocked := ps.Phase == core.PhaseBlocked
	agentName := u.StartAgentName(pane)
	title := "Starting " + agentName
	switch {
	case pane.Starting.Active() && pane.Starting.Wake:
		title = "Waking " + agentName
	case pane.Starting.Active() && pane.Starting.Resume:
		title = "Resuming " + agentName
	}
	if uiview.PaneSandboxed(pane) {
		title += " in " + ps.Type.Name()
	}
	steps := StartSteps(pane)
	began := startBegan(pane)
	colour := theme.Text
	raw := ""
	if blocked {
		title, colour = ps.Problem, SbRed()
		if head, ok := failedHeadline(ps.Steps, agentName); ok {
			title, raw = head, ps.Problem
		}
	}
	sub := sp.Name + " · " + wt.DisplayName()
	if blocked {
		sub = "bento never falls back to no sandbox by itself."
		if !ps.Began.IsZero() {
			if last := lastEnd(ps); !last.IsZero() {
				sub = "after " + ClockText(last.Sub(ps.Began)) + " · " + sub
			}
		}
	} else if t := typicalTotal(steps); t > 0 {
		sub += " · usually ready in about " + durationText(t)
	}
	if !blocked && pane.Starting.Active() && pane.Starting.Wake {
		sub += " · you can type once it's up"
	}
	out := []layout.FlexChild{
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if blocked {
						return uiview.SbIcon(u.SbIcons().Cross, SbRed(), 18)(gtx)
					}
					return u.Spinner(theme.Accent)(gtx)
				}),
				kit.Hspace(10),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					l := u.Label(theme.FontUIBold, theme.TextSizeTitle, colour, title)
					l.MaxLines = 0
					return u.Area("sandbox-state:"+string(pane.ID), l.Layout)(gtx)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if blocked || began.IsZero() {
						return layout.Dimensions{}
					}
					return kit.LabelledBox("start-clock:"+string(pane.ID), u.Label(theme.FontMono, theme.TextSize, theme.Text, ClockText(gtx.Now.Sub(began))).Layout)(gtx)
				}),
			)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if raw == "" {
				return layout.Dimensions{}
			}
			return layout.Inset{Left: 28, Top: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				l := u.Label(theme.FontMono, theme.TextSizeSmall, theme.TextDim, raw)
				l.MaxLines = 3
				return u.Area("sandbox-problem:"+string(pane.ID), l.Layout)(gtx)
			})
		}),
		kit.Vspace(4),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 28}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, sub)
				l.MaxLines = 0
				return l.Layout(gtx)
			})
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if pane.NoEffort == "" || blocked {
				return layout.Dimensions{}
			}
			return layout.Inset{Left: 28, Top: 4}.Layout(gtx, kit.LabelledBox("start-no-effort:"+string(pane.ID),
				u.Label(theme.FontUI, theme.TextSizeSmall, theme.CheckPending, "this claude has no --effort; update it to use effort").Layout))
		}),
		kit.Vspace(10),
	}
	for _, step := range steps {
		var running []core.RunningLine
		if step.State == core.StepNow && runsUnder(step.Name) {
			running = pane.Starting.Running
		}
		out = append(out, layout.Rigid(u.StartStepRow(step, agentName, running)))
	}
	switch {
	case pane.Started != nil && blocked:
		key := "start:" + string(pane.ID)
		out = append(out, kit.Vspace(8), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 28}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.CommandHeader(gtx, key, agentName+" started with exactly this", pane.Started)
					}),
					kit.Vspace(4),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.CommandLines(gtx, key, sp, pane.Started, 320)
					}),
				)
			})
		}))
	case pane.Started != nil && pane.Kind == core.PaneAgent:
		out = append(out, kit.Vspace(6), layout.Rigid(u.startCommandLine(pane)))
	}
	return out
}

func (u *SettingsView) startCommandLine(pane core.Pane) layout.Widget {
	st := u.SandboxTabOf(pane.ID)
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: 28}.Layout(gtx, kit.LabelledBox("start-command:"+string(pane.ID), func(gtx layout.Context) layout.Dimensions {
			children := []layout.FlexChild{
				layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, CommandSummary(pane)+" · ").Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.Link(gtx, &st.Info, "btn:start-get-info:"+string(pane.ID), "Get Info")
				}),
			}
			if h := u.Hint(keymap.AgentInfo); h != "" {
				children = append(children, kit.Hspace(theme.PadSmall), layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, h).Layout))
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx, children...)
		}))
	}
}

func StartSteps(pane core.Pane) []core.StartStep {
	out := make([]core.StartStep, 0, len(pane.Starting.Steps)+len(pane.Sandbox.Steps))
	for _, s := range pane.Starting.Steps {
		if s.Name == core.StepWaiting && pane.Starting.Held {
			out = append(out, s)
		}
	}
	out = append(out, pane.Sandbox.Steps...)
	out = withMCPStep(pane, out)
	for _, s := range pane.Starting.Steps {
		if s.Name != core.StepWaiting {
			out = append(out, s)
		}
	}
	return out
}

func startBegan(pane core.Pane) time.Time {
	if pane.Starting.Active() {
		return pane.Starting.Began
	}
	return pane.Sandbox.Began
}

func runsUnder(name string) bool {
	switch name {
	case core.StepClaudeStarting, core.StepOpening, core.StepFirstScreen:
		return true
	}
	return false
}

func (u *SettingsView) StartAgentName(pane core.Pane) string {
	if pane.Kind == core.PaneAgent {
		if ag, ok := u.State().AgentForPane(pane.ID); ok && ag.Name != "" {
			return ag.Name
		}
	}
	return startWhat(pane)
}

const slowerThanUsual = 3

func (u *SettingsView) StartStepRow(step core.StartStep, agentName string, running []core.RunningLine) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		state := string(step.State)
		if state == "" {
			state = "todo"
		}
		nameColour, font := theme.Text, theme.FontUI
		var mark layout.Widget
		var clock string
		switch step.State {
		case core.StepDone:
			mark = uiview.SbIcon(u.SbIcons().Check, uiview.SbGreen(), 14)
			if step.Took >= 50*time.Millisecond {
				clock = durationText(step.Took)
			}
		case core.StepNow:
			mark, font = u.Spinner(theme.Accent), theme.FontUIBold
			clock = ClockText(gtx.Now.Sub(step.Began))
		case core.StepFailed:
			mark, nameColour, font = uiview.SbIcon(u.SbIcons().Cross, SbRed(), 14), SbRed(), theme.FontUIBold
			clock = durationText(step.Took)
		default:
			mark, nameColour = u.hollowMark, theme.TextDim
			if step.Typical > 0 {
				clock = "usually " + durationText(step.Typical)
			}
		}
		detail := step.Detail
		if detail == "" && (step.Name == core.StepOpening || step.Name == core.StepFirstScreen) {
			detail = "until " + agentDisplay(agentName) + " draws"
		}
		if step.Total > 0 {
			detail = strings.TrimSpace(detail + fmt.Sprintf(" · step %d of %d", step.Done, step.Total))
			detail = strings.TrimPrefix(detail, "· ")
		}
		return kit.LabelledBox("start-step:"+step.Name+":"+state, func(gtx layout.Context) layout.Dimensions {
			rows := []layout.FlexChild{
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return layout.Inset{Right: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								gtx.Constraints.Min = image.Pt(gtx.Dp(18), gtx.Dp(18))
								return layout.Center.Layout(gtx, mark)
							})
						}),
						layout.Rigid(u.Label(font, theme.TextSize, nameColour, startStepName(step.Name, agentName)).Layout),
						kit.Hspace(8),
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							return u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, detail).Layout(gtx)
						}),
						layout.Rigid(u.Label(theme.FontMono, theme.TextSizeSmall, theme.TextDim, clock).Layout),
					)
				}),
			}
			if step.State == core.StepNow && step.Total > 0 {
				rows = append(rows, kit.Vspace(6), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: 28}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return progressBar(gtx, float32(step.Done)/float32(step.Total), 260)
					})
				}))
			}
			if step.Output != "" && (step.State == core.StepNow || step.State == core.StepFailed) {
				rows = append(rows, kit.Vspace(4), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: 28}.Layout(gtx, kit.LabelledBox("start-step-output:"+step.Name, u.Label(theme.FontMono, theme.TextSizeSmall, theme.TextDim, step.Output).Layout))
				}))
			}
			if step.State == core.StepNow && len(running) > 0 {
				rows = append(rows, kit.Vspace(6), layout.Rigid(u.runningBox(running)))
			}
			if step.State == core.StepNow && step.Typical > 0 && gtx.Now.Sub(step.Began) > slowerThanUsual*step.Typical {
				slow := "Slower than usual: usually " + durationText(step.Typical) + "."
				rows = append(rows, kit.Vspace(4), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: 28}.Layout(gtx, kit.LabelledBox("start-step-slow:"+step.Name, u.Label(theme.FontUI, theme.TextSizeSmall, uiview.SbAmber(), slow).Layout))
				}))
			}
			return layout.Inset{Top: 4, Bottom: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
			})
		})(gtx)
	}
}

func (u *SettingsView) runningBox(lines []core.RunningLine) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: 28}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Background{}.Layout(gtx,
				func(gtx layout.Context) layout.Dimensions {
					kit.FillRoundRect(gtx, gtx.Constraints.Min, theme.Surface, gtx.Dp(5))
					return layout.Dimensions{Size: gtx.Constraints.Min}
				},
				func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: 10, Right: 10, Top: 6, Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						rows := make([]layout.FlexChild, 0, len(lines))
						for _, l := range lines {
							clock := ""
							if !l.Since.IsZero() {
								clock = ClockText(gtx.Now.Sub(l.Since))
							}
							rows = append(rows, layout.Rigid(kit.LabelledBox("start-running:"+l.Command, func(gtx layout.Context) layout.Dimensions {
								return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
									layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
										lb := u.Label(theme.FontMono, theme.TextSizeSmall, theme.Text, l.Command)
										lb.MaxLines = 1
										return lb.Layout(gtx)
									}),
									kit.Hspace(12),
									layout.Rigid(u.Label(theme.FontMono, theme.TextSizeSmall, theme.TextDim, clock).Layout),
								)
							})))
						}
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
					})
				},
			)
		})
	}
}

func startWhat(p core.Pane) string {
	switch {
	case p.Kind == core.PaneAgent:
		return "claude"
	case p.Kind == core.PaneTask:
		return "the commit"
	}
	return "a shell"
}

func stepName(name string) string {
	switch name {
	case "Services":
		return "Services on your Mac"
	case "Profile":
		return "The Mac sandbox's rules"
	case "Git":
		return "Worktree"
	case "Tools":
		return "The space's tools"
	case core.StepWaiting:
		return "Waiting for its turn"
	}
	return name
}

func failedHeadline(steps []core.StartStep, agentName string) (string, bool) {
	for _, st := range steps {
		if st.State != core.StepFailed {
			continue
		}
		var head string
		switch st.Name {
		case "Image":
			head = "The image isn't ready"
			if st.Total > 0 {
				head = "The image didn't build"
			}
		case "Services":
			head = "The services on your Mac didn't start"
		case "Tools":
			head = "The space's tools aren't ready"
		case core.StepContainerStarting:
			head = "The container didn't start"
		case core.StepClaudeStarting:
			head = agentDisplay(agentName) + " didn't start"
		default:
			head = startStepName(st.Name, agentName) + " failed"
		}
		if st.Total > 0 {
			head += fmt.Sprintf(": step %d of %d failed", st.Done, st.Total)
		}
		return head, true
	}
	return "", false
}

func startStepName(name, agentName string) string {
	if name == core.StepClaudeStarting {
		return agentDisplay(agentName) + " starting"
	}
	return stepName(name)
}

func agentDisplay(agentName string) string {
	return core.AgentKindOfName(agentName).Display()
}

func typicalTotal(steps []core.StartStep) time.Duration {
	var t time.Duration
	for _, s := range steps {
		if s.Name == "Approvals" || s.Name == core.StepWaiting {
			continue
		}
		if s.Typical <= 0 {
			return 0
		}
		t += s.Typical
	}
	return t
}

func lastEnd(ps core.PaneSandbox) time.Time {
	var t time.Time
	for _, s := range ps.Steps {
		if s.State == core.StepDone || s.State == core.StepFailed {
			if e := s.Began.Add(s.Took); !s.Began.IsZero() && e.After(t) {
				t = e
			}
		}
	}
	return t
}

func ClockText(d time.Duration) string {
	d = max(d, 0).Truncate(time.Second)
	h, m, s := int(d.Hours()), int(d.Minutes())%60, int(d.Seconds())%60
	if h > 0 {
		return fmt.Sprintf("%d:%02d:%02d", h, m, s)
	}
	return fmt.Sprintf("%d:%02d", m, s)
}

func durationText(d time.Duration) string {
	switch {
	case d < time.Minute:
		return strconv.FormatFloat(max(d, 0).Seconds(), 'f', 1, 64) + " s"
	default:
		return ClockText(d)
	}
}

func countWord(n int) string {
	words := []string{"none", "one", "two", "three", "four", "five", "six", "seven", "eight", "nine", "ten"}
	if n >= 0 && n < len(words) {
		return words[n]
	}
	return strconv.Itoa(n)
}

func (u *SettingsView) hollowMark(gtx layout.Context) layout.Dimensions {
	d := gtx.Dp(12)
	u.Strokes.Ellipse(gtx, image.Pt(d, d), float32(gtx.Dp(1.5)), theme.TextFaint)
	return layout.Dimensions{Size: image.Pt(d, d)}
}

func progressBar(gtx layout.Context, frac float32, width unit.Dp) layout.Dimensions {
	w, h := gtx.Dp(width), gtx.Dp(4)
	r := h / 2
	kit.FillRoundRectAt(gtx, image.Rect(0, 0, w, h), theme.Border, r)
	fill := int(float32(w) * min(max(frac, 0), 1))
	kit.FillRoundRectAt(gtx, image.Rect(0, 0, fill, h), theme.Accent, r)
	return layout.Dimensions{Size: image.Pt(w, h)}
}

func (u *SettingsView) Lines(gtx layout.Context, l *widget.List, n int, row layout.ListElement) layout.Dimensions {
	l.Axis = layout.Vertical
	return u.MaterialList(gtx, l, n, row)
}

func (u *SettingsView) OpenSandboxPlan(spaceID, worktreeID core.ID) {
	text := "Start an agent in this worktree to see the exact container bento asks for."
	if u.Sandbox() != nil {
		if t := u.Sandbox().SandboxPlanText(spaceID, worktreeID); t != "" {
			text = t
		}
	}
	u.SetDialog(u.NewDialog(uiview.DialogSandboxPlan, spaceID))
	u.ShownDialog().SetPlanText(text)
}

func (u *SettingsView) SandboxPlanBody(gtx layout.Context) layout.Dimensions {
	d := u.ShownDialog()
	if d.CopyPlan().Clicked(gtx) {
		gtx.Execute(clipboard.WriteCmd{Type: "text/plain", Data: io.NopCloser(strings.NewReader(d.PlanText()))})
	}
	lines := strings.Split(strings.TrimRight(d.PlanText(), "\n"), "\n")
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.Y = min(gtx.Constraints.Max.Y-gtx.Dp(140), gtx.Dp(520))
			return u.Lines(gtx, d.SandboxList(), len(lines), func(gtx layout.Context, i int) layout.Dimensions {
				return u.Label(theme.FontMono, theme.TextSizeSmall, theme.Text, lines[i]).Layout(gtx)
			})
		}),
		kit.Vspace(10),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.Button(gtx, d.CopyPlan(), "btn:sandbox-plan-copy", "Copy", false)
		}),
	)
}

func MemoryText(mb int) string {
	if mb >= 1024 && mb%1024 == 0 {
		return strconv.Itoa(mb/1024) + " GB"
	}
	if mb >= 1024 {
		return strconv.FormatFloat(float64(mb)/1024, 'f', 1, 64) + " GB"
	}
	return strconv.Itoa(mb) + " MB"
}

func (u *SettingsView) TabStartNote(gtx layout.Context, tab core.Tab) layout.Dimensions {
	if len(tab.Panes) == 0 {
		return layout.Dimensions{}
	}
	pane := tab.Active()
	ps := pane.Sandbox
	var text string
	colour := theme.TextDim
	switch {
	case uiview.StartActive(pane):
		st := pane.Starting
		if !st.Wake && !uiview.PaneSandboxed(pane) && gtx.Now.Before(st.Began.Add(uiview.StartQuietFor)) {
			u.WakeAt(st.Began.Add(uiview.StartQuietFor))
			return layout.Dimensions{}
		}
		text = "Starting"
		switch {
		case st.Wake:
			text = "Waking up"
		case st.WaitsItsTurn():
			text = "Waiting"
		case st.Resume:
			text = "Resuming"
		}
		kit.Tick(gtx, time.Second, 60)
		text += " · " + ClockText(gtx.Now.Sub(st.Began))
	case ps.Phase == core.PhasePreparing || ps.Phase == core.PhaseBuilding:
		text = "Starting"
		if !ps.Began.IsZero() {
			kit.Tick(gtx, time.Second, 60)
			text += " · " + ClockText(gtx.Now.Sub(ps.Began))
		}
	case ps.Phase == core.PhaseNeedsGrant:
		text, colour = "Waits for your answer", uiview.SbAmber()
	case ps.Phase == core.PhaseBlocked:
		text, colour = "Didn't start", SbRed()
	default:
		return layout.Dimensions{}
	}
	return layout.Inset{Left: 6}.Layout(gtx, kit.LabelledBox("tab-starting:"+string(pane.ID), u.Label(theme.FontUI, theme.TextSizeSmall, colour, text).Layout))
}

func (u *SettingsView) tabAccount(paneID core.ID) (core.Account, bool) {
	ag, ok := u.State().AgentForPane(paneID)
	if !ok || !u.State().SeveralAccounts(ag.SpaceID, core.AgentKindOfName(ag.Name)) {
		return core.Account{}, false
	}
	return u.State().PaneAccount(paneID)
}

func failedAtImage(ps core.PaneSandbox) bool {
	if ps.Phase != core.PhaseBlocked {
		return false
	}
	for _, s := range ps.Steps {
		if s.State == core.StepFailed && (s.Name == "Image" || s.Name == "Tools") {
			return true
		}
	}
	return false
}
