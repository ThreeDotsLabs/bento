package windowview

import (
	"image"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"github.com/ThreeDotsLabs/bento/internal/core"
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

func startGivesWay(pane core.Pane) bool {
	return pane.StartError != "" || pane.HeldCommand != "" ||
		pane.Sandbox.Phase == core.PhaseBlocked || pane.Sandbox.Phase == core.PhaseNeedsGrant
}

type drawnTerminal interface{ Drew() bool }

func startShown(t uiview.Terminal, pane core.Pane, now time.Time) bool {
	if !uiview.StartActive(pane) {
		return false
	}
	if resuming(t) && !startGivesWay(pane) {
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
	return uiview.PaneSandboxed(pane) || !now.Before(pane.Starting.Began.Add(uiview.StartQuietFor))
}

func wakeShown(t uiview.Terminal, pane core.Pane) bool {
	if t == nil || !pane.Starting.Wake || !uiview.StartActive(pane) || pane.HeldCommand != "" {
		return false
	}
	if d, ok := t.(drawnTerminal); ok && d.Drew() {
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

func asleepToastShown(ag core.Agent, pane core.Pane) bool {
	return ag.Asleep && !uiview.StartActive(pane) && !startGivesWay(pane)
}

const (
	startToastWidth  unit.Dp = 420
	asleepToastWidth unit.Dp = 320
)

var toastInset = layout.Inset{Top: 12, Right: 18, Left: 12}

func (u *WindowView) cornerToast(gtx layout.Context, size image.Point, width unit.Dp, w layout.Widget) {
	room := size.X - gtx.Dp(toastInset.Left) - gtx.Dp(toastInset.Right)
	if room <= 0 {
		return
	}
	gtx.Constraints = layout.Constraints{Max: image.Pt(min(room, gtx.Dp(width)), size.Y)}
	macro := op.Record(gtx.Ops)
	dims := u.Surface(gtx, gtx.Dp(asksheet.Radius), func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return w(gtx)
	})
	call := macro.Stop()
	defer op.Offset(image.Pt(size.X-gtx.Dp(toastInset.Right)-dims.Size.X, gtx.Dp(toastInset.Top))).Push(gtx.Ops).Pop()
	call.Add(gtx.Ops)
}

func (u *WindowView) startToast(gtx layout.Context, size image.Point, pane core.Pane) {
	u.cornerToast(gtx, size, startToastWidth, u.Area("term:start-toast:"+string(pane.ID), func(gtx layout.Context) layout.Dimensions {
		return u.StartToast(gtx, pane)
	}))
}

func AsleepToastWords(ag core.Agent, now time.Time) (title, sub string) {
	return "Asleep since " + ClockTime(ag.AsleepAt, now), "Type to wake it · its conversation goes on"
}

func (u *WindowView) asleepToast(gtx layout.Context, size image.Point, st *TermTag, ag core.Agent) {
	if st.wake.Clicked(gtx) {
		u.Sink().Push(core.WakeAgents{PaneIDs: []core.ID{ag.PaneID}})
	}
	title, sub := AsleepToastWords(ag, gtx.Now)
	id := "term:asleep:" + string(ag.PaneID)
	u.cornerToast(gtx, size, asleepToastWidth, u.Area(id, func(gtx layout.Context) layout.Dimensions {
		return asksheet.Pad(gtx, func(gtx layout.Context) layout.Dimensions {
			ring := func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					dims := u.PulsedDot(gtx, u.State().AgentStatus(&ag), true, uiview.PulseOf{Agent: ag.ID})
					u.Strokes.Zz(gtx, dims.Size.X, gtx.Metric.PxPerDp, asleepZzColour())
					return dims
				})
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
				layout.Rigid(ring),
				kit.Hspace(12),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							dims := u.HoverArea(gtx, &st.asleepTip, u.Label(theme.FontUIBold, theme.TextSize, theme.Text, title).Layout)
							if st.asleepTip.Showing(gtx.Now) && u.Modal() == "" {
								u.TooltipBox(gtx, "tooltip:"+id, dims.Size, kit.TipBelow, 280,
									u.Label(theme.FontUI, theme.TextSizeSmall, theme.Text, AsleepTip(ag, gtx.Now)).Layout)
							}
							return dims
						}),
						kit.Vspace(theme.PadSmall),
						layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, sub).Layout),
						kit.Vspace(10),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							gtx.Constraints.Min.X = 0
							return u.Button(gtx, &st.wake, "btn:wake:"+string(ag.ID), "Wake Up", false)
						}),
					)
				}),
			)
		})
	}))
}
