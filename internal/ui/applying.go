package ui

import (
	"cmp"
	"image"
	"image/color"
	"math"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/detect"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/shipview"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (u *UI) CardDrawn(id core.ID) {
	if u.cardsDrawn == nil {
		u.cardsDrawn = map[core.ID]uint64{}
	}
	u.cardsDrawn[id] = u.frameN
}

func (u *UI) cardOnScreen(id core.ID) bool {
	f, ok := u.cardsDrawn[id]
	return ok && (f == u.frameN || f+1 == u.frameN)
}

func (u *UI) endFrameCards(gtx layout.Context) {
	for _, id := range u.statusAssumed {
		if u.cardsDrawn[id] != u.frameN {
			u.WakeAt(gtx.Now)
		}
	}
	u.statusAssumed = u.statusAssumed[:0]
	if len(u.cardsDrawn) > 64 {
		for id, f := range u.cardsDrawn {
			if f+2 < u.frameN {
				delete(u.cardsDrawn, id)
			}
		}
	}
}

func rowStatusWords(p core.RowProgress, now time.Time) string {
	if said := p.Said(now); said != "" {
		return p.Doing + " · " + said
	}
	parts := []string{p.Doing}
	if w := p.Words(); w != "" {
		parts = append(parts, w)
	}
	if !p.Started.IsZero() {
		parts = append(parts, uiview.StepTime(max(now.Sub(p.Started), 0)))
	}
	return strings.Join(parts, " · ")
}

func (u *UI) CancelOf(card core.ApprovalCard, now time.Time) (core.ApprovalItem, core.RowProgress, bool) {
	row, _, _, ok := card.Applying()
	if !ok {
		return core.ApprovalItem{}, core.RowProgress{}, false
	}
	p, _ := u.state.RowNow(card, row)
	if p.Cancel == nil && p.NoCancel == "" {
		p.Cancel, p.Cancelling = core.CancelRow{CardID: card.ID, ItemID: row.ID}, card.StopAfter == row.ID
		p.EndsFirst = true
	}
	if !card.WroteWhileApplying.IsZero() || p.Started.IsZero() || now.Sub(p.Started) >= core.CancelAfter || u.AskApproved[card.ID] {
		return row, p, true
	}
	u.WakeAt(p.Started.Add(core.CancelAfter))
	return row, p, false
}

func (u *UI) cancelPulse(gtx layout.Context, since time.Duration) float32 {
	const once = 1200 * time.Millisecond
	if since < 0 || since >= once || u.state.Settings.PulseOff {
		return 0
	}
	gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(pulseFrame)})
	if u.reduceMotion {
		return 1
	}
	return float32((1 - math.Cos(2*math.Pi*float64(since)/float64(once))) / 2)
}

func (u *UI) pulsed(gtx layout.Context, level float32, w layout.Widget) layout.Dimensions {
	if level <= 0 {
		return w(gtx)
	}
	m := op.Record(gtx.Ops)
	dims := w(gtx)
	call := m.Stop()
	grow := gtx.Dp(3)
	c := theme.Accent
	c.A = uint8(float32(c.A) * 0.45 * level)
	st := op.Offset(image.Pt(-grow, -grow)).Push(gtx.Ops)
	kit.FillRoundRect(gtx, image.Pt(dims.Size.X+2*grow, dims.Size.Y+2*grow), c, gtx.Dp(theme.Radius)+grow)
	st.Pop()
	call.Add(gtx.Ops)
	return dims
}

func (u *UI) CancelButton(gtx layout.Context, card core.ApprovalCard, c *widget.Clickable, id string, p core.RowProgress) layout.Dimensions {
	if p.NoCancel != "" {
		return u.DisabledButton(gtx, id, "Cancel", uiview.Sentence(p.NoCancel))
	}
	if c.Clicked(gtx) && !p.Cancelling {
		u.sink.Push(p.Cancel)
	}
	level := float32(0)
	if !card.WroteWhileApplying.IsZero() {
		level = u.cancelPulse(gtx, gtx.Now.Sub(card.WroteWhileApplying))
	}
	return u.pulsed(gtx, level, func(gtx layout.Context) layout.Dimensions {
		return u.BusyButton(gtx, c, id, "Cancel", false, p.Cancelling)
	})
}

