package ui

import (
	"fmt"
	"image/color"
	"slices"
	"strconv"
	"strings"
	"unsafe"

	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/github"
	"github.com/ThreeDotsLabs/bento/internal/review"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type shipMergeState struct {
	box           mergeBox
	text          mergeText
	readAgain     widget.Clickable
	reviewFiles   widget.Clickable
	signIn, retry widget.Clickable
	moreCommits   widget.Clickable
	allCommits    bool
	prSum         prSumCache
	prDots        prDotsCache
}

type mergeText struct {
	title, message widget.Editor
	src, sent      struct{ title, message string }
}

type prSumCache struct {
	key    prSumKey
	sum    shipSummary
	unread map[string]bool
	ok     bool
}

type prDotsCache struct {
	key  prDotsKey
	dots map[string]bool
	ok   bool
}

type prDotsKey struct {
	sum     prSumKey
	n       int
	commits unsafe.Pointer
}

type prSumKey struct {
	n, files, marks                int
	filesAt, marksAt, seen, scores unsafe.Pointer
}

func (st *shipState) mergeOf() *shipMergeState {
	if st.mergeSt == nil {
		st.mergeSt = &shipMergeState{}
		st.mergeSt.text.title.SingleLine = true
	}
	return st.mergeSt
}

type shipMergeFacts struct {
	it        core.ApprovalItem
	facts     core.MergeFacts
	n         int
	d         github.Detail
	read      bool
	status    github.DetailRead
	signedOut bool
	method    string
	when      core.MergeWhen
	base      string
	moved     bool
}

func (u *UI) shipMergeFactsOf(c *shipCtx, it core.ApprovalItem) shipMergeFacts {
	m := shipMergeFacts{it: it, method: cmpOr(it.Param("method"), "SQUASH"), when: core.MergeWhen(it.Param("when"))}
	if it.Step != nil && it.Step.Merge != nil {
		m.facts = *it.Step.Merge
	}
	m.base = cmpOr(m.facts.Base, shipBase(c.card))
	m.n = c.card.ShipPR()
	if u.pulls == nil {
		return m
	}
	m.signedOut = !u.pulls.GitHubAuth().LoggedIn
	if m.n > 0 && !m.signedOut {
		m.d, m.read = u.pulls.PRDetail(c.wt.ID, m.n)
		m.read = m.read && m.d.PR.Number == m.n
		m.status = u.pulls.PRDetailRead(c.wt.ID, m.n)
	}
	if m.read && it.Step != nil && it.Step.PRHead != "" && m.d.PR.HeadOID != "" && m.d.PR.HeadOID != it.Step.PRHead && c.card.Open() {
		m.moved = true
	}
	return m
}

func (u *UI) shipCommitText(c *shipCtx, m shipMergeFacts) (text github.CommitText, source string, ok bool) {
	it := m.it
	if m.method == "REBASE" {
		return github.CommitText{}, "", false
	}
	if it.MergeTextEdited() {
		return github.CommitText{Headline: it.Param("title"), Body: it.Param("body")}, "Edited by you", true
	}
	var info github.RepoInfo
	if u.pulls != nil {
		if list, ok := u.pulls.PullRequests(c.wt.ID); ok {
			info = list.Info
		}
	}
	if m.read {
		if t, ok := m.d.CommitTextFor(m.method); ok && t.Headline != "" {
			return t, mergeTextSource(info, m.method), true
		}
	}
	if it.Param("title") != "" {
		return github.CommitText{Headline: it.Param("title"), Body: it.Param("body")}, mergeTextSource(info, m.method), true
	}
	if m.n > 0 {
		title := u.prTitleOf(c.wt.ID, m.n)
		if title == "" && shipPRTitle(c.card) == "" {
			return github.CommitText{}, mergeTextSource(info, m.method) + ", not read now", true
		}
		return shipPredictedText(c, info, m, title), mergeTextSource(info, m.method) + ", not read now", true
	}
	return shipPredictedText(c, info, m, ""), mergeTextSource(info, m.method) + ", once the pull request is open", true
}

func (u *UI) prTitleOf(wt core.ID, n int) string {
	if u.pulls == nil {
		return ""
	}
	list, _ := u.pulls.PullRequests(wt)
	for _, pr := range list.PRs {
		if pr.Number == n {
			return pr.Title
		}
	}
	return ""
}

func shipPredictedText(c *shipCtx, info github.RepoInfo, m shipMergeFacts, title string) github.CommitText {
	title = firstLineOf(cmpOr(shipPRTitle(c.card), title))
	number := "#N"
	if m.n > 0 {
		number = "#" + strconv.Itoa(m.n)
	}
	body := ""
	if pr, ok := c.card.ItemByRef(core.RefOpenPR); ok {
		body = pr.Param("body")
	}
	var msgs []string
	commits := c.card.ShipCommits()
	for i := len(commits) - 1; i >= 0; i-- {
		msgs = append(msgs, "* "+commits[i].Subject)
	}
	if it, ok := c.card.ItemByRef(core.RefCommit); ok && !it.Off && it.Step != nil && len(it.Step.Files) > 0 {
		msgs = append(msgs, "* "+firstLineOf(cmpOr(c.wt.Changes.Message, it.Step.Message)))
	}
	if m.method == "MERGE" {
		head := shipTarget(c.card)
		t := github.CommitText{Headline: "Merge pull request " + number + " from " + head, Body: title}
		if info.MergeMessage == "PR_BODY" {
			t.Body = body
		}
		return t
	}
	t := github.CommitText{Headline: strings.TrimSpace(title + " (" + number + ")")}
	switch {
	case info.SquashMessage == "PR_BODY":
		t.Body = body
	case info.SquashMessage == "BLANK":
	case info.SquashMessage == "PR_TITLE":
		t.Body = title
	default:
		t.Body = strings.Join(msgs, "\n")
	}
	if len(msgs) == 1 && (info.SquashTitle == "" || info.SquashTitle == "COMMIT_OR_PR_TITLE") {
		t.Headline = strings.TrimPrefix(msgs[0], "* ") + " (" + number + ")"
	}
	return t
}

func (u *UI) shipMergeBody(gtx layout.Context, c *shipCtx, it core.ApprovalItem, r *approvalRow) layout.Dimensions {
	m := u.shipMergeFactsOf(c, it)
	ms := c.st.mergeOf()
	u.shipMergeClicks(gtx, c, m, ms)
	if gtx.Constraints.Max.X < gtx.Dp(560) {
		return u.mergeLinesIn(gtx, "ship:merge", it.RefOf(), u.shipMergeLines(c, m))
	}
	return u.shipMergeBox(gtx, c, m, ms)
}

func (u *UI) mergeLinesIn(gtx layout.Context, id, ref string, lines []mergeLine) layout.Dimensions {
	var groups []layout.FlexChild
	for i := 0; i < len(lines); {
		sec := mergeLineSections[lines[i].id]
		j := i + 1
		for j < len(lines) && mergeLineSections[lines[j].id] == sec {
			j++
		}
		run := lines[i:j]
		w := func(gtx layout.Context) layout.Dimensions { return u.mergeLines(gtx, id, run) }
		if sec != "" {
			w = u.area(stepSecID(ref, sec), w)
		}
		groups = append(groups, layout.Rigid(w))
		i = j
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, groups...)
}

func (u *UI) shipMergeClicks(gtx layout.Context, c *shipCtx, m shipMergeFacts, ms *shipMergeState) {
	if ms.readAgain.Clicked(gtx) && c.card.Open() {
		u.sink.Push(core.ReadCardAgain{CardID: c.card.ID})
	}
	if ms.reviewFiles.Clicked(gtx) && c.tab != "" {
		if _, pr := u.shipLandFiles(c, m, ms); pr {
			u.sink.Push(core.OpenPR{WorktreeID: c.wt.ID, Number: m.n})
		} else if tab, ok := u.state.ActiveTab(); ok && tab.ID == c.tab {
			u.setShipView(c.st, tab.Active().ID, core.ShipViewChanges)
		}
	}
	if ms.signIn.Clicked(gtx) {
		u.sink.Push(core.GitHubLogin{})
	}
	if ms.retry.Clicked(gtx) {
		u.sink.Push(core.RefreshPRs{WorktreeID: c.wt.ID})
	}
	if ms.moreCommits.Clicked(gtx) {
		ms.allCommits = !ms.allCommits
	}
}

func (u *UI) shipMergeBox(gtx layout.Context, c *shipCtx, m shipMergeFacts, ms *shipMergeState) layout.Dimensions {
	var rows []layout.FlexChild
	ref := m.it.RefOf()
	var part []layout.FlexChild
	add := func(w layout.Widget) { part = append(part, layout.Rigid(w)) }
	gap := func() { part = append(part, vspace(theme.Pad)) }
	end := func(name string) {
		children := part
		part = nil
		rows = append(rows, layout.Rigid(u.area(stepSecID(ref, name), func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
		})))
	}
	section := func(name string) {
		gap()
		add(hline(theme.BorderLight))
		gap()
		add(u.label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, name).Layout)
		part = append(part, vspace(theme.PadSmall))
	}

	switch {
	case m.read:
		part = append(part, ms.box.standingLines(u, gtx, c.wt, m.d)...)
		add(func(gtx layout.Context) layout.Dimensions { return u.shipReadLine(gtx, c, m, ms) })
	default:
		part = append(part, u.shipProposedStanding(gtx, c, m, ms)...)
	}
	if m.moved {
		gap()
		add(func(gtx layout.Context) layout.Dimensions {
			return u.shipAmber(gtx, "ship:merge:moved", movedSinceProposal(m.d, m.it.Step.PRHead, c.callee), &ms.readAgain, "ship:merge:read-again", "Read Again")
		})
	}
	if m.read && !m.d.PR.Open() {
		gap()
		add(func(gtx layout.Context) layout.Dimensions { return u.shipMergeEnded(gtx, m) })
	}
	end("standing")

	section("What lands on " + m.base)
	add(func(gtx layout.Context) layout.Dimensions { return u.shipLanding(gtx, c, m, ms) })
	end("landing")

	if text, source, ok := u.shipCommitText(c, m); ok {
		section("The commit on " + m.base)
		add(func(gtx layout.Context) layout.Dimensions { return u.shipCommitFields(gtx, c, m, ms, text, source) })
	} else {
		section("On " + m.base)
		add(func(gtx layout.Context) layout.Dimensions {
			l := u.label(theme.FontUI, theme.TextSizeNote, theme.TextDim, "Rebase and merge writes no commit of its own: each commit goes onto "+m.base+" with its own message.")
			l.MaxLines = 2
			return u.area("ship:merge:rebase", l.Layout)(gtx)
		})
	}
	end("commit")

	section("When it merges")
	add(func(gtx layout.Context) layout.Dimensions { return u.shipMergeWays(gtx, c, m) })
	end("when")

	if m.read && stackBelow(m.d) > 0 {
		gap()
		add(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(u.area("ship:merge:stack", u.label(theme.FontUI, theme.TextSizeNote, theme.Text, fmt.Sprintf("It merges with the %s below it in its stack:", plural(stackBelow(m.d), "pull request", "pull requests"))).Layout)),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return stackRows(u, gtx, m.d) }),
			)
		})
		end("stack")
	}
	if line := u.shipStillWorking(c, gtx); line != "" {
		gap()
		add(func(gtx layout.Context) layout.Dimensions {
			l := u.label(theme.FontUI, theme.TextSizeNote, theme.CheckPending, line)
			l.MaxLines = 2
			return u.area("ship:merge:working", l.Layout)(gtx)
		})
	}
	rows = append(rows, part...)
	return u.box(gtx, theme.BorderLight, theme.Surface, func(gtx layout.Context) layout.Dimensions {
		return u.area("ship:merge-box", func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
		})(gtx)
	})
}

