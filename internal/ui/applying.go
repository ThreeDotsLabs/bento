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
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

func (u *UI) cardDrawn(id core.ID) {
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
			u.wakeAt(gtx.Now)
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

func liveWords(p core.RowProgress) string {
	w := p.Words()
	if p.Step != "" && p.Line != "" {
		w += " · " + p.Line
	}
	return w
}

func rowStatusWords(p core.RowProgress, now time.Time) string {
	parts := []string{p.Doing}
	if w := p.Words(); w != "" {
		parts = append(parts, w)
	}
	if !p.Started.IsZero() {
		parts = append(parts, stepTime(max(now.Sub(p.Started), 0)))
	}
	return strings.Join(parts, " · ")
}

func (u *UI) cancelOf(card core.ApprovalCard, now time.Time) (core.ApprovalItem, core.RowProgress, bool) {
	row, _, _, ok := card.Applying()
	if !ok {
		return core.ApprovalItem{}, core.RowProgress{}, false
	}
	p, _ := u.state.RowNow(card, row)
	if p.Cancel == nil {
		p.Cancel, p.Cancelling = core.CancelRow{CardID: card.ID, ItemID: row.ID}, card.StopAfter == row.ID
		p.EndsFirst = true
	}
	if !card.WroteWhileApplying.IsZero() || p.Started.IsZero() || now.Sub(p.Started) >= core.CancelAfter {
		return row, p, true
	}
	u.wakeAt(p.Started.Add(core.CancelAfter))
	return row, p, false
}

func cancelWords(it core.ApprovalItem, p core.RowProgress) string {
	switch {
	case p.Cancelling && p.EndsFirst:
		return "Cancelled: " + core.RowNoun(it) + " ends, and the rows after it don't run."
	case p.EndsFirst:
		return "Cancel lets " + core.RowNoun(it) + " end; the rows after it don't run."
	case it.Kind == core.KindUseSpace:
		return "Cancel stops the clone and removes its half-made folder; the rows after it don't run."
	case it.Kind == core.KindCreateWorktree && core.InWorktree(it):
		return "Cancel stops " + core.RowNoun(it) + "; the worktree and its files stay; the rows after it don't run."
	case it.Kind == core.KindCreateWorktree:
		return "Cancel stops the worktree's creation and removes what it made; the rows after it don't run."
	}
	return "Cancel stops " + core.RowNoun(it) + "; the rows after it don't run."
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
	fillRoundRect(gtx, image.Pt(dims.Size.X+2*grow, dims.Size.Y+2*grow), c, gtx.Dp(theme.Radius)+grow)
	st.Pop()
	call.Add(gtx.Ops)
	return dims
}

func (u *UI) cancelButton(gtx layout.Context, card core.ApprovalCard, c *widget.Clickable, id string, p core.RowProgress) layout.Dimensions {
	if c.Clicked(gtx) && !p.Cancelling {
		u.sink.Push(p.Cancel)
	}
	level := float32(0)
	if !card.WroteWhileApplying.IsZero() {
		level = u.cancelPulse(gtx, gtx.Now.Sub(card.WroteWhileApplying))
	}
	return u.pulsed(gtx, level, func(gtx layout.Context) layout.Dimensions {
		return u.busyButton(gtx, c, id, "Cancel", false, p.Cancelling)
	})
}

func (u *UI) rowTitle(it core.ApprovalItem) string {
	switch it.Kind {
	case core.KindUseSpace:
		title, _ := u.state.UseWords(it)
		return title
	case core.KindCreateWorktree:
		if core.InWorktree(it) && !core.Continues(it) {
			return core.InWorktreeHead(it.Param(core.ParamAgentName), it.Param("branch"))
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
	r := u.rowOf(card, it, large)
	u.rowInput(gtx, card, it, r)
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
		detail = cmpOr(liveWords(p), p.Doing)
		if holds {
			detail = waitWords
		}
	case core.ResultPending:
		glyph, glyphInk, titleInk = u.icons.todo, theme.TextFaint, theme.TextDim
		detail = card.AfterWhat(it)
	case core.ResultDone:
		glyph, glyphInk = u.icons.checkOK, theme.PROpen
		detail = cmp.Or(u.tabWaitWords(it), it.Note, it.Detail)
	case core.ResultFailed:
		glyph, glyphInk, detailInk = u.icons.checkFail, theme.Danger, theme.Danger
		detail = it.Error
	case core.ResultCancelled, core.ResultNotRun:
		glyph, titleInk = u.icons.hide, theme.TextDim
		detail = it.Error
	case core.ResultInterrupted:
		glyph, glyphInk = u.icons.info, theme.Batch
		detail = "running when bento quit"
	case core.ResultRejected:
		glyph, glyphInk, titleInk = u.icons.close, theme.TextFaint, theme.TextFaint
		detail = "unticked, not run"
	}
	took := ""
	switch {
	case holds:
	case live && !p.Started.IsZero():
		took = stepTime(max(now.Sub(p.Started), 0))
	case it.Result != core.ResultDone && it.Progress != nil && !it.Progress.Started.IsZero() && !it.Progress.Ended.IsZero():
		took = stepTime(it.Progress.Ended.Sub(it.Progress.Started))
	}
	output := it.Output
	if live {
		output = p.Output
	}
	if r.outputOpen == nil && it.Result == core.ResultFailed && output != "" {
		open := true
		r.outputOpen = &open
	}
	if r.output.Clicked(gtx) {
		open := !(r.outputOpen != nil && *r.outputOpen)
		r.outputOpen = &open
	}
	waiting, waits := u.state.TabWaitOf(it)
	engine := ""
	if waits && waiting.Sandbox.EngineDown != "" && detect.App(waiting.Sandbox.EngineDown) != "" {
		engine = waiting.Sandbox.EngineDown
	}
	if r.engine.Clicked(gtx) && engine != "" && u.sandbox != nil {
		u.sandbox.OpenEngine(engine)
	}
	if r.again.Clicked(gtx) && waits {
		u.sink.Push(core.RestartPane{PaneID: waiting.ID})
	}
	if r.openIt.Clicked(gtx) {
		u.openContinued(it)
	}
	restartName, restarts := u.toolRestart(card, it)
	if r.restartCaller.Clicked(gtx) && restarts {
		u.restart([]core.ID{card.Caller}, core.PendingRestart{})
	}
	_, _, opens := u.continueOpenOf(it)
	retry := card.State == core.CardDone && (it.Result == core.ResultFailed || it.Result == core.ResultCancelled)
	head := func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				size := unit.Dp(16)
				return u.area(id+":"+cmpOr(string(it.Result), "pending"), func(gtx layout.Context) layout.Dimensions {
					if glyph == nil {
						gtx.Constraints.Min = image.Pt(gtx.Dp(size), gtx.Dp(size))
						return layout.Center.Layout(gtx, u.loader(theme.Accent, loaderSmall))
					}
					return smallIconColour(gtx, glyph, size, glyphInk)
				})(gtx)
			}),
			hspace(8),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return smallIconColour(gtx, u.kindIcon(it.Kind), 15, theme.TextDim)
			}),
			hspace(8),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				l := u.label(theme.FontUIMedium, theme.TextSize, titleInk, title)
				l.MaxLines = 1
				return u.area(id+":title", l.Layout)(gtx)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if took == "" {
					return layout.Dimensions{}
				}
				return layout.Inset{Left: 8}.Layout(gtx, u.area(id+":took", u.label(theme.FontMono, theme.TextSizeSmall, theme.TextDim, took).Layout))
			}),
		)
	}
	under := []layout.FlexChild{}
	line := func(lid, text string, ink color.NRGBA, maxLines int) {
		if text == "" {
			return
		}
		under = append(under, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			l := u.label(theme.FontUI, theme.TextSizeSmall, ink, text)
			l.MaxLines = maxLines
			return layout.Inset{Top: 2}.Layout(gtx, u.area(lid, l.Layout))
		}))
	}
	if restarts {
		label := "Restart " + restartName
		under = append(under, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.linkedText(gtx, id+":detail", detail+" · "+label, label, &r.restartCaller, id+":restart-caller", theme.TextSizeSmall, detailInk)
			})
		}))
	} else if opens {
		under = append(under, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.linkedText(gtx, id+":detail", detail+" · Open Its Tab", "Open Its Tab", &r.openIt, id+":open-it", theme.TextSizeSmall, detailInk)
			})
		}))
	} else {
		line(id+":detail", detail, detailInk, 3)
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
				links := []layout.FlexChild{}
				if engine != "" {
					links = append(links, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.linkSized(gtx, &r.engine, id+":start-engine", "Start "+engine, theme.TextSizeSmall)
					}), hspace(theme.Pad))
				}
				links = append(links, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.linkSized(gtx, &r.again, id+":try-again", "Try Again", theme.TextSizeSmall)
				}))
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx, links...)
			})
		}))
	}
	if retry {
		under = append(under, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				links := []layout.FlexChild{}
				if it.TeamCommit() && it.Result == core.ResultFailed && output != "" {
					links = append(links, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.teamOutputLink(gtx, it, r, id, output)
					}), hspace(theme.Pad))
				}
				links = append(links, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.linkSized(gtx, &r.retry, id+":retry", "Retry From Here", theme.TextSizeSmall)
				}))
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx, links...)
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
	if it.Kind == core.KindUseSpace && it.Result == core.ResultDone && it.Out["space"] != "" {
		if pick, _ := core.ParseUsePick(it.Param(core.UseParamPick)); pick.Clone {
			line(id+":scripts", "Its scripts on your Mac ask the first time they would run, each with its text.", theme.TextDim, 2)
		}
	}
	if output != "" {
		open := r.outputOpen != nil && *r.outputOpen
		label := "▸ Show output"
		if open {
			label = "▾ Hide output"
		}
		under = append(under, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.linkSized(gtx, &r.output, id+":output", label, theme.TextSizeSmall)
			})
		}))
		if open {
			under = append(under, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.outputBox(gtx, id+":output-text", output, &r.outputSel)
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
	who := cmpOr(it.Param(core.ParamAgentName), string(core.AgentClaude))
	switch p.Sandbox.Phase {
	case core.PhaseBlocked:
		problem := strings.TrimSuffix(p.Sandbox.Problem, ".")
		if rest, ok := strings.CutPrefix(problem, "You "); ok {
			problem = "you " + rest
		}
		return who + " waits in its tab: " + cmpOr(problem, "its start stopped")
	case core.PhasePreparing, core.PhaseBuilding:
		return who + " is starting in its tab"
	case core.PhaseRunning:
		return who + " started in its tab"
	}
	return ""
}

func (u *UI) keptWords(card core.ApprovalCard) string {
	for _, it := range card.Items {
		if _, ok := u.state.TabWaitOf(it); ok {
			return "This card stays until " + cmpOr(it.Param(core.ParamAgentName), string(core.AgentClaude)) + " starts in its tab."
		}
	}
	return ""
}

func (u *UI) showCard(card core.ApprovalCard) {
	switch {
	case card.Caller == core.CallerConcierge:
		u.showConcierge()
	case card.Caller == core.CallerStart:
		u.sink.Push(core.SetCardLarge{CardID: card.ID, Large: true})
	case card.ShipFor() != "":
		u.sink.Push(core.OpenShip{WorktreeID: card.ShipFor()})
	default:
		if ag, ok := u.state.AgentForPane(card.Caller); ok {
			u.goToAgent(ag.ID)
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
			return u.quietControl(gtx, c, "status:applying", func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "· ").Layout),
					layout.Rigid(u.loader(theme.StatusColor(core.Working), loaderSmall)),
					hspace(theme.PadSmall),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						l := u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, text)
						l.MaxLines = 1
						return u.area("status:applying:text", l.Layout)(gtx)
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

func (u *UI) applyingLine(gtx layout.Context, card core.ApprovalCard) layout.Dimensions {
	u.cardDrawn(card.ID)
	w := u.cardWidgets(card.ID)
	id := "card:" + string(card.Caller) + ":applying"
	text := u.cardTitle(card)
	if row, _, _, ok := card.Applying(); ok {
		if p, ok := u.state.RowNow(card, row); ok {
			text += " · " + rowStatusWords(p, gtx.Now)
		}
	}
	_, p, cancel := u.cancelOf(card, gtx.Now)
	return u.box(gtx, theme.Accent, theme.Surface, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return layout.Inset{Left: 10, Right: 8, Top: 6, Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(u.loader(theme.Accent, loaderRegular)),
				hspace(8),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					l := u.label(theme.FontUI, theme.TextSizeSmall, theme.Text, text)
					l.MaxLines = 1
					return u.area(id, l.Layout)(gtx)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if !cancel {
						return layout.Dimensions{}
					}
					return layout.Inset{Left: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return u.cancelButton(gtx, card, &w.cancelRow, id+":cancel", p)
					})
				}),
			)
		})
	})
}
