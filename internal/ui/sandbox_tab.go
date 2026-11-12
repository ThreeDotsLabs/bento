package ui

import (
	"fmt"
	"image"
	"io"
	"slices"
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
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type sandboxTab struct {
	chip                      widget.Clickable
	info                      widget.Clickable
	settings                  widget.Clickable
	once, always, dont, never widget.Clickable
	anyway                    widget.Clickable
	retry                     widget.Clickable
	engine                    widget.Clickable
	showLog                   widget.Clickable
	cancel                    widget.Clickable
	startNow                  widget.Clickable
	logOpen                   bool
	logList                   widget.List
	ports                     []widget.Clickable
	disk                      diskFix
}

func (u *UI) sandboxTabOf(pane core.ID) *sandboxTab {
	if u.sbTabs == nil {
		u.sbTabs = map[core.ID]*sandboxTab{}
	}
	t, ok := u.sbTabs[pane]
	if !ok {
		t = &sandboxTab{}
		t.logList.Axis = layout.Vertical
		u.sbTabs[pane] = t
	}
	return t
}

func (u *UI) paneSandbox(sp core.Space, p core.Pane) core.Sandbox {
	return sandbox.ForPane(sp, p, u.state.Sandboxing.UsualNetwork)
}

type paneRun struct {
	sp            core.Space
	wt            core.Worktree
	sb            core.Sandbox
	picked, shown bool
}

func (u *UI) paneRuns(pane core.Pane) (r paneRun) {
	ps := pane.Sandbox
	sp, wt, p, ok := u.state.Pane(pane.ID)
	if !ok {
		return r
	}
	r.sp, r.wt, r.sb = sp, wt, u.paneSandbox(sp, p)
	if !r.sb.On() && !ps.Unsandboxed {
		r.shown = ps.SkipsPermissions
		return r
	}
	if !ps.Unsandboxed && ps.Phase != core.PhaseRunning {
		return r
	}
	r.picked, r.shown = sandbox.PickedByPane(sp, p), true
	return r
}

func sandboxBars(pane core.Pane, r *paneRun) (runs, network int8) {
	if !r.shown {
		return 0, 0
	}
	ps := pane.Sandbox
	runs = slotQuiet
	if r.picked || ps.Unsandboxed || len(ps.Amber) > 0 || !r.sb.On() {
		runs = slotNote
	}
	if len(ps.Blocked) > 0 && !ps.Unsandboxed && r.sb.On() {
		network = slotNote
		if _, allow, open := blockedOffer(r.sp, ps); allow != "" || open {
			network = slotBlocks
		}
	}
	return runs, network
}

func sandboxName(pane core.Pane, r *paneRun) (name string, amber bool, facts string) {
	sb, ps := r.sb, pane.Sandbox
	if !sb.On() && !ps.Unsandboxed {
		return "No sandbox · skips permissions", true, "runs as you and asks for nothing"
	}
	name, amber = sb.Type.Name(), len(ps.Amber) > 0
	switch {
	case r.picked:
		name, amber = sb.Type.Name()+" · this tab only", true
	case ps.Unsandboxed:
		name, amber = "No sandbox · this once", true
	default:
		if pr := sb.Preset; pr != "" {
			name += " · " + presetWord(pr)
		}
	}
	facts = strings.Join(ps.Facts, " · ")
	if len(ps.Amber) > 0 {
		facts = barFacts(infoStartedIn(pane, *r), ps.Amber)
	}
	return name, amber, facts
}

func presetWord(n string) string {
	return strings.TrimSuffix(presetLabel(n), "…")
}

func barFacts(sb core.Sandbox, amber []string) string {
	short := map[string]string{}
	for _, l := range sandbox.Loosenings(sb, "") {
		short[l.Line] = l.Short
	}
	var words []string
	for _, a := range amber {
		w, ok := short[a]
		if !ok {
			w, _, _ = strings.Cut(a, ":")
		}
		if !slices.Contains(words, w) {
			words = append(words, w)
		}
	}
	const shown = 2
	if len(words) <= shown {
		return strings.Join(words, " · ")
	}
	return strings.Join(words[:shown], " · ") + fmt.Sprintf(" and %d more", len(words)-shown)
}

func (u *UI) sandboxBar(gtx layout.Context, pane core.Pane, r *paneRun) slotView {
	sp, sb := r.sp, r.sb
	st := u.sandboxTabOf(pane.ID)
	if st.chip.Clicked(gtx) {
		u.openAgentInfo(pane.ID)
	}
	name, amber, facts := sandboxName(pane, r)
	if acc, ok := u.tabAccount(pane.ID); ok {
		name += " · " + acc.Name
	}
	v := slotView{
		strip: "sandbox:" + string(pane.ID), accent: theme.BorderLight,
		icon: u.sbIcons.types[sb.Type], iconInk: theme.TextDim,
		textID: "sandbox-chip:" + string(pane.ID), text: name, ink: theme.Text, note: facts,
	}
	if amber {
		v.accent, v.iconInk, v.ink = sbAmber(), sbAmber(), sbAmber()
	}
	if len(pane.Sandbox.Amber) > 0 {
		v.noteInk = sbAmber()
	}
	v.press, v.opened = &st.chip, u.infoShownFor(pane.ID)
	if !sb.On() && !pane.Sandbox.Unsandboxed {
		v.icon = u.sbIcons.types[core.SandboxNone]
		v.actions = []stripAction{{id: "btn:sandbox-settings", label: "Space Settings…", do: func() { u.openSpaceSettingsOn(sp, spaceTabSandbox) }}}
	}
	return v
}

func (u *UI) networkBar(pane core.Pane, r *paneRun) slotView {
	sp, ps := r.sp, pane.Sandbox
	text, allow, open := blockedOffer(sp, ps)
	v := slotView{strip: "network:" + string(pane.ID), accent: sbAmber(), textID: "sandbox-blocked:" + string(ps.Type), text: text, ink: theme.Text}
	if b, ok := pane.BlockOf(core.BlockAddress); ok && b.Told {
		if ag, ok := u.state.AgentForPane(pane.ID); ok {
			v.note = toldWords(pane, b, ag, true)
		}
	}
	if allow != "" {
		v.actions = append(v.actions, stripAction{id: "btn:blocked-allow", label: "Allow " + allow + " for This Space", do: func() {
			u.sink.Push(core.LoosenSpaceNetwork{SpaceID: sp.ID, Allow: allow})
		}})
	}
	if open {
		v.actions = append(v.actions, stripAction{id: "btn:blocked-open", label: "Switch This Space to Open", do: func() {
			u.sink.Push(core.LoosenSpaceNetwork{SpaceID: sp.ID})
		}})
	}
	if len(v.actions) == 0 {
		if ag, ok := u.state.AgentForPane(pane.ID); ok {
			if act, ok := u.restartLacksAction(pane, ag); ok {
				v.actions = append(v.actions, act)
			}
		}
	}
	return v
}

func blockedOffer(sp core.Space, ps core.PaneSandbox) (text, allow string, open bool) {
	var tried []string
	for i, b := range ps.Blocked {
		if i == 3 {
			tried = append(tried, fmt.Sprintf("%d more", len(ps.Blocked)-3))
			break
		}
		tried = append(tried, fmt.Sprintf("%s (%d×)", b.Addr, b.Count))
	}
	text = "No local network turned away " + strings.Join(tried, ", ")
	if mode := sp.Sandbox.Network; mode != core.NetNoLocal {
		return text + " · the space is " + sandbox.NetworkName(mode) + " from this tab's next start", "", false
	}
	for _, b := range ps.Blocked {
		if !slices.ContainsFunc(sp.Sandbox.Except, func(e core.NetException) bool { return e.Address == b.Addr }) {
			return text, b.Addr, true
		}
	}
	return text + " · allowed for this space from this tab's next start", "", false
}

func sandboxStateShown(pane core.Pane) bool {
	switch pane.Sandbox.Phase {
	case core.PhasePreparing, core.PhaseBuilding, core.PhaseBlocked, core.PhaseNeedsGrant:
		return true
	}
	return false
}

func (u *UI) sandboxState(gtx layout.Context, pane core.Pane) layout.Dimensions {
	ps := pane.Sandbox
	st := u.sandboxTabOf(pane.ID)
	sp, wt, _, _ := u.state.Pane(pane.ID)
	agentPane := pane.Kind == core.PaneAgent
	if st.anyway.Clicked(gtx) && agentPane {
		u.sink.Push(core.StartUnsandboxedOnce{PaneID: pane.ID})
	}
	if st.retry.Clicked(gtx) {
		u.sink.Push(core.RestartPane{PaneID: pane.ID})
	}
	if st.engine.Clicked(gtx) && u.sandbox != nil {
		u.sandbox.OpenEngine(ps.EngineDown)
	}
	if st.disk.cont.Clicked(gtx) && u.sandbox != nil {
		u.sandbox.ContinueVMFull(pane.ID)
	}
	atImage := failedAtImage(ps)
	if st.settings.Clicked(gtx) {
		switch {
		case atImage:
			u.openSpaceSettingsOn(sp, spaceTabImage)
		case ps.Phase == core.PhaseNeedsGrant:
			u.openSpaceSettingsOn(sp, spaceTabScripts)
		default:
			u.openSpaceSettingsOn(sp, spaceTabSandbox)
		}
	}
	if st.info.Clicked(gtx) {
		u.openAgentInfo(pane.ID)
	}
	if st.showLog.Clicked(gtx) {
		st.logOpen = !st.logOpen
	}
	if st.cancel.Clicked(gtx) {
		u.sink.Push(core.CancelSandboxStart{PaneID: pane.ID})
	}
	if st.startNow.Clicked(gtx) && pane.Starting.Waiting() {
		u.sink.Push(core.StartNow{PaneID: pane.ID})
	}
	refused := u.state.PaneScriptsRefused(pane.ID)
	for _, b := range []struct {
		c *widget.Clickable
		a core.ScriptAnswer
	}{{&st.once, core.RunOnce}, {&st.always, core.RunAlways}, {&st.dont, core.DontRun}, {&st.never, core.DontAskAgain}} {
		if b.c.Clicked(gtx) && len(ps.Pending) > 0 && (b.a != core.DontAskAgain || refused) {
			u.sink.Push(core.AnswerPaneScripts{PaneID: pane.ID, Answer: b.a})
		}
	}
	var buttons []layout.FlexChild
	add := func(c *widget.Clickable, id, label string, primary bool) {
		buttons = append(buttons, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Right: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.button(gtx, c, id, label, primary)
			})
		}))
	}
	logButton := func() {
		if ps.Log != "" {
			add(&st.showLog, "btn:sandbox-log", map[bool]string{false: "Show the Whole Log", true: "Hide the Log"}[st.logOpen], false)
		}
	}
	var children []layout.FlexChild
	switch {
	case ps.Phase == core.PhaseNeedsGrant:
		children = u.pendingCard(sp, ps)
		add(&st.once, "btn:sandbox-run-once", "Run Once", true)
		add(&st.always, "btn:sandbox-run-always", "Always for "+sp.Name, false)
		add(&st.dont, "btn:sandbox-dont-run", "Don't Run", false)
		if refused {
			add(&st.never, "btn:sandbox-never", "Don't Ask Again for "+sp.Name, false)
		}
		add(&st.cancel, "btn:sandbox-cancel", "Cancel", false)
		add(&st.settings, "btn:sandbox-settings", "Space Settings…", false)
	case ps.Phase == core.PhaseBlocked:
		children = u.startHeader(pane, sp, wt, ps)
		if ps.VMDiskFull {
			children = append(children, u.vmDiskFix(gtx, &st.disk, sp, pane)...)
		}
		if ps.EngineDown != "" && detect.App(ps.EngineDown) != "" {
			add(&st.engine, "btn:sandbox-open-engine", "Start "+ps.EngineDown, true)
		}
		add(&st.retry, "btn:sandbox-retry", "Try Again", ps.EngineDown == "" && !ps.VMDiskFull)
		if ps.VMDiskEarly {
			add(&st.disk.cont, "btn:vm-continue-full", "Continue Anyway", false)
		}
		logButton()
		if atImage {
			add(&st.settings, "btn:sandbox-open-image", "Open Image and Tools", false)
		} else {
			add(&st.settings, "btn:sandbox-settings", "Space Settings…", false)
		}
		if agentPane {
			add(&st.info, "btn:start-get-info:"+string(pane.ID), strings.TrimSpace("Get Info  "+u.hint(keymap.AgentInfo)), false)
		}
		buttons = append(buttons, layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return layout.Dimensions{Size: image.Pt(gtx.Constraints.Min.X, 0)}
		}))
		if agentPane {
			add(&st.anyway, "btn:sandbox-start-anyway", "Start Without a Sandbox, This Once", false)
		}
	default:
		children = u.startHeader(pane, sp, wt, ps)
		if pane.Starting.Waiting() {
			add(&st.startNow, "btn:start-now", "Start Now", true)
		}
		logButton()
		if ps.Phase == core.PhasePreparing || ps.Phase == core.PhaseBuilding {
			add(&st.cancel, "btn:sandbox-cancel", "Cancel", false)
		}
	}
	children = append(children, vspace(14), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, buttons...)
	}))
	if st.logOpen && ps.Log != "" {
		children = append(children, vspace(10), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.Y = gtx.Dp(300)
			lines := strings.Split(ps.Log, "\n")
			return u.lines(gtx, &st.logList, len(lines), func(gtx layout.Context, i int) layout.Dimensions {
				return u.label(theme.FontMono, theme.TextSizeSmall, theme.TextDim, lines[i]).Layout(gtx)
			})
		}))
	}
	return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(760))
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return layout.UniformInset(24).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
		})
	})
}

