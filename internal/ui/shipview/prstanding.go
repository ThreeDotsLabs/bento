package shipview

import (
	"fmt"
	"image"
	"image/color"
	"slices"
	"strconv"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/forge"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

const prReadOld = 2 * time.Minute

const (
	prSideWidth = unit.Dp(200)
	prSideFrom  = unit.Dp(1000)
)

func ReadAgeText(now time.Time, r forge.DetailRead) (string, bool) {
	age := ""
	if !r.At.IsZero() {
		age = uiview.Ago(now, r.At)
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

func CheckTime(now time.Time, c forge.Check) string {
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
	took := uiview.ShortDuration(end.Sub(c.Started))
	if forge.CheckOutcome(c) == "FAILURE" {
		return "failed · " + took
	}
	return took
}

func toneColour(t forge.Tone) color.NRGBA {
	switch t {
	case forge.ToneReady:
		return theme.PROpen
	case forge.ToneWaiting:
		return theme.CheckPending
	case forge.ToneBlocked:
		return theme.PRClosed
	case forge.ToneAuto:
		return theme.Accent
	}
	return theme.TextDim
}

func (u *ShipView) stepGlyph(s forge.StepState) (*widget.Icon, color.NRGBA) {
	switch s {
	case forge.StepOK:
		return u.Icons().CheckOK, theme.PROpen
	case forge.StepFailed:
		return u.Icons().CheckFail, theme.PRClosed
	case forge.StepRunning:
		return u.Icons().CheckPending, theme.CheckPending
	case forge.StepTodo:
		return u.Icons().Todo, theme.TextFaint
	}
	return u.Icons().Info, theme.TextFaint
}

func (v *mergeBox) step(u *ShipView, gtx layout.Context, id string, s forge.Step, detail, right layout.Widget) layout.Dimensions {
	ic, colour := u.stepGlyph(s.State)
	if detail == nil {
		detail = func(gtx layout.Context) layout.Dimensions {
			l := u.Label(theme.FontUI, theme.TextSize, theme.TextDim, s.Detail)
			l.MaxLines = 2
			return l.Layout(gtx)
		}
	}
	return layout.Inset{Top: 3, Bottom: 3}.Layout(gtx, u.Area(id, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.ChecksIcon(gtx, ic, theme.IconInline, colour)
			}),
			kit.Hspace(theme.Pad),
			layout.Rigid(u.Label(theme.FontUIBold, theme.TextSize, theme.Text, s.Name).Layout),
			kit.Hspace(theme.Pad),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if s.Strong == "" {
					return layout.Dimensions{}
				}
				return layout.Inset{Right: theme.PadSmall}.Layout(gtx, u.Label(theme.FontUIBold, theme.TextSize, theme.Text, s.Strong).Layout)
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

func ChecksSentence(t forge.ChecksTally, more, manual int, listed bool, where, site string) (string, string) {
	t.Running -= min(manual, t.Running)
	total := t.Total() + manual
	said, rest := "", ""
	for _, p := range []struct {
		n    int
		word string
	}{{t.Failed, "failed"}, {t.Running, "running"}, {manual, "manual"}, {t.Passed, "passed"}, {t.Skipped, "skipped"}, {t.Cancelled, "cancelled"}} {
		switch {
		case p.n == 0:
		case said == "" && p.n == total && total > 1:
			said = fmt.Sprintf("All %d checks %s", total, p.word)
		case said == "" && total == 1:
			said = "1 check " + p.word
		case said == "":
			said = fmt.Sprintf("%d of %d checks %s", p.n, total, p.word)
		case p.word != "passed" && !listed:
			rest += fmt.Sprintf(" · %d %s", p.n, p.word)
		}
	}
	if more > 0 {
		rest += fmt.Sprintf(" · %d more on %s", more, site)
	}
	return said + where, strings.TrimPrefix(rest, " · ")
}

func (v *mergeBox) checksLine(u *ShipView, gtx layout.Context, id string, s forge.StepState, said, rest string, right layout.Widget) layout.Dimensions {
	return v.step(u, gtx, id, forge.Step{State: s, Name: said}, func(gtx layout.Context) layout.Dimensions {
		l := u.Label(theme.FontUI, theme.TextSize, theme.TextDim, rest)
		l.MaxLines = 1
		return l.Layout(gtx)
	}, right)
}

func (u *ShipView) showChecksLink(click *widget.Clickable, id string, open bool) layout.Widget {
	word, ic := "Show", u.Icons().Collapsed
	if open {
		word, ic = "Hide", u.Icons().Expanded
	}
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.LinkWith(gtx, click, id, word, theme.TextSizeSmall, theme.TextDim, theme.Text, theme.Text)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return kit.SmallIconColour(gtx, ic, theme.IconChevron, theme.TextDim)
			}),
		)
	}
}