func (u *UI) rowTitle(it core.ApprovalItem) string {
	switch it.Kind {
	case core.KindUseSpace:
		title, _ := u.state.UseWords(it)
		return title
	case core.KindCreateWorktree:
		if others := it.Param(core.ParamBeside); others != "" && core.InWorktree(it) {
			return core.BesideHead(it.Param(core.ParamAgentName), it.Param("branch"), others)
		}
		if core.InWorktree(it) && !core.Continues(it) {
			return core.InWorktreeHead(it.Param(core.ParamAgentName), it.Param("branch"))
		}
		if core.NoAgent(it) {
			return strings.SplitN(it.Title, " / ", 2)[0] + " / " + it.Param("branch") + " · no agent"
		}
		return strings.SplitN(it.Title, " / ", 2)[0] + " / " + it.Param("branch")
	}
	return it.Title
}

func (u *UI) outcomeTitle(card core.ApprovalCard, it core.ApprovalItem) string {
	if it.Kind == core.KindCreateWorktree && core.Continues(it) {
		return u.continueTitle(card, it)
	}
	return u.rowTitle(it)
}

func (u *UI) outcomeRow(gtx layout.Context, card core.ApprovalCard, it core.ApprovalItem, large bool) layout.Dimensions {
	r := u.RowOf(card, it, large)
	u.RowInput(gtx, card, it, r)
	id := "card:" + string(card.Caller) + ":row:" + string(it.ID)
	now := gtx.Now
	p, live := u.state.RowNow(card, it)
	title := u.outcomeTitle(card, it)
	titleInk, detailInk := theme.Text, theme.TextDim
	var glyph *widget.Icon
	glyphInk := theme.TextDim
	detail := ""
	waitWords, holds := "", false
	if it.Result == core.ResultRunning {
		waitWords, holds = u.continueWaits(card, now)
	}
	switch it.Result {
	case core.ResultRunning:
		detail = kit.CmpOr(shipview.LiveWords(p), p.Doing)
		if detail == title {
			detail = ""
		}
		if holds {
			detail = waitWords
			if len(card.Items) == 1 {
				detail = strings.TrimPrefix(waitWords, u.CardTitle(card)+" · ")
			}
		}
	case core.ResultPending:
		glyph, glyphInk, titleInk = u.icons.Todo, theme.TextFaint, theme.TextDim
		detail = card.AfterWhat(it)
	case core.ResultDone:
		glyph, glyphInk = u.icons.CheckOK, theme.PROpen
		detail = cmp.Or(u.tabWaitWords(it), it.Note, it.Detail)
	case core.ResultFailed:
		glyph, glyphInk, detailInk = u.icons.CheckFail, theme.Danger, theme.Danger
		detail = it.Error
	case core.ResultCancelled, core.ResultNotRun:
		glyph, titleInk = u.icons.Hide, theme.TextDim
		detail = it.Error
	case core.ResultInterrupted:
		glyph, glyphInk = u.icons.Info, theme.Batch
		detail = "running when bento quit"
	case core.ResultRejected:
		glyph, glyphInk, titleInk = u.icons.Close, theme.TextFaint, theme.TextFaint
		detail = "unticked, not run"
	}
	took := ""
	switch {
	case holds:
	case live && !p.Started.IsZero():
		took = uiview.StepTime(max(now.Sub(p.Started), 0))
	case it.Result != core.ResultDone && it.Progress != nil && !it.Progress.Started.IsZero() && !it.Progress.Ended.IsZero():
		took = uiview.StepTime(it.Progress.Ended.Sub(it.Progress.Started))
	}
	output := it.Output
	if live {
		output = p.Output
	}
	if r.OutputOpen == nil && it.Result == core.ResultFailed && output != "" {
		open := true
		r.OutputOpen = &open
	}
	if r.Output.Clicked(gtx) {
		open := !(r.OutputOpen != nil && *r.OutputOpen)
		r.OutputOpen = &open
	}
	waiting, waits := u.state.TabWaitOf(it)
	engine := ""
	if waits && waiting.Sandbox.EngineDown != "" && detect.App(waiting.Sandbox.EngineDown) != "" {
		engine = waiting.Sandbox.EngineDown
	}
	if r.Engine.Clicked(gtx) && engine != "" && u.sandbox != nil {
		u.sandbox.OpenEngine(engine)
	}
	if r.Again.Clicked(gtx) && waits {
		u.sink.Push(core.RestartPane{PaneID: waiting.ID})
	}
	if r.OpenIt.Clicked(gtx) {
		u.OpenContinued(it)
	}

	restartName, restarts := u.ToolRestart(card, it)
	if r.RestartCaller.Clicked(gtx) && restarts {
		u.Restart([]core.ID{card.Caller}, core.PendingRestart{From: core.RestartFromChange})
	}
	_, _, opens := u.ContinueOpenOf(it)
	agentLink, openAgent := u.spaceAgentLink(it)
	if r.OpenAgent.Clicked(gtx) && openAgent != nil {
		openAgent()
	}
	stopped := card.State == core.CardDone && (it.Result == core.ResultFailed || it.Result == core.ResultCancelled)
	retry := stopped && !it.NoRetry
	head := func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				size := unit.Dp(16)
				return u.Area(id+":"+kit.CmpOr(string(it.Result), "pending"), func(gtx layout.Context) layout.Dimensions {
					if glyph == nil {
						gtx.Constraints.Min = image.Pt(gtx.Dp(size), gtx.Dp(size))
						return layout.Center.Layout(gtx, u.Loader(theme.Accent, uiview.LoaderSmall))
					}
					return kit.SmallIconColour(gtx, glyph, size, glyphInk)
				})(gtx)
			}),
			kit.Hspace(8),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return kit.SmallIconColour(gtx, u.KindIcon(it.Kind), 15, theme.TextDim)
			}),
			kit.Hspace(8),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				l := u.Label(theme.FontUIMedium, theme.TextSize, titleInk, title)
				l.MaxLines = 1
				return u.Area(id+":title", l.Layout)(gtx)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if took == "" {
					return layout.Dimensions{}
				}
				return layout.Inset{Left: 8}.Layout(gtx, u.Area(id+":took", u.Label(theme.Digits(theme.FontUI), theme.TextSizeSmall, theme.TextDim, took).Layout))
			}),
		)
	}
	under := []layout.FlexChild{}
	line := func(lid, text string, ink color.NRGBA, maxLines int) {
		if text == "" {
			return
		}
		under = append(under, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			l := u.Label(theme.FontUI, theme.TextSizeSmall, ink, text)
			l.MaxLines = maxLines
			return layout.Inset{Top: 2}.Layout(gtx, u.Area(lid, l.Layout))
		}))
	}
	if restarts {
		label := "Restart " + restartName
		under = append(under, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.LinkedText(gtx, id+":detail", detail+" · "+label, label, &r.RestartCaller, id+":restart-caller", theme.TextSizeSmall, detailInk)
			})
		}))
	} else if agentLink != "" {
		under = append(under, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.LinkedText(gtx, id+":detail", detail+" · "+agentLink, agentLink, &r.OpenAgent, id+":open-agent", theme.TextSizeSmall, detailInk)
			})
		}))
	} else if opens {
		under = append(under, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.LinkedText(gtx, id+":detail", detail+" · Show Tab", "Show Tab", &r.OpenIt, id+":open-it", theme.TextSizeSmall, detailInk)
			})
		}))
	} else {
		line(id+":detail", detail, detailInk, 3)
	}
	if made := u.MadeLinks(it, r, id); made != nil {
		under = append(under, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 3}.Layout(gtx, made)
		}))
	}
	if it.Result == core.ResultRunning && core.Continues(it) && it.Kind == core.KindCreateWorktree {
		under = append(under, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 4}.Layout(gtx, u.continueLive(card, it, r, id))
		}))
	}
	if it.Result == core.ResultFailed {
		line(id+":facts", it.FailFacts, theme.TextDim, 4)
	}
	if waits {
		under = append(under, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				buttons := []layout.FlexChild{}
				if engine != "" {
					buttons = append(buttons, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.SmallButton(gtx, &r.Engine, id+":start-engine", "Start "+engine, false)
					}), kit.Hspace(theme.Pad))
				}
				buttons = append(buttons, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.SmallButton(gtx, &r.Again, id+":try-again", "Try Again", false)
				}))
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, buttons...)
			})
		}))
	}
	if stopped && it.NoRetry {
		line(id+":retry-why", kit.CmpOr(it.RetryWhy, "Retry would fail the same way."), theme.TextDim, 3)
	}
	openOutput := it.Result == core.ResultFailed && output != "" && !live
	if retry || openOutput {
		under = append(under, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				links := []layout.FlexChild{}
				if openOutput {
					links = append(links, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.RowOutputLink(gtx, it, r, id, output)
					}))
				}
				if retry {
					if len(links) > 0 {
						links = append(links, kit.Hspace(theme.Pad))
					}
					links = append(links, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.SmallButton(gtx, &r.Retry, id+":retry", "Retry From Here", false)
					}))
				}
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, links...)
			})
		}))
	}
	if live && p.Percent > 0 {
		under = append(under, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 5, Bottom: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.noticeBar(gtx, p.Percent)
			})
		}))
	}
	if live {
		line(id+":note", p.Note, theme.TextDim, 2)
	}
	if live && !holds && u.RowLineShows(gtx, p) {
		under = append(under, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.RowLineUnder(gtx, card, it, p, 0)
		}))
	}
	if it.Kind == core.KindUseSpace && it.Result == core.ResultDone && it.Out["space"] != "" {
		if pick, _ := core.ParseUsePick(it.Param(core.UseParamPick)); pick.Clone {
			line(id+":scripts", "Its scripts on your Mac ask the first time they would run, each with its text.", theme.TextDim, 2)
		}
	}
	if output != "" {
		open := r.OutputOpen != nil && *r.OutputOpen
		label := "Show the Whole Log"
		if open {
			label = "Hide the Log"
		}
		under = append(under, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.LinkSized(gtx, &r.Output, id+":output", label, theme.TextSizeSmall)
			})
		}))
		if open {
			under = append(under, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.OutputBox(gtx, id+":output-text", uiview.Output{Text: output, Failed: it.Result == core.ResultFailed, Ended: !live}, &r.Out)
				})
			}))
		}
	}
	return layout.Inset{Left: 12, Right: 8, Top: 6, Bottom: 7}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(head),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if len(under) == 0 {
					return layout.Dimensions{}
				}
				return layout.Inset{Left: 16 + 8 + 15 + 8, Right: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx, under...)
				})
			}),
		)
	})
}