func (u *UI) startHeader(pane core.Pane, sp core.Space, wt core.Worktree, ps core.PaneSandbox) []layout.FlexChild {
	blocked := ps.Phase == core.PhaseBlocked
	agentName := u.startAgentName(pane)
	title := "Starting " + agentName
	if pane.Starting.Active() && pane.Starting.Resume {
		title = "Resuming " + agentName
	}
	if paneSandboxed(pane) {
		title += " in " + ps.Type.Name()
	}
	steps := startSteps(pane)
	began := startBegan(pane)
	colour := theme.Text
	raw := ""
	if blocked {
		title, colour = ps.Problem, sbRed()
		if head, ok := failedHeadline(ps.Steps, agentName); ok {
			title, raw = head, ps.Problem
		}
	}
	sub := sp.Name + " · " + wt.DisplayName()
	if blocked {
		sub = "bento never falls back to no sandbox by itself."
		if !ps.Began.IsZero() {
			if last := lastEnd(ps); !last.IsZero() {
				sub = "after " + clockText(last.Sub(ps.Began)) + " · " + sub
			}
		}
	} else if t := typicalTotal(steps); t > 0 {
		sub += " · usually ready in about " + durationText(t)
	}
	out := []layout.FlexChild{
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if blocked {
						return sbIcon(u.sbIcons.cross, sbRed(), 18)(gtx)
					}
					return u.spinner(theme.Accent)(gtx)
				}),
				hspace(10),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					l := u.label(theme.FontUIBold, theme.TextSizeTitle, colour, title)
					l.MaxLines = 0
					return u.area("sandbox-state:"+string(pane.ID), l.Layout)(gtx)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if blocked || began.IsZero() {
						return layout.Dimensions{}
					}
					return labelledBox("start-clock:"+string(pane.ID), u.label(theme.FontMono, theme.TextSize, theme.Text, clockText(gtx.Now.Sub(began))).Layout)(gtx)
				}),
			)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if raw == "" {
				return layout.Dimensions{}
			}
			return layout.Inset{Left: 28, Top: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				l := u.label(theme.FontMono, theme.TextSizeSmall, theme.TextDim, raw)
				l.MaxLines = 3
				return u.area("sandbox-problem:"+string(pane.ID), l.Layout)(gtx)
			})
		}),
		vspace(4),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 28}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				l := u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, sub)
				l.MaxLines = 0
				return l.Layout(gtx)
			})
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if pane.NoEffort == "" || blocked {
				return layout.Dimensions{}
			}
			return layout.Inset{Left: 28, Top: 4}.Layout(gtx, labelledBox("start-no-effort:"+string(pane.ID),
				u.label(theme.FontUI, theme.TextSizeSmall, theme.CheckPending, "this claude has no --effort; update it to use effort").Layout))
		}),
		vspace(10),
	}
	for _, step := range steps {
		var running []core.RunningLine
		if step.State == core.StepNow && runsUnder(step.Name) {
			running = pane.Starting.Running
		}
		out = append(out, layout.Rigid(u.startStepRow(step, agentName, running)))
	}
	switch {
	case pane.Started != nil && blocked:
		key := "start:" + string(pane.ID)
		out = append(out, vspace(8), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 28}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.commandHeader(gtx, key, agentName+" started with exactly this", pane.Started)
					}),
					vspace(4),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.commandLines(gtx, key, sp, pane.Started, 320)
					}),
				)
			})
		}))
	case pane.Started != nil && pane.Kind == core.PaneAgent:
		out = append(out, vspace(6), layout.Rigid(u.startCommandLine(pane)))
	}
	return out
}