func (u *UI) shipProposedStanding(gtx layout.Context, c *shipCtx, m shipMergeFacts, ms *shipMergeState) []layout.FlexChild {
	head, later := "Once the pull request is open", " · they run after the push"
	branch := github.Step{State: github.StepInfo, Name: "Branch", Detail: "compared with " + m.base + " once the pull request is open"}
	if m.n > 0 {
		head, later = fmt.Sprintf("#%d, as read when the card was staged", m.n), " · not read now"
		branch.Detail = "not read now"
	}
	var reviews, checks []string
	for _, r := range m.facts.Required {
		if strings.Contains(r, "review") {
			reviews = append(reviews, r)
		} else {
			checks = append(checks, r)
		}
	}
	line := head + ": nothing in " + m.base + "'s rules waits for it"
	if len(m.facts.Required) > 0 {
		line = head + ": it waits for " + strings.Join(m.facts.Required, " and ")
	}
	review := github.Step{State: github.StepInfo, Name: "Review", Detail: "not required on " + m.base}
	if len(reviews) > 0 {
		review = github.Step{State: github.StepTodo, Name: "Review", Detail: strings.Join(reviews, ", ") + " required on " + m.base}
	}
	chk := github.Step{State: github.StepInfo, Name: "Checks", Detail: "none required on " + m.base + later}
	if len(checks) > 0 {
		chk = github.Step{State: github.StepTodo, Name: "Checks", Detail: strings.Join(checks, ", ") + later}
	}
	rows := []layout.FlexChild{
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			l := u.label(theme.FontUIBold, theme.TextSize, theme.Text, line)
			l.MaxLines = 2
			return u.area("ship:merge:status", l.Layout)(gtx)
		}),
		vspace(theme.PadSmall),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return ms.box.step(u, gtx, "ship:merge-step:review", review, nil, nil)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return ms.box.step(u, gtx, "ship:merge-step:checks", chk, nil, nil)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return ms.box.step(u, gtx, "ship:merge-step:branch", branch, nil, nil)
		}),
	}
	if m.n > 0 || m.signedOut {
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.shipReadLine(gtx, c, m, ms) }))
	}
	return rows
}