func (u *UI) tabWaitWords(it core.ApprovalItem) string {
	id := core.ID(it.Out[core.RowOutWaitsIn])
	if id == "" || it.Kind != core.KindCreateWorktree {
		return ""
	}
	_, _, p, ok := u.state.Pane(id)
	if !ok {
		return ""
	}
	who := kit.CmpOr(it.Param(core.ParamAgentName), string(core.AgentClaude))
	switch p.Sandbox.Phase {
	case core.PhaseBlocked:
		problem := strings.TrimSuffix(kit.CmpOr(p.Sandbox.Problem, "Its start stopped"), ".")
		return who + " waits in its tab. " + problem + "."
	case core.PhasePreparing, core.PhaseBuilding:
		return who + " is starting in its tab"
	case core.PhaseRunning:
		return who + " started in its tab"
	}
	return ""
}

func (u *UI) KeptWords(card core.ApprovalCard) string {
	for _, it := range card.Items {
		if _, ok := u.state.TabWaitOf(it); ok {
			return "This card stays until " + kit.CmpOr(it.Param(core.ParamAgentName), string(core.AgentClaude)) + " starts in its tab."
		}
	}
	return ""
}

func (u *UI) showCard(card core.ApprovalCard) {
	switch {
	case card.Caller == core.CallerConcierge:
		u.ShowConcierge()
	case card.Caller == core.CallerStart:
		u.sink.Push(core.SetCardLarge{CardID: card.ID, Large: true})
	case card.ShipFor() != "":
		u.sink.Push(core.OpenShip{WorktreeID: card.ShipFor()})
	default:
		if ag, ok := u.state.AgentForPane(card.Caller); ok {
			u.GoToAgent(ag.ID)
		}
	}
}