func (u *UI) startCommandLine(pane core.Pane) layout.Widget {
	st := u.sandboxTabOf(pane.ID)
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: 28}.Layout(gtx, labelledBox("start-command:"+string(pane.ID), func(gtx layout.Context) layout.Dimensions {
			children := []layout.FlexChild{
				layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, commandSummary(pane)+" · ").Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.link(gtx, &st.info, "btn:start-get-info:"+string(pane.ID), "Get Info")
				}),
			}
			if h := u.hint(keymap.AgentInfo); h != "" {
				children = append(children, hspace(theme.PadSmall), layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, h).Layout))
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx, children...)
		}))
	}
}

func startSteps(pane core.Pane) []core.StartStep {
	out := make([]core.StartStep, 0, len(pane.Starting.Steps)+len(pane.Sandbox.Steps))
	for _, s := range pane.Starting.Steps {
		if s.Name == core.StepWaiting {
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

func (u *UI) startAgentName(pane core.Pane) string {
	if pane.Kind == core.PaneAgent {
		if ag, ok := u.state.AgentForPane(pane.ID); ok && ag.Name != "" {
			return ag.Name
		}
	}
	return startWhat(pane)
}

const slowerThanUsual = 3

func (u *UI) startStepRow(step core.StartStep, agentName string, running []core.RunningLine) layout.Widget {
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
			mark = sbIcon(u.sbIcons.check, sbGreen(), 14)
			if step.Took >= 50*time.Millisecond {
				clock = durationText(step.Took)
			}
		case core.StepNow:
			mark, font = u.spinner(theme.Accent), theme.FontUIBold
			clock = clockText(gtx.Now.Sub(step.Began))
		case core.StepFailed:
			mark, nameColour, font = sbIcon(u.sbIcons.cross, sbRed(), 14), sbRed(), theme.FontUIBold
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
		return labelledBox("start-step:"+step.Name+":"+state, func(gtx layout.Context) layout.Dimensions {
			rows := []layout.FlexChild{
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return layout.Inset{Right: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								gtx.Constraints.Min = image.Pt(gtx.Dp(18), gtx.Dp(18))
								return layout.Center.Layout(gtx, mark)
							})
						}),
						layout.Rigid(u.label(font, theme.TextSize, nameColour, startStepName(step.Name, agentName)).Layout),
						hspace(8),
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							return u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, detail).Layout(gtx)
						}),
						layout.Rigid(u.label(theme.FontMono, theme.TextSizeSmall, theme.TextDim, clock).Layout),
					)
				}),
			}
			if step.State == core.StepNow && step.Total > 0 {
				rows = append(rows, vspace(6), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: 28}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return progressBar(gtx, float32(step.Done)/float32(step.Total), 260)
					})
				}))
			}
			if step.Output != "" && (step.State == core.StepNow || step.State == core.StepFailed) {
				rows = append(rows, vspace(4), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: 28}.Layout(gtx, labelledBox("start-step-output:"+step.Name, u.label(theme.FontMono, theme.TextSizeSmall, theme.TextDim, step.Output).Layout))
				}))
			}
			if step.State == core.StepNow && len(running) > 0 {
				rows = append(rows, vspace(6), layout.Rigid(u.runningBox(running)))
			}
			if step.State == core.StepNow && step.Typical > 0 && gtx.Now.Sub(step.Began) > slowerThanUsual*step.Typical {
				slow := "Slower than usual: usually " + durationText(step.Typical) + "."
				rows = append(rows, vspace(4), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: 28}.Layout(gtx, labelledBox("start-step-slow:"+step.Name, u.label(theme.FontUI, theme.TextSizeSmall, sbAmber(), slow).Layout))
				}))
			}
			return layout.Inset{Top: 4, Bottom: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
			})
		})(gtx)
	}
}