func (u *UI) shipReadLine(gtx layout.Context, c *shipCtx, m shipMergeFacts, ms *shipMergeState) layout.Dimensions {
	var text, id string
	ink := theme.TextDim
	var btn *widget.Clickable
	label := ""
	switch {
	case m.signedOut:
		text, id, ink, btn, label = "Not signed in to GitHub: what the card read when it was staged is all there is; Approve still runs it", "ship:merge:signed-out", theme.Batch, &ms.signIn, core.GitHubSignInLabel
	case m.status.Err != "" && !m.status.Reading:
		when := "never read"
		if !m.status.At.IsZero() {
			when = "read " + ago(gtx.Now, m.status.At)
		}
		text, id, ink, btn, label = "GitHub didn't answer: "+m.status.Err+" · "+when+" · Approve works on what the card shows", "ship:merge:not-read", theme.Batch, &ms.retry, "Retry"
	case m.status.Reading && !m.read:
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(u.loader(theme.TextDim, loaderSmall)),
			hspace(theme.PadSmall),
			layout.Rigid(u.area("ship:merge:reading", u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, fmt.Sprintf("Reading #%d…", m.n)).Layout)),
		)
	case !m.status.At.IsZero():
		age, old := readAgeText(gtx.Now, m.status)
		text, id = "read "+age+" · live while this tab is in front", "ship:merge:read"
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
				return u.area(id, l.Layout)(gtx)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if btn == nil {
					return layout.Dimensions{}
				}
				return layout.Inset{Left: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.buttonWith(gtx, btn, id+":action", buttonPlain, buttonSmall, u.buttonLabel(buttonSmall, label))
				})
			}),
		)
	})
}

