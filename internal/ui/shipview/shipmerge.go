package shipview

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
	"github.com/ThreeDotsLabs/bento/internal/forge"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/review"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type shipMergeState struct {
	box           mergeBox
	Text          mergeText
	readAgain     widget.Clickable
	reviewFiles   widget.Clickable
	signIn, retry widget.Clickable
	moreCommits   widget.Clickable
	allCommits    bool
	squash        widget.Bool
	prSum         prSumCache
	prDots        prDotsCache
}

type mergeText struct {
	Title, message widget.Editor
	src, sent      struct{ title, message string }
	site           string
}

type prSumCache struct {
	key    prSumKey
	sum    ShipSummary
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

func (st *ShipState) mergeOf() *shipMergeState {
	if st.MergeSt == nil {
		st.MergeSt = &shipMergeState{}
		st.MergeSt.Text.Title.SingleLine = true
	}
	return st.MergeSt
}

type shipMergeFacts struct {
	it        core.ApprovalItem
	facts     core.MergeFacts
	n         int
	d         forge.Detail
	read      bool
	status    forge.DetailRead
	signedOut bool
	host      forge.HostView
	method    string
	when      core.MergeWhen
	base      string
	moved     bool
}

func (u *ShipView) shipMergeFactsOf(c *ShipCtx, it core.ApprovalItem) shipMergeFacts {
	m := shipMergeFacts{it: it, method: kit.CmpOr(it.Param("method"), "SQUASH"), when: core.MergeWhen(it.Param("when"))}
	if it.Step != nil && it.Step.Merge != nil {
		m.facts = *it.Step.Merge
	}
	m.base = kit.CmpOr(m.facts.Base, shipBase(c.Card))
	m.n = c.Card.ShipPR()
	m.host = u.HostOf(c.Wt.ID)
	if u.Pulls() == nil {
		return m
	}
	m.signedOut = !u.HostAuthOf(c.Wt.ID).LoggedIn
	if m.n > 0 && !m.signedOut {
		m.d, m.read = u.Pulls().PRDetail(c.Wt.ID, m.n)
		m.read = m.read && m.d.PR.Number == m.n
		m.status = u.Pulls().PRDetailRead(c.Wt.ID, m.n)
	}
	if m.read && it.Step != nil && it.Step.PRHead != "" && m.d.PR.HeadOID != "" && m.d.PR.HeadOID != it.Step.PRHead && c.Card.Open() {
		m.moved = true
	}
	return m
}

func (u *ShipView) shipCommitText(c *ShipCtx, m shipMergeFacts) (text forge.CommitText, source string, ok bool) {
	it := m.it
	if m.method == "REBASE" {
		return forge.CommitText{}, "", false
	}
	if it.MergeTextEdited() {
		return forge.CommitText{Headline: it.Param("title"), Body: it.Param("body")}, "Edited by you", true
	}
	var info forge.RepoInfo
	if u.Pulls() != nil {
		if list, ok := u.Pulls().PullRequests(c.Wt.ID); ok {
			info = list.Info
		}
	}
	if m.read {
		if t, ok := m.d.CommitTextFor(m.method); ok && t.Headline != "" {
			return t, mergeTextSourceOn(m.host.Words.Site, info, m.method), true
		}
	}
	if it.Param("title") != "" {
		return forge.CommitText{Headline: it.Param("title"), Body: it.Param("body")}, mergeTextSourceOn(m.host.Words.Site, info, m.method), true
	}
	if m.n > 0 {
		title := u.prTitleOf(c.Wt.ID, m.n)
		if title == "" && shipPRTitle(c.Card) == "" {
			return forge.CommitText{}, mergeTextSourceOn(m.host.Words.Site, info, m.method) + ", not read now", true
		}
		return shipPredictedText(c, info, m, title), mergeTextSourceOn(m.host.Words.Site, info, m.method) + ", not read now", true
	}
	return shipPredictedText(c, info, m, ""), mergeTextSourceOn(m.host.Words.Site, info, m.method) + ", once the " + m.host.Words.PR + " is open", true
}

func (u *ShipView) prTitleOf(wt core.ID, n int) string {
	if u.Pulls() == nil {
		return ""
	}
	list, _ := u.Pulls().PullRequests(wt)
	for _, pr := range list.PRs {
		if pr.Number == n {
			return pr.Title
		}
	}
	return ""
}

func shipPredictedText(c *ShipCtx, info forge.RepoInfo, m shipMergeFacts, title string) forge.CommitText {
	title = uiview.FirstLineOf(kit.CmpOr(shipPRTitle(c.Card), title))
	number := "#N"
	if m.n > 0 {
		number = "#" + strconv.Itoa(m.n)
	}
	body := ""
	if pr, ok := c.Card.ItemByRef(core.RefOpenPR); ok {
		body = pr.Param("body")
	}
	var msgs []string
	commits := c.Card.ShipCommits()
	for i := len(commits) - 1; i >= 0; i-- {
		msgs = append(msgs, "* "+commits[i].Subject)
	}
	if it, ok := c.Card.ItemByRef(core.RefCommit); ok && !it.Off && it.Step != nil && len(it.Step.Files) > 0 {
		msgs = append(msgs, "* "+uiview.FirstLineOf(kit.CmpOr(c.Wt.Changes.Message, it.Step.Message)))
	}
	if m.method == "MERGE" {
		head := shipTarget(c.Card)
		t := forge.CommitText{Headline: "Merge pull request " + number + " from " + head, Body: title}
		if info.MergeMessage == "PR_BODY" {
			t.Body = body
		}
		return t
	}
	t := forge.CommitText{Headline: strings.TrimSpace(title + " (" + number + ")")}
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

func (u *ShipView) ShipMergeBody(gtx layout.Context, c *ShipCtx, it core.ApprovalItem, r *uiview.ApprovalRow) layout.Dimensions {
	m := u.shipMergeFactsOf(c, it)
	ms := c.St.mergeOf()
	u.shipMergeClicks(gtx, c, m, ms)
	if gtx.Constraints.Max.X < gtx.Dp(560) {
		return u.mergeLinesIn(gtx, "ship:merge", it.RefOf(), u.shipMergeLines(c, m))
	}
	return u.shipMergeBox(gtx, c, m, ms)
}

func (u *ShipView) mergeLinesIn(gtx layout.Context, id, ref string, lines []uiview.MergeLine) layout.Dimensions {
	var groups []layout.FlexChild
	for i := 0; i < len(lines); {
		sec := mergeLineSections[lines[i].Id]
		j := i + 1
		for j < len(lines) && mergeLineSections[lines[j].Id] == sec {
			j++
		}
		run := lines[i:j]
		w := func(gtx layout.Context) layout.Dimensions { return u.mergeLines(gtx, id, run) }
		if sec != "" {
			w = u.Area(uiview.StepSecID(ref, sec), w)
		}
		groups = append(groups, layout.Rigid(w))
		i = j
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, groups...)
}

func (u *ShipView) shipMergeClicks(gtx layout.Context, c *ShipCtx, m shipMergeFacts, ms *shipMergeState) {
	if ms.readAgain.Clicked(gtx) && c.Card.Open() {
		u.Sink().Push(core.ReadCardAgain{CardID: c.Card.ID})
	}
	if ms.reviewFiles.Clicked(gtx) && c.Tab != "" {
		if _, pr := u.shipLandFiles(c, m, ms); pr {
			u.Sink().Push(core.OpenPR{WorktreeID: c.Wt.ID, Number: m.n})
		} else if tab, ok := u.State().ActiveTab(); ok && tab.ID == c.Tab {
			u.SetShipView(c.St, tab.Active().ID, core.ShipViewChanges)
		}
	}
	if ms.signIn.Clicked(gtx) {
		if uiview.OnGitHub(m.host.Words) {
			u.Sink().Push(core.GitHubLogin{})
		} else {
			u.OpenGitLabSignIn(uiview.GitLabSignInOf(u.Pulls(), c.Wt.ID).Host)
		}
	}
	if ms.retry.Clicked(gtx) {
		u.Sink().Push(core.RefreshPRs{WorktreeID: c.Wt.ID})
	}
	if ms.moreCommits.Clicked(gtx) {
		ms.allCommits = !ms.allCommits
	}
}

func (u *ShipView) shipMergeBox(gtx layout.Context, c *ShipCtx, m shipMergeFacts, ms *shipMergeState) layout.Dimensions {
	var rows []layout.FlexChild
	ref := m.it.RefOf()
	var part []layout.FlexChild
	add := func(w layout.Widget) { part = append(part, layout.Rigid(w)) }
	gap := func() { part = append(part, kit.Vspace(theme.Pad)) }
	end := func(name string) {
		children := part
		part = nil
		rows = append(rows, layout.Rigid(u.Area(uiview.StepSecID(ref, name), func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
		})))
	}
	section := func(name string) {
		gap()
		add(kit.Hline(theme.BorderLight))
		gap()
		add(u.Label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, name).Layout)
		part = append(part, kit.Vspace(theme.PadSmall))
	}

	switch {
	case m.read:
		part = append(part, ms.box.standingLines(u, gtx, c.Wt, m.d)...)
		add(func(gtx layout.Context) layout.Dimensions { return u.shipReadLine(gtx, c, m, ms) })
	default:
		part = append(part, u.shipProposedStanding(gtx, c, m, ms)...)
	}
	if m.moved {
		gap()
		add(func(gtx layout.Context) layout.Dimensions {
			return u.shipAmber(gtx, "ship:merge:moved", movedSinceProposal(m.d, m.it.Step.PRHead, c.Callee), &ms.readAgain, "ship:merge:read-again", "Read Again")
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
			l := u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, noCommitWords(m.host, m.base))
			l.MaxLines = 2
			return u.Area("ship:merge:rebase", l.Layout)(gtx)
		})
		if picks, _ := m.host.Can(forge.CanPickMethod); !picks {
			part = append(part, u.shipProjectLines(gtx, c, m, ms)...)
		}
	}
	end("commit")

	section("When it merges")
	add(func(gtx layout.Context) layout.Dimensions { return u.shipMergeWays(gtx, c, m) })
	end("when")

	if m.read && StackBelow(m.d) > 0 {
		gap()
		add(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(u.Area("ship:merge:stack", u.Label(theme.FontUI, theme.TextSizeNote, theme.Text, fmt.Sprintf("It merges with the %s below it in its stack:", kit.Plural(StackBelow(m.d), m.host.Words.PR, m.host.Words.PRs))).Layout)),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return stackRows(u, gtx, m.d) }),
			)
		})
		end("stack")
	}
	if line := u.shipStillWorking(c, gtx); line != "" {
		gap()
		add(func(gtx layout.Context) layout.Dimensions {
			l := u.Label(theme.FontUI, theme.TextSizeNote, theme.CheckPending, line)
			l.MaxLines = 2
			return u.Area("ship:merge:working", l.Layout)(gtx)
		})
	}
	rows = append(rows, part...)
	return u.Box(gtx, theme.BorderLight, theme.Surface, func(gtx layout.Context) layout.Dimensions {
		return u.Area("ship:merge-box", func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
		})(gtx)
	})
}