func (u *UI) runningBox(lines []core.RunningLine) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: 28}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Background{}.Layout(gtx,
				func(gtx layout.Context) layout.Dimensions {
					fillRoundRect(gtx, gtx.Constraints.Min, theme.Surface, gtx.Dp(5))
					return layout.Dimensions{Size: gtx.Constraints.Min}
				},
				func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: 10, Right: 10, Top: 6, Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						rows := make([]layout.FlexChild, 0, len(lines))
						for _, l := range lines {
							clock := ""
							if !l.Since.IsZero() {
								clock = clockText(gtx.Now.Sub(l.Since))
							}
							rows = append(rows, layout.Rigid(labelledBox("start-running:"+l.Command, func(gtx layout.Context) layout.Dimensions {
								return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
									layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
										lb := u.label(theme.FontMono, theme.TextSizeSmall, theme.Text, l.Command)
										lb.MaxLines = 1
										return lb.Layout(gtx)
									}),
									hspace(12),
									layout.Rigid(u.label(theme.FontMono, theme.TextSizeSmall, theme.TextDim, clock).Layout),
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

func (u *UI) pendingCard(sp core.Space, ps core.PaneSandbox) []layout.FlexChild {
	var commands []core.GrantItem
	out := []layout.FlexChild{
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			l := u.label(theme.FontUIBold, theme.TextSizeTitle, sbAmber(), sp.Name+"'s sandbox wants to run commands on your Mac")
			l.MaxLines = 0
			return u.area("sandbox-state:approve", l.Layout)(gtx)
		}),
		vspace(6),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			l := u.label(theme.FontUI, theme.TextSize, theme.TextDim, "This repository's .bento/space.yml runs these on your Mac, as you, outside any sandbox, before the agent starts. Always is for these exact texts: a changed text asks again; it allows nothing else of the sandbox. Don't Run starts without them. Settings › Runs on your Mac lists them.")
			l.MaxLines = 0
			return l.Layout(gtx)
		}),
		vspace(10),
	}
	for _, g := range ps.Pending {
		if g.Kind == core.GrantCommand {
			commands = append(commands, g)
			continue
		}
		out = append(out, layout.Rigid(labelledBox("sandbox-pending:"+string(g.Kind), u.point(u.sbIcons.partly, sbAmber(), g.Line))), vspace(6))
	}
	if len(commands) > 0 {
		head := "A command that runs on your Mac, as you, when an agent starts"
		if len(commands) > 1 {
			w := countWord(len(commands))
			head = fmt.Sprintf("%s commands that run on your Mac, as you, when an agent starts", strings.ToUpper(w[:1])+w[1:])
		}
		out = append(out, layout.Rigid(labelledBox("sandbox-pending:command", u.point(u.sbIcons.partly, sbAmber(), head))))
		for _, c := range commands {
			out = append(out, vspace(3), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 17}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					l := u.label(theme.FontMono, theme.TextSizeSmall, theme.TextDim, c.Value)
					l.MaxLines = 0
					return l.Layout(gtx)
				})
			}))
		}
	}
	return out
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
			head = "The image didn't build"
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