func (v *mergeBox) standingBox(u *ShipView, gtx layout.Context, wt core.Worktree, d forge.Detail, info forge.RepoInfo) layout.Dimensions {
	st := forge.StandingWith(d, u.WordsOf(wt.ID))
	children := v.standingLines(u, gtx, wt, d)
	if d.PR.Open() {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return v.mergeRow(u, gtx, wt, d, info, st)
			})
		}))
	}
	children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions { return v.afterMerge(u, gtx, d, u.WordsOf(wt.ID)) }))
	return u.prBox(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	})
}

func (v *mergeBox) standingLines(u *ShipView, gtx layout.Context, wt core.Worktree, d forge.Detail) []layout.FlexChild {
	h := u.HostOf(wt.ID)
	st := forge.StandingWith(d, h.Words)
	open := d.PR.Open()
	act := func(kind core.PRActionKind) core.PRAction {
		return core.PRAction{WorktreeID: wt.ID, Number: d.PR.Number, Kind: kind}
	}
	if v.showChecks.Clicked(gtx) {
		v.checksOpen = !v.checksOpen
	}
	v.ciTo = ciTarget{wt: wt, number: d.PR.Number, head: d.PR.HeadRef, base: d.PR.BaseRef}
	children := []layout.FlexChild{
		layout.Rigid(u.Area("pr-merge:status", func(gtx layout.Context) layout.Dimensions {
			l := u.Label(theme.FontUIBold, theme.TextSize, toneColour(st.Tone), st.Line)
			l.MaxLines = 2
			return l.Layout(gtx)
		})),
		kit.Vspace(theme.PadSmall),
	}
	if open {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return v.step(u, gtx, "pr-step:review", st.Review, nil, nil)
		}))
	}
	if len(d.Checks) > 0 || open {
		quiet := st.Tally.Failed+st.Tally.Running == 0 || !open
		var right layout.Widget
		if st.Tally.Total() > 0 && quiet {
			right = u.showChecksLink(&v.showChecks, "pr-checks:show", v.checksOpen)
		}
		if st.Tally.Failed > 0 && right == nil {
			right = v.rerunFailedLink(u, wt, d)
		}
		if st.Tally.Total() == 0 {
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return v.step(u, gtx, "pr-step:checks", st.Checks, nil, nil)
			}))
		} else {
			said, rest := ChecksSentence(st.Tally, d.ChecksTotal-len(d.Checks), waitingManual(d.Checks), !quiet || v.checksOpen, "", h.Words.Site)
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return v.checksLine(u, gtx, "pr-step:checks", st.Checks.State, said, rest, right)
			}))
		}
		if !quiet || v.checksOpen {
			v.sendTo = u.prCheckSendOf(wt, d)
			children = append(children, v.checkRowsOn(u, gtx, prCheckList, d.Checks, h)...)
		}
		if ps, ok := u.prSendInTab(wt.ID, d.PR.Number); ok {
			w := wt
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: theme.Pad, Bottom: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.PrSendBody(gtx, w, ps, true)
				})
			}))
		}
	}
	if open {
		var right layout.Widget
		conflicts := d.PR.Mergeable == "CONFLICTING" || d.PR.MergeState == "DIRTY"
		switch {
		case d.CanUpdateBranch && d.Behind > 0 && st.Branch.State != forge.StepFailed:
			update := act(core.PRUpdateBranch)
			if v.update.Clicked(gtx) && !u.CommandBusy(update) {
				u.Sink().Push(update)
			}
			right = func(gtx layout.Context) layout.Dimensions {
				return v.updateLink(u, gtx, h, u.CommandBusy(update), u.CommandSince(update))
			}
		case conflicts:
			to := u.prCheckSendOf(wt, d)
			if to.ok {
				click := v.link("conflict:send")
				if click.Clicked(gtx) {
					u.OpenPRSend(to.wt.ID, "", uiview.PrSendFrom{Number: d.PR.Number, Title: d.PR.Title, News: "conflicts with " + d.PR.BaseRef, One: true})
				}
				label := "Send to Agent…"
				if to.agent == "" {
					label = "Start claude on It…"
				}
				right = func(gtx layout.Context) layout.Dimensions {
					return u.Link(gtx, click, "pr-branch:send", label)
				}
			}
		}
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return v.step(u, gtx, "pr-step:branch", st.Branch, nil, right)
		}))
		if ps, ok := u.PrSends()[wt.ID]; ok && ps.Open && ps.From.One && len(ps.From.Failed) == 0 && ps.From.Number == d.PR.Number {
			w := wt
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: theme.Pad, Bottom: theme.Pad, Left: theme.IconInline + theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.PrSendBody(gtx, w, ps, true)
				})
			}))
		}
	}
	return children
}

