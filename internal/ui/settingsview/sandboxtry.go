package settingsview

import (
	"image"
	"time"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/detect"
	"github.com/ThreeDotsLabs/bento/internal/ui/asksheet"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type tryButtons struct {
	try, again, back, close, engine, log, mac widget.Clickable
	logOpen                                   bool
	logList                                   widget.List
	copyLog                                   widget.Clickable
	logCopied                                 time.Time
	asked                                     core.ID
	askSince                                  time.Time
	high                                      int
}

func (u *SettingsView) tryButtonsOf(space core.ID) *tryButtons {
	if u.tryBtns == nil {
		u.tryBtns = map[core.ID]*tryButtons{}
	}
	b := u.tryBtns[space]
	if b == nil {
		b = &tryButtons{}
		b.logList.Axis = layout.Vertical
		u.tryBtns[space] = b
	}
	return b
}

func (u *SettingsView) conciergeTries() []layout.FlexChild {
	var out []layout.FlexChild
	for i := range u.State().Tries {
		t := &u.State().Tries[i]
		if t.From != core.TryByCard {
			continue
		}
		out = append(out, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.Y = gtx.Constraints.Max.Y * 7 / 10
			gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(uiview.ConciergeCardWide))
			if u.SettingsOpen() {
				gtx = gtx.Disabled()
			}
			b := u.tryButtonsOf(t.SpaceID)
			return layout.UniformInset(12).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.MaterialList(gtx, &b.logList, 1, func(gtx layout.Context, _ int) layout.Dimensions {
					return u.sandboxTryView(gtx, t, u.State().SandboxTryHead(t))
				})
			})
		}), layout.Rigid(kit.Hline(theme.Border)))
	}
	return out
}

func (u *SettingsView) sandboxTryUnder(space core.ID, pos *layout.Position) func(gtx layout.Context, above int) layout.Dimensions {
	b := u.tryButtonsOf(space)
	t, ok := u.State().SandboxTryOf(space)
	if !ok {
		b.high = 0
		return nil
	}
	return func(gtx layout.Context, above int) layout.Dimensions {
		dims := u.sandboxTryRow(gtx, t)
		if b.high != 0 && pos.First == 0 && pos.Offset > above {
			pos.Offset += dims.Size.Y - b.high
		}
		b.high = dims.Size.Y
		return dims
	}
}

func (u *SettingsView) sandboxTryRow(gtx layout.Context, t *core.SandboxTry) layout.Dimensions {
	head := u.State().SandboxTryRowHead(t)
	return u.Area("sandbox-try-row:"+string(t.SpaceID), func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: 4, Bottom: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(620))
			if t.Going() && !t.Waits() {
				return u.sandboxTryLine(gtx, t, head)
			}
			return u.sandboxTryView(gtx, t, head)
		})
	})(gtx)
}

func (u *SettingsView) tryWorksLine(gtx layout.Context, t *core.SandboxTry) layout.Dimensions {
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 2, Right: 6}.Layout(gtx, uiview.SbIcon(u.SbIcons().Check, uiview.SbGreen(), 14))
		}),
		layout.Flexed(1, u.Area("sandbox-try-end:"+string(t.SpaceID), u.tryWords(u.State().SandboxTryEndWords(t), uiview.SbGreen()))),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.tryClose(gtx, t) }),
	)
}

func (u *SettingsView) sandboxTryLine(gtx layout.Context, t *core.SandboxTry, head string) layout.Dimensions {
	words := head
	if step, ok := t.SandboxTryStepNow(); ok {
		words += ". " + core.StartStepWords(step.Name, t.Agent) + ", " + ClockText(gtx.Now.Sub(step.Began))
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(u.Spinner(theme.Accent)),
		kit.Hspace(10),
		layout.Flexed(1, u.Area("sandbox-try:"+string(t.SpaceID), u.tryWordsIn(theme.Digits(theme.FontUI), words, theme.Text))),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.tryClose(gtx, t) }),
	)
}

func (u *SettingsView) tryWords(text string, ink kit.Colour) layout.Widget {
	return u.tryWordsIn(theme.FontUI, text, ink)
}

func (u *SettingsView) tryWordsIn(face font.Font, text string, ink kit.Colour) layout.Widget {
	l := u.Label(face, theme.TextSize, ink, text)
	l.MaxLines = 0
	return l.Layout
}

func (u *SettingsView) tryClose(gtx layout.Context, t *core.SandboxTry) layout.Dimensions {
	b := u.tryButtonsOf(t.SpaceID)
	if b.close.Clicked(gtx) {
		u.Sink().Push(core.DropSandboxTry{SpaceID: t.SpaceID})
	}
	id, tip := "btn:sandbox-try-close:"+string(t.SpaceID), "Close"
	if t.Going() {
		tip = "Stop the Try"
	}
	return u.Tipped(gtx, "tooltip:"+id, tip, func(gtx layout.Context) layout.Dimensions {
		return u.IconButton(gtx, &b.close, id, u.Icons().Close, false, 20)
	})
}