func movedSinceProposal(d github.Detail, from, callee string) string {
	s := movedText(d, from, false)
	s = strings.Replace(s, "since this step opened", "since "+cmpOr(callee, "the agent")+" proposed this", 1)
	return s + " Approve waits until it is read again."
}

func (u *UI) shipMergeEnded(gtx layout.Context, m shipMergeFacts) layout.Dimensions {
	text, ink, id := "", theme.Text, ""
	switch m.d.PR.State {
	case "MERGED":
		text, ink, id = fmt.Sprintf("Merged on GitHub%s: nothing to merge; this step does not run", byEvent(m.d, "MergedEvent")), theme.PRMerged, "ship:merge:merged-elsewhere"
	case "CLOSED":
		text, ink, id = fmt.Sprintf("Closed on GitHub%s: it can't merge. Reopen it there, or Discard.", byEvent(m.d, "ClosedEvent")), theme.PRClosed, "ship:merge:closed-elsewhere"
	}
	l := u.label(theme.FontUIMedium, theme.TextSize, ink, text)
	l.MaxLines = 2
	return u.area(id, l.Layout)(gtx)
}

func byEvent(d github.Detail, kind string) string {
	for i := len(d.Events) - 1; i >= 0; i-- {
		if e := d.Events[i]; e.Kind == kind && e.Actor != "" {
			return " by " + e.Actor
		}
	}
	return ""
}

type shipLandCommit struct {
	short, subject string
	unread         bool
}

func (u *UI) shipLandCommits(c *shipCtx, m shipMergeFacts) []shipLandCommit {
	unread := func(oid string) bool { return c.read != nil && c.read.groups["ship:commit:"+oid] > 0 }
	var out []shipLandCommit
	if m.read && len(m.d.Commits) > 0 {
		var dots map[string]bool
		asked := false
		for i := len(m.d.Commits) - 1; i >= 0; i-- {
			cm := m.d.Commits[i]
			un := unread(cm.OID)
			if _, known := c.read.scopeOf(cm.OID); !known {
				if !asked {
					ms := c.st.mergeOf()
					dots, asked = u.prCommitDots(c.wt, m.n, m.d.PR.HeadRef == c.wt.Branch, &ms.prSum, &ms.prDots), true
				}
				un = dots[cm.OID]
			}
			out = append(out, shipLandCommit{short: cm.Short, subject: cm.Headline, unread: un})
		}
		return out
	}
	if it, ok := c.card.ItemByRef(core.RefCommit); ok && !it.Off && it.Step != nil && len(it.Step.Files) > 0 {
		msg := firstLineOf(cmpOr(c.wt.Changes.Message, it.Step.Message))
		out = append(out, shipLandCommit{short: "new", subject: msg, unread: c.read != nil && c.read.groups["ship:draft"] > 0})
	}
	for _, cm := range c.card.ShipCommits() {
		out = append(out, shipLandCommit{short: cm.Short, subject: cm.Subject, unread: unread(cm.OID)})
	}
	return out
}