func (v *mergeBox) updateLink(u *ShipView, gtx layout.Context, h forge.HostView, busy bool, since time.Time) layout.Dimensions {
	label, doing := "Update branch", "Updating…"
	if !uiview.OnGitHub(h.Words) {
		label, doing = h.Words.Update, h.Words.Update+"…"
		if h.Words.Update == "Rebase" {
			doing = "Rebasing…"
		}
	}
	if busy {
		what := h.Words.Site + " is updating the branch from its base"
		if doing == "Rebasing…" {
			what = h.Words.Site + " is rebasing the branch onto its base"
		}
		return u.UnderLoad(gtx, "pr-update-branch-wait", kit.Load{What: what, Op: "pr/update-branch", Since: since}, layout.Inset{}, kit.LabelledBox("pr-update-branch:busy", u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, doing).Layout))
	}
	link := func(gtx layout.Context) layout.Dimensions { return u.Link(gtx, &v.update, "pr-update-branch", label) }
	if ok, why := h.Can(forge.CanUpdateByMerge); !ok {
		return u.Tipped(gtx, "tip:pr-update-branch", uiview.WhySaid(why)+": rebases onto the base and pushes.", link)
	}
	return link(gtx)
}

func mergeLabel(w forge.Words) string {
	if uiview.OnGitHub(w) {
		return "Merge Pull Request"
	}
	return "Merge"
}

func autoMergeLabels(w forge.Words) (on, off string) {
	if uiview.OnGitHub(w) {
		return "Enable Auto-Merge", "Disable Auto-Merge"
	}
	return "Set to Auto-Merge", "Cancel Auto-Merge"
}

func (v *mergeBox) mergePresses(u *ShipView, gtx layout.Context, wt core.Worktree, d forge.Detail) {
	n := d.PR.Number
	ready := core.PRAction{WorktreeID: wt.ID, Number: n, Kind: core.PRReady}
	if v.ready.Clicked(gtx) && !u.CommandBusy(ready) {
		u.Sink().Push(ready)
	}
	key := u.State().PRKeyOf(wt.ID, n)
	if v.merge.Clicked(gtx) && forge.StandingWith(d, u.WordsOf(wt.ID)).CanMerge && !u.CommandBusy(core.PRAction{WorktreeID: wt.ID, Number: n, Kind: core.PRMerge}) {
		v.stepOf(key).start(false, d)
		v.scrollChecks = true
	}
	if st, ok := v.steps[key]; ok && st.run.Active {
		if _, done, ok := st.run.Poll(u.RunHost(), gtx); done && ok {
			delete(v.steps, key)
		}
	}
}