func (u *SettingsView) sandboxTryView(gtx layout.Context, t *core.SandboxTry, head string) layout.Dimensions {
	if t.End == core.TryWorks {
		return u.tryWorksLine(gtx, t)
	}
	s := u.State()
	steps := t.Steps()
	children := []layout.FlexChild{layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
			layout.Flexed(1, u.Area("sandbox-try:"+string(t.SpaceID), func(gtx layout.Context) layout.Dimensions {
				l := u.Label(theme.FontUIBold, theme.TextSize, theme.Text, head)
				l.MaxLines = 0
				return l.Layout(gtx)
			})),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.tryClose(gtx, t) }),
		)
	}), kit.Vspace(6)}
	if len(steps) > 0 || t.Problem != "" || t.Waits() {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.tryStepsCard(gtx, t, steps) }))
	}
	if t.End == core.TryFailed {
		end := s.SandboxTryEndWords(t)
		if u.tryOffersMac(t) {
			sp, _ := s.Space(t.SpaceID)
			end += " " + core.TryOnMacWords(sp.Sandbox)
		}
		children = append(children, kit.Vspace(6), layout.Rigid(u.Area("sandbox-try-end:"+string(t.SpaceID), u.tryWords(end, theme.Text))),
			kit.Vspace(8), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return uiview.FlowRowMiddle(gtx, 8, 8, u.tryFailedButtons(gtx, t)...)
			}))
		if log, b := t.Log(), u.tryButtonsOf(t.SpaceID); b.logOpen && log != "" {
			children = append(children, kit.Vspace(10), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				l := u.TermLabel(log)
				l.Color = theme.TextDim
				return u.logTerm(gtx, "sandbox-try-log:"+string(t.SpaceID), log, &b.copyLog, &b.logCopied, l.Layout)
			}))
		}
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func (u *SettingsView) tryStepsCard(gtx layout.Context, t *core.SandboxTry, steps []core.StartStep) layout.Dimensions {
	why := u.State().SandboxTryWaitWords(t)
	if len(steps) == 0 && t.Problem == "" && why != "" && t.Pane().Starting.SignIn == nil {
		return u.tryCommandsAsk(gtx, t)
	}
	var rows []layout.FlexChild
	said := false
	for _, st := range steps {
		if t.End == core.TryFailed && (st.State == core.StepTodo || st.State == core.StepDone && t.Problem != "") {
			continue
		}
		here := st.State == core.StepWaitsForYou
		problem := st.State == core.StepFailed && t.Problem != ""
		if problem {
			st.Output, st.Detail = "", ""
		}
		rows = append(rows, layout.Rigid(u.startStepRow(st, t.Agent, nil, "", startHold{})))
		switch {
		case problem && !said:
			rows, said = append(rows, u.tryUnderStep(u.tryProblem(t))), true
		case here:
			rows, said = append(rows, u.tryUnderStep(u.tryWaits(t, why))), true
		}
	}
	switch {
	case said:
	case t.Problem != "":
		rows = append(rows, layout.Rigid(u.tryProblem(t)))
	case why != "":
		rows = append(rows, u.tryUnderStep(u.tryWaits(t, why)))
	}
	return layout.Background{}.Layout(gtx,
		func(gtx layout.Context) layout.Dimensions {
			kit.GroupFace(gtx, gtx.Constraints.Min)
			return layout.Dimensions{Size: gtx.Constraints.Min}
		},
		func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return layout.Inset{Left: 10, Right: 10, Top: 4, Bottom: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
			})
		},
	)
}

func (u *SettingsView) tryUnderStep(w layout.Widget) layout.FlexChild {
	return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: 28, Bottom: 6}.Layout(gtx, w)
	})
}

func (u *SettingsView) tryProblem(t *core.SandboxTry) layout.Widget {
	return u.Area("sandbox-try-problem:"+string(t.SpaceID), u.tryWords(t.Problem, theme.TextDim))
}

func (u *SettingsView) tryWaits(t *core.SandboxTry, why string) layout.Widget {
	next := func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min = image.Point{}
		return u.signInForStartButton(t.PaneID())(gtx)
	}
	if t.Pane().Starting.SignIn == nil {
		return func(gtx layout.Context) layout.Dimensions { return u.tryCommandsAsk(gtx, t) }
	}
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(u.Area("sandbox-try-waits:"+string(t.SpaceID), u.tryWords(why, theme.TextDim))),
			kit.Vspace(6),
			layout.Rigid(next),
		)
	}
}

