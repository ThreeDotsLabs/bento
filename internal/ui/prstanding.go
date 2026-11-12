package ui

import (
	"fmt"
	"image/color"
	"slices"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/github"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

const prReadOld = 2 * time.Minute

const (
	prSideWidth = unit.Dp(200)
	prSideFrom  = unit.Dp(1000)
)

func readAgeText(now time.Time, r github.DetailRead) (string, bool) {
	age := ""
	if !r.At.IsZero() {
		age = ago(now, r.At)
	}
	old := !r.At.IsZero() && now.Sub(r.At) >= prReadOld
	switch {
	case r.Err != "" && !r.Reading:
		if r.At.IsZero() {
			return "not read · Retry", true
		}
		return "not read since " + r.At.Local().Format("15:04") + " · Retry", true
	case r.Reading && old:
		return age + " · reading…", true
	case r.Reading:
		return "reading…", false
	}
	return age, old
}

func checkTime(now time.Time, c github.Check) string {
	if c.Started.IsZero() {
		return ""
	}
	end := c.Completed
	if end.IsZero() || end.Before(c.Started) {
		if c.Status == "COMPLETED" {
			return ""
		}
		end = now
	}
	if end.Before(c.Started) {
		return ""
	}
	took := shortDuration(end.Sub(c.Started))
	if github.CheckOutcome(c) == "FAILURE" {
		return "failed · " + took
	}
	return took
}

func shortDuration(d time.Duration) string { return core.ShortDuration(d) }

func toneColour(t github.Tone) color.NRGBA {
	switch t {
	case github.ToneReady:
		return theme.PROpen
	case github.ToneWaiting:
		return theme.CheckPending
	case github.ToneBlocked:
		return theme.PRClosed
	case github.ToneAuto:
		return theme.Accent
	}
	return theme.TextDim
}

func (u *UI) stepGlyph(s github.StepState) (*widget.Icon, color.NRGBA) {
	switch s {
	case github.StepOK:
		return u.icons.checkOK, theme.PROpen
	case github.StepFailed:
		return u.icons.checkFail, theme.PRClosed
	case github.StepRunning:
		return u.icons.checkPending, theme.CheckPending
	case github.StepTodo:
		return u.icons.todo, theme.TextFaint
	}
	return u.icons.info, theme.TextFaint
}

func (v *mergeBox) step(u *UI, gtx layout.Context, id string, s github.Step, detail, right layout.Widget) layout.Dimensions {
	ic, colour := u.stepGlyph(s.State)
	if detail == nil {
		detail = func(gtx layout.Context) layout.Dimensions {
			l := u.label(theme.FontUI, theme.TextSize, theme.TextDim, s.Detail)
			l.MaxLines = 2
			return l.Layout(gtx)
		}
	}
	return layout.Inset{Top: 3, Bottom: 3}.Layout(gtx, u.area(id, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.checksIcon(gtx, ic, theme.IconInline, colour)
			}),
			hspace(theme.Pad),
			layout.Rigid(u.label(theme.FontUIBold, theme.TextSize, theme.Text, s.Name).Layout),
			hspace(theme.Pad),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if s.Strong == "" {
					return layout.Dimensions{}
				}
				return layout.Inset{Right: theme.PadSmall}.Layout(gtx, u.label(theme.FontUIBold, theme.TextSize, theme.Text, s.Strong).Layout)
			}),
			layout.Flexed(1, detail),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if right == nil {
					return layout.Dimensions{}
				}
				return layout.Inset{Left: theme.Pad}.Layout(gtx, right)
			}),
		)
	}))
}

func (u *UI) tally(gtx layout.Context, id string, t github.ChecksTally, more int) layout.Dimensions {
	type part struct {
		n      int
		word   string
		colour color.NRGBA
	}
	var children []layout.FlexChild
	for _, p := range []part{{t.Failed, "failed", theme.PRClosed}, {t.Running, "running", theme.CheckPending}, {t.Passed, "passed", theme.Text}, {t.Skipped, "skipped", theme.Text}, {t.Cancelled, "cancelled", theme.Text}} {
		if p.n == 0 {
			continue
		}
		if len(children) > 0 {
			children = append(children, layout.Rigid(u.label(theme.FontUI, theme.TextSize, theme.TextFaint, " · ").Layout))
		}
		children = append(children,
			layout.Rigid(u.label(theme.FontUIBold, theme.TextSize, p.colour, fmt.Sprint(p.n)).Layout),
			layout.Rigid(u.label(theme.FontUI, theme.TextSize, theme.TextDim, " "+p.word).Layout),
		)
	}
	if more > 0 {
		children = append(children, layout.Rigid(u.label(theme.FontUI, theme.TextSize, theme.TextDim, fmt.Sprintf(" · %d more on GitHub", more)).Layout))
	}
	return u.area(id, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx, children...)
	})(gtx)
}