func (v *mergeBox) mergeRow(u *ShipView, gtx layout.Context, wt core.Worktree, d forge.Detail, info forge.RepoInfo, st forge.Standing) layout.Dimensions {
	method := v.mergeMethod(info)
	h := u.HostOf(wt.ID)
	picks, _ := h.Can(forge.CanPickMethod)
	stackWrites, stackWhy := h.Can(forge.CanStackWrites)
	autoOnLabel, autoOffLabel := autoMergeLabels(h.Words)
	n := d.PR.Number
	act := func(kind core.PRActionKind) core.PRAction {
		return core.PRAction{WorktreeID: wt.ID, Number: n, Kind: kind}
	}
	autoOn, autoOff := act(core.PRAutoMerge), act(core.PRAutoMergeOff)
	autoOn.Method = method
	step := v.stepOf(u.State().PRKeyOf(wt.ID, n))
	if v.auto.Clicked(gtx) && !u.CommandBusy(autoOn) {
		step.start(true, d)
		v.scrollChecks = true
	}
	if step.shown(d, st) {
		return v.layoutMergeStep(u, gtx, wt, d, info, step)
	}
	if v.autoOff.Clicked(gtx) && !u.CommandBusy(autoOff) {
		u.Sink().Push(autoOff)
	}
	button, note, showMethod := layout.Widget(nil), "", true
	switch {
	case d.PR.Draft:
		showMethod = false
		button = func(gtx layout.Context) layout.Dimensions {
			return u.BusyButton(gtx, &v.ready, "btn:pr-ready", "Ready for Review", true, u.CommandBusy(act(core.PRReady)))
		}
	case st.CanMerge:
		label := mergeLabel(h.Words)
		if StackBelow(d) > 0 {
			label = "Merge Stack up to Here"
			if !stackWrites {
				button = func(gtx layout.Context) layout.Dimensions {
					return u.DisabledButton(gtx, "btn:pr-merge", label, stackWhy)
				}
				break
			}
		}
		button = func(gtx layout.Context) layout.Dimensions {
			return u.BusyButton(gtx, &v.merge, "btn:pr-merge", label, true, u.CommandBusy(act(core.PRMerge)))
		}
	case d.AutoMerge != nil:
		showMethod = false
		note = methodLabel(d.AutoMerge.Method)
		if !picks {
			note = projectMergeOfInfo(info).words()
		}
		if d.AutoMerge.By != "" {
			note += " · set by " + d.AutoMerge.By
		}
		button = func(gtx layout.Context) layout.Dimensions {
			return u.BusyButton(gtx, &v.autoOff, "btn:pr-auto-merge-off", autoOffLabel, false, u.CommandBusy(autoOff))
		}
	case d.CanAutoMerge:
		note = "Merges automatically when ready."
		button = func(gtx layout.Context) layout.Dimensions {
			return u.BusyButton(gtx, &v.auto, "btn:pr-auto-merge", autoOnLabel, false, u.CommandBusy(autoOn))
		}
	default:
		why := strings.ReplaceAll(st.Line, " · ", ", ")
		button = func(gtx layout.Context) layout.Dimensions {
			return u.DisabledButton(gtx, "btn:pr-merge", mergeLabel(h.Words), why)
		}
	}
	var load kit.Load
	ref := h.Words.Ref(d.PR.Number)
	switch {
	case u.CommandBusy(act(core.PRReady)):
		load = kit.Load{What: h.Words.Site + " is marking " + ref + " ready for review", Op: "pr/ready", Since: u.CommandSince(act(core.PRReady))}
	case u.CommandBusy(act(core.PRMerge)):
		load = kit.Load{What: h.Words.Site + " is merging " + ref, Op: "pr/merge", Since: u.CommandSince(act(core.PRMerge))}
	case u.CommandBusy(autoOff):
		load = kit.Load{What: h.Words.Site + " is turning auto-merge off for " + ref, Op: "pr/auto-merge-off", Since: u.CommandSince(autoOff)}
	case u.CommandBusy(autoOn):
		load = kit.Load{What: h.Words.Site + " is turning auto-merge on for " + ref, Op: "pr/auto-merge-on", Since: u.CommandSince(autoOn)}
	}
	return u.UnderLoad(gtx, "pr-merge-wait", load, layout.Inset{}, func(gtx layout.Context) layout.Dimensions {
		return v.mergeLine(u, gtx, button, showMethod, picks, info, method, note)
	})
}

func (v *mergeBox) mergeLine(u *ShipView, gtx layout.Context, button layout.Widget, showMethod, picks bool, info forge.RepoInfo, method string, note string) layout.Dimensions {
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(button),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if !showMethod {
				return layout.Dimensions{}
			}
			return layout.Inset{Left: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				if !picks {
					return u.Area("pr-merge:method", u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, projectMergeOfInfo(info).words()).Layout)(gtx)
				}
				return v.methodLink(u, gtx, info, method)
			})
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if note == "" {
				return layout.Dimensions{}
			}
			return layout.Inset{Left: theme.Pad}.Layout(gtx, kit.LabelledBox("pr-merge:note", u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, note).Layout))
		}),
	)
}

type PrSideSection struct {
	Name  string
	Lines []PrSideLine
}

type PrSideLine struct {
	Text   string
	Word   string
	State  forge.StepState
	Swatch string
	Glyph  bool
	Faint  bool
	Again  string
}