func (u *ShipView) shipProposedStanding(gtx layout.Context, c *ShipCtx, m shipMergeFacts, ms *shipMergeState) []layout.FlexChild {
	w := m.host.Words
	head, later := "Once the "+w.PR+" is open", " · they run after the push"
	branch := forge.Step{State: forge.StepInfo, Name: "Branch", Detail: "compared with " + m.base + " once the " + w.PR + " is open"}
	if m.n > 0 {
		head, later = w.Ref(m.n)+", as read when the card was staged", " · not read now"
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
	review := forge.Step{State: forge.StepInfo, Name: "Review", Detail: "not required on " + m.base}
	if len(reviews) > 0 {
		review = forge.Step{State: forge.StepTodo, Name: "Review", Detail: strings.Join(reviews, ", ") + " required on " + m.base}
	}
	chk := forge.Step{State: forge.StepInfo, Name: "Checks", Detail: "none required on " + m.base + later}
	if len(checks) > 0 {
		chk = forge.Step{State: forge.StepTodo, Name: "Checks", Detail: strings.Join(checks, ", ") + later}
	}
	rows := []layout.FlexChild{
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			l := u.Label(theme.FontUIBold, theme.TextSize, theme.Text, line)
			l.MaxLines = 2
			return u.Area("ship:merge:status", l.Layout)(gtx)
		}),
		kit.Vspace(theme.PadSmall),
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

func (u *ShipView) shipReadLine(gtx layout.Context, c *ShipCtx, m shipMergeFacts, ms *shipMergeState) layout.Dimensions {
	var text, id string
	ink := theme.TextDim
	var btn *widget.Clickable
	label := ""
	site := m.host.Words.Site
	switch {
	case m.signedOut:
		text, id, ink, btn, label = "Not signed in to "+site+": what the card read when it was staged is all there is; Approve still runs it", "ship:merge:signed-out", theme.Batch, &ms.signIn, u.signInLabel(c.Wt.ID)
	case m.status.Err != "" && !m.status.Reading:
		when := "never read"
		if !m.status.At.IsZero() {
			when = "read " + uiview.Ago(gtx.Now, m.status.At)
		}
		text, id, ink, btn, label = m.status.Err+" · "+when+" · Approve works on what the card shows", "ship:merge:not-read", theme.Batch, &ms.retry, "Retry"
	case m.status.Reading && !m.read:
		load := kit.Load{What: site + " is reading " + m.host.Words.Ref(m.n), Op: "load/pr"}
		return u.UnderLoad(gtx, "ship:merge:reading-wait", load, layout.Inset{}, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(u.Loader(theme.TextDim, uiview.LoaderSmall)),
				kit.Hspace(theme.PadSmall),
				layout.Rigid(u.Area("ship:merge:reading", u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Reading "+m.host.Words.Ref(m.n)+"…").Layout)),
			)
		})
	case !m.status.At.IsZero():
		age, old := ReadAgeText(gtx.Now, m.status)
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
				l := u.Label(theme.FontUI, theme.TextSizeSmall, ink, text)
				l.MaxLines = 2
				return u.Area(id, l.Layout)(gtx)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if btn == nil {
					return layout.Dimensions{}
				}
				return layout.Inset{Left: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.ButtonWith(gtx, btn, id+":action", kit.ButtonPlain, kit.ButtonSmall, u.ButtonLabel(kit.ButtonSmall, label))
				})
			}),
		)
	})
}