func (v *mergeBox) standingBox(u *UI, gtx layout.Context, wt core.Worktree, d github.Detail, info github.RepoInfo) layout.Dimensions {
	st := github.StandingOf(d)
	children := v.standingLines(u, gtx, wt, d)
	if d.PR.Open() {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return v.mergeRow(u, gtx, wt, d, info, st)
			})
		}))
	}
	children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions { return v.afterMerge(u, gtx, d) }))
	return u.box(gtx, theme.BorderLight, theme.Surface, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	})
}

func (v *mergeBox) standingLines(u *UI, gtx layout.Context, wt core.Worktree, d github.Detail) []layout.FlexChild {
	st := github.StandingOf(d)
	open := d.PR.Open()
	act := func(kind core.PRActionKind) core.PRAction {
		return core.PRAction{WorktreeID: wt.ID, Number: d.PR.Number, Kind: kind}
	}
	if v.showChecks.Clicked(gtx) {
		v.checksOpen = !v.checksOpen
	}
	children := []layout.FlexChild{
		layout.Rigid(u.area("pr-merge:status", func(gtx layout.Context) layout.Dimensions {
			l := u.label(theme.FontUIBold, theme.TextSize, toneColour(st.Tone), st.Line)
			l.MaxLines = 2
			return l.Layout(gtx)
		})),
		vspace(theme.PadSmall),
	}
	if open {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return v.step(u, gtx, "pr-step:review", st.Review, nil, nil)
		}))
	}
	if len(d.Checks) > 0 || open {
		quiet := st.Tally.Failed+st.Tally.Running == 0 || !open
		var detail, right layout.Widget
		if st.Tally.Total() > 0 {
			detail = func(gtx layout.Context) layout.Dimensions {
				return u.tally(gtx, "pr-checks:summary", st.Tally, d.ChecksTotal-len(d.Checks))
			}
			if quiet {
				text := "Show ▸"
				if v.checksOpen {
					text = "Hide ▾"
				}
				right = func(gtx layout.Context) layout.Dimensions {
					return u.link(gtx, &v.showChecks, "pr-checks:show", text)
				}
			}
		}
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return v.step(u, gtx, "pr-step:checks", st.Checks, detail, right)
		}))
		if !quiet || v.checksOpen {
			v.sendTo = u.prCheckSendOf(wt, d)
			children = append(children, v.checkRows(u, gtx, prCheckList, d.Checks)...)
		}
		if ps, ok := u.prSends[wt.ID]; ok && ps.open && ps.start && !ps.from.one && ps.from.number == d.PR.Number {
			w := wt
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: theme.Pad, Bottom: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.prSendBody(gtx, w, ps, true)
				})
			}))
		}
	}
	if open {
		var right layout.Widget
		conflicts := d.PR.Mergeable == "CONFLICTING" || d.PR.MergeState == "DIRTY"
		switch {
		case d.CanUpdateBranch && d.Behind > 0 && st.Branch.State != github.StepFailed:
			update := act(core.PRUpdateBranch)
			if v.update.Clicked(gtx) && !u.commandBusy(update) {
				u.sink.Push(update)
			}
			right = func(gtx layout.Context) layout.Dimensions {
				if u.commandBusy(update) {
					return labelledBox("pr-update-branch:busy", u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Updating…").Layout)(gtx)
				}
				return u.link(gtx, &v.update, "pr-update-branch", "Update branch")
			}
		case conflicts:
			to := u.prCheckSendOf(wt, d)
			if to.ok {
				click := v.link("conflict:send")
				if click.Clicked(gtx) {
					u.openPRSend(to.wt.ID, to.agent, prSendFrom{number: d.PR.Number, title: d.PR.Title, news: "conflicts with " + d.PR.BaseRef, one: true})
				}
				label := "Send to Agent…"
				if to.agent == "" {
					label = "Start claude on It…"
				}
				right = func(gtx layout.Context) layout.Dimensions {
					return u.link(gtx, click, "pr-branch:send", label)
				}
			}
		}
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return v.step(u, gtx, "pr-step:branch", st.Branch, nil, right)
		}))
		if ps, ok := u.prSends[wt.ID]; ok && ps.open && ps.from.one && len(ps.from.failed) == 0 && ps.from.number == d.PR.Number {
			w := wt
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: theme.Pad, Bottom: theme.Pad, Left: theme.IconInline + theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.prSendBody(gtx, w, ps, true)
				})
			}))
		}
	}
	return children
}