func PrSideOf(d forge.Detail) []PrSideSection {
	var reviewers []PrSideLine
	approvals := 0
	asked := func(login string) bool { return slices.Contains(d.Reviewers, login) }
	again := func(login string) string {
		if asked(login) || login == d.Viewer {
			return ""
		}
		return login
	}
	for _, o := range d.Opinions {
		if asked(o.Login) {
			continue
		}
		switch o.State {
		case "APPROVED":
			approvals++
			reviewers = append(reviewers, PrSideLine{Text: o.Login, Word: "approved", State: forge.StepOK, Glyph: true, Again: again(o.Login)})
		case "CHANGES_REQUESTED":
			reviewers = append(reviewers, PrSideLine{Text: o.Login, Word: "changes requested", State: forge.StepFailed, Glyph: true, Again: again(o.Login)})
		}
	}
	for _, login := range forge.PastReviewers(d) {
		if asked(login) || slices.ContainsFunc(d.Opinions, func(o forge.Opinion) bool { return o.Login == login && o.State != "DISMISSED" }) ||
			!slices.ContainsFunc(d.Reviews, func(r forge.Review) bool { return r.Author == login }) {
			continue
		}
		reviewers = append(reviewers, PrSideLine{Text: login, Word: "commented", State: forge.StepInfo, Glyph: true, Again: again(login)})
	}
	for _, r := range d.Reviewers {
		reviewers = append(reviewers, PrSideLine{Text: r, Word: "asked", State: forge.StepTodo, Glyph: true})
	}
	if len(reviewers) == 0 {
		reviewers = append(reviewers, PrSideLine{Text: "No reviewers requested", Faint: true})
	}
	switch {
	case d.ApprovalsRequired > 0 && len(d.Opinions)+len(d.Reviewers) > 0:
		reviewers = append(reviewers, PrSideLine{Text: fmt.Sprintf("%d of %s", approvals, kit.Plural(d.ApprovalsRequired, "approval", "approvals"))})
	case d.ApprovalsRequired > 0:
		reviewers = append(reviewers, PrSideLine{Text: kit.Plural(d.ApprovalsRequired, "approval", "approvals") + " required"})
	}
	names := func(xs []string, none string) []PrSideLine {
		if len(xs) == 0 {
			return []PrSideLine{{Text: none, Faint: true}}
		}
		out := make([]PrSideLine, len(xs))
		for i, x := range xs {
			out[i] = PrSideLine{Text: x}
		}
		return out
	}
	side := []PrSideSection{
		{"Reviewers", reviewers},
		{"Assignees", names(d.Assignees, "Nobody")},
		{"Labels", names(d.Labels, "None")},
	}
	if len(d.Closes) > 0 {
		var lines []PrSideLine
		for _, i := range d.Closes {
			lines = append(lines, PrSideLine{Text: fmt.Sprintf("#%d %s", i.Number, i.Title)})
		}
		side = append(side, PrSideSection{"Closes", lines})
	}
	milestone := []PrSideLine{{Text: "No milestone", Faint: true}}
	if d.Milestone != "" {
		milestone = []PrSideLine{{Text: d.Milestone}}
	}
	return append(side, PrSideSection{"Milestone", milestone})
}

func labelSwatch(gtx layout.Context, hex string) layout.Dimensions {
	v, err := strconv.ParseUint(hex, 16, 32)
	if err != nil || len(hex) != 6 {
		return layout.Dimensions{}
	}
	d := gtx.Dp(8)
	kit.FillEllipse(gtx, image.Rect(0, 0, d, d), color.NRGBA{R: uint8(v >> 16), G: uint8(v >> 8), B: uint8(v), A: 0xff})
	return layout.Dimensions{Size: image.Pt(d+gtx.Dp(6), d)}
}