func clockText(d time.Duration) string {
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
		return clockText(d)
	}
}

func countWord(n int) string {
	words := []string{"none", "one", "two", "three", "four", "five", "six", "seven", "eight", "nine", "ten"}
	if n >= 0 && n < len(words) {
		return words[n]
	}
	return strconv.Itoa(n)
}

func (u *UI) hollowMark(gtx layout.Context) layout.Dimensions {
	d := gtx.Dp(12)
	u.strokes.ellipse(gtx, image.Pt(d, d), float32(gtx.Dp(1.5)), theme.TextFaint)
	return layout.Dimensions{Size: image.Pt(d, d)}
}

func progressBar(gtx layout.Context, frac float32, width unit.Dp) layout.Dimensions {
	w, h := gtx.Dp(width), gtx.Dp(4)
	r := h / 2
	fillRoundRectAt(gtx, image.Rect(0, 0, w, h), theme.Border, r)
	fill := int(float32(w) * min(max(frac, 0), 1))
	fillRoundRectAt(gtx, image.Rect(0, 0, fill, h), theme.Accent, r)
	return layout.Dimensions{Size: image.Pt(w, h)}
}

func (u *UI) lines(gtx layout.Context, l *widget.List, n int, row layout.ListElement) layout.Dimensions {
	l.Axis = layout.Vertical
	return u.materialList(gtx, l, n, row)
}

