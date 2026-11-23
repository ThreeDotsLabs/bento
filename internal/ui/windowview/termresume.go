package windowview

import (
	"image"
	"image/color"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"github.com/ThreeDotsLabs/bento/internal/core"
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
	return pane.StartError != "" || pane.HeldCommand != "" || uiview.SandboxStateShown(pane)
}

type drawnTerminal interface{ Drew() bool }

func startShown(t uiview.Terminal, pane core.Pane, now time.Time) bool {
	if !uiview.StartActive(pane) {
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

func wakingLine(step string) string {
	if step == "" {
		return "You can type once it's up"
	}
	return step + " · you can type once it's up"
}

const wakingFade = 0x8c

func (u *WindowView) wakingCover(gtx layout.Context, size image.Point, pane core.Pane, bg color.NRGBA) {
	gtx.Constraints = layout.Exact(size)
	bg.A = wakingFade
	kit.Fill(gtx, bg)
	layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min = image.Point{}
		return u.Area("term:waking:"+string(pane.ID), func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(u.Loader(theme.Text, wakingLoader)),
				kit.Vspace(theme.Pad),
				layout.Rigid(u.Label(theme.FontUI, theme.TextSize, theme.Text, "Waking up").Layout),
				kit.Vspace(theme.PadSmall),
				layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, wakingLine(u.WakingStep(pane))).Layout),
			)
		})(gtx)
	})
}

var wakingLoader = kit.LoaderSize{Box: 28, Text: theme.TextSize}

func (u *WindowView) resumingChip(gtx layout.Context, size image.Point) {
	inset := gtx.Dp(theme.Pad)
	macro := op.Record(gtx.Ops)
	gtx.Constraints.Min = image.Point{}
	dims := u.Area("term:resuming", func(gtx layout.Context) layout.Dimensions {
		return layout.Background{}.Layout(gtx,
			func(gtx layout.Context) layout.Dimensions {
				kit.FillRoundRect(gtx, gtx.Constraints.Min, theme.Surface, gtx.Dp(theme.Radius))
				return layout.Dimensions{Size: gtx.Constraints.Min}
			},
			func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 8, Right: 8, Top: 3, Bottom: 3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(u.Loader(theme.TextDim, uiview.LoaderSmall)),
						kit.Hspace(5),
						layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Resuming…").Layout),
					)
				})
			},
		)
	})(gtx)
	call := macro.Stop()
	defer op.Offset(image.Pt(size.X-dims.Size.X-inset, inset)).Push(gtx.Ops).Pop()
	call.Add(gtx.Ops)
}