func (v *mergeBox) mergeRow(u *UI, gtx layout.Context, wt core.Worktree, d github.Detail, info github.RepoInfo, st github.Standing) layout.Dimensions {
	method := v.mergeMethod(info)
	n := d.PR.Number
	act := func(kind core.PRActionKind) core.PRAction {
		return core.PRAction{WorktreeID: wt.ID, Number: n, Kind: kind}
	}
	autoOn, autoOff := act(core.PRAutoMerge), act(core.PRAutoMergeOff)
	autoOn.Method = method
	step := v.stepOf(u.state.PRKeyOf(wt.ID, n))
	if v.auto.Clicked(gtx) && !u.commandBusy(autoOn) {
		step.start(true, d)
		v.scrollChecks = true
	}
	if step.shown(d, st) {
		return v.layoutMergeStep(u, gtx, wt, d, info, step)
	}
	if v.autoOff.Clicked(gtx) && !u.commandBusy(autoOff) {
		u.sink.Push(autoOff)
	}
	button, note, showMethod := layout.Widget(nil), "", true
	switch {
	case d.PR.Draft:
		showMethod = false
		button = func(gtx layout.Context) layout.Dimensions {
			return u.busyButton(gtx, &v.ready, "btn:pr-ready", "Ready for Review", true, u.commandBusy(act(core.PRReady)))
		}
	case st.CanMerge:
		label := "Merge Pull Request"
		if stackBelow(d) > 0 {
			label = "Merge Stack up to Here"
		}
		button = func(gtx layout.Context) layout.Dimensions {
			return u.busyButton(gtx, &v.merge, "btn:pr-merge", label, true, u.commandBusy(act(core.PRMerge)))
		}
	case d.AutoMerge != nil:
		showMethod = false
		note = methodLabel(d.AutoMerge.Method)
		if d.AutoMerge.By != "" {
			note += " · set by " + d.AutoMerge.By
		}
		button = func(gtx layout.Context) layout.Dimensions {
			return u.busyButton(gtx, &v.autoOff, "btn:pr-auto-merge-off", "Disable Auto-Merge", false, u.commandBusy(autoOff))
		}
	case d.CanAutoMerge:
		note = "Merges by itself once it can."
		button = func(gtx layout.Context) layout.Dimensions {
			return u.busyButton(gtx, &v.auto, "btn:pr-auto-merge", "Enable Auto-Merge", false, u.commandBusy(autoOn))
		}
	default:
		button = u.area("btn:pr-merge:disabled", func(gtx layout.Context) layout.Dimensions {
			return u.pill(gtx, theme.SurfaceRaised, theme.TextFaint, "Merge Pull Request")
		})
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(button),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if !showMethod {
				return layout.Dimensions{}
			}
			return layout.Inset{Left: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return v.methodLink(u, gtx, info, method)
			})
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if note == "" {
				return layout.Dimensions{}
			}
			return layout.Inset{Left: theme.Pad}.Layout(gtx, labelledBox("pr-merge:note", u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, note).Layout))
		}),
	)
}

type prSideSection struct {
	name  string
	lines []prSideLine
}

type prSideLine struct {
	text  string
	word  string
	state github.StepState
	glyph bool
	faint bool
	again string
}

func prSideOf(d github.Detail) []prSideSection {
	var reviewers []prSideLine
	approvals := 0
	asked := func(login string) bool { return slices.Contains(d.Reviewers, login) }
	again := func(login string) string {
		if asked(login) || login == d.Viewer {
			return ""
		}
		return login
	}
	for _, o := range d.Opinions {
		switch o.State {
		case "APPROVED":
			approvals++
			reviewers = append(reviewers, prSideLine{text: o.Login, word: "approved", state: github.StepOK, glyph: true, again: again(o.Login)})
		case "CHANGES_REQUESTED":
			reviewers = append(reviewers, prSideLine{text: o.Login, word: "changes requested", state: github.StepFailed, glyph: true, again: again(o.Login)})
		}
	}
	for _, login := range github.PastReviewers(d) {
		if asked(login) || slices.ContainsFunc(d.Opinions, func(o github.Opinion) bool { return o.Login == login && o.State != "DISMISSED" }) ||
			!slices.ContainsFunc(d.Reviews, func(r github.Review) bool { return r.Author == login }) {
			continue
		}
		reviewers = append(reviewers, prSideLine{text: login, word: "commented", state: github.StepInfo, glyph: true, again: again(login)})
	}
	for _, r := range d.Reviewers {
		reviewers = append(reviewers, prSideLine{text: r, word: "asked", state: github.StepTodo, glyph: true})
	}
	if len(reviewers) == 0 {
		reviewers = append(reviewers, prSideLine{text: "Nobody asked", faint: true})
	}
	switch {
	case d.ApprovalsRequired > 0 && len(d.Opinions)+len(d.Reviewers) > 0:
		reviewers = append(reviewers, prSideLine{text: fmt.Sprintf("%d of %s", approvals, plural(d.ApprovalsRequired, "approval", "approvals"))})
	case d.ApprovalsRequired > 0:
		reviewers = append(reviewers, prSideLine{text: plural(d.ApprovalsRequired, "approval", "approvals") + " required"})
	}
	names := func(xs []string, none string) []prSideLine {
		if len(xs) == 0 {
			return []prSideLine{{text: none, faint: true}}
		}
		out := make([]prSideLine, len(xs))
		for i, x := range xs {
			out[i] = prSideLine{text: x}
		}
		return out
	}
	side := []prSideSection{
		{"Reviewers", reviewers},
		{"Assignees", names(d.Assignees, "Nobody")},
		{"Labels", names(d.Labels, "None")},
	}
	if len(d.Closes) > 0 {
		var lines []prSideLine
		for _, i := range d.Closes {
			lines = append(lines, prSideLine{text: fmt.Sprintf("#%d %s", i.Number, i.Title)})
		}
		side = append(side, prSideSection{"Closes", lines})
	}
	if d.Milestone != "" {
		side = append(side, prSideSection{"Milestone", []prSideLine{{text: d.Milestone}}})
	}
	return side
}