func (u *UI) openSandboxPlan(spaceID, worktreeID core.ID) {
	text := "Start an agent in this worktree to see the exact container bento asks for."
	if u.sandbox != nil {
		if t := u.sandbox.SandboxPlanText(spaceID, worktreeID); t != "" {
			text = t
		}
	}
	u.dialog = &dialogState{kind: dialogSandboxPlan, target: spaceID}
	u.dialog.planText = text
}

func (u *UI) sandboxPlanBody(gtx layout.Context) layout.Dimensions {
	d := u.dialog
	if d.copyPlan.Clicked(gtx) {
		gtx.Execute(clipboard.WriteCmd{Type: "text/plain", Data: io.NopCloser(strings.NewReader(d.planText))})
	}
	lines := strings.Split(strings.TrimRight(d.planText, "\n"), "\n")
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.Y = min(gtx.Constraints.Max.Y-gtx.Dp(140), gtx.Dp(520))
			return u.lines(gtx, &d.sandboxList, len(lines), func(gtx layout.Context, i int) layout.Dimensions {
				return u.label(theme.FontMono, theme.TextSizeSmall, theme.Text, lines[i]).Layout(gtx)
			})
		}),
		vspace(10),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.button(gtx, &d.copyPlan, "btn:sandbox-plan-copy", "Copy", false)
		}),
	)
}

