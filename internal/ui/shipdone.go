package ui

import (
	"fmt"
	"image/color"
	"regexp"
	"strings"

	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/github"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type shipPRNow struct {
	n                    int
	detail               github.Detail
	read, merged, closed bool
	auto                 bool
}

func (u *UI) shipPROf(c *shipCtx) shipPRNow {
	p := shipPRNow{n: c.card.ShipPR()}
	if p.n == 0 {
		return p
	}
	if u.pulls != nil {
		if d, ok := u.pulls.PRDetail(c.wt.ID, p.n); ok && d.PR.Number == p.n {
			p.detail, p.read = d, true
			p.merged, p.closed = d.PR.State == "MERGED", d.PR.State == "CLOSED"
		}
		if pr, ok := u.pulls.PRForBranch(c.wt.ID); ok && pr.Number == p.n && !p.read {
			p.merged, p.closed = pr.State == "MERGED", pr.State == "CLOSED"
		}
	}
	if f, ok := u.freshnessOf(c.wt.ID); ok && f.PR != nil && f.PR.Number == p.n {
		p.merged, p.closed = true, false
	}
	merge, done := shipRow(c.card, core.RefMerge)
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

func (u *UI) shipOutcome(gtx layout.Context, c *shipCtx) []layout.Widget {
	p := u.shipPROf(c)
	var rows []layout.Widget
	for _, st := range shipListSteps(c.card) {
		num, it := st.n, shipOutcomeItem(st)
		rows = append(rows, func(gtx layout.Context) layout.Dimensions { return u.shipOutcomeRow(gtx, c, p, num, it) })
	}
	rows = append(rows, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			l := u.label(theme.FontUI, theme.TextSizeNote, theme.TextDim, u.shipTakeBackWords(c, p))
			l.MaxLines = 3
			return u.area("ship:take-back", l.Layout)(gtx)
		})
	})
	return rows
}

func shipOutcomeItem(st shipStepRef) core.ApprovalItem {
	if st.row {
		return *st.it
	}
	c := st.commit
	return core.ApprovalItem{ID: core.ID("commit:" + c.OID), Kind: core.KindCommit, Result: core.ResultDone,
		Out: map[string]string{"commit": c.OID}, Step: &core.ShipStep{Message: c.Message}}
}

func (u *UI) shipTakeBackWords(c *shipCtx, p shipPRNow) string {
	if c.card.Running() {
		return "The steps run one after another; each says how it went as it ends."
	}
	if p.merged {
		return "Everything in " + c.wt.Branch + " is on " + cmpOr(p.detail.PR.BaseRef, "the base") + " now."
	}
	done := func(ref string) bool {
		it, ok := shipRow(c.card, ref)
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
		lines = append(lines, "Pushed and opened can't be taken back from here.")
	case 1:
		lines = append(lines, upperFirst(cannot[0])+" can't be taken back from here.")
	}
	if p.auto {
		lines = append(lines, "Auto-merge can, until GitHub merges.")
	}
	if c.hasAg {
		lines = append(lines, "Anything else goes to "+c.callee+" ("+u.hint(keymap.ShipView)+").")
	}
	return strings.Join(lines, " ")
}

