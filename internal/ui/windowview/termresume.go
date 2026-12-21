package windowview

import (
	"image"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/launchnote"
	"github.com/ThreeDotsLabs/bento/internal/ui/asksheet"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type placeholderTerminal interface{ Placeholder() bool }

type stillTerminal interface{ Still() bool }

func resuming(t uiview.Terminal) bool {
	p, ok := t.(placeholderTerminal)
	return ok && p.Placeholder()
}

func stillGivesWay(t uiview.Terminal, pane core.Pane) bool {
	s, ok := t.(stillTerminal)
	if !ok || !s.Still() {
		return false
	}
	return startGivesWay(pane)
}

func stoppedGivesWay(t uiview.Terminal, pane core.Pane) bool {
	if _, exited := t.ExitCode(); !exited {
		return false
	}
	return pane.Kind == core.PaneAgent && pane.Sandbox.Phase == core.PhaseBlocked
}

func startGivesWay(pane core.Pane) bool {
	return pane.StartError != "" || pane.HeldCommand != "" ||
		pane.Sandbox.Phase == core.PhaseBlocked || pane.Sandbox.Phase == core.PhaseNeedsGrant
}

type drawnTerminal interface{ Drew() bool }

type launcherTerminal interface{ LauncherNotes() []string }

func agentDrew(t uiview.Terminal) bool {
	d, ok := t.(drawnTerminal)
	if !ok || !d.Drew() {
		return false
	}
	l, ok := t.(launcherTerminal)
	return !ok || !launchnote.Holds(launchnote.ParseAll(l.LauncherNotes()))
}

func startShown(t uiview.Terminal, pane core.Pane, now time.Time) bool {
	if pane.Creation != nil && creationGoesOn(t, pane) {
		return true
	}
	if !uiview.StartActive(pane) {
		return false
	}
	if resuming(t) && !startGivesWay(pane) {
		return false
	}
	if t != nil {
		if agentDrew(t) {
			return false
		}
		if _, exited := t.ExitCode(); exited {
			return false
		}
	}
	return uiview.PaneSandboxed(pane) || !now.Before(pane.Starting.Began.Add(uiview.StartQuietFor))
}

func wakeShown(t uiview.Terminal, pane core.Pane) bool {
	if t == nil || !pane.Starting.Wake || !uiview.StartActive(pane) || pane.HeldCommand != "" {
		return false
	}
	if agentDrew(t) {
		return false
	}
	_, exited := t.ExitCode()
	return !exited
}

func stepsQuiet(pane core.Pane, now time.Time) bool {
	return !uiview.PaneSandboxed(pane) && now.Before(pane.Starting.Began.Add(uiview.StartQuietFor))
}

func startToastShown(t uiview.Terminal, pane core.Pane, now time.Time) bool {
	kept := wakeShown(t, pane) || resuming(t) && uiview.StartActive(pane) && !startGivesWay(pane)
	return kept && !stepsQuiet(pane, now)
}

func asleepRowShown(ag core.Agent, pane core.Pane) bool {
	return ag.Asleep && !uiview.StartActive(pane) && !startGivesWay(pane)
}

const startToastWidth unit.Dp = 420

var toastInset = layout.Inset{Top: 12, Right: CornerEdge, Left: 12}

func (u *WindowView) cornerToast(gtx layout.Context, size image.Point, width unit.Dp, label string, above image.Rectangle, w layout.Widget) image.Rectangle {
	room := size.X - gtx.Dp(toastInset.Left) - gtx.Dp(toastInset.Right)
	if room <= 0 {
		return image.Rectangle{}
	}
	gtx.Constraints = layout.Constraints{Max: image.Pt(min(room, gtx.Dp(width)), size.Y)}
	u.BalloonToastBegin(gtx, label)
	macro := op.Record(gtx.Ops)
	dims := u.Area(label, func(gtx layout.Context) layout.Dimensions {
		return asksheet.ResultFrame(u.Kit, gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return w(gtx)
		})
	})(gtx)
	call := macro.Stop()
	at := image.Pt(size.X-gtx.Dp(toastInset.Right)-dims.Size.X, gtx.Dp(toastInset.Top))
	r := image.Rectangle{Min: at, Max: at.Add(dims.Size)}
	if r.Overlaps(above) {
		r = r.Add(image.Pt(0, above.Max.Y+gtx.Dp(askGap)-r.Min.Y))
	}
	defer op.Offset(r.Min).Push(gtx.Ops).Pop()
	call.Add(gtx.Ops)
	u.BalloonStopEnd(gtx, dims.Size)
	return r
}

func (u *WindowView) startToast(gtx layout.Context, size image.Point, pane core.Pane, above image.Rectangle) image.Rectangle {
	return u.cornerToast(gtx, size, startToastWidth, "term:start-toast:"+string(pane.ID), above, func(gtx layout.Context) layout.Dimensions {
		return u.StartToast(gtx, pane)
	})
}

func (u *WindowView) moveToast(gtx layout.Context, size image.Point, pane core.Pane, above image.Rectangle) image.Rectangle {
	return u.cornerToast(gtx, size, startToastWidth, "term:move-toast:"+string(pane.ID), above, func(gtx layout.Context) layout.Dimensions {
		return u.MoveToast(gtx, pane)
	})
}

func AsleepRowWords(ag core.Agent, now time.Time) (title, sub string) {
	return "Asleep since " + ClockTime(ag.AsleepAt, now), "Type to wake it · conversation continues"
}

