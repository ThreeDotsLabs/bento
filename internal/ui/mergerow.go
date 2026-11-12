package ui

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/github"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type mergeRowState struct {
	box                   mergeBox
	text                  mergeText
	methodBtn, reviewFile widget.Clickable
	signIn, retry         widget.Clickable
	methodMenu            menu
	prSum                 prSumCache
	prDots                prDotsCache
}

func (u *UI) mergeRowOf(id core.ID) *mergeRowState {
	if u.mergeRows == nil {
		u.mergeRows = map[core.ID]*mergeRowState{}
	}
	st, ok := u.mergeRows[id]
	if !ok {
		st = &mergeRowState{}
		u.mergeRows[id] = st
	}
	return st
}

type mergeRowFacts struct {
	wt        core.Worktree
	n         int
	d         github.Detail
	read      bool
	status    github.DetailRead
	info      github.RepoInfo
	signedOut bool
	method    string
	off       bool
	moved     bool
}

func (u *UI) mergeRowFactsOf(it core.ApprovalItem) mergeRowFacts {
	m := mergeRowFacts{off: it.Param("auto_merge") == "off", method: cmp.Or(it.Param("method"), "SQUASH")}
	m.n, _ = strconv.Atoi(it.Param("number"))
	sp, ok := u.state.Space(core.ID(it.Param("space")))
	if !ok || len(sp.Worktrees) == 0 {
		return m
	}
	m.wt = sp.Worktrees[0]
	if u.pulls == nil {
		m.signedOut = true
		return m
	}
	m.signedOut = !u.pulls.GitHubAuth().LoggedIn
	if list, ok := u.pulls.PullRequests(m.wt.ID); ok {
		m.info = list.Info
	}
	if m.n > 0 && !m.signedOut {
		m.d, m.read = u.pulls.PRDetail(m.wt.ID, m.n)
		m.read = m.read && m.d.PR.Number == m.n
		m.status = u.pulls.PRDetailRead(m.wt.ID, m.n)
	}
	if head := it.Param("head"); m.read && head != "" && m.d.PR.HeadOID != "" && m.d.PR.HeadOID != head {
		m.moved = true
	}
	return m
}

func (m mergeRowFacts) allowedMethods() []string {
	var out []string
	if m.info.MergeAllowed {
		out = append(out, "MERGE")
	}
	if m.info.SquashAllowed {
		out = append(out, "SQUASH")
	}
	if m.info.RebaseAllowed {
		out = append(out, "REBASE")
	}
	if len(out) == 0 {
		out = []string{m.method}
	}
	return out
}

func notMerging(_ *UI, _ core.ApprovalCard, it core.ApprovalItem) bool {
	return it.Param("auto_merge") != "off"
}