func (u *UI) shipLandFiles(c *shipCtx, m shipMergeFacts, ms *shipMergeState) (sum shipSummary, pr bool) {
	sum = u.shipSummaryOf(c)
	if sum.Files > 0 || m.n == 0 {
		return sum, false
	}
	if s, ok := u.prFilesSum(c.wt, m.n, m.read && m.d.PR.HeadRef == c.wt.Branch, &ms.prSum); ok {
		return s, true
	}
	return sum, false
}

func (u *UI) prCommitDots(wt core.Worktree, n int, carry bool, sum *prSumCache, cache *prDotsCache) map[string]bool {
	if u.history == nil || n <= 0 {
		return nil
	}
	if _, ok := u.prFilesSum(wt, n, carry, sum); !ok {
		return nil
	}
	commits, ok := u.history.ReviewCommits(wt.ID, n)
	if !ok {
		return nil
	}
	k := prDotsKey{sum: sum.key, n: len(commits), commits: sliceAt(commits)}
	if cache.ok && cache.key == k {
		return cache.dots
	}
	dots := map[string]bool{}
	for _, c := range commits {
		if slices.ContainsFunc(c.Paths, func(p string) bool { return sum.unread[p] }) {
			dots[c.OID] = true
		}
	}
	cache.key, cache.dots, cache.ok = k, dots, true
	return dots
}

func (u *UI) prFilesSum(wt core.Worktree, n int, carry bool, cache *prSumCache) (shipSummary, bool) {
	if u.pulls == nil || n <= 0 {
		return shipSummary{}, false
	}
	ch, ok := u.pulls.PRChanges(wt.ID, n)
	if !ok {
		return shipSummary{}, false
	}
	ins, _ := u.pulls.PRInsights(wt.ID, n)
	k := prSumKey{n: n, files: len(ch.Files), filesAt: sliceAt(ch.Files), marks: len(wt.Review.Marks), marksAt: sliceAt(wt.Review.Marks),
		seen: mapAt(wt.Review.Seen), scores: mapAt(ins.Scores)}
	if cache.ok && cache.key == k {
		return cache.sum, true
	}
	var marks treeMarks
	marks.read(wt, fileSource{number: n, carry: carry})
	s := shipSummary{Files: len(ch.Files)}
	unread := map[string]bool{}
	folded := map[review.Rule]int{}
	for _, f := range ch.Files {
		if rule := ins.Scores[f.Path].Fold; rule != "" {
			folded[rule]++
			continue
		}
		s.ToReview++
		content := gitdiff.ContentKey(ch.Base[f.Path], f.Blob)
		switch {
		case marks.mark(f.Path, ins.Hashes[f.Path], content) == core.Reviewed:
			s.Reviewed++
		case !wt.Review.Seen.Has(f.Path, content):
			s.Unread++
			unread[f.Path] = true
		}
	}
	for _, rule := range review.Rules {
		if n := folded[rule]; n > 0 {
			s.Folded = append(s.Folded, shipFolded{Rule: rule, N: n})
		}
	}
	cache.key, cache.sum, cache.unread, cache.ok = k, s, unread, true
	return s, true
}