const (
	asleepRingGap   unit.Dp = 8
	asleepWordsGap  unit.Dp = 12
	asleepButtonGap unit.Dp = 16
)

func asleepRowRoom(h, cellH int) int {
	return max(h-keptRows*cellH, 0)
}

func (u *WindowView) asleepRow(gtx layout.Context, st *TermTag, pane core.Pane, ag core.Agent, width, foot int) {
	refused := u.State().WakeRefused(pane.ID)
	if st.wake.Clicked(gtx) && refused == "" {
		u.Sink().Push(core.WakeAgents{PaneIDs: []core.ID{pane.ID}})
	}
	title, sub := AsleepRowWords(ag, gtx.Now)
	if refused != "" {
		sub = refused
	}
	id := "term:asleep:" + string(pane.ID)
	margin := gtx.Dp(theme.Pad)
	gtx.Constraints = layout.Constraints{Max: image.Pt(max(width-2*margin, 0), max(foot, 0))}
	if gtx.Constraints.Max.X == 0 {
		st.asleepRowH = 0
		return
	}
	u.BalloonToastBegin(gtx, id)
	macro := op.Record(gtx.Ops)
	dims := u.Area(id, func(gtx layout.Context) layout.Dimensions {
		return asksheet.ResultFrame(u.Kit, gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return u.asleepRowInside(gtx, st, ag, id, title, sub, refused)
		})
	})(gtx)
	call := macro.Stop()
	h := dims.Size.Y + margin
	if h != st.asleepRowH {
		st.asleepRowH = h
		gtx.Execute(op.InvalidateCmd{})
	}
	at := image.Pt(margin, foot-h)
	if pane.ID == u.CornerPane() && (u.PingsBottom == 0 || u.TermTop+at.Y < u.PingsBottom) {
		u.PingsBottom = u.TermTop + at.Y
	}
	defer op.Offset(at).Push(gtx.Ops).Pop()
	call.Add(gtx.Ops)
	u.BalloonStopEnd(gtx, dims.Size)
}

func (u *WindowView) asleepRowInside(gtx layout.Context, st *TermTag, ag core.Agent, id, title, sub, refused string) layout.Dimensions {
	tight := gtx
	tight.Constraints.Min = image.Point{}
	ringMacro := op.Record(gtx.Ops)
	ringDims := u.PulsedDot(tight, u.State().AgentStatus(&ag), true, uiview.PulseOf{Agent: ag.ID})
	u.Strokes.Zz(tight, ringDims.Size.X, gtx.Metric.PxPerDp, asleepZzColour())
	ring := ringMacro.Stop()
	btnMacro := op.Record(gtx.Ops)
	var btnDims layout.Dimensions
	if refused != "" {
		btnDims = u.DisabledButton(tight, "btn:wake:"+string(ag.ID), "Wake Up", refused)
	} else {
		btnDims = u.BalloonButton(tight, &st.wake, "wake", "btn:wake:"+string(ag.ID), "Wake Up", false)
	}
	btn := btnMacro.Stop()

	room := gtx.Constraints.Max.X - ringDims.Size.X - gtx.Dp(asleepRingGap) - gtx.Dp(asleepButtonGap) - btnDims.Size.X
	titleW := u.TextWidth(gtx, theme.FontUIBold, theme.TextSize, title)
	showSub := sub != "" && titleW+gtx.Dp(asleepWordsGap)+u.TextWidth(gtx, theme.FontUI, theme.TextSizeNote, sub) <= room
	replay := func(c op.CallOp, d layout.Dimensions) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			c.Add(gtx.Ops)
			return d
		}
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(replay(ring, ringDims)),
		kit.Hspace(asleepRingGap),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = 0
			gtx.Constraints.Max.X = max(min(gtx.Constraints.Max.X, room), 0)
			l := u.Label(theme.FontUIBold, theme.TextSize, theme.Text, title)
			l.MaxLines, l.Truncator = 1, "…"
			dims := u.HoverArea(gtx, &st.asleepTip, l.Layout)
			if st.asleepTip.Showing(gtx.Now) && u.Modal() == "" {
				u.TooltipBox(gtx, "tooltip:"+id, dims.Size, kit.TipAbove, 280,
					u.Label(theme.FontUI, theme.TextSizeSmall, theme.Text, AsleepTip(ag, gtx.Now)).Layout)
			}
			return dims
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if !showSub {
				return layout.Dimensions{}
			}
			gtx.Constraints.Min.X = 0
			l := u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, sub)
			l.MaxLines, l.Truncator = 1, "…"
			return layout.Inset{Left: asleepWordsGap}.Layout(gtx, l.Layout)
		}),
		kit.Hspace(asleepButtonGap),
		layout.Rigid(replay(btn, btnDims)),
	)
}

func shellStartShown(t uiview.Terminal, pane core.Pane) bool {
	if pane.Kind != core.PaneShell || !uiview.SandboxStateShown(pane) {
		return false
	}
	if d, ok := t.(drawnTerminal); ok && d.Drew() && pane.Sandbox.Phase != core.PhaseBlocked {
		return false
	}
	return true
}

func creationGoesOn(t uiview.Terminal, pane core.Pane) bool {
	if pane.Kind != core.PaneAgent || pane.StartError != "" {
		return false
	}
	switch pane.Sandbox.Phase {
	case core.PhaseBlocked, core.PhaseNeedsGrant:
		return false
	}
	if t != nil {
		if d, ok := t.(drawnTerminal); ok && d.Drew() {
			return false
		}
		if _, exited := t.ExitCode(); exited {
			return false
		}
	}
	return true
}