var mergePRSections = []rowSection{
	{name: "standing", lines: func(u *UI, x *rowView) []mergeLine {
		m := u.mergeRowFactsOf(x.it)
		return u.mergeRowStandingLines(m, x.it)
	}, full: func(u *UI, gtx layout.Context, x *rowView) layout.Dimensions {
		m := u.mergeRowFactsOf(x.it)
		st := u.mergeRowOf(x.it.ID)
		u.mergeRowClicks(gtx, m, st)
		if !m.read {
			return u.mergeLines(gtx, x.id+":standing", u.mergeRowStandingLines(m, x.it))
		}
		rows := st.box.standingLines(u, gtx, m.wt, m.d)
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.mergeRowRead(gtx, x, m, st) }))
		if m.moved {
			rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				l := u.label(theme.FontUI, theme.TextSizeSmall, theme.Batch, mergeRowMoved(m, x.it))
				l.MaxLines = 2
				return layout.Inset{Top: theme.PadSmall}.Layout(gtx, u.area(x.id+":moved", l.Layout))
			}))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
	}},
	{name: "landing", shows: notMerging, lines: func(u *UI, x *rowView) []mergeLine {
		m := u.mergeRowFactsOf(x.it)
		return u.mergeRowLandingLines(m, u.mergeRowOf(x.it.ID))
	}, full: func(u *UI, gtx layout.Context, x *rowView) layout.Dimensions {
		m := u.mergeRowFactsOf(x.it)
		return u.mergeRowLanding(gtx, x, m, u.mergeRowOf(x.it.ID))
	}},
	{name: "commit", shows: notMerging, full: func(u *UI, gtx layout.Context, x *rowView) layout.Dimensions {
		m := u.mergeRowFactsOf(x.it)
		st := u.mergeRowOf(x.it.ID)
		text, source, ok := mergeRowText(m, x.it)
		method := func(gtx layout.Context) layout.Dimensions { return u.mergeRowMethod(gtx, x, m, st) }
		if !ok {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(method),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					l := u.label(theme.FontUI, theme.TextSizeNote, theme.TextDim, "Rebase and merge writes no commit of its own: each commit goes onto "+cmpOr(m.d.PR.BaseRef, "the base")+" with its own message.")
					l.MaxLines = 2
					return layout.Inset{Top: theme.PadSmall}.Layout(gtx, u.area(x.id+":rebase", l.Layout))
				}),
			)
		}
		editable := x.card.Open() && !x.it.Off && slices.Contains(x.it.Editable, "title")
		maxLines := 6
		if x.wide {
			maxLines = 10
		}
		return u.commitFields(gtx, &st.text, commitFieldIDs{title: x.id + ":merge-title", message: x.id + ":merge-message", source: x.id + ":merge-source"},
			x.card, x.it, editable, text, source, method, cmpOr(m.d.PR.BaseRef, "the base"), maxLines)
	}},
	{name: "when", lines: func(u *UI, x *rowView) []mergeLine {
		m := u.mergeRowFactsOf(x.it)
		return []mergeLine{mergeRowWhen(m)}
	}},
	{name: "stack", shows: func(u *UI, _ core.ApprovalCard, it core.ApprovalItem) bool {
		m := u.mergeRowFactsOf(it)
		return !m.off && m.read && stackBelow(m.d) > 0
	}, lines: func(u *UI, x *rowView) []mergeLine {
		m := u.mergeRowFactsOf(x.it)
		var nums []string
		for _, e := range stackMerging(m.d) {
			if e.Number != m.n {
				nums = append(nums, "#"+strconv.Itoa(e.Number))
			}
		}
		return []mergeLine{warnLine("stack", "Stack", "it merges "+andWords(nums)+" below it too, each as its method says")}
	}, full: func(u *UI, gtx layout.Context, x *rowView) layout.Dimensions {
		m := u.mergeRowFactsOf(x.it)
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(u.label(theme.FontUI, theme.TextSizeNote, theme.Text, fmt.Sprintf("It merges with the %s below it in its stack:", plural(stackBelow(m.d), "pull request", "pull requests"))).Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return stackRows(u, gtx, m.d) }),
		)
	}},
}

func (u *UI) mergeRowClicks(gtx layout.Context, m mergeRowFacts, st *mergeRowState) {
	if st.signIn.Clicked(gtx) {
		u.sink.Push(core.GitHubLogin{})
	}
	if st.retry.Clicked(gtx) && m.wt.ID != "" {
		u.sink.Push(core.RefreshPRs{WorktreeID: m.wt.ID})
	}
	if st.reviewFile.Clicked(gtx) && m.wt.ID != "" && m.n > 0 {
		u.sink.Push(core.OpenPR{WorktreeID: m.wt.ID, Number: m.n})
	}
}

func prStandingLines(d github.Detail) []mergeLine {
	st := github.StandingOf(d)
	checks := shipChecksWords(shipPRNow{read: true, detail: d})
	return []mergeLine{
		{id: "checks", name: "Checks", text: cmpOr(checks, st.Checks.Detail), state: st.Checks.State},
		{id: "review", name: "Review", text: st.Review.Detail, state: st.Review.State},
		{id: "branch", name: "Branch", text: st.Branch.Detail, state: st.Branch.State},
	}
}

func (u *UI) mergeRowStandingLines(m mergeRowFacts, it core.ApprovalItem) []mergeLine {
	switch {
	case m.wt.ID == "":
		return []mergeLine{warnLine("gone", "PR", "its space is gone")}
	case m.signedOut:
		return []mergeLine{warnLine("signed-out", "PR", fmt.Sprintf("#%d: not signed in to GitHub, so nothing about it is read", m.n))}
	case !m.read && m.status.Err != "":
		return []mergeLine{warnLine("not-read", "PR", fmt.Sprintf("#%d: GitHub didn't answer: %s", m.n, m.status.Err))}
	case !m.read:
		return []mergeLine{factLine("reading", "PR", fmt.Sprintf("reading #%d…", m.n))}
	}
	lines := []mergeLine{factLine("pr", "PR", fmt.Sprintf("#%d %s · %s → %s · %s", m.n, m.d.PR.Title, m.d.PR.HeadRef, m.d.PR.BaseRef, strings.ToLower(m.d.PR.State)))}
	if m.off {
		auto := "auto-merge is on: it goes off, and #" + strconv.Itoa(m.n) + " stays open"
		if m.d.AutoMerge == nil {
			auto = "auto-merge is off already: nothing changes"
		}
		return append(lines, factLine("auto", "Auto-merge", auto))
	}
	lines = append(lines, prStandingLines(m.d)...)
	if m.moved {
		lines = append(lines, warnLine("moved", "Moved", mergeRowMoved(m, it)))
	}
	return lines
}

