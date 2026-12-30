package shipview

import (
	"fmt"
	"image/color"
	"regexp"
	"strings"

	"gioui.org/layout"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/forge"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type shipPRNow struct {
	n                    int
	detail               forge.Detail
	read, merged, closed bool
	auto                 bool
	w                    forge.Words
}

func (p shipPRNow) words() forge.Words {
	if p.w.Site == "" {
		return uiview.WordsOf(nil, "")
	}
	return p.w
}

func (u *ShipView) shipPROf(c *ShipCtx) shipPRNow {
	p := shipPRNow{n: c.Card.ShipPR(), w: u.WordsOf(c.Wt.ID)}
	if p.n == 0 {
		return p
	}
	if u.Pulls() != nil {
		if d, ok := u.Pulls().PRDetail(c.Wt.ID, p.n); ok && d.PR.Number == p.n {
			p.detail, p.read = d, true
			p.merged, p.closed = d.PR.State == "MERGED", d.PR.State == "CLOSED"
		}
		if pr, ok := u.Pulls().PRForBranch(c.Wt.ID); ok && pr.Number == p.n && !p.read {
			p.merged, p.closed = pr.State == "MERGED", pr.State == "CLOSED"
		}
	}
	if f, ok := u.FreshnessOf(c.Wt.ID); ok && f.PR != nil && f.PR.Number == p.n {
		p.merged, p.closed = true, false
	}
	merge, done := shipRow(c.Card, core.RefMerge)
	enabled := done && merge.Result == core.ResultDone && core.MergeWhen(merge.Param("when")) == core.MergeReady && merge.Out["merge"] != "merged"
	switch {
	case p.merged || p.closed:
	case p.read:
		p.auto = p.detail.AutoMerge != nil
	default:
		p.auto = enabled
	}
	return p
}

func (u *ShipView) shipOutcome(gtx layout.Context, c *ShipCtx) []layout.Widget {
	p := u.shipPROf(c)
	var rows []layout.Widget
	if stop := u.shipStopNotice(gtx, c); stop != nil {
		rows = append(rows, stop)
	}
	for _, st := range shipListSteps(c.Card) {
		num, it := st.n, shipOutcomeItem(st)
		rows = append(rows, func(gtx layout.Context) layout.Dimensions { return u.shipOutcomeRow(gtx, c, p, num, it) })
	}
	if words := u.shipTakeBackWords(c, p); words != "" {
		rows = append(rows, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: theme.Pad}.Layout(gtx, u.Area("ship:take-back", u.NoteColour(words, theme.TextDim)))
		})
	}
	return rows
}

func (u *ShipView) shipStopNotice(gtx layout.Context, c *ShipCtx) layout.Widget {
	f, ok := c.Card.Failed()
	if !ok || c.Card.State != core.CardDone || f.Item.Error == "" {
		return nil
	}
	it := f.Item
	title, text, _ := strings.Cut(strings.TrimSpace(it.Error), ". ")
	if text != "" {
		text = strings.TrimSuffix(text, ".") + "."
	}
	n := kit.Notice{ID: "ship:stopped", Kind: kit.NoticeBad, Title: strings.TrimSuffix(title, "."), Text: text}
	var under layout.Widget
	if it.Kind == core.KindPush && it.Out["refused_commit"] != "" {
		n.Actions, under = u.shipRefusedPush(gtx, c, it, "ship:outcome:"+it.RefOf())
	}
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: 8, Bottom: shipNoticeGap}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.NoticeView(gtx, n) }),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if under == nil {
						return layout.Dimensions{}
					}
					return layout.Inset{Top: theme.Pad}.Layout(gtx, under)
				}),
			)
		})
	}
}

func shipOutcomeItem(st shipStepRef) core.ApprovalItem {
	if st.row {
		return *st.it
	}
	c := st.commit
	return core.ApprovalItem{ID: core.ID("commit:" + c.OID), Kind: core.KindCommit, Result: core.ResultDone,
		Out: map[string]string{"commit": c.OID}, Step: &core.ShipStep{Message: c.Message}}
}

func (u *ShipView) shipTakeBackWords(c *ShipCtx, p shipPRNow) string {
	if c.Card.Running() {
		return ""
	}
	if p.merged {
		return "Everything in " + c.Wt.Branch + " is on " + kit.CmpOr(p.detail.PR.BaseRef, "the base") + " now."
	}
	done := func(ref string) bool {
		it, ok := shipRow(c.Card, ref)
		return ok && it.Result == core.ResultDone
	}
	var cannot []string
	if done(core.RefPush) {
		cannot = append(cannot, "Pushed")
	}
	if done(core.RefOpenPR) {
		cannot = append(cannot, "opened")
	}
	var lines []string
	switch len(cannot) {
	case 2:
		lines = append(lines, "Pushed commits and opened "+p.words().PRs+" can't be undone from here.")
	case 1:
		lines = append(lines, uiview.UpperFirst(cannot[0])+" can't be undone from here.")
	}
	if p.auto {
		lines = append(lines, "Auto-merge can be disabled until "+p.words().Site+" merges.")
	}
	if c.hasAg {
		lines = append(lines, "Anything else goes to "+c.Callee+" ("+u.Hint(keymap.ShipView)+").")
	}
	return strings.Join(lines, " ")
}