func (u *UI) shipOutcomeRow(gtx layout.Context, c *shipCtx, p shipPRNow, num int, it core.ApprovalItem) layout.Dimensions {
	id := "ship:outcome:" + it.RefOf()
	st := c.st
	glyph, ink := u.icons.checkOK, theme.PROpen
	mark := cmpOr(string(it.Result), "pending")
	text, target, after := shipOutcomeWords(c, p, it)
	if it.Result == core.ResultRunning {
		if live, ok := u.state.RowNow(c.card, it); ok {
			after = liveWords(live)
			if !live.Started.IsZero() {
				after = strings.TrimPrefix(after+" · "+stepTime(max(gtx.Now.Sub(live.Started), 0)), " · ")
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
		glyph, ink, textInk = u.icons.checkFail, theme.Danger, theme.Danger
	case core.ResultNotRun, core.ResultSkipped:
		glyph, ink, textInk = u.icons.hide, theme.TextFaint, theme.TextDim
	case core.ResultCancelled:
		glyph, textInk = u.icons.hide, theme.TextDim
	case core.ResultInterrupted:
		glyph, ink = u.icons.info, theme.Batch
	case core.ResultRejected:
		glyph, ink, textInk = u.icons.close, theme.TextFaint, theme.TextDim
	case core.ResultPending:
		glyph, ink, textInk = u.icons.checkPending, theme.TextFaint, theme.TextDim
	}
	switch it.Kind {
	case core.KindPush:
		if it.Result == core.ResultFailed && it.Out["refused_commit"] != "" {
			right, under = u.shipRefusedPush(gtx, c, it, id)
		}
	case core.KindCommit:
		if run := c.wt.Changes.Run; it.Result == core.ResultFailed && run != nil && !run.Running {
			k := homeShip
			if c.tab == "" {
				k = homeOverviewShip
			}
			tree := &u.shipChangesOf(k).tree
			under = func(gtx layout.Context) layout.Dimensions {
				tree.handleRun(u, gtx, c.wt)
				return tree.runRows(u, gtx, c.wt)
			}
		}
	case core.KindOpenPR:
		if p.n > 0 && it.Result == core.ResultDone {
			if st.prTab.Clicked(gtx) {
				u.sink.Push(core.OpenPR{WorktreeID: c.wt.ID, Number: p.n, As: core.TabBranch})
			}
			right = func(gtx layout.Context) layout.Dimensions {
				return u.linkSized(gtx, &st.prTab, id+":pr-tab", "PR Tab", theme.TextSizeNote)
			}
		}
	case core.KindMergeOn:
		if it.Result != core.ResultDone {
			break
		}
		switch {
		case p.merged:
			glyph, ink, mark = u.icons.pr, theme.PRMerged, "merged"
		case p.closed:
			glyph, ink, textInk, mark = u.icons.pr, theme.PRClosed, theme.TextDim, "closed"
		case p.auto:
			glyph, ink = u.icons.checkPending, theme.CheckPending
			off := core.PRAction{WorktreeID: c.wt.ID, Number: p.n, Kind: core.PRAutoMergeOff}
			if st.autoOff.Clicked(gtx) && !u.commandBusy(off) {
				u.sink.Push(off)
			}
			right = func(gtx layout.Context) layout.Dimensions {
				return u.busyButton(gtx, &st.autoOff, "ship:auto-merge-off", "Disable Auto-Merge", false, u.commandBusy(off))
			}
		}
		if p.read && !p.merged && !p.closed && len(p.detail.Checks) > 0 {
			box := &st.followBox
			d, wt := p.detail, c.wt
			under = func(gtx layout.Context) layout.Dimensions {
				box.sendTo = u.prCheckSendOf(wt, d)
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, box.checkRows(u, gtx, prCheckList, d.Checks)...)
			}
		}
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if num == 1 {
				return layout.Dimensions{}
			}
			return hline(theme.BorderLight)(gtx)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 10, Bottom: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.X = gtx.Dp(22)
						return layout.Inset{Top: 1}.Layout(gtx, u.area(id+":n", u.label(theme.FontMono, theme.TextSizeNote, theme.TextDim, fmt.Sprint(num)).Layout))
					}),
					hspace(10),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if glyph == nil {
							return layout.Inset{Left: 2, Right: 2}.Layout(gtx, u.loader(theme.Accent, loaderSmall))
						}
						return u.area(id+":"+mark, func(gtx layout.Context) layout.Dimensions {
							return smallIconColour(gtx, glyph, 16, ink)
						})(gtx)
					}),
					hspace(10),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						line := func(gtx layout.Context) layout.Dimensions {
							children := []layout.FlexChild{layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								l := u.label(theme.FontUI, theme.TextSize, textInk, text)
								l.MaxLines = 2
								return u.area(id, l.Layout)(gtx)
							})}
							if target != "" {
								children = append(children, hspace(theme.PadSmall), layout.Rigid(u.label(theme.FontMono, theme.TextSizeNote, textInk, target).Layout))
							}
							if after != "" {
								children = append(children, hspace(theme.PadSmall), layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
									l := u.label(theme.FontUI, theme.TextSizeNote, theme.TextDim, after)
									l.MaxLines = 1
									if it.Result == core.ResultFailed {
										l.MaxLines = 3
									}
									return u.area(id+":after", l.Layout)(gtx)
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

func shipOutcomeWords(c *shipCtx, p shipPRNow, it core.ApprovalItem) (text, target, after string) {
	switch it.Result {
	case core.ResultFailed, core.ResultCancelled:
		return shipStepName(it) + " did not happen", "", it.Error
	case core.ResultNotRun:
		return shipStepName(it), "", it.Error
	case core.ResultSkipped:
		return shipStepName(it) + " skipped", "", it.Error
	case core.ResultRunning:
		return shipRunning(it), "", ""
	case core.ResultInterrupted:
		return shipStepName(it) + " was running when bento quit", "", ""
	case core.ResultRejected:
		return shipStepName(it) + ": unticked, not run", "", ""
	case core.ResultPending:
		return shipStepName(it) + ": waits for the steps before it", "", ""
	}
	s := it.Step
	switch it.Kind {
	case core.KindCommit:
		if sha := it.Out["commit"]; sha != "" {
			subject := ""
			if s != nil {
				subject = firstLineOf(s.Message)
			}
			if it.Note == "committed in the Commit window" {
				subject = it.Note
			}
			return "Committed", short7(sha), subject
		}
		return upperFirst(shipDone(it)), "", ""
	case core.KindPush:
		t := ""
		if s != nil {
			t = cmpOr(it.Param("remote"), s.Target.Remote) + "/" + cmpOr(it.Param("branch"), s.Target.Branch)
		}
		if n := shipPushCount(c.card); n > 0 {
			return "Pushed " + plural(n, "commit", "commits") + " →", t, ""
		}
		return "Pushed →", t, ""
	case core.KindOpenPR:
		if p.n > 0 {
			return fmt.Sprintf("Opened #%d", p.n), "", "“" + it.Param("title") + "”"
		}
	case core.KindShipReply:
		return upperFirst(shipDone(it)), "", ""
	case core.KindMergeOn:
		base := cmpOr(it.Param("base"), p.detail.PR.BaseRef)
		if s != nil && s.Merge != nil {
			base = cmpOr(s.Merge.Base, base)
		}
		base = cmpOr(base, "the base")
		checks := shipChecksWords(p)
		switch {
		case p.merged:
			return "Merged into", base, checks
		case p.closed:
			return fmt.Sprintf("#%d was closed without merging", p.n), "", ""
		case core.MergeWhen(it.Param("when")) == core.MergeNow || it.Out["merge"] == "merged":
			return "Merged into", base, ""
		case core.MergeWhen(it.Param("when")) == core.MergeLeave:
			return fmt.Sprintf("#%d left open", p.n), "", checks
		case p.auto:
			how := strings.ToLower(methodLabel(it.Param("method"))) + " into " + base
			if checks != "" {
				how += " · " + checks
			}
			return "Auto-merge", "", how
		case p.read:
			return "Auto-merge disabled", "", fmt.Sprintf("#%d stays open", p.n)
		}
		return "Auto-merge enabled", "", ""
	}
	return upperFirst(shipDone(it)), "", ""
}

func shipChecksWords(p shipPRNow) string {
	if !p.read || len(p.detail.Checks) == 0 {
		return ""
	}
	t := github.TallyOf(github.Latest(p.detail.Checks))
	var parts []string
	for _, c := range []struct {
		n    int
		word string
	}{{t.Failed, "failed"}, {t.Running, "running"}, {t.Passed, "passed"}, {t.Cancelled, "cancelled"}, {t.Skipped, "skipped"}} {
		switch {
		case c.n == 0:
		case len(parts) == 0:
			parts = append(parts, plural(c.n, "check", "checks")+" "+c.word)
		default:
			parts = append(parts, itoa(c.n)+" "+c.word)
		}
	}
	return strings.Join(parts, " · ")
}

var templateExpr = regexp.MustCompile(`\$\{\{.*?\}\}`)

func checkName(c github.Check) string {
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

func (u *UI) shipOutcomeFoot(c *shipCtx) (sentence string, ink color.NRGBA, buttons []shipFootButton) {
	st := c.st
	w := u.cardWidgets(c.card.ID)
	p := u.shipPROf(c)
	dismiss := shipFootButton{&w.dismiss, "ship:dismiss", "Dismiss", buttonPlain}
	switch {
	case p.merged:
		return "", theme.TextDim, []shipFootButton{dismiss, {&st.removeWT, "ship:remove-worktree", "Remove Worktree…", buttonPrimary}}
	case p.closed:
		return fmt.Sprintf("#%d was closed without merging: reopen it on GitHub, or remove the worktree.", p.n), theme.TextDim,
			[]shipFootButton{dismiss, {&st.showPR, "ship:show-pr", "Show Pull Request", buttonPlain}, {&st.removeWT, "ship:remove-worktree", "Remove Worktree…", buttonPlain}}
	case p.n > 0:
		return fmt.Sprintf("Stays here until #%d merges or closes.", p.n), theme.TextDim, []shipFootButton{dismiss, {&st.showPR, "ship:show-pr", "Show Pull Request", buttonPlain}}
	}
	return u.shipEnded(c.card), theme.TextDim, []shipFootButton{dismiss}
}

type shipFootButton struct {
	c     *widget.Clickable
	id    string
	label string
	kind  buttonKind
}