func (u *UI) prSideLine(gtx layout.Context, section string, l prSideLine, again layout.Widget) layout.Dimensions {
	colour := theme.Text
	if l.faint {
		colour = theme.TextDim
	}
	ic, icColour := u.stepGlyph(l.state)
	wordColour := icColour
	if wordColour == theme.TextFaint {
		wordColour = theme.TextDim
	}
	return layout.Inset{Top: 1, Bottom: 1}.Layout(gtx, u.area("pr-side:"+strings.ToLower(section)+":"+l.text, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if !l.glyph {
					return layout.Dimensions{}
				}
				return layout.Inset{Right: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return smallIconColour(gtx, ic, theme.IconInline, icColour)
				})
			}),
			layout.Flexed(1, u.label(theme.FontUI, theme.TextSizeSmall, colour, l.text).Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if l.word == "" {
					return layout.Dimensions{}
				}
				return labelledBox("pr-side-word:"+l.text+":"+l.word, u.label(theme.FontUI, theme.TextSizeSmall, wordColour, l.word).Layout)(gtx)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if again == nil {
					return layout.Dimensions{}
				}
				return layout.Inset{Left: 4}.Layout(gtx, again)
			}),
		)
	}))
}

func (v *prTabView) prAgain(u *UI, wt core.ID, number int, login string) layout.Widget {
	if v.again == nil {
		v.again = map[string]*widget.Clickable{}
	}
	c, ok := v.again[login]
	if !ok {
		c = &widget.Clickable{}
		v.again[login] = c
	}
	id := "pr-side:again:" + login
	return func(gtx layout.Context) layout.Dimensions {
		if c.Clicked(gtx) {
			u.sink.Push(core.PRAction{WorktreeID: wt, Number: number, Kind: core.PRRequestReview, Reviewers: []string{login}})
		}
		tip := fmt.Sprintf("Re-request Review: asks %s to review #%d again, as you on GitHub; it goes back to %s's review requests. Posts no text.", login, number, login)
		return u.tipped(gtx, id, tip, func(gtx layout.Context) layout.Dimensions {
			return u.iconButton(gtx, c, id, u.icons.refresh, false, 18)
		})
	}
}

func (v *prTabView) prSide(u *UI, gtx layout.Context, wt core.ID, d github.Detail) layout.Dimensions {
	var children []layout.FlexChild
	for i, s := range prSideOf(d) {
		if i > 0 {
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: theme.Pad, Bottom: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return hairlineW(gtx)
				})
			}))
		}
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Bottom: 3}.Layout(gtx, u.label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, s.name).Layout)
		}))
		for _, l := range s.lines {
			var again layout.Widget
			if l.again != "" && d.PR.State == "OPEN" {
				again = v.prAgain(u, wt, d.PR.Number, l.again)
			}
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.prSideLine(gtx, s.name, l, again) }))
		}
	}
	return u.area("pr-side", func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	})(gtx)
}

func prSideText(d github.Detail) string {
	var parts []string
	for _, s := range prSideOf(d) {
		var words []string
		for _, l := range s.lines {
			w := l.text
			if l.word != "" {
				w += " " + l.word
			}
			words = append(words, w)
		}
		parts = append(parts, s.name+": "+strings.Join(words, ", "))
	}
	return strings.Join(parts, "  ·  ")
}