func mergeRowMoved(m mergeRowFacts, it core.ApprovalItem) string {
	return movedText(m.d, it.Param("head"), false) + " The merge is pinned to the head it was proposed at: GitHub refuses it now."
}

func (u *UI) mergeRowRead(gtx layout.Context, x *rowView, m mergeRowFacts, st *mergeRowState) layout.Dimensions {
	text, ink := "", theme.TextDim
	var btn *widget.Clickable
	label := ""
	switch {
	case m.status.Err != "" && !m.status.Reading:
		text, ink, btn, label = "GitHub didn't answer: "+m.status.Err+" · Approve works on what the card shows", theme.Batch, &st.retry, "Retry"
	case !m.status.At.IsZero():
		age, old := readAgeText(gtx.Now, m.status)
		text = "read " + age + " · live while this card is open"
		if old {
			ink = theme.CheckPending
		}
	default:
		return layout.Dimensions{}
	}
	return layout.Inset{Top: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				l := u.label(theme.FontUI, theme.TextSizeSmall, ink, text)
				l.MaxLines = 2
				return u.area(x.id+":read", l.Layout)(gtx)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if btn == nil {
					return layout.Dimensions{}
				}
				return layout.Inset{Left: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.buttonWith(gtx, btn, x.id+":retry", buttonPlain, buttonSmall, u.buttonLabel(buttonSmall, label))
				})
			}),
		)
	})
}

func (u *UI) mergeRowCommits(m mergeRowFacts, st *mergeRowState) []shipLandCommit {
	dots := u.prCommitDots(m.wt, m.n, false, &st.prSum, &st.prDots)
	out := make([]shipLandCommit, 0, len(m.d.Commits))
	for i := len(m.d.Commits) - 1; i >= 0; i-- {
		c := m.d.Commits[i]
		out = append(out, shipLandCommit{short: c.Short, subject: c.Headline, unread: dots[c.OID]})
	}
	return out
}

func (u *UI) mergeRowLandingLines(m mergeRowFacts, st *mergeRowState) []mergeLine {
	if !m.read {
		return []mergeLine{factLine("commits", "Lands", "what lands is read with #"+strconv.Itoa(m.n))}
	}
	ctext := plural(len(m.d.Commits), "commit", "commits")
	unread := 0
	for _, cm := range u.mergeRowCommits(m, st) {
		if cm.unread {
			unread++
		}
	}
	if unread > 0 {
		ctext += " · " + itoa(unread) + " unread"
	}
	switch m.method {
	case "SQUASH":
		ctext += " · squashed into one"
	case "REBASE":
		ctext += " · rebased onto " + m.d.PR.BaseRef
	}
	lines := []mergeLine{factLine("commits", "Commits", ctext)}
	if sum, ok := u.prFilesSum(m.wt, m.n, false, &st.prSum); ok {
		lines = append(lines, mergeLine{id: "files", name: "Files", text: sum.Line(), state: github.StepInfo, max: 2})
	} else {
		lines = append(lines, factLine("files", "Files", plural(m.d.PR.ChangedFiles, "file", "files")+" · +"+strconv.Itoa(m.d.PR.Additions)+" −"+strconv.Itoa(m.d.PR.Deletions)))
	}
	if len(m.d.Closes) > 0 {
		words := make([]string, len(m.d.Closes))
		for i, c := range m.d.Closes {
			words[i] = "#" + strconv.Itoa(c.Number)
		}
		lines = append(lines, factLine("closes", "Closes", andWords(words)))
	}
	return lines
}