func (u *ShipView) shipOutcomeRow(gtx layout.Context, c *ShipCtx, p shipPRNow, num int, it core.ApprovalItem) layout.Dimensions {
	id := "ship:outcome:" + it.RefOf()
	st := c.St
	glyph, ink := u.Icons().CheckOK, theme.PROpen
	mark := kit.CmpOr(string(it.Result), "pending")
	text, target, after := shipOutcomeWords(c, p, it)
	afterFace := theme.FontUI
	if it.Result == core.ResultFailed && c.Card.State == core.CardDone {
		after = ""
	}
	var live core.RowProgress
	running := false
	if it.Result == core.ResultRunning {
		if live, running = u.State().RowNow(c.Card, it); running {
			after = LiveWords(live)
			if !live.Started.IsZero() {
				after = strings.TrimPrefix(after+" · "+uiview.StepTime(max(gtx.Now.Sub(live.Started), 0)), " · ")
				afterFace = theme.Digits(afterFace)
			}
		}
	}
	textInk := theme.Text
	var right layout.Widget
	var under layout.Widget
	switch it.Result {
	case core.ResultRunning:
		glyph = nil
	case core.ResultFailed:
		glyph, ink, textInk = u.Icons().CheckFail, theme.Danger, theme.Danger
	case core.ResultNotRun, core.ResultSkipped:
		glyph, ink, textInk = u.Icons().Hide, theme.TextFaint, theme.TextDim
	case core.ResultCancelled:
		glyph, textInk = u.Icons().Hide, theme.TextDim
	case core.ResultInterrupted:
		glyph, ink = u.Icons().Info, theme.Batch
	case core.ResultRejected:
		glyph, ink, textInk = u.Icons().Close, theme.TextFaint, theme.TextDim
	case core.ResultPending:
		glyph, ink, textInk = u.Icons().Todo, theme.TextFaint, theme.TextDim
	}
	switch it.Kind {
	case core.KindCommit:
		if run := c.Wt.Changes.Run; it.Result == core.ResultFailed && run != nil && !run.Running {
			k := uiview.HomeShip
			if c.Tab == "" {
				k = uiview.HomeOverviewShip
			}
			tree := &u.ShipChangesOf(k).tree
			under = func(gtx layout.Context) layout.Dimensions {
				tree.handleRun(u, gtx, c.Wt)
				return tree.runRows(u, gtx, c.Wt)
			}
		}
	case core.KindOpenPR:
		if p.n > 0 && it.Result == core.ResultDone {
			if st.prTab.Clicked(gtx) {
				u.Sink().Push(core.OpenPR{WorktreeID: c.Wt.ID, Number: p.n, As: core.TabBranch})
			}
			made := madeLinksOf(it)
			if st.prWeb.Clicked(gtx) && made.url != "" && u.Pulls() != nil {
				u.Pulls().OpenURL(made.url)
			}
			right = func(gtx layout.Context) layout.Dimensions {
				tab := func(gtx layout.Context) layout.Dimensions {
					return u.LinkSized(gtx, &st.prTab, id+":pr-tab", u.WordsOf(c.Wt.ID).Short+" Tab", theme.TextSizeNote)
				}
				if made.url == "" {
					return tab(gtx)
				}
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
					layout.Rigid(tab),
					kit.Hspace(theme.Pad),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.TipWith(gtx, id+":pr-web:tip", made.host, "", kit.TipAbove, func(gtx layout.Context) layout.Dimensions {
							return u.LinkSized(gtx, &st.prWeb, id+":pr-web", made.onWeb, theme.TextSizeNote)
						})
					}),
				)
			}
		}
	case core.KindMergeOn:
		if it.Result != core.ResultDone {
			break
		}
		switch {
		case p.merged:
			glyph, ink, mark = u.Icons().Pr, theme.PRMerged, "merged"
		case p.closed:
			glyph, ink, textInk, mark = u.Icons().Pr, theme.PRClosed, theme.TextDim, "closed"
		case p.auto:
			glyph, ink = u.Icons().CheckPending, theme.CheckPending
			off := core.PRAction{WorktreeID: c.Wt.ID, Number: p.n, Kind: core.PRAutoMergeOff}
			if st.autoOff.Clicked(gtx) && !u.CommandBusy(off) {
				u.Sink().Push(off)
			}
			right = func(gtx layout.Context) layout.Dimensions {
				return u.BusyButton(gtx, &st.autoOff, "ship:auto-merge-off", "Disable Auto-Merge", false, u.CommandBusy(off))
			}
		}
		if p.read && !p.merged && !p.closed && len(p.detail.Checks) > 0 {
			box := &st.followBox
			d, wt := p.detail, c.Wt
			under = func(gtx layout.Context) layout.Dimensions {
				box.sendTo = u.prCheckSendOf(wt, d)
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, box.checkRows(u, gtx, prCheckList, d.Checks)...)
			}
		}
	}
	if running && under == nil && u.RowLineShows(gtx, live) {
		under = func(gtx layout.Context) layout.Dimensions { return u.RowLineUnder(gtx, c.Card, it, live, 0) }
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if num == 1 {
				return layout.Dimensions{}
			}
			return kit.Hline(theme.BorderLight)(gtx)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 10, Bottom: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.X = gtx.Dp(22)
						return layout.Inset{Top: 1}.Layout(gtx, u.Area(id+":n", u.Label(theme.Digits(theme.FontUI), theme.TextSizeNote, theme.TextDim, fmt.Sprint(num)).Layout))
					}),
					kit.Hspace(10),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if glyph == nil {
							return layout.Inset{Left: 2, Right: 2}.Layout(gtx, u.Loader(theme.Accent, uiview.LoaderSmall))
						}
						return u.Area(id+":"+mark, func(gtx layout.Context) layout.Dimensions {
							return kit.SmallIconColour(gtx, glyph, 16, ink)
						})(gtx)
					}),
					kit.Hspace(10),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						line := func(gtx layout.Context) layout.Dimensions {
							children := []layout.FlexChild{layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								l := u.Label(theme.FontUI, theme.TextSize, textInk, text)
								l.MaxLines = 2
								return u.Area(id, l.Layout)(gtx)
							})}
							if target != "" {
								children = append(children, kit.Hspace(theme.PadSmall), layout.Rigid(u.Label(theme.FontMono, theme.TextSizeNote, textInk, target).Layout))
							}
							if after != "" {
								children = append(children, kit.Hspace(theme.PadSmall), layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
									l := u.Label(afterFace, theme.TextSizeNote, theme.TextDim, after)
									l.MaxLines = 1
									if it.Result == core.ResultFailed {
										l.MaxLines = 3
									}
									return u.Area(id+":after", l.Layout)(gtx)
								}))
							}
							return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx, children...)
						}
						if under == nil {
							return line(gtx)
						}
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
							layout.Rigid(line),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return layout.Inset{Top: 6}.Layout(gtx, under)
							}),
						)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if right == nil {
							return layout.Dimensions{}
						}
						return layout.Inset{Left: theme.Pad}.Layout(gtx, right)
					}),
				)
			})
		}),
	)
}