func movedSinceProposal(d forge.Detail, from, callee string) string {
	s := movedText(d, from, false)
	s = strings.Replace(s, "since this step opened", "since "+kit.CmpOr(callee, "the agent")+" proposed this", 1)
	return s + " Approve waits until it is read again."
}

func (u *ShipView) shipMergeEnded(gtx layout.Context, m shipMergeFacts) layout.Dimensions {
	text, ink, id := "", theme.Text, ""
	switch m.d.PR.State {
	case "MERGED":
		text, ink, id = fmt.Sprintf("Merged on %s%s: nothing to merge; this step does not run", m.host.Words.Site, byEvent(m.d, "MergedEvent")), theme.PRMerged, "ship:merge:merged-elsewhere"
	case "CLOSED":
		text, ink, id = fmt.Sprintf("Closed on %s%s: it can't merge. Reopen it there, or Discard.", m.host.Words.Site, byEvent(m.d, "ClosedEvent")), theme.PRClosed, "ship:merge:closed-elsewhere"
	}
	l := u.Label(theme.FontUIMedium, theme.TextSize, ink, text)
	l.MaxLines = 2
	return u.Area(id, l.Layout)(gtx)
}

func byEvent(d forge.Detail, kind string) string {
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

func (u *ShipView) shipLandCommits(c *ShipCtx, m shipMergeFacts) []shipLandCommit {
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
					ms := c.St.mergeOf()
					dots, asked = u.prCommitDots(c.Wt, m.n, m.d.PR.HeadRef == c.Wt.Branch, &ms.prSum, &ms.prDots), true
				}
				un = dots[cm.OID]
			}
			out = append(out, shipLandCommit{short: cm.Short, subject: cm.Headline, unread: un})
		}
		return out
	}
	if it, ok := c.Card.ItemByRef(core.RefCommit); ok && !it.Off && it.Step != nil && len(it.Step.Files) > 0 {
		msg := uiview.FirstLineOf(kit.CmpOr(c.Wt.Changes.Message, it.Step.Message))
		out = append(out, shipLandCommit{short: "new", subject: msg, unread: c.read != nil && c.read.groups["ship:draft"] > 0})
	}
	for _, cm := range c.Card.ShipCommits() {
		out = append(out, shipLandCommit{short: cm.Short, subject: cm.Subject, unread: unread(cm.OID)})
	}
	return out
}