func (u *UI) mergeRowLanding(gtx layout.Context, x *rowView, m mergeRowFacts, st *mergeRowState) layout.Dimensions {
	if !m.read {
		return u.mergeLines(gtx, x.id+":landing", u.mergeRowLandingLines(m, st))
	}
	commits := u.mergeRowCommits(m, st)
	shown := min(len(commits), 6)
	rows := make([]layout.FlexChild, 0, shown+6)
	rows = append(rows, layout.Rigid(u.label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, "What lands on "+m.d.PR.BaseRef).Layout))
	for i := range shown {
		cm := commits[i]
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 2, Bottom: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.X = gtx.Dp(theme.Pad * 2)
						if !cm.unread {
							return layout.Dimensions{Size: gtx.Constraints.Min}
						}
						d := u.unreadDot(x.id + ":commit-unread:" + cm.short)(gtx)
						d.Size.X = gtx.Constraints.Min.X
						return d
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.X = gtx.Dp(64)
						return u.label(theme.FontMono, theme.TextSizeSmall, theme.Accent, cm.short).Layout(gtx)
					}),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						l := u.label(theme.FontUI, theme.TextSizeNote, theme.Text, cm.subject)
						l.MaxLines = 1
						return u.area(x.id+":commit:"+cm.short, l.Layout)(gtx)
					}),
				)
			})
		}))
	}
	if rest := len(commits) - shown; rest > 0 {
		rows = append(rows, layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "and "+plural(rest, "more commit", "more commits")).Layout))
	}
	what := mergeWhat(m.d, stepKind{method: m.method, stacked: stackBelow(m.d) > 0}, m.d.PR.HeadOID, m.info.CommitEmail).String()
	if what != "" {
		rows = append(rows, vspace(theme.PadSmall), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			l := u.label(theme.FontUI, theme.TextSizeNote, theme.TextDim, what)
			l.MaxLines = 2
			return l.Layout(gtx)
		}))
	}
	sum, summed := u.prFilesSum(m.wt, m.n, false, &st.prSum)
	line := plural(m.d.PR.ChangedFiles, "file", "files")
	if summed {
		line = sum.Line()
	}
	rows = append(rows, vspace(theme.Pad), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				l := u.label(theme.FontUI, theme.TextSizeNote, theme.Text, line)
				l.MaxLines = 2
				if !summed {
					return u.area(x.id+":files", l.Layout)(gtx)
				}
				return u.tipped(gtx, "tooltip:"+x.id+":files", sum.Sentence(), u.area(x.id+":files", l.Layout))
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.buttonWith(gtx, &st.reviewFile, x.id+":review-files", buttonPlain, buttonSmall, u.buttonLabel(buttonSmall, "Review Files…"))
				})
			}),
		)
	}))
	if len(m.d.Closes) > 0 {
		words := make([]string, len(m.d.Closes))
		for i, c := range m.d.Closes {
			words[i] = "#" + strconv.Itoa(c.Number)
		}
		rows = append(rows, vspace(theme.PadSmall), layout.Rigid(u.label(theme.FontUI, theme.TextSizeNote, theme.Text, "Closes "+andWords(words)+" when it merges").Layout))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
}

func mergeRowText(m mergeRowFacts, it core.ApprovalItem) (text github.CommitText, source string, ok bool) {
	if m.method == "REBASE" {
		return github.CommitText{}, "", false
	}
	if it.MergeTextEdited() {
		return github.CommitText{Headline: it.Param("title"), Body: it.Param("body")}, "Edited by you", true
	}
	if m.read {
		if t, ok := m.d.CommitTextFor(m.method); ok && t.Headline != "" {
			return t, mergeTextSource(m.info, m.method), true
		}
	}
	return github.CommitText{}, mergeTextSource(m.info, m.method) + ", once #" + strconv.Itoa(m.n) + " is read", true
}

func (u *UI) mergeRowMethod(gtx layout.Context, x *rowView, m mergeRowFacts, st *mergeRowState) layout.Dimensions {
	return u.methodDrop(gtx, x.id+":method", m.method, m.allowedMethods(), x.card.Open() && !x.it.Off, &st.methodBtn, &st.methodMenu, func(method string) {
		u.sink.Push(core.EditApprovalItem{CardID: x.card.ID, ItemID: x.it.ID, Key: "method", Value: method})
	})
}

func mergeRowWhen(m mergeRowFacts) mergeLine {
	if m.off {
		return factLine("when", "When", "on Approve: auto-merge goes off, nothing merges")
	}
	words := strings.ToLower(methodLabel(m.method))
	if !m.read {
		return factLine("when", "When", "on Approve, at once: "+words+"; GitHub refuses it while the base's rules wait")
	}
	st := github.StandingOf(m.d)
	if !st.CanMerge {
		return warnLine("when", "When", "on Approve, at once: "+words+", but GitHub refuses it now: "+lowerFirst(st.Line))
	}
	return okLine("when", "When", "on Approve, at once: "+words+" · GitHub allows it now")
}