func shipOutcomeWords(c *ShipCtx, p shipPRNow, it core.ApprovalItem) (text, target, after string) {
	switch it.Result {
	case core.ResultFailed, core.ResultCancelled:
		return uiview.ShipStepName(it) + " did not happen", "", it.Error
	case core.ResultNotRun:
		return uiview.ShipStepName(it), "", it.Error
	case core.ResultSkipped:
		return uiview.ShipStepName(it) + " skipped", "", it.Error
	case core.ResultRunning:
		return uiview.ShipRunning(it), "", ""
	case core.ResultInterrupted:
		return uiview.ShipStepName(it) + " was running when bento quit", "", ""
	case core.ResultRejected:
		why, _ := c.Card.ReasonHere(it)
		return uiview.ShipStepName(it), "", why
	case core.ResultPending:
		if it.LeavesOpen() {
			return "Then the " + it.PRWords().PR() + " stays open", "", ""
		}
		return uiview.ShipStepName(it) + ": waits for the steps before it", "", ""
	}
	s := it.Step
	switch it.Kind {
	case core.KindNewBranch:
		return "Made", it.Param(core.ParamNewBranch), ""
	case core.KindCommit:
		if sha := it.Out["commit"]; sha != "" {
			subject := uiview.FirstLineOf(it.CommitMessage())
			if it.Note == "committed in the Commit window" {
				subject = it.Note
			}
			return "Committed", uiview.Short7(sha), subject
		}
		return uiview.UpperFirst(uiview.ShipDone(it)), "", ""
	case core.KindPush:
		t := ""
		if s != nil {
			t = kit.CmpOr(it.Param("remote"), s.Target.Remote) + "/" + kit.CmpOr(it.Param("branch"), s.Target.Branch)
		}
		if n := shipPushCount(c.Card); n > 0 {
			return "Pushed " + kit.Plural(n, "commit", "commits") + " →", t, ""
		}
		return "Pushed →", t, ""
	case core.KindOpenPR:
		if p.n > 0 {
			return "Opened " + p.words().Ref(p.n), "", "“" + it.Param("title") + "”"
		}
	case core.KindShipReply:
		return uiview.UpperFirst(uiview.ShipDone(it)), "", ""
	case core.KindMergeOn:
		base := kit.CmpOr(it.Param("base"), p.detail.PR.BaseRef)
		if s != nil && s.Merge != nil {
			base = kit.CmpOr(s.Merge.Base, base)
		}
		base = kit.CmpOr(base, "the base")
		checks := shipChecksWords(p)
		switch {
		case p.merged:
			return "Merged into", base, checks
		case p.closed:
			return p.words().Ref(p.n) + " was closed without merging", "", ""
		case core.MergeWhen(it.Param("when")) == core.MergeNow || it.Out["merge"] == "merged":
			return "Merged into", base, ""
		case it.LeavesOpen():
			return p.words().Ref(p.n) + " left open", "", checks
		case p.auto:
			how := strings.ToLower(methodLabel(it.Param("method"))) + " into " + base
			if checks != "" {
				how += " · " + checks
			}
			return "Auto-merge", "", how
		case p.read:
			return "Auto-merge disabled", "", p.words().Ref(p.n) + " stays open"
		}
		return "Auto-merge enabled", "", ""
	}
	return uiview.UpperFirst(uiview.ShipDone(it)), "", ""
}