func (u *UI) shipLanding(gtx layout.Context, c *shipCtx, m shipMergeFacts, ms *shipMergeState) layout.Dimensions {
	commits := u.shipLandCommits(c, m)
	shown := len(commits)
	if !ms.allCommits {
		shown = min(shown, 6)
	}
	rows := make([]layout.FlexChild, 0, shown+6)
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
						d := u.unreadDot("ship:merge:commit-unread:" + cm.short)(gtx)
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
						return u.area("ship:merge:commit:"+cm.short, l.Layout)(gtx)
					}),
				)
			})
		}))
	}
	if rest := len(commits) - shown; rest > 0 || ms.allCommits && len(commits) > 6 {
		label := fmt.Sprintf("and %s more", plural(rest, "commit", "commits"))
		if ms.allCommits {
			label = "Fewer"
		}
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: theme.Pad + theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.linkSized(gtx, &ms.moreCommits, "ship:merge:more-commits", label, theme.TextSizeNote)
			})
		}))
	}
	if what := u.shipMergeWhat(c, m); what != "" {
		rows = append(rows, vspace(theme.PadSmall), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			l := u.label(theme.FontUI, theme.TextSizeNote, theme.TextDim, what)
			l.MaxLines = 2
			return u.area("ship:merge:what", l.Layout)(gtx)
		}))
	}
	sum, _ := u.shipLandFiles(c, m, ms)
	rows = append(rows, vspace(theme.Pad), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return u.tipped(gtx, "tooltip:ship:merge:summary", sum.Sentence(), func(gtx layout.Context) layout.Dimensions {
					l := u.label(theme.FontUI, theme.TextSizeNote, theme.Text, sum.Line())
					l.MaxLines = 2
					return u.area("ship:merge:summary", l.Layout)(gtx)
				})
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if c.tab == "" {
					return layout.Dimensions{}
				}
				return layout.Inset{Left: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.buttonWith(gtx, &ms.reviewFiles, "btn:ship-merge-review", buttonPlain, buttonSmall, u.buttonLabel(buttonSmall, "Review Files…"))
				})
			}),
		)
	}))
	if closes := u.shipCloses(c, m); len(closes) > 0 {
		words := make([]string, len(closes))
		for i, n := range closes {
			words[i] = "#" + strconv.Itoa(n)
		}
		rows = append(rows, vspace(theme.PadSmall), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			l := u.label(theme.FontUI, theme.TextSizeNote, theme.Text, "Closes "+andWords(words)+" when it merges")
			l.MaxLines = 1
			return u.area("ship:merge:closes", l.Layout)(gtx)
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
}

func (u *UI) shipCloses(c *shipCtx, m shipMergeFacts) []int {
	if m.read {
		var out []int
		for _, i := range m.d.Closes {
			out = append(out, i.Number)
		}
		return out
	}
	if pr, ok := c.card.ItemByRef(core.RefOpenPR); ok {
		return prCloses(pr.Param("body"))
	}
	return nil
}

func (u *UI) shipMergeWhat(c *shipCtx, m shipMergeFacts) string {
	if m.read {
		var info github.RepoInfo
		if u.pulls != nil {
			if list, ok := u.pulls.PullRequests(c.wt.ID); ok {
				info = list.Info
			}
		}
		return mergeWhat(m.d, stepKind{method: m.method, stacked: stackBelow(m.d) > 0}, cmpOr(m.it.Step.PRHead, m.d.PR.HeadOID), info.CommitEmail).String()
	}
	n := len(u.shipLandCommits(c, m))
	if n == 0 && m.n > 0 {
		return fmt.Sprintf("#%d's commits are not read now: they land as GitHub has them.", m.n)
	}
	switch m.method {
	case "REBASE":
		return fmt.Sprintf("The %s go onto %s one by one, each with its own message.", plural(n, "commit", "commits"), m.base)
	case "MERGE":
		return fmt.Sprintf("A merge commit on %s joins the %s.", m.base, plural(n, "commit", "commits"))
	}
	if n <= 1 {
		return "The commit becomes one commit on " + m.base + "."
	}
	return fmt.Sprintf("The %s become one commit on %s.", plural(n, "commit", "commits"), m.base)
}

func (u *UI) shipCommitFields(gtx layout.Context, c *shipCtx, m shipMergeFacts, ms *shipMergeState, text github.CommitText, source string) layout.Dimensions {
	editable := c.card.Open() && !c.behind && slices.Contains(m.it.Editable, "title")
	method := func(gtx layout.Context) layout.Dimensions { return u.shipMethod(gtx, c, m.it) }
	return u.commitFields(gtx, &ms.text, commitFieldIDs{title: "field:ship-merge-title", message: "field:ship-merge-message", source: "ship:merge:source"},
		c.card, m.it, editable, text, source, method, m.base, 10)
}

type commitFieldIDs struct{ title, message, source string }

func (u *UI) commitFields(gtx layout.Context, mt *mergeText, ids commitFieldIDs, card core.ApprovalCard, it core.ApprovalItem, editable bool, text github.CommitText, source string, method layout.Widget, base string, maxLines int) layout.Dimensions {
	mt.title.SingleLine = true
	if text.Headline != mt.src.title {
		if mt.title.Text() == mt.src.title {
			mt.title.SetText(text.Headline)
			mt.title.SetCaret(0, 0)
		}
		mt.src.title = text.Headline
	}
	if text.Body != mt.src.message {
		if mt.message.Text() == mt.src.message {
			mt.message.SetText(text.Body)
			mt.message.SetCaret(0, 0)
		}
		mt.src.message = text.Body
	}
	mt.title.ReadOnly, mt.message.ReadOnly = !editable, !editable
	u.noteDrawn(card.ID, it.ID, "title", mt.title.Text())
	u.noteDrawn(card.ID, it.ID, "body", mt.message.Text())
	field := func(ed *widget.Editor, id string, minLines, maxLines int) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			line := gtx.Dp(20)
			gtx.Constraints.Min.Y = line*minLines + gtx.Dp(12)
			gtx.Constraints.Max.Y = line*maxLines + gtx.Dp(12)
			border := theme.BorderLight
			if gtx.Source.Focused(ed) {
				border = theme.Accent
			}
			return u.box(gtx, border, theme.Bg, func(gtx layout.Context) layout.Dimensions {
				u.textField(ed, areaPane)
				es := u.editor(ed, "")
				es.Font, es.TextSize, es.Color, es.HintColor, es.SelectionColor = theme.FontUI, theme.TextSize, theme.Text, theme.TextFaint, theme.TextSelection
				return u.area(id, es.Layout)(gtx)
			})
		}
	}
	caption := func(s string) layout.Widget {
		return u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, s).Layout
	}
	body := mt.message.Text()
	lines := 0
	if body != "" {
		lines = strings.Count(body, "\n") + 1
	}
	dims := layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(method),
				hspace(theme.PadSmall),
				layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "into "+base).Layout),
			)
		}),
		vspace(theme.Pad),
		layout.Rigid(caption("Commit title")),
		vspace(theme.PadSmall),
		layout.Rigid(field(&mt.title, ids.title, 1, 1)),
		vspace(theme.Pad),
		layout.Rigid(caption("Commit message")),
		vspace(theme.PadSmall),
		layout.Rigid(field(&mt.message, ids.message, min(4, maxLines), maxLines)),
		vspace(theme.PadSmall),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			text := source + " · plain text on GitHub, no Markdown"
			if lines > 0 {
				text = source + " · " + plural(lines, "line", "lines") + " · plain text on GitHub, no Markdown"
			}
			l := caption(text)
			return u.area(ids.source, l)(gtx)
		}),
	)
	if editable {
		t, b := mt.title.Text(), mt.message.Text()
		if (t != text.Headline || b != text.Body) && (t != mt.sent.title || b != mt.sent.message) {
			if t != it.Param("title") {
				u.sink.Push(core.EditApprovalItem{CardID: card.ID, ItemID: it.ID, Key: "title", Value: t})
			}
			if b != it.Param("body") {
				u.sink.Push(core.EditApprovalItem{CardID: card.ID, ItemID: it.ID, Key: "body", Value: b})
			}
			mt.sent.title, mt.sent.message = t, b
		}
	}
	return dims
}

