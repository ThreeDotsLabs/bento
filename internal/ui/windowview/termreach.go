package windowview

import (
	"image"
	"strings"
	"time"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/text"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func ReachWaits(s *core.State, pane core.Pane) (core.ReachFact, bool) {
	return s.PaneNotReached(pane)
}

func reachMachine(s *core.State, pane core.Pane) string {
	if _, wt, _, ok := s.Pane(pane.ID); ok {
		if h, ok := s.RemEnv(wt.RemEnv); ok {
			return h.Name
		}
	}
	return "its remote environment"
}

func reachProgram(pane core.Pane) string {
	if pane.Kind == core.PaneAgent {
		return core.AgentKindOfName(pane.Name).Name()
	}
	return "the shell"
}

func reachBarPrimary(pane core.Pane, f core.ReachFact) (label string, cmd core.Command) {
	if f.Phase == core.ReachRefused {
		return "Open Remote Environments", core.OpenRemEnvsSettings{RemEnv: f.RemEnv}
	}
	return keymap.Spell("Try Again  ↩"), core.TryRemEnvAgain{RemEnv: f.RemEnv}
}

type reachTyping struct {
	uiview.Terminal
	ret, typed func()
}

func (r reachTyping) Write(p []byte) error {
	s := string(p)
	if strings.ContainsAny(s, "\r\n") {
		r.ret()
		s = strings.Map(func(c rune) rune {
			if c == '\r' || c == '\n' {
				return -1
			}
			return c
		}, s)
	}
	if strings.Map(printable, s) != "" {
		r.typed()
	}
	return nil
}

func (r reachTyping) SendKey(e key.Event, _ string) (bool, error) {
	if e.Name == key.NameReturn || e.Name == key.NameEnter {
		r.ret()
		return true, nil
	}
	return false, nil
}

func (r reachTyping) Paste(text string) error {
	if text != "" {
		r.typed()
	}
	return nil
}

func (v *TermPane) reachTypingOf(u *WindowView, st *TermTag, t uiview.Terminal, f core.ReachFact) reachTyping {
	return reachTyping{
		Terminal: t,
		ret: func() {
			if f.Phase != core.ReachRefused {
				u.Sink().Push(core.TryRemEnvAgain{RemEnv: f.RemEnv})
			}
		},
		typed: func() { st.reachTyped = true },
	}
}

func (v *TermPane) reachBarInput(u *WindowView, gtx layout.Context, st *TermTag, pane core.Pane, f core.ReachFact, keys bool) {
	_, cmd := reachBarPrimary(pane, f)
	press := st.restart.Clicked(gtx)
	for keys {
		ev, ok := gtx.Event(key.Filter{Focus: &st.Tag, Name: key.NameReturn})
		if !ok {
			break
		}
		if e, ok := ev.(key.Event); ok && e.State == key.Press {
			press = true
		}
	}
	if st.reachTry.Clicked(gtx) {
		u.Sink().Push(core.TryRemEnvAgain{RemEnv: f.RemEnv})
	}
	if press && cmd != nil {
		if _, view := cmd.(core.OpenRemEnvsSettings); view {
			u.RunCommand(cmd)
		} else {
			u.Sink().Push(cmd)
		}
	}
	if st.closeTab.Clicked(gtx) {
		u.Sink().Push(u.ClosePaneCmd(pane.ID))
	}
}

func (v *TermPane) reachBar(u *WindowView, gtx layout.Context, st *TermTag, pane core.Pane, f core.ReachFact) layout.Dimensions {
	says := core.ReachTabBarWords(reachMachine(u.State(), pane), f, reachProgram(pane), u.Now(), st.reachTyped)
	ink := theme.TextDim
	if f.Phase == core.ReachRefused {
		ink = uiview.SbAmber()
	} else if !f.NextTry.IsZero() {
		kit.Tick(gtx, time.Second, 60)
	}
	label, _ := reachBarPrimary(pane, f)
	ground := theme.Surface
	button := func(gtx layout.Context, c *widget.Clickable, id, label string, primary bool) layout.Dimensions {
		kind := kit.ButtonPlain
		if primary {
			kind = kit.ButtonPrimary
		}
		return u.ButtonWith(gtx, c, id, kind, kit.ButtonSmall, u.ButtonLabel(kit.ButtonSmall, label))
	}
	dims := kit.Hbar(gtx, theme.TabHeight, ground, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: theme.Pad + theme.PadSmall, Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = 0
					lbl := u.Label(theme.FontUI, theme.TextSize, ink, says)
					lbl.MaxLines, lbl.Truncator = 1, "…"
					return u.Area("reach-waits:"+string(pane.ID), lbl.Layout)(gtx)
				}),
				kit.Hspace(theme.Pad),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return button(gtx, &st.restart, "btn:reach-primary:"+string(pane.ID), label, true)
				}),
				kit.Hspace(theme.Pad),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if f.Phase != core.ReachRefused {
						return layout.Dimensions{}
					}
					return layout.Inset{Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return button(gtx, &st.reachTry, "btn:reach-try:"+string(pane.ID), "Try Again", false)
					})
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return button(gtx, &st.closeTab, "btn:close-pane:"+string(pane.ID), "Close", false)
				}),
			)
		})
	})
	kit.FillRectAt(gtx, image.Rect(0, 0, dims.Size.X, 1), theme.Border)
	return dims
}

func (v *TermPane) reachEmpty(u *WindowView, gtx layout.Context, st *TermTag, pane core.Pane, f core.ReachFact) layout.Dimensions {
	size := gtx.Constraints.Max
	bar := gtx.Dp(theme.TabHeight)
	{
		gtx := gtx
		gtx.Constraints = layout.Exact(image.Pt(size.X, max(size.Y-bar, 0)))
		layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			lbl := u.Label(theme.FontUI, theme.TextSize, theme.TextDim, core.ReachEmptyWords(reachMachine(u.State(), pane), reachProgram(pane)))
			lbl.Alignment = text.Middle
			lbl.MaxLines = 0
			return u.Area("reach-empty:"+string(pane.ID), lbl.Layout)(gtx)
		})
	}
	return layout.S.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return v.reachBar(u, gtx, st, pane, f)
	})
}