func (u *ShipView) prSideLine(gtx layout.Context, section string, l PrSideLine, again layout.Widget) layout.Dimensions {
	colour := theme.Text
	if l.Faint {
		colour = theme.TextDim
	}
	ic, icColour := u.stepGlyph(l.State)
	wordColour := icColour
	if wordColour == theme.TextFaint {
		wordColour = theme.TextDim
	}
	return layout.Inset{Top: 1, Bottom: 1}.Layout(gtx, u.Area("pr-side:"+strings.ToLower(section)+":"+l.Text, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if !l.Glyph {
					return layout.Dimensions{}
				}
				return layout.Inset{Right: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return kit.SmallIconColour(gtx, ic, theme.IconInline, icColour)
				})
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return labelSwatch(gtx, l.Swatch) }),
			layout.Flexed(1, u.Label(theme.FontUI, theme.TextSizeNote, colour, l.Text).Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if l.Word == "" {
					return layout.Dimensions{}
				}
				return kit.LabelledBox("pr-side-word:"+l.Text+":"+l.Word, u.Label(theme.FontUI, theme.TextSizeNote, wordColour, l.Word).Layout)(gtx)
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

func (v *PrTabView) prAgain(u *ShipView, wt core.ID, number int, login string) layout.Widget {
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
			u.Sink().Push(core.PRAction{WorktreeID: wt, Number: number, Kind: core.PRRequestReview, Reviewers: []string{login}})
		}
		tip := fmt.Sprintf("Re-request review from %s", login)
		return u.Tipped(gtx, id, tip, func(gtx layout.Context) layout.Dimensions {
			return u.IconButton(gtx, c, id, u.Icons().Refresh, false, 18)
		})
	}
}

func (v *PrTabView) prSide(u *ShipView, gtx layout.Context, wt core.ID, d forge.Detail) layout.Dimensions {
	repo := ""
	if u.Pulls() != nil {
		if list, ok := u.Pulls().PullRequests(wt); ok && list.Repo.Owner != "" {
			repo = list.Repo.String()
		}
	}
	fields := []core.IssueActionKind{core.IssueAssignees, core.IssueLabels, core.IssueMilestone}
	for i, field := range fields {
		if v.gears[i].Clicked(gtx) && repo != "" {
			spec := uiview.PickerSpec{Field: field, Repo: repo, Number: d.PR.Number, WorktreeID: wt}
			for _, sp := range u.State().Spaces {
				for _, w := range sp.Worktrees {
					if w.ID == wt {
						spec.SpaceID = sp.ID
					}
				}
			}
			switch field {
			case core.IssueAssignees:
				spec.Has = d.Assignees
			case core.IssueLabels:
				spec.Has = d.Labels
			case core.IssueMilestone:
				if d.Milestone != "" {
					spec.Has = []string{d.Milestone}
				}
			}
			u.OpenPicker(spec)
		}
	}
	if v.gearFor == nil {
		ws := [3]layout.Widget{sideGear(u, &v.gears[0], "Assignees"), sideGear(u, &v.gears[1], "Labels"), sideGear(u, &v.gears[2], "Milestone")}
		v.gearFor = func(section string) layout.Widget {
			switch section {
			case "Assignees":
				return ws[0]
			case "Labels":
				return ws[1]
			case "Milestone":
				return ws[2]
			}
			return nil
		}
	}
	gear := v.gearFor
	if repo == "" {
		gear = nil
	}
	return sideColumnWith(u, gtx, PrSideOf(d), func(l PrSideLine) layout.Widget {
		if l.Again != "" && d.PR.State == "OPEN" {
			return v.prAgain(u, wt, d.PR.Number, l.Again)
		}
		return nil
	}, gear)
}

func sideColumn(u *ShipView, gtx layout.Context, sections []PrSideSection, again func(PrSideLine) layout.Widget) layout.Dimensions {
	return sideColumnWith(u, gtx, sections, again, nil)
}

func sideColumnWith(u *ShipView, gtx layout.Context, sections []PrSideSection, again func(PrSideLine) layout.Widget, gear func(section string) layout.Widget) layout.Dimensions {
	var children []layout.FlexChild
	for i, s := range sections {
		if i > 0 {
			children = append(children, kit.Vspace(14))
		}
		var g layout.Widget
		if gear != nil {
			g = gear(s.Name)
		}
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Bottom: 3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, u.Label(theme.FontUIBold, theme.TextSizeNote, theme.Text, s.Name).Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if g == nil {
							return layout.Dimensions{}
						}
						return g(gtx)
					}),
				)
			})
		}))
		for _, l := range s.Lines {
			act := again(l)
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.prSideLine(gtx, s.Name, l, act) }))
		}
	}
	return u.Area("pr-side", func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	})(gtx)
}

func prSideText(d forge.Detail) string {
	var parts []string
	for _, s := range PrSideOf(d) {
		var words []string
		for _, l := range s.Lines {
			w := l.Text
			if l.Word != "" {
				w += " " + l.Word
			}
			words = append(words, w)
		}
		parts = append(parts, s.Name+": "+strings.Join(words, ", "))
	}
	return strings.Join(parts, ".  ")
}