func (u *UI) shipMergeWays(gtx layout.Context, c *shipCtx, m shipMergeFacts) layout.Dimensions {
	opts := shipMergeOptions(c.card)
	children := make([]layout.FlexChild, 0, len(opts)+1)
	for i, o := range opts {
		if i >= len(c.st.merge) {
			break
		}
		i, o := i, o
		note := shipMergeNote(m.facts, o)
		if o.When == core.MergeNow && o.Warn && o.Off == "" {
			note = u.shipBypassWords(m) + ". Only ⌥⌘↩ approves it."
		}
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.shipRadioInk(gtx, &c.st.merge[i], "ship:merge:"+string(o.When), o.Label, note, o.When == m.when, o.Off == "" && c.card.Open() && !m.it.Off && !c.behind, o.Warn, o.When == core.MergeNow && o.Warn)
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func (u *UI) shipBypassWords(m shipMergeFacts) string {
	if m.read {
		st := github.StandingOf(m.d)
		var parts []string
		notPassed := 0
		for _, c := range m.d.Checks {
			if c.Required && github.CheckOutcome(c) != "SUCCESS" {
				notPassed++
			}
		}
		if notPassed > 0 {
			parts = append(parts, plural(notPassed, "required check", "required checks")+" that haven't passed")
		}
		if st.Approvals > 0 {
			parts = append(parts, plural(st.Approvals, "required approval", "required approvals"))
		}
		if len(parts) > 0 {
			return "Bypasses " + andWords(parts)
		}
	}
	return "Bypasses " + m.base + "'s rules: " + strings.Join(m.facts.Required, " and ")
}

func (u *UI) shipRadioInk(gtx layout.Context, c *widget.Clickable, id, label, note string, on, enabled, warn, danger bool) layout.Dimensions {
	if !danger {
		return u.shipRadio(gtx, c, id, label, note, on, enabled, warn)
	}
	return u.shipRadioWith(gtx, c, id, label, note, on, enabled, theme.Danger)
}

func (u *UI) shipStillWorking(c *shipCtx, gtx layout.Context) string {
	var names []string
	for _, ag := range u.state.Agents {
		if ag.WorktreeID != c.wt.ID || ag.Status != core.Working {
			continue
		}
		if c.hasAg && ag.ID == c.ag.ID && !worksOnSomethingElse(ag) {
			continue
		}
		names = append(names, ag.Name)
	}
	if len(names) == 0 {
		return ""
	}
	who, verb := names[0], "is"
	if len(names) > 1 {
		who, verb = andWords(names), "are"
	}
	return fmt.Sprintf("%s %s still working in %s: what it pushes after the merge needs another pull request.", who, verb, c.wt.DisplayName())
}

type mergeLine struct {
	id, name, text string
	ink            color.NRGBA
	state          github.StepState
	max            int
}

func (u *UI) mergeLines(gtx layout.Context, id string, lines []mergeLine) layout.Dimensions {
	rows := make([]layout.FlexChild, 0, len(lines))
	for _, l := range lines {
		l := l
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.mergeLineRow(gtx, id+":line:"+l.id, l)
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
}

func (u *UI) mergeLineRow(gtx layout.Context, id string, l mergeLine) layout.Dimensions {
	ic, colour := u.stepGlyph(l.state)
	return layout.Inset{Top: 2, Bottom: 2}.Layout(gtx, u.area(id, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: 1}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.checksIcon(gtx, ic, theme.IconInline, colour)
				})
			}),
			hspace(theme.PadSmall),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Dp(64)
				return u.label(theme.FontUIMedium, theme.TextSizeNote, theme.Text, l.name).Layout(gtx)
			}),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				ink := l.ink
				if ink == (color.NRGBA{}) {
					ink = theme.TextDim
				}
				lb := u.label(theme.FontUI, theme.TextSizeNote, ink, l.text)
				lb.MaxLines = max(l.max, 1)
				return lb.Layout(gtx)
			}),
		)
	}))
}