func (u *UI) rowStatus(gtx layout.Context, c *widget.Clickable) layout.Dimensions {
	for i := len(u.state.Approvals) - 1; i >= 0; i-- {
		card := u.state.Approvals[i]
		if !card.Running() {
			continue
		}
		row, _, _, ok := card.Applying()
		if !ok {
			continue
		}
		p, ok := u.state.RowNow(card, row)
		if !ok || p.Doing == "" {
			continue
		}
		if u.cardOnScreen(card.ID) {
			u.statusAssumed = append(u.statusAssumed, card.ID)
			continue
		}
		if c.Clicked(gtx) {
			u.showCard(card)
		}
		text := rowStatusWords(p, gtx.Now)
		if waits, ok := u.continueWaits(card, gtx.Now); ok {
			text = waits
		}
		return layout.Inset{Left: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return u.QuietControl(gtx, c, "status:applying", func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "· ").Layout),
					layout.Rigid(u.Loader(theme.StatusColor(core.Working), uiview.LoaderSmall)),
					kit.Hspace(theme.PadSmall),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						l := u.Label(theme.Digits(theme.FontUI), theme.TextSizeSmall, theme.TextDim, text)
						l.MaxLines = 1
						return u.Area("status:applying:text", l.Layout)(gtx)
					}),
				)
			})
		})
	}
	return layout.Dimensions{}
}