func (u *ShipView) shipLandFiles(c *ShipCtx, m shipMergeFacts, ms *shipMergeState) (sum ShipSummary, pr bool) {
	sum = u.shipSummaryOf(c)
	if sum.Files > 0 || m.n == 0 {
		return sum, false
	}
	if s, ok := u.prFilesSum(c.Wt, m.n, m.read && m.d.PR.HeadRef == c.Wt.Branch, &ms.prSum); ok {
		return s, true
	}
	return sum, false
}

func (u *ShipView) prCommitDots(wt core.Worktree, n int, carry bool, sum *prSumCache, cache *prDotsCache) map[string]bool {
	if u.History() == nil || n <= 0 {
		return nil
	}
	if _, ok := u.prFilesSum(wt, n, carry, sum); !ok {
		return nil
	}
	commits, ok := u.History().ReviewCommits(wt.ID, n)
	if !ok {
		return nil
	}
	k := prDotsKey{sum: sum.key, n: len(commits), commits: SliceAt(commits)}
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

func (u *ShipView) prFilesSum(wt core.Worktree, n int, carry bool, cache *prSumCache) (ShipSummary, bool) {
	if u.Pulls() == nil || n <= 0 {
		return ShipSummary{}, false
	}
	ch, ok := u.Pulls().PRChanges(wt.ID, n)
	if !ok {
		return ShipSummary{}, false
	}
	ins, _ := u.Pulls().PRInsights(wt.ID, n)
	k := prSumKey{n: n, files: len(ch.Files), filesAt: SliceAt(ch.Files), marks: len(wt.Review.Marks), marksAt: SliceAt(wt.Review.Marks),
		seen: mapAt(wt.Review.Seen), scores: mapAt(ins.Scores)}
	if cache.ok && cache.key == k {
		return cache.sum, true
	}
	var marks uiview.TreeMarks
	marks.Read(wt, uiview.FileSource{Number: n, Carry: carry})
	s := ShipSummary{Files: len(ch.Files)}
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
		case marks.Mark(f.Path, ins.Hashes[f.Path], content) == core.Reviewed:
			s.Reviewed++
		case !wt.Review.Seen.Has(f.Path, content):
			s.Unread++
			unread[f.Path] = true
		}
	}
	for _, rule := range review.Rules {
		if n := folded[rule]; n > 0 {
			s.Folded = append(s.Folded, ShipFolded{Rule: rule, N: n})
		}
	}
	cache.key, cache.sum, cache.unread, cache.ok = k, s, unread, true
	return s, true
}

