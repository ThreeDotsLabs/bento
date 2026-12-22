package settingsview

import (
	"image"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/op"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/said"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

const didntStartSaidLines = 6

func (u *SettingsView) DidntStartCard(gtx layout.Context, pane core.Pane, c uiview.DidntStartCard) layout.Dimensions {
	words, ok := u.State().DidntStart(pane.ID)
	if !ok {
		return layout.Dimensions{Size: gtx.Constraints.Max}
	}
	st := u.SandboxTabOf(pane.ID)
	if st.ShowLog.Clicked(gtx) {
		st.LogOpen = !st.LogOpen
	}
	id := string(pane.ID)
	agentName := u.StartAgentName(pane)
	steps := didntStartSteps(pane, words.Said)
	log := didntStartLog(pane)

	children := []layout.FlexChild{
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(uiview.SbIcon(u.SbIcons().Cross, SbRed(), 18)),
				kit.Hspace(10),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					l := u.Label(theme.FontUIBold, theme.TextSizeTitle, SbRed(), words.Head)
					l.MaxLines = 0
					return u.Area("start-error:"+id, l.Layout)(gtx)
				}),
			)
		}),
	}
	fault := pane.StartNetFault
	if fault != nil {
		children = append(children, u.netFaultOnCard(pane, *fault, c.Retry)...)
		words.Why, words.Said, steps = "", "", nil
	}
	if words.Why != "" {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 28, Top: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				l := u.Label(theme.FontUI, theme.TextSize, theme.Text, words.Why)
				l.MaxLines = 0
				return u.Area("start-error-why:"+id, l.Layout)(gtx)
			})
		}))
	}
	if words.Said != "" {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 28, Top: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				l := u.Label(theme.FontMono, theme.TextSizeSmall, theme.TextDim, words.Said)
				l.MaxLines, l.Truncator = didntStartSaidLines, "…"
				return u.Tipped(gtx, "tooltip:start-error:"+id, words.Said, kit.LabelledBox("start-error-said:"+id, l.Layout))
			})
		}))
	}
	if after := didntStartAfter(pane); after != "" && fault == nil {
		children = append(children, kit.Vspace(4), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 28}.Layout(gtx, kit.LabelledBox("start-error-after:"+id,
				u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, after).Layout))
		}))
	}
	if len(steps) > 0 {
		children = append(children, kit.Vspace(10))
	}
	for _, step := range steps {
		children = append(children, layout.Rigid(u.startStepRow(step, agentName, nil, "", startHold{})))
	}

	helperFirst := pane.StartCause == core.LauncherHelper && u.State().HelperSilent != nil
	if helperFirst && st.EndHelper.Clicked(gtx) {
		u.Sink().Push(core.AskEndHelper{Open: true})
	}
	_, wt, _, _ := u.State().Pane(pane.ID)
	withoutSandbox := core.LauncherInContainer(pane.StartCause) && pane.Sandbox.Type.Containers() && !u.State().WorktreePlace(wt).SandboxIsAContainer() &&
		fault == nil
	if withoutSandbox && st.Anyway.Clicked(gtx) {
		u.Sink().Push(core.StartUnsandboxedOnce{PaneID: pane.ID})
	}
	var buttons []layout.Widget
	if helperFirst {
		buttons = append(buttons, func(gtx layout.Context) layout.Dimensions {
			return u.Button(gtx, &st.EndHelper, "btn:start-end-helper:"+id, "End Daemon…", true)
		})
	}
	if fault == nil {
		buttons = append(buttons, func(gtx layout.Context) layout.Dimensions {
			return u.Button(gtx, c.Retry, "btn:retry:"+id, "Try Again", !helperFirst && !c.FixFirst)
		})
	}
	buttons = append(buttons, func(gtx layout.Context) layout.Dimensions { return u.MoveOutButton(gtx, pane.ID) })
	if u.StartOutShown(pane.ID) {
		if st.EditRetry.Clicked(gtx) {
			u.CancelStartSheet(pane.ID)
		}
		buttons = append(buttons, func(gtx layout.Context) layout.Dimensions {
			return u.Button(gtx, &st.EditRetry, "btn:start-edit-retry:"+id, core.EditAndRetryLabel, false)
		})
	}
	if log != "" {
		buttons = append(buttons, func(gtx layout.Context) layout.Dimensions {
			return u.Button(gtx, &st.ShowLog, "btn:start-log:"+id, map[bool]string{false: "Show the Whole Log", true: "Hide the Log"}[st.LogOpen], false)
		})
	}
	if withoutSandbox {
		buttons = append(buttons, func(gtx layout.Context) layout.Dimensions {
			return u.Button(gtx, &st.Anyway, "btn:sandbox-start-anyway:"+id, "Start Without a Sandbox, This Once", false)
		})
	}
	if c.FixLabel != "" {
		buttons = append(buttons, func(gtx layout.Context) layout.Dimensions {
			return u.Button(gtx, c.Fix, "btn:start-fix:"+id, c.FixLabel, c.FixFirst && !helperFirst)
		})
	}
	if c.Feedback != nil {
		buttons = append(buttons, c.Feedback)
	}
	buttons = append(buttons,
		func(gtx layout.Context) layout.Dimensions {
			return u.Button(gtx, c.Close, "btn:close-pane:"+id, "Close", false)
		},
	)
	children = append(children, kit.Vspace(14), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		row := func(gtx layout.Context) layout.Dimensions { return uiview.FlowRowMiddle(gtx, 8, 8, buttons...) }
		if fault != nil {
			return layout.Inset{Left: 28}.Layout(gtx, row)
		}
		return row(gtx)
	}))
	if st.LogOpen && log != "" {
		lines := strings.Split(log, "\n")
		children = append(children, kit.Vspace(10), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.Y = gtx.Dp(300)
			return u.Area("start-log:"+id, func(gtx layout.Context) layout.Dimensions {
				return u.Lines(gtx, &st.LogList, len(lines), func(gtx layout.Context, i int) layout.Dimensions {
					l := u.Label(theme.FontMono, theme.TextSizeSmall, theme.TextDim, lines[i])
					l.MaxLines = 0
					return l.Layout(gtx)
				})
			})(gtx)
		}))
	}

	size := gtx.Constraints.Max
	cgtx := gtx
	cgtx.Constraints.Min = image.Point{}
	cgtx.Constraints.Max.X = min(size.X, gtx.Dp(760))
	cgtx.Constraints.Min.X = cgtx.Constraints.Max.X
	m := op.Record(gtx.Ops)
	dims := layout.UniformInset(24).Layout(cgtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	})
	call := m.Stop()
	off := image.Pt(max(size.X-dims.Size.X, 0)/2, max(size.Y-dims.Size.Y, 0)/2)
	defer op.Offset(off).Push(gtx.Ops).Pop()
	call.Add(gtx.Ops)
	return layout.Dimensions{Size: size}
}