func (u *UI) followsCardRow(n core.Notice) bool {
	_, _, ok := u.state.NoticeRow(n)
	return ok
}

func (u *UI) ApplyingLine(gtx layout.Context, card core.ApprovalCard) layout.Dimensions {
	u.CardDrawn(card.ID)
	w := u.CardWidgets(card.ID)
	id := "card:" + string(card.Caller) + ":applying"
	text := u.CardTitle(card)
	if _, _, of, ok := card.Applying(); ok && of == 1 {
		name, detail, when := u.RowSentenceOf(card)
		text = uiview.JoinNonEmpty(" · ", name, detail, when)
	} else if row, _, _, ok := card.Applying(); ok {
		if p, ok := u.state.RowNow(card, row); ok {
			text += " · " + rowStatusWords(p, gtx.Now)
		}
	}
	_, p, cancel := u.CancelOf(card, gtx.Now)
	return u.Box(gtx, theme.Accent, theme.Surface, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return layout.Inset{Left: 10, Right: 8, Top: 6, Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(u.Loader(theme.Accent, uiview.LoaderRegular)),
				kit.Hspace(8),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					l := u.Label(theme.Digits(theme.FontUI), theme.TextSizeSmall, theme.Text, text)
					l.MaxLines = 1
					return u.Area(id, l.Layout)(gtx)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if !cancel {
						return layout.Dimensions{}
					}
					return layout.Inset{Left: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return u.CancelButton(gtx, card, &w.CancelRow, id+":cancel", p)
					})
				}),
			)
		})
	})
}