func (u *ShipView) shipLanding(gtx layout.Context, c *ShipCtx, m shipMergeFacts, ms *shipMergeState) layout.Dimensions {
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
						return u.Label(theme.FontMono, theme.TextSizeSmall, theme.Accent, cm.short).Layout(gtx)
					}),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						l := u.Label(theme.FontUI, theme.TextSizeNote, theme.Text, cm.subject)
						l.MaxLines = 1
						return u.Area("ship:merge:commit:"+cm.short, l.Layout)(gtx)
					}),
				)
			})
		}))
	}
	if rest := len(commits) - shown; rest > 0 || ms.allCommits && len(commits) > 6 {
		label := fmt.Sprintf("and %s more", kit.Plural(rest, "commit", "commits"))
		if ms.allCommits {
			label = "Fewer"
		}
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: theme.Pad + theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.LinkSized(gtx, &ms.moreCommits, "ship:merge:more-commits", label, theme.TextSizeNote)
			})
		}))
	}
	if what := u.shipMergeWhat(c, m); what != "" {
		rows = append(rows, kit.Vspace(theme.PadSmall), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			l := u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, what)
			l.MaxLines = 2
			return u.Area("ship:merge:what", l.Layout)(gtx)
		}))
	}
	sum, _ := u.shipLandFiles(c, m, ms)
	rows = append(rows, kit.Vspace(theme.Pad), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return u.Tipped(gtx, "tooltip:ship:merge:summary", sum.Sentence(), func(gtx layout.Context) layout.Dimensions {
					l := u.Label(theme.FontUI, theme.TextSizeNote, theme.Text, sum.Line())
					l.MaxLines = 2
					return u.Area("ship:merge:summary", l.Layout)(gtx)
				})
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if c.Tab == "" {
					return layout.Dimensions{}
				}
				return layout.Inset{Left: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.ButtonWith(gtx, &ms.reviewFiles, "btn:ship-merge-review", kit.ButtonPlain, kit.ButtonSmall, u.ButtonLabel(kit.ButtonSmall, "Review Files…"))
				})
			}),
		)
	}))
	if closes := u.shipCloses(c, m); len(closes) > 0 {
		words := make([]string, len(closes))
		for i, n := range closes {
			words[i] = "#" + strconv.Itoa(n)
		}
		rows = append(rows, kit.Vspace(theme.PadSmall), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			l := u.Label(theme.FontUI, theme.TextSizeNote, theme.Text, "Closes "+uiview.AndWords(words)+" when it merges")
			l.MaxLines = 1
			return u.Area("ship:merge:closes", l.Layout)(gtx)
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
}

func (u *ShipView) shipCloses(c *ShipCtx, m shipMergeFacts) []int {
	if m.read {
		var out []int
		for _, i := range m.d.Closes {
			out = append(out, i.Number)
		}
		return out
	}
	if pr, ok := c.Card.ItemByRef(core.RefOpenPR); ok {
		return prCloses(pr.Param("body"))
	}
	return nil
}

func (u *ShipView) shipMergeWhat(c *ShipCtx, m shipMergeFacts) string {
	if m.read {
		var info forge.RepoInfo
		if u.Pulls() != nil {
			if list, ok := u.Pulls().PullRequests(c.Wt.ID); ok {
				info = list.Info
			}
		}
		return mergeWhat(m.d, stepKind{method: m.method, stacked: StackBelow(m.d) > 0}, kit.CmpOr(m.it.Step.PRHead, m.d.PR.HeadOID), info.CommitEmail).String()
	}
	n := len(u.shipLandCommits(c, m))
	if n == 0 && m.n > 0 {
		return fmt.Sprintf("%s's commits are not read now: they land as %s has them.", m.host.Words.Ref(m.n), m.host.Words.Site)
	}
	switch m.method {
	case "REBASE":
		return fmt.Sprintf("The %s go onto %s one by one, each with its own message.", kit.Plural(n, "commit", "commits"), m.base)
	case "MERGE":
		return fmt.Sprintf("A merge commit on %s joins the %s.", m.base, kit.Plural(n, "commit", "commits"))
	}
	if n <= 1 {
		return "The commit becomes one commit on " + m.base + "."
	}
	return fmt.Sprintf("The %s become one commit on %s.", kit.Plural(n, "commit", "commits"), m.base)
}

func (u *ShipView) shipCommitFields(gtx layout.Context, c *ShipCtx, m shipMergeFacts, ms *shipMergeState, text forge.CommitText, source string) layout.Dimensions {
	editable := c.Card.Open() && !c.Behind && slices.Contains(m.it.Editable, "title")
	method := func(gtx layout.Context) layout.Dimensions { return u.shipMethod(gtx, c, m.it) }
	if picks, _ := m.host.Can(forge.CanPickMethod); !picks {
		p := u.shipProject(c, m)
		method = u.Area("ship:merge-method:fact", u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, p.words()).Layout)
		rows := []layout.FlexChild{layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			ms.Text.site = m.host.Words.Site
			return u.commitFields(gtx, &ms.Text, commitFieldIDs{title: "field:ship-merge-title", message: "field:ship-merge-message", source: "ship:merge:source"},
				c.Card, m.it, editable, text, source, method, m.base, 10)
		}), kit.Vspace(theme.PadSmall)}
		rows = append(rows, u.shipProjectLines(gtx, c, m, ms)...)
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
	}
	return u.commitFields(gtx, &ms.Text, commitFieldIDs{title: "field:ship-merge-title", message: "field:ship-merge-message", source: "ship:merge:source"},
		c.Card, m.it, editable, text, source, method, m.base, 10)
}