func shipChecksWords(p shipPRNow) string {
	if !p.read || len(p.detail.Checks) == 0 {
		return ""
	}
	t := forge.TallyOf(forge.Latest(p.detail.Checks))
	var parts []string
	for _, c := range []struct {
		n    int
		word string
	}{{t.Failed, "failed"}, {t.Running, "running"}, {t.Passed, "passed"}, {t.Cancelled, "cancelled"}, {t.Skipped, "skipped"}} {
		switch {
		case c.n == 0:
		case len(parts) == 0:
			parts = append(parts, kit.Plural(c.n, "check", "checks")+" "+c.word)
		default:
			parts = append(parts, uiview.Itoa(c.n)+" "+c.word)
		}
	}
	return strings.Join(parts, " · ")
}

var templateExpr = regexp.MustCompile(`\$\{\{.*?\}\}`)

func checkName(c forge.Check) string {
	if !strings.Contains(c.Name, "${{") {
		return c.Name
	}
	var parts []string
	for _, part := range strings.Split(c.Name, " / ") {
		part = templateExpr.ReplaceAllString(part, "")
		part = strings.Join(strings.FieldsFunc(part, func(r rune) bool { return r == '/' }), "/")
		if part = strings.TrimSpace(part); part != "" {
			parts = append(parts, part)
		}
	}
	if c.Workflow != "" && (len(parts) == 0 || parts[0] != c.Workflow) {
		parts = append([]string{c.Workflow}, parts...)
	}
	if len(parts) == 0 {
		return c.Name
	}
	return strings.Join(parts, " / ")
}

func (u *ShipView) shipOutcomeFoot(c *ShipCtx) (sentence string, ink color.NRGBA, buttons []shipFootButton) {
	st := c.St
	w := u.CardWidgets(c.Card.ID)
	p := u.shipPROf(c)
	dismiss := shipFootButton{&w.Dismiss, "ship:dismiss", "Dismiss", kit.ButtonPlain}
	switch {
	case p.merged:
		return "", theme.TextDim, []shipFootButton{dismiss, {&st.removeWT, "ship:remove-worktree", "Remove Worktree…", kit.ButtonPrimary}}
	case p.closed:
		return fmt.Sprintf("%s was closed without merging: reopen it on %s, or remove the worktree.", p.words().Ref(p.n), p.words().Site), theme.TextDim,
			[]shipFootButton{dismiss, {&st.showPR, "ship:show-pr", "Show " + p.words().PRTitle, kit.ButtonPlain}, {&st.removeWT, "ship:remove-worktree", "Remove Worktree…", kit.ButtonPlain}}
	case p.n > 0:
		return fmt.Sprintf("Stays here until %s merges or closes.", p.words().Ref(p.n)), theme.TextDim, []shipFootButton{dismiss, {&st.showPR, "ship:show-pr", "Show " + p.words().PRTitle, kit.ButtonPlain}}
	}
	return u.ShipEnded(c.Card), theme.TextDim, []shipFootButton{dismiss}
}

type shipFootButton struct {
	c     *widget.Clickable
	id    string
	label string
	kind  kit.ButtonKind
}
