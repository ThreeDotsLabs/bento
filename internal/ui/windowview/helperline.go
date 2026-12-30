package windowview

import (
	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/oswords"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

func (v *AgentsView) helperLine(u *WindowView, gtx layout.Context) layout.Dimensions {
	hs := u.State().HelperSilent
	if hs == nil {
		return layout.Dimensions{}
	}
	agents, shells := u.State().HelperKeeps()
	busy := hs.Trying || hs.Ending
	if !busy && v.helperTry.Clicked(gtx) {
		u.Sink().Push(core.RetryHelper{})
	}
	if !busy && v.helperEnd.Clicked(gtx) {
		u.Sink().Push(core.AskEndHelper{Open: true})
	}
	title := u.Label(theme.FontUIMedium, theme.TextSizeSmall, theme.Text, core.HelperSilentTitle)
	body := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, HelperLineSays(*hs, agents, shells))
	body.MaxLines = 4
	title.MaxLines = 2
	indent := theme.Dot + theme.Pad
	line := func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.Y = 0
		return layout.Background{}.Layout(gtx,
			func(gtx layout.Context) layout.Dimensions {
				kit.FillRect(gtx, gtx.Constraints.Min, theme.SurfaceRaised)
				return layout.Dimensions{Size: gtx.Constraints.Min}
			},
			func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return layout.Inset{Left: theme.Pad, Right: theme.Pad, Top: theme.PadSmall + 2, Bottom: theme.PadSmall + 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
								layout.Rigid(u.DotWidget(core.Interrupted, false)),
								kit.Hspace(theme.Pad),
								layout.Flexed(1, title.Layout),
							)
						}),
						kit.Vspace(2),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return layout.Inset{Left: indent}.Layout(gtx, body.Layout)
						}),
						kit.Vspace(theme.PadSmall),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return layout.Inset{Left: indent}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								if busy {
									word := "trying…"
									if hs.Ending {
										word = "ending…"
									}
									return u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, word).Layout(gtx)
								}
								return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
									layout.Rigid(func(gtx layout.Context) layout.Dimensions {
										return u.SmallButton(gtx, &v.helperTry, "agents:helper-try-again", "Try Again", true)
									}),
									kit.Hspace(theme.PadSmall),
									layout.Rigid(func(gtx layout.Context) layout.Dimensions {
										return u.SmallButton(gtx, &v.helperEnd, "agents:helper-end", "End Daemon…", false)
									}),
								)
							})
						}),
					)
				})
			},
		)
	}
	return v.helperMenu.LayoutLazy(u.MenusOf(), gtx, func(gtx layout.Context) layout.Dimensions {
		return u.Area("agents:helper-silent", line)(gtx)
	}, func() []menus.MenuItem {
		why := ""
		switch {
		case hs.Ending:
			why = "ending"
		case hs.Trying:
			why = "trying"
		}
		return []menus.MenuItem{
			menus.MenuItem{Id: "helper-try-again", Label: "Try Again", Action: func() { u.Sink().Push(core.RetryHelper{}) }}.Unless(why),
			menus.MenuItem{Id: "helper-end", Label: "End Daemon…", Action: func() { u.Sink().Push(core.AskEndHelper{Open: true}) }}.Unless(why),
		}
	})
}

func HelperLineSays(hs core.HelperSilent, agents, shells int) string {
	switch {
	case hs.Ending:
		return "Ending it and what it keeps."
	case hs.DidntEnd:
		return oswords.Say(core.HelperDidntEndWords(hs.PID))
	}
	return core.HelperSilentBody(agents, shells)
}

func HelperWaits(s *core.State, pane core.Pane) bool {
	return s.HelperSilent != nil && pane.StartErrorAttach && pane.HelperTerm != ""
}

func (v *TermPane) helperWaitBar(u *WindowView, gtx layout.Context, pane core.Pane) layout.Dimensions {
	return kit.Hbar(gtx, theme.TabHeight, theme.SurfaceRaised, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: theme.Pad + theme.PadSmall, Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return u.Area("helper-waits:"+string(pane.ID), u.Label(theme.FontUI, theme.TextSize, theme.TextDim, pane.StartError).Layout)(gtx)
		})
	})
}