func (u *ShipView) shipProject(c *ShipCtx, m shipMergeFacts) projectMerge {
	info := u.listInfo(c.Wt.ID)
	allowed := m.facts.Methods
	if len(allowed) == 0 {
		allowed = allowedMethods(info)
	}
	return projectMergeOf(allowed, info.DefaultMergeMethod)
}

func (u *ShipView) shipProjectLines(gtx layout.Context, c *ShipCtx, m shipMergeFacts, ms *shipMergeState) []layout.FlexChild {
	open := c.Card.Open() && !m.it.Off && !c.Behind
	return u.projectMergeLines(gtx, "ship:merge", m.host, u.shipProject(c, m), u.listInfo(c.Wt.ID).DeleteBranchOnMerge, m.method, open, &ms.squash, func(method string) {
		u.Sink().Push(core.EditApprovalItem{CardID: c.Card.ID, ItemID: m.it.ID, Key: "method", Value: method})
	})
}

func (u *ShipView) listInfo(wt core.ID) forge.RepoInfo {
	if u.Pulls() == nil {
		return forge.RepoInfo{}
	}
	list, _ := u.Pulls().PullRequests(wt)
	return list.Info
}

func noCommitWords(h forge.HostView, base string) string {
	if picks, _ := h.Can(forge.CanPickMethod); !picks {
		return "A fast-forward writes no commit of its own: each commit goes onto " + base + " as it is."
	}
	return "Rebase and merge writes no commit of its own: each commit goes onto " + base + " with its own message."
}

type commitFieldIDs struct{ title, message, source string }