func memoryText(mb int) string {
	if mb >= 1024 && mb%1024 == 0 {
		return strconv.Itoa(mb/1024) + " GB"
	}
	if mb >= 1024 {
		return strconv.FormatFloat(float64(mb)/1024, 'f', 1, 64) + " GB"
	}
	return strconv.Itoa(mb) + " MB"
}

func (u *UI) tabStartNote(gtx layout.Context, tab core.Tab) layout.Dimensions {
	if len(tab.Panes) == 0 {
		return layout.Dimensions{}
	}
	pane := tab.Active()
	ps := pane.Sandbox
	var text string
	colour := theme.TextDim
	switch {
	case startActive(pane):
		st := pane.Starting
		if !paneSandboxed(pane) && gtx.Now.Before(st.Began.Add(startQuietFor)) {
			u.wakeAt(st.Began.Add(startQuietFor))
			return layout.Dimensions{}
		}
		text = "Starting"
		switch {
		case st.Waiting():
			text = "Waiting"
		case st.Resume:
			text = "Resuming"
		}
		tick(gtx, time.Second, 60)
		text += " · " + clockText(gtx.Now.Sub(st.Began))
	case ps.Phase == core.PhasePreparing || ps.Phase == core.PhaseBuilding:
		text = "Starting"
		if !ps.Began.IsZero() {
			tick(gtx, time.Second, 60)
			text += " · " + clockText(gtx.Now.Sub(ps.Began))
		}
	case ps.Phase == core.PhaseNeedsGrant:
		text, colour = "Waits for your answer", sbAmber()
	case ps.Phase == core.PhaseBlocked:
		text, colour = "Didn't start", sbRed()
	default:
		return layout.Dimensions{}
	}
	return layout.Inset{Left: 6}.Layout(gtx, labelledBox("tab-starting:"+string(pane.ID), u.label(theme.FontUI, theme.TextSizeSmall, colour, text).Layout))
}

func (u *UI) tabAccount(paneID core.ID) (core.Account, bool) {
	ag, ok := u.state.AgentForPane(paneID)
	if !ok || !u.state.SeveralAccounts(ag.SpaceID, core.AgentKindOfName(ag.Name)) {
		return core.Account{}, false
	}
	return u.state.PaneAccount(paneID)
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