func (u *UI) shipMergeLines(c *shipCtx, m shipMergeFacts) []mergeLine {
	var lines []mergeLine
	if m.read {
		lines = append(lines, prStandingLines(m.d)...)
		if m.moved {
			lines = append(lines, mergeLine{id: "moved", name: "Moved", text: movedSinceProposal(m.d, m.it.Step.PRHead, c.callee), ink: theme.Batch, state: github.StepTodo})
		}
	} else {
		later := " · after the push"
		if m.n > 0 {
			later = " · as staged, not read now"
		}
		text := "none required" + later
		if len(m.facts.Required) > 0 {
			text = strings.Join(m.facts.Required, ", ") + later
		}
		lines = append(lines, mergeLine{id: "checks", name: "Rules", text: text, state: github.StepTodo})
	}
	commits := u.shipLandCommits(c, m)
	unread := 0
	for _, cm := range commits {
		if cm.unread {
			unread++
		}
	}
	ctext := plural(len(commits), "commit", "commits")
	if unread > 0 {
		ctext += " · " + itoa(unread) + " unread"
	}
	switch m.method {
	case "SQUASH":
		ctext += " · squashed into one"
	case "REBASE":
		ctext += " · rebased onto " + m.base
	}
	lines = append(lines, mergeLine{id: "commits", name: "Commits", text: ctext, state: github.StepInfo})
	sum, _ := u.shipLandFiles(c, m, c.st.mergeOf())
	lines = append(lines, mergeLine{id: "files", name: "Files", text: sum.Line(), state: github.StepInfo})
	if closes := u.shipCloses(c, m); len(closes) > 0 {
		words := make([]string, len(closes))
		for i, n := range closes {
			words[i] = "#" + strconv.Itoa(n)
		}
		lines = append(lines, mergeLine{id: "closes", name: "Closes", text: andWords(words), state: github.StepInfo})
	}
	if text, _, ok := u.shipCommitText(c, m); ok {
		n := 0
		if text.Body != "" {
			n = strings.Count(text.Body, "\n") + 1
		}
		words := "GitHub's text, not read now"
		if text.Headline != "" {
			words = strconv.Quote(text.Headline)
		}
		if n > 0 {
			words += " · " + plural(n, "line", "lines")
		}
		lines = append(lines, mergeLine{id: "commit", name: "On " + m.base, text: words, state: github.StepInfo})
	}
	for _, o := range shipMergeOptions(c.card) {
		if o.When != m.when {
			continue
		}
		ink := color.NRGBA{}
		if o.Warn {
			ink = theme.Danger
		}
		lines = append(lines, mergeLine{id: "when", name: "When", text: o.Label + " · " + strings.ToLower(methodLabel(m.method)), ink: ink, state: github.StepInfo})
	}
	return lines
}
