package ui

import (
	"image"
	"time"

	"gioui.org/layout"
	"gioui.org/op"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type placeholderTerminal interface{ Placeholder() bool }

type stillTerminal interface{ Still() bool }

func resuming(t Terminal) bool {
	p, ok := t.(placeholderTerminal)
	return ok && p.Placeholder()
}

func stillGivesWay(t Terminal, pane core.Pane) bool {
	s, ok := t.(stillTerminal)
	if !ok || !s.Still() {
		return false
	}
	return pane.StartError != "" || pane.HeldCommand != "" || sandboxStateShown(pane)
}

const startQuietFor = time.Second

type drawnTerminal interface{ Drew() bool }

func startActive(pane core.Pane) bool {
	if pane.Kind != core.PaneAgent || !pane.Starting.Active() || pane.StartError != "" {
		return false
	}
	switch pane.Sandbox.Phase {
	case core.PhaseBlocked, core.PhaseNeedsGrant:
		return false
	}
	return true
}

func paneSandboxed(pane core.Pane) bool {
	return pane.Sandbox.Type != core.SandboxNone && !pane.Sandbox.Unsandboxed
}

func startShown(t Terminal, pane core.Pane, now time.Time) bool {
	if !startActive(pane) {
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
	return paneSandboxed(pane) || !now.Before(pane.Starting.Began.Add(startQuietFor))
}

func (u *UI) resumingChip(gtx layout.Context, size image.Point) {
	inset := gtx.Dp(theme.Pad)
	macro := op.Record(gtx.Ops)
	gtx.Constraints.Min = image.Point{}
	dims := u.area("term:resuming", func(gtx layout.Context) layout.Dimensions {
		return layout.Background{}.Layout(gtx,
			func(gtx layout.Context) layout.Dimensions {
				fillRoundRect(gtx, gtx.Constraints.Min, theme.Surface, gtx.Dp(theme.Radius))
				return layout.Dimensions{Size: gtx.Constraints.Min}
			},
			func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 8, Right: 8, Top: 3, Bottom: 3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(u.loader(theme.TextDim, loaderSmall)),
						hspace(5),
						layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Resuming…").Layout),
					)
				})
			},
		)
	})(gtx)
	call := macro.Stop()
	defer op.Offset(image.Pt(size.X-dims.Size.X-inset, inset)).Push(gtx.Ops).Pop()
	call.Add(gtx.Ops)
}
