package windowview

import (
	"image"

	"gioui.org/io/key"
	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func EngineWaits(s *core.State, pane core.Pane) (core.EngineFact, bool) {
	f, ok := s.EngineOfPane(pane.ID)
	if !ok {
		return core.EngineFact{}, false
	}
	switch {
	case f.Down():
		return f, true
	case pane.Kind != core.PaneAgent:
		return f, true
	case f.Phase == core.EnginePhaseBack:
		return f, !uiview.StartActive(pane) && !uiview.SandboxStateShown(pane)
	}
	return core.EngineFact{}, false
}

func EngineSilentWaits(s *core.State, pane core.Pane) (core.EngineFact, bool) {
	if _, waits := EngineWaits(s, pane); waits {
		return core.EngineFact{}, false
	}
	return s.EngineSilentOfPane(pane.ID)
}

func (v *TermPane) engineSilentBar(u *WindowView, gtx layout.Context, pane core.Pane, f core.EngineFact) layout.Dimensions {
	program := "the shell"
	if pane.Kind == core.PaneAgent {
		program = core.AgentKindOfName(pane.Name).Name()
	}
	dims := kit.Hbar(gtx, theme.TabHeight, theme.SurfaceRaised, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: theme.Pad + theme.PadSmall, Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			lbl := u.Label(theme.FontUI, theme.TextSize, theme.TextDim, core.EngineSilentTabBar(f, program))
			lbl.MaxLines, lbl.Truncator = 1, "…"
			return u.Area("engine-silent:"+string(pane.ID), lbl.Layout)(gtx)
		})
	})
	kit.FillRectAt(gtx, image.Rect(0, 0, dims.Size.X, 1), theme.Border)
	return dims
}

func engineBarPrimary(pane core.Pane, f core.EngineFact) (label string, cmd core.Command, busy bool) {
	switch {
	case pane.Kind != core.PaneAgent:
		return keymap.Spell("Restart  ↩"), core.RestartPane{PaneID: pane.ID}, false
	case f.Phase == core.EnginePhaseBack:
		return "", nil, false
	case f.Phase == core.EnginePhaseStarting:
		return "Starting " + f.Name + "…", nil, true
	case f.Phase == core.EnginePhaseStopped && f.CanStart():
		return "Start " + f.Name + keymap.Spell("  ↩"), core.StartEngine{Key: f.Key}, false
	}
	return keymap.Spell("Try Again  ↩"), core.StartEngine{Key: f.Key}, false
}

func (v *TermPane) engineBarInput(u *WindowView, gtx layout.Context, st *TermTag, pane core.Pane, f core.EngineFact, keys bool) {
	_, cmd, _ := engineBarPrimary(pane, f)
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
	if press && cmd != nil {
		u.Sink().Push(cmd)
	}
	if st.closeTab.Clicked(gtx) {
		u.Sink().Push(u.ClosePaneCmd(pane.ID))
	}
}

func (v *TermPane) engineBar(u *WindowView, gtx layout.Context, st *TermTag, pane core.Pane, f core.EngineFact) layout.Dimensions {
	program := "the shell"
	if pane.Kind == core.PaneAgent {
		program = core.AgentKindOfName(pane.Name).Name()
	}
	says := core.EngineTabBarWords(f, program, pane.Kind == core.PaneAgent)
	label, _, busy := engineBarPrimary(pane, f)
	dims := kit.Hbar(gtx, theme.TabHeight, theme.SurfaceRaised, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: theme.Pad + theme.PadSmall, Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = 0
					lbl := u.Label(theme.FontUI, theme.TextSize, theme.TextDim, says)
					lbl.MaxLines, lbl.Truncator = 1, "…"
					return u.Area("engine-waits:"+string(pane.ID), lbl.Layout)(gtx)
				}),
				kit.Hspace(theme.Pad),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if label == "" {
						return layout.Dimensions{}
					}
					return u.BusyButton(gtx, &st.restart, "btn:engine-start:"+string(pane.ID), label, true, busy)
				}),
				kit.Hspace(theme.Pad),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.Button(gtx, &st.closeTab, "btn:close-pane:"+string(pane.ID), "Close", false)
				}),
			)
		})
	})
	kit.FillRectAt(gtx, image.Rect(0, 0, dims.Size.X, 1), theme.Border)
	return dims
}