func (u *ShipView) commitFields(gtx layout.Context, mt *mergeText, ids commitFieldIDs, card core.ApprovalCard, it core.ApprovalItem, editable bool, text forge.CommitText, source string, method layout.Widget, base string, maxLines int) layout.Dimensions {
	mt.Title.SingleLine = true
	if text.Headline != mt.src.title {
		if mt.Title.Text() == mt.src.title {
			mt.Title.SetText(text.Headline)
			mt.Title.SetCaret(0, 0)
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
	mt.Title.ReadOnly, mt.message.ReadOnly = !editable, !editable
	u.NoteDrawn(card.ID, it.ID, "title", mt.Title.Text())
	u.NoteDrawn(card.ID, it.ID, "body", mt.message.Text())
	field := func(ed *widget.Editor, id string, minLines, maxLines int) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			line := gtx.Dp(20)
			gtx.Constraints.Min.Y = line*minLines + gtx.Dp(12)
			gtx.Constraints.Max.Y = line*maxLines + gtx.Dp(12)
			border := theme.BorderLight
			if gtx.Source.Focused(ed) {
				border = theme.Accent
			}
			return u.Box(gtx, border, theme.Bg, func(gtx layout.Context) layout.Dimensions {
				u.TextField(ed, uiview.AreaPane)
				es := u.Editor(ed, "")
				es.Font, es.TextSize, es.Color, es.HintColor, es.SelectionColor = theme.FontUI, theme.TextSize, theme.Text, theme.TextFaint, theme.TextSelection
				return u.Area(id, es.Layout)(gtx)
			})
		}
	}
	caption := func(s string) layout.Widget {
		return u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, s).Layout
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
				kit.Hspace(theme.PadSmall),
				layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "into "+base).Layout),
			)
		}),
		kit.Vspace(theme.Pad),
		layout.Rigid(caption("Commit title")),
		kit.Vspace(theme.PadSmall),
		layout.Rigid(field(&mt.Title, ids.title, 1, 1)),
		kit.Vspace(theme.Pad),
		layout.Rigid(caption("Commit message")),
		kit.Vspace(theme.PadSmall),
		layout.Rigid(field(&mt.message, ids.message, min(4, maxLines), maxLines)),
		kit.Vspace(theme.PadSmall),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			on := kit.CmpOr(mt.site, u.hostOfItem(it).Words.Site)
			text := source + " · plain text on " + on + ", no Markdown"
			if lines > 0 {
				text = source + " · " + kit.Plural(lines, "line", "lines") + " · plain text on " + on + ", no Markdown"
			}
			l := caption(text)
			return u.Area(ids.source, l)(gtx)
		}),
	)
	if editable {
		t, b := mt.Title.Text(), mt.message.Text()
		if (t != text.Headline || b != text.Body) && (t != mt.sent.title || b != mt.sent.message) {
			if t != it.Param("title") {
				u.Sink().Push(core.EditApprovalItem{CardID: card.ID, ItemID: it.ID, Key: "title", Value: t})
			}
			if b != it.Param("body") {
				u.Sink().Push(core.EditApprovalItem{CardID: card.ID, ItemID: it.ID, Key: "body", Value: b})
			}
			mt.sent.title, mt.sent.message = t, b
		}
	}
	return dims
}

func (u *ShipView) shipMergeWays(gtx layout.Context, c *ShipCtx, m shipMergeFacts) layout.Dimensions {
	opts := shipMergeOptions(c.Card)
	children := make([]layout.FlexChild, 0, len(opts)+1)
	chosen := -1
	for i, o := range opts {
		if o.When == m.when {
			chosen = i
		}
	}
	u.ChoicesIn(gtx, c.St.merge[:min(len(opts), len(c.St.merge))], chosen, kit.ArrowChooses)
	for i, o := range opts {
		if i >= len(c.St.merge) {
			break
		}
		i, o := i, o
		note := shipMergeNote(m.facts, o, m.host.Words.Site)
		if o.When == core.MergeNow && o.Warn && o.Off == "" {
			note = u.shipBypassWords(m) + ". Only " + u.Hint(keymap.ShipSendBack) + " approves it."
		}
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.shipRadioInk(gtx, &c.St.merge[i], "ship:merge:"+string(o.When), o.Label, note, o.When == m.when, o.Off == "" && c.Card.Open() && !m.it.Off && !c.Behind, o.Warn, o.When == core.MergeNow && o.Warn)
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func (u *ShipView) shipBypassWords(m shipMergeFacts) string {
	if m.read {
		st := forge.StandingWith(m.d, m.host.Words)
		var parts []string
		notPassed := 0
		for _, c := range m.d.Checks {
			if c.Required && forge.CheckOutcome(c) != "SUCCESS" {
				notPassed++
			}
		}
		if notPassed > 0 {
			parts = append(parts, kit.Plural(notPassed, "required check", "required checks")+" that haven't passed")
		}
		if st.Approvals > 0 {
			parts = append(parts, kit.Plural(st.Approvals, "required approval", "required approvals"))
		}
		if len(parts) > 0 {
			return "Bypasses " + uiview.AndWords(parts)
		}
	}
	return "Bypasses " + m.base + "'s rules: " + strings.Join(m.facts.Required, " and ")
}

func (u *ShipView) shipRadioInk(gtx layout.Context, c *widget.Clickable, id, label, note string, on, enabled, warn, danger bool) layout.Dimensions {
	if !danger {
		return u.shipRadio(gtx, c, id, label, note, on, enabled, warn)
	}
	return u.shipRadioWith(gtx, c, id, label, note, on, enabled, theme.Danger)
}

func (u *ShipView) shipStillWorking(c *ShipCtx, gtx layout.Context) string {
	var names []string
	for _, ag := range u.State().Agents {
		if ag.WorktreeID != c.Wt.ID || ag.Status != core.Working {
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
		who, verb = uiview.AndWords(names), "are"
	}
	return fmt.Sprintf("%s %s still working in %s: what it pushes after the merge needs another pull request.", who, verb, c.Wt.DisplayName())
}

func (u *ShipView) mergeLines(gtx layout.Context, id string, lines []uiview.MergeLine) layout.Dimensions {
	rows := make([]layout.FlexChild, 0, len(lines))
	for _, l := range lines {
		l := l
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.MergeLineRow(gtx, id+":line:"+l.Id, l)
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
}

func (u *ShipView) MergeLineRow(gtx layout.Context, id string, l uiview.MergeLine) layout.Dimensions {
	ic, colour := u.stepGlyph(l.State)
	return layout.Inset{Top: 2, Bottom: 2}.Layout(gtx, u.Area(id, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: 1}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.ChecksIcon(gtx, ic, theme.IconInline, colour)
				})
			}),
			kit.Hspace(theme.PadSmall),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Dp(64)
				return u.Label(theme.FontUIMedium, theme.TextSizeNote, theme.Text, l.Name).Layout(gtx)
			}),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				ink := l.Ink
				if ink == (color.NRGBA{}) {
					ink = theme.TextDim
				}
				lb := u.Label(theme.FontUI, theme.TextSizeNote, ink, l.Text)
				lb.MaxLines = max(l.Max, 1)
				return lb.Layout(gtx)
			}),
		)
	}))
}