func didntStartAfter(pane core.Pane) string {
	var parts []string
	if tries := core.TriesWords(pane.StartTries); tries != "" {
		parts = append(parts, tries)
	}
	if ran := pane.StartErrorEnded.Sub(pane.StartErrorBegan); ran >= time.Second {
		parts = append(parts, "after "+ClockText(ran))
	}
	return strings.Join(parts, " · ")
}

func didntStartSteps(pane core.Pane, said string) []core.StartStep {
	if ps := pane.Sandbox; ps.Phase == core.PhaseBlocked {
		for _, s := range ps.Steps {
			if s.State == core.StepFailed {
				return withoutSaidAtHead(ps.Steps, said)
			}
		}
	}
	if pane.StartCause != "" && pane.Sandbox.Type.Containers() && !pane.StartErrorBegan.IsZero() {
		var rows []core.StartStep
		for _, s := range pane.Sandbox.Steps {
			if s.State == core.StepDone {
				rows = append(rows, s)
			}
		}
		return append(rows, core.StartStep{Name: core.StepContainerStarting, State: core.StepFailed,
			Began: pane.StartErrorBegan, Took: pane.StartErrorEnded.Sub(pane.StartErrorBegan)})
	}
	if pane.StartErrorBegan.IsZero() && said == "" && pane.StartErrorOutput == "" {
		return nil
	}
	return []core.StartStep{{Name: core.StepClaudeStarting, State: core.StepFailed,
		Began: pane.StartErrorBegan, Took: pane.StartErrorEnded.Sub(pane.StartErrorBegan)}}
}

func didntStartLog(pane core.Pane) string {
	if lines := said.Lines(pane.StartErrorOutput); len(lines) > 0 {
		return strings.Join(lines, "\n")
	}
	if pane.Sandbox.Phase == core.PhaseBlocked {
		return pane.Sandbox.Log
	}
	return ""
}