func (u *SettingsView) tryCommandsAsk(gtx layout.Context, t *core.SandboxTry) layout.Dimensions {
	sp, ok := u.State().Space(t.SpaceID)
	if !ok {
		return layout.Dimensions{}
	}
	b, pane := u.tryButtonsOf(t.SpaceID), *t.Pane()
	if b.asked != pane.ID {
		b.asked, b.askSince = pane.ID, gtx.Now
	}
	refused := u.State().PaneScriptsRefused(pane.ID)
	ask := SandboxStartAsk(sp, pane.Sandbox.Pending, refused, SheetReach(u.State(), pane.ID))
	ask.Deaf, _ = uiview.JustCameForPress(b.askSince, gtx.Now)
	dims, press := u.AskSheet(gtx, &ask)
	if press.Kind == asksheet.PressDots && press.ID == "cancel" {
		u.Sink().Push(core.DropSandboxTry{SpaceID: t.SpaceID})
		return dims
	}
	u.sandboxAskAnswer(pane, sp, press, refused)
	return dims
}

func (u *SettingsView) tryOffersMac(t *core.SandboxTry) bool {
	if t.End != core.TryFailed || t.Sandbox.Type != core.SandboxDocker || !sandbox.OnThisOS(core.SandboxMac) || u.Sandbox() == nil {
		return false
	}
	if t.Was != nil && t.Was.Type == core.SandboxMac && !t.Project {
		return false
	}
	if wt, ok := u.State().Worktree(t.WorktreeID); !ok || !u.State().WorktreePlace(wt).HasMacSandbox() {
		return false
	}
	det, ok := u.Sandbox().SandboxDetection()
	return ok && len(det.Engines) == 0 && det.Mac.Available
}

func (u *SettingsView) tryFailedButtons(gtx layout.Context, t *core.SandboxTry) []layout.Widget {
	b, id := u.tryButtonsOf(t.SpaceID), string(t.SpaceID)
	button := func(c *widget.Clickable, name, label string, primary bool) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			return u.Button(gtx, c, "btn:sandbox-try-"+name+":"+id, label, primary)
		}
	}
	if b.log.Clicked(gtx) {
		b.logOpen = !b.logOpen
	}
	if b.again.Clicked(gtx) {
		b.logOpen = false
		u.Sink().Push(core.RequestSandboxTry{SpaceID: t.SpaceID})
	}
	if b.back.Clicked(gtx) {
		u.Settings.Win.Balloon = uiview.SettingsBalloon{}
		u.Sink().Push(core.SandboxTryBack{SpaceID: t.SpaceID})
	}
	if b.mac.Clicked(gtx) {
		b.logOpen = false
		u.Settings.Win.Balloon = uiview.SettingsBalloon{}
		u.Sink().Push(core.SandboxTryOnMac{SpaceID: t.SpaceID})
	}
	var out []layout.Widget
	mended := false
	if engine := t.Pane().Sandbox.EngineDown; engine != "" && detect.App(engine) != "" && u.Sandbox() != nil {
		if b.engine.Clicked(gtx) {
			u.Sandbox().OpenEngine(engine)
		}
		out, mended = append(out, button(&b.engine, "engine", "Start "+engine, true)), true
	}
	if u.tryOffersMac(t) {
		out, mended = append(out, button(&b.mac, "mac", core.TryOnMacLabel, !mended)), true
	}
	out = append(out, button(&b.again, "again", "Try Again", !mended))
	if back := t.SandboxTryBackLabel(); back != "" {
		out = append(out, button(&b.back, "back", back, false))
	}
	if t.Log() != "" {
		out = append(out, button(&b.log, "log", map[bool]string{false: "Show the Whole Log", true: "Hide the Log"}[b.logOpen], false))
	}
	return out
}

func (u *SettingsView) sandboxTryButton(gtx layout.Context, space core.ID) layout.Dimensions {
	sp, ok := u.State().Space(space)
	if !ok || !sp.Sandbox.On() {
		return layout.Dimensions{}
	}
	if t, tried := u.State().SandboxTryOf(space); tried && t.End != core.TryWorks {
		return layout.Dimensions{}
	}
	b := u.tryButtonsOf(space)
	if b.try.Clicked(gtx) {
		u.Sink().Push(core.RequestSandboxTry{SpaceID: space})
	}
	id := "btn:sandbox-try:" + string(space)
	if _, why := u.State().SandboxTryPlace(space, u.Now()); why != "" {
		return flowMiddle(gtx, 8, 4,
			func(gtx layout.Context) layout.Dimensions { return u.DisabledButton(gtx, id, "Try", why) },
			u.Area("sandbox-try-why", u.NoteColour(uiview.UpperFirst(why)+".", theme.TextDim)),
		)
	}
	return u.Tipped(gtx, "tooltip:"+id, "Starts the space's agent once in this sandbox, with no tab, to see that it works", func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min = image.Point{}
		return u.SmallButton(gtx, &b.try, id, "Try", false)
	})
}