func (u *ShipView) shipMergeLines(c *ShipCtx, m shipMergeFacts) []uiview.MergeLine {
	var lines []uiview.MergeLine
	if m.read {
		lines = append(lines, prStandingLinesIn(m.d, m.host.Words)...)
		if m.moved {
			lines = append(lines, uiview.MergeLine{Id: "moved", Name: "Moved", Text: movedSinceProposal(m.d, m.it.Step.PRHead, c.Callee), Ink: theme.Batch, State: forge.StepTodo})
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
		lines = append(lines, uiview.MergeLine{Id: "checks", Name: "Rules", Text: text, State: forge.StepTodo})
	}
	commits := u.shipLandCommits(c, m)
	unread := 0
	for _, cm := range commits {
		if cm.unread {
			unread++
		}
	}
	ctext := kit.Plural(len(commits), "commit", "commits")
	if unread > 0 {
		ctext += " · " + uiview.Itoa(unread) + " unread"
	}
	switch m.method {
	case "SQUASH":
		ctext += " · squashed into one"
	case "REBASE":
		ctext += " · rebased onto " + m.base
	}
	lines = append(lines, uiview.MergeLine{Id: "commits", Name: "Commits", Text: ctext, State: forge.StepInfo})
	sum, _ := u.shipLandFiles(c, m, c.St.mergeOf())
	lines = append(lines, uiview.MergeLine{Id: "files", Name: "Files", Text: sum.Line(), State: forge.StepInfo})
	if closes := u.shipCloses(c, m); len(closes) > 0 {
		words := make([]string, len(closes))
		for i, n := range closes {
			words[i] = "#" + strconv.Itoa(n)
		}
		lines = append(lines, uiview.MergeLine{Id: "closes", Name: "Closes", Text: uiview.AndWords(words), State: forge.StepInfo})
	}
	if text, _, ok := u.shipCommitText(c, m); ok {
		n := 0
		if text.Body != "" {
			n = strings.Count(text.Body, "\n") + 1
		}
		words := m.host.Words.Site + "'s text, not read now"
		if text.Headline != "" {
			words = strconv.Quote(text.Headline)
		}
		if n > 0 {
			words += " · " + kit.Plural(n, "line", "lines")
		}
		lines = append(lines, uiview.MergeLine{Id: "commit", Name: "On " + m.base, Text: words, State: forge.StepInfo})
	}
	for _, o := range shipMergeOptions(c.Card) {
		if o.When != m.when {
			continue
		}
		ink := color.NRGBA{}
		if o.Warn {
			ink = theme.Danger
		}
		lines = append(lines, uiview.MergeLine{Id: "when", Name: "When", Text: o.Label + " · " + methodWordsOn(m.host, m.method), Ink: ink, State: forge.StepInfo})
	}
	return lines
}
