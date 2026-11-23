package shipview

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/forge"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type MergeRowState struct {
	box                   mergeBox
	squash                widget.Bool
	text                  mergeText
	methodBtn, reviewFile widget.Clickable
	signIn, retry         widget.Clickable
	methodMenu            menus.Menu
	prSum                 prSumCache
	prDots                prDotsCache
	edit                  widget.Clickable
	editing               bool
}

func (u *ShipView) MergeLook(it core.ApprovalItem) (value, sub string) {
	m := u.mergeRowFactsOf(it)
	n := m.w.Ref(m.n)
	title := strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(it.Title, "Merge "), n))
	if m.read && m.d.PR.Title != "" {
		title = m.d.PR.Title
	}
	value = strings.TrimSpace(n + " " + title)
	switch {
	case m.off:
		return value, "auto-merge goes off; " + n + " stays open"
	case m.wt.ID == "":
		return value, "its space is gone"
	case m.signedOut:
		return value, "not signed in to " + m.w.Site + ": nothing about " + n + " is read"
	}
	base := kit.CmpOr(m.d.PR.BaseRef, "its base")
	how := map[string]string{"SQUASH": "squashed into ", "REBASE": "rebased onto ", "MERGE": "with a merge commit into "}[m.method]
	if !m.picks && m.method == forge.MethodRebase {
		how = "fast-forwarded onto "
	}
	parts := []string{how + base}
	switch {
	case !m.read && m.status.Err != "":
		parts = append(parts, m.w.Site+" didn't answer: "+m.status.Err)
	case !m.read:
		parts = append(parts, "reading "+n+"…")
	}
	if m.read && StackBelow(m.d) > 0 {
		var nums []string
		for _, e := range stackMerging(m.d) {
			if e.Number != m.n {
				nums = append(nums, m.w.Ref(e.Number))
			}
		}
		parts = append(parts, "with "+uiview.AndWords(nums)+" below it")
	}
	if m.read && len(m.d.Closes) > 0 {
		words := make([]string, len(m.d.Closes))
		for i, c := range m.d.Closes {
			words[i] = "#" + strconv.Itoa(c.Number)
		}
		parts = append(parts, "closes "+uiview.AndWords(words))
	}
	return value, strings.Join(parts, " · ")
}

func (u *ShipView) GitHubRefusesWhy(card core.ApprovalCard) string {
	for _, it := range card.Items {
		if it.Off {
			continue
		}
		switch it.Kind {
		case core.KindMergePR:
			m := u.mergeRowFactsOf(it)
			if m.off || !m.read {
				continue
			}
			if m.moved {
				return fmt.Sprintf("%s moved since it was proposed: the merge is pinned to the head it showed, and %s refuses it", m.w.Ref(m.n), m.w.Site)
			}
			st := forge.StandingWith(m.d, m.w)
			if !st.CanMerge && st.Line != "" && !strings.HasPrefix(st.Line, m.w.Site+" is still checking") {
				return fmt.Sprintf("%s refuses the merge of %s now: %s", m.w.Site, m.w.Ref(m.n), strings.TrimSuffix(kit.LowerFirst(st.Line), "."))
			}
		case core.KindReview:
			if it.Param(core.ReviewParamEvent) != "COMMENT" && u.ReviewOfOwnPR(it) {
				return "GitHub refuses an approval or a request for changes on your own pull request " + uiview.PostNumber(atoiOf(it.Param("number"))) + ": pick Comment on its row"
			}
		}
	}
	return ""
}

func (u *ShipView) mergeLookCommit(gtx layout.Context, x *uiview.RowView, m mergeRowFacts, st *MergeRowState, text forge.CommitText, source string, ok bool) layout.Dimensions {
	editable := x.Card.Open() && !x.It.Off && slices.Contains(x.It.Editable, "title")
	if editable && st.edit.Clicked(gtx) {
		st.editing = true
		if ok {
			gtx.Execute(key.FocusCmd{Tag: &st.text.Title})
		}
	}
	if !editable {
		st.editing = false
	}
	method := func(gtx layout.Context) layout.Dimensions { return u.mergeRowMethod(gtx, x, m, st) }
	if st.editing {
		if !ok {
			return method(gtx)
		}
		maxLines := 6
		if x.Wide {
			maxLines = 10
		}
		st.text.site = m.w.Site
		return u.commitFields(gtx, &st.text, commitFieldIDs{title: x.Id + ":merge-title", message: x.Id + ":merge-message", source: x.Id + ":merge-source"},
			x.Card, x.It, editable, text, source, method, kit.CmpOr(m.d.PR.BaseRef, "the base"), maxLines)
	}
	if ok {
		u.NoteDrawn(x.Card.ID, x.It.ID, "title", text.Headline)
		u.NoteDrawn(x.Card.ID, x.It.ID, "body", text.Body)
	}
	ink := theme.Text
	if x.It.Off {
		ink = theme.TextFaint
	}
	words := func(gtx layout.Context) layout.Dimensions {
		switch {
		case !ok:
			l := u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, noCommitWords(m.host, kit.CmpOr(m.d.PR.BaseRef, "the base")))
			l.MaxLines = 2
			return u.Area(x.Id+":rebase", l.Layout)(gtx)
		case text.Headline == "":
			l := u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, source)
			l.MaxLines = 2
			return u.Area(x.Id+":merge-text", l.Layout)(gtx)
		}
		return u.Area(x.Id+":merge-text", func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					l := u.Label(theme.FontUI, theme.TextSize, ink, text.Headline)
					l.MaxLines = 0
					return l.Layout(gtx)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if text.Body == "" {
						return layout.Dimensions{}
					}
					l := u.Label(theme.FontUI, theme.TextSizeNote, ink, text.Body)
					l.MaxLines = 0
					return layout.Inset{Top: 3}.Layout(gtx, l.Layout)
				}),
			)
		})(gtx)
	}
	if !editable {
		return words(gtx)
	}
	return st.edit.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		pointer.CursorText.Add(gtx.Ops)
		return words(gtx)
	})
}

func (u *ShipView) mergeRowOf(id core.ID) *MergeRowState {
	if u.MergeRows == nil {
		u.MergeRows = map[core.ID]*MergeRowState{}
	}
	st, ok := u.MergeRows[id]
	if !ok {
		st = &MergeRowState{}
		u.MergeRows[id] = st
	}
	return st
}

type mergeRowFacts struct {
	wt        core.Worktree
	n         int
	d         forge.Detail
	read      bool
	status    forge.DetailRead
	info      forge.RepoInfo
	signedOut bool
	host      forge.HostView
	w         forge.Words
	picks     bool
	method    string
	off       bool
	moved     bool
}

func (u *ShipView) mergeRowFactsOf(it core.ApprovalItem) mergeRowFacts {
	m := mergeRowFacts{off: it.Param("auto_merge") == "off", method: cmp.Or(it.Param("method"), "SQUASH"), host: forge.GitHubView, w: forge.GitHubWords, picks: true}
	m.n, _ = strconv.Atoi(it.Param("number"))
	sp, ok := u.State().Space(core.ID(it.Param("space")))
	if !ok || len(sp.Worktrees) == 0 {
		return m
	}
	m.wt = sp.Worktrees[0]
	m.host = u.HostOf(m.wt.ID)
	m.w = m.host.Words
	m.picks, _ = m.host.Can(forge.CanPickMethod)
	if u.Pulls() == nil {
		m.signedOut = true
		return m
	}
	m.signedOut = !u.HostAuthOf(m.wt.ID).LoggedIn
	if list, ok := u.Pulls().PullRequests(m.wt.ID); ok {
		m.info = list.Info
	}
	if m.n > 0 && !m.signedOut {
		m.d, m.read = u.Pulls().PRDetail(m.wt.ID, m.n)
		m.read = m.read && m.d.PR.Number == m.n
		m.status = u.Pulls().PRDetailRead(m.wt.ID, m.n)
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

func NotMerging(_ *ShipView, _ core.ApprovalCard, it core.ApprovalItem) bool {
	return it.Param("auto_merge") != "off"
}

func (u *ShipView) MergeSecStandingLines(x *uiview.RowView) []uiview.MergeLine {
	m := u.mergeRowFactsOf(x.It)
	return u.mergeRowStandingLines(m, x.It)
}

func (u *ShipView) MergeSecStanding(gtx layout.Context, x *uiview.RowView) layout.Dimensions {
	m := u.mergeRowFactsOf(x.It)
	st := u.mergeRowOf(x.It.ID)
	u.mergeRowClicks(gtx, m, st)
	if !m.read {
		return u.mergeLines(gtx, x.Id+":standing", u.mergeRowStandingLines(m, x.It))
	}
	rows := st.box.standingLines(u, gtx, m.wt, m.d)
	rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.mergeRowRead(gtx, x, m, st) }))
	if m.moved {
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.Batch, mergeRowMoved(m, x.It))
			l.MaxLines = 2
			return layout.Inset{Top: theme.PadSmall}.Layout(gtx, u.Area(x.Id+":moved", l.Layout))
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
}

func (u *ShipView) MergeSecLandingLines(x *uiview.RowView) []uiview.MergeLine {
	m := u.mergeRowFactsOf(x.It)
	return u.mergeRowLandingLines(m, u.mergeRowOf(x.It.ID))
}

func (u *ShipView) MergeSecLanding(gtx layout.Context, x *uiview.RowView) layout.Dimensions {
	m := u.mergeRowFactsOf(x.It)
	return u.mergeRowLanding(gtx, x, m, u.mergeRowOf(x.It.ID))
}

func (u *ShipView) MergeSecCommit(gtx layout.Context, x *uiview.RowView) layout.Dimensions {
	m := u.mergeRowFactsOf(x.It)
	st := u.mergeRowOf(x.It.ID)
	text, source, ok := mergeRowText(m, x.It)
	if x.KindW > 0 {
		return u.mergeLookCommit(gtx, x, m, st, text, source, ok)
	}
	method := func(gtx layout.Context) layout.Dimensions { return u.mergeRowMethod(gtx, x, m, st) }
	var project []layout.FlexChild
	if !m.picks {
		project = u.mergeRowProject(gtx, x, m, st)
	}
	if !ok {
		rows := []layout.FlexChild{
			layout.Rigid(method),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				l := u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, noCommitWords(m.host, kit.CmpOr(m.d.PR.BaseRef, "the base")))
				l.MaxLines = 2
				return layout.Inset{Top: theme.PadSmall}.Layout(gtx, u.Area(x.Id+":rebase", l.Layout))
			}),
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, append(rows, project...)...)
	}
	editable := x.Card.Open() && !x.It.Off && slices.Contains(x.It.Editable, "title")
	maxLines := 6
	if x.Wide {
		maxLines = 10
	}
	fields := func(gtx layout.Context) layout.Dimensions {
		st.text.site = m.w.Site
		return u.commitFields(gtx, &st.text, commitFieldIDs{title: x.Id + ":merge-title", message: x.Id + ":merge-message", source: x.Id + ":merge-source"},
			x.Card, x.It, editable, text, source, method, kit.CmpOr(m.d.PR.BaseRef, "the base"), maxLines)
	}
	if len(project) == 0 {
		return fields(gtx)
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, append([]layout.FlexChild{layout.Rigid(fields), kit.Vspace(theme.PadSmall)}, project...)...)
}

func (u *ShipView) mergeRowProject(gtx layout.Context, x *uiview.RowView, m mergeRowFacts, st *MergeRowState) []layout.FlexChild {
	open := x.Card.Open() && !x.It.Off
	return u.projectMergeLines(gtx, x.Id+":merge", m.host, projectMergeOf(m.allowedMethods(), m.info.DefaultMergeMethod), m.info.DeleteBranchOnMerge, m.method, open, &st.squash, func(method string) {
		u.Sink().Push(core.EditApprovalItem{CardID: x.Card.ID, ItemID: x.It.ID, Key: "method", Value: method})
	})
}

func (u *ShipView) MergeSecWhenLines(x *uiview.RowView) []uiview.MergeLine {
	m := u.mergeRowFactsOf(x.It)
	return []uiview.MergeLine{mergeRowWhen(m)}
}

func (u *ShipView) MergeSecStackShows(_ core.ApprovalCard, it core.ApprovalItem) bool {
	m := u.mergeRowFactsOf(it)
	return !m.off && m.read && StackBelow(m.d) > 0
}

func (u *ShipView) MergeSecStackLines(x *uiview.RowView) []uiview.MergeLine {
	m := u.mergeRowFactsOf(x.It)
	var nums []string
	for _, e := range stackMerging(m.d) {
		if e.Number != m.n {
			nums = append(nums, m.w.Ref(e.Number))
		}
	}
	return []uiview.MergeLine{uiview.WarnLine("stack", "Stack", "it merges "+uiview.AndWords(nums)+" below it too, each as its method says")}
}

func (u *ShipView) MergeSecStack(gtx layout.Context, x *uiview.RowView) layout.Dimensions {
	m := u.mergeRowFactsOf(x.It)
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(u.Label(theme.FontUI, theme.TextSizeNote, theme.Text, fmt.Sprintf("It merges with the %s below it in its stack:", kit.Plural(StackBelow(m.d), m.w.PR, m.w.PRs))).Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return stackRows(u, gtx, m.d) }),
	)
}

func (u *ShipView) mergeRowClicks(gtx layout.Context, m mergeRowFacts, st *MergeRowState) {
	if st.signIn.Clicked(gtx) {
		u.Sink().Push(core.GitHubLogin{})
	}
	if st.retry.Clicked(gtx) && m.wt.ID != "" {
		u.Sink().Push(core.RefreshPRs{WorktreeID: m.wt.ID})
	}
	if st.reviewFile.Clicked(gtx) && m.wt.ID != "" && m.n > 0 {
		u.Sink().Push(core.OpenPR{WorktreeID: m.wt.ID, Number: m.n})
	}
}

func prStandingLines(d forge.Detail) []uiview.MergeLine {
	return prStandingLinesIn(d, forge.GitHubWords)
}

func prStandingLinesIn(d forge.Detail, w forge.Words) []uiview.MergeLine {
	st := forge.StandingWith(d, w)
	checks := shipChecksWords(shipPRNow{read: true, detail: d})
	return []uiview.MergeLine{
		{Id: "checks", Name: "Checks", Text: kit.CmpOr(checks, st.Checks.Detail), State: st.Checks.State},
		{Id: "review", Name: "Review", Text: st.Review.Detail, State: st.Review.State},
		{Id: "branch", Name: "Branch", Text: st.Branch.Detail, State: st.Branch.State},
	}
}

func (u *ShipView) mergeRowStandingLines(m mergeRowFacts, it core.ApprovalItem) []uiview.MergeLine {
	switch {
	case m.wt.ID == "":
		return []uiview.MergeLine{uiview.WarnLine("gone", "PR", "its space is gone")}
	case m.signedOut:
		return []uiview.MergeLine{uiview.WarnLine("signed-out", m.w.Short, fmt.Sprintf("%s: not signed in to %s, so nothing about it is read", m.w.Ref(m.n), m.w.Site))}
	case !m.read && m.status.Err != "":
		return []uiview.MergeLine{uiview.WarnLine("not-read", m.w.Short, fmt.Sprintf("%s: %s didn't answer: %s", m.w.Ref(m.n), m.w.Site, m.status.Err))}
	case !m.read:
		return []uiview.MergeLine{uiview.FactLine("reading", m.w.Short, fmt.Sprintf("reading %s…", m.w.Ref(m.n)))}
	}
	lines := []uiview.MergeLine{uiview.FactLine("pr", m.w.Short, fmt.Sprintf("%s %s · %s → %s · %s", m.w.Ref(m.n), m.d.PR.Title, m.d.PR.HeadRef, m.d.PR.BaseRef, strings.ToLower(m.d.PR.State)))}
	if m.off {
		auto := "auto-merge is on: it goes off, and " + m.w.Ref(m.n) + " stays open"
		if m.d.AutoMerge == nil {
			auto = "auto-merge is off already: nothing changes"
		}
		return append(lines, uiview.FactLine("auto", "Auto-merge", auto))
	}
	lines = append(lines, prStandingLinesIn(m.d, m.w)...)
	if m.moved {
		lines = append(lines, uiview.WarnLine("moved", "Moved", mergeRowMoved(m, it)))
	}
	return lines
}

func mergeRowMoved(m mergeRowFacts, it core.ApprovalItem) string {
	return movedText(m.d, it.Param("head"), false) + " The merge is pinned to the head it was proposed at: " + m.w.Site + " refuses it now."
}

func (u *ShipView) mergeRowRead(gtx layout.Context, x *uiview.RowView, m mergeRowFacts, st *MergeRowState) layout.Dimensions {
	text, ink := "", theme.TextDim
	var btn *widget.Clickable
	label := ""
	switch {
	case m.status.Err != "" && !m.status.Reading:
		text, ink, btn, label = m.w.Site+" didn't answer: "+m.status.Err+" · Approve works on what the card shows", theme.Batch, &st.retry, "Retry"
	case !m.status.At.IsZero():
		age, old := ReadAgeText(gtx.Now, m.status)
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
				l := u.Label(theme.FontUI, theme.TextSizeSmall, ink, text)
				l.MaxLines = 2
				return u.Area(x.Id+":read", l.Layout)(gtx)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if btn == nil {
					return layout.Dimensions{}
				}
				return layout.Inset{Left: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.ButtonWith(gtx, btn, x.Id+":retry", kit.ButtonPlain, kit.ButtonSmall, u.ButtonLabel(kit.ButtonSmall, label))
				})
			}),
		)
	})
}

func (u *ShipView) mergeRowCommits(m mergeRowFacts, st *MergeRowState) []shipLandCommit {
	dots := u.prCommitDots(m.wt, m.n, false, &st.prSum, &st.prDots)
	out := make([]shipLandCommit, 0, len(m.d.Commits))
	for i := len(m.d.Commits) - 1; i >= 0; i-- {
		c := m.d.Commits[i]
		out = append(out, shipLandCommit{short: c.Short, subject: c.Headline, unread: dots[c.OID]})
	}
	return out
}

func (u *ShipView) mergeRowLandingLines(m mergeRowFacts, st *MergeRowState) []uiview.MergeLine {
	if !m.read {
		return []uiview.MergeLine{uiview.FactLine("commits", "Lands", "what lands is read with #"+strconv.Itoa(m.n))}
	}
	ctext := kit.Plural(len(m.d.Commits), "commit", "commits")
	unread := 0
	for _, cm := range u.mergeRowCommits(m, st) {
		if cm.unread {
			unread++
		}
	}
	if unread > 0 {
		ctext += " · " + uiview.Itoa(unread) + " unread"
	}
	switch m.method {
	case "SQUASH":
		ctext += " · squashed into one"
	case "REBASE":
		ctext += " · rebased onto " + m.d.PR.BaseRef
		if !m.picks {
			ctext = strings.Replace(ctext, "rebased onto", "fast-forwarded onto", 1)
		}
	}
	lines := []uiview.MergeLine{uiview.FactLine("commits", "Commits", ctext)}
	if sum, ok := u.prFilesSum(m.wt, m.n, false, &st.prSum); ok {
		lines = append(lines, uiview.MergeLine{Id: "files", Name: "Files", Text: sum.Line(), State: forge.StepInfo, Max: 2})
	} else {
		lines = append(lines, uiview.FactLine("files", "Files", kit.Plural(m.d.PR.ChangedFiles, "file", "files")+" · +"+strconv.Itoa(m.d.PR.Additions)+" −"+strconv.Itoa(m.d.PR.Deletions)))
	}
	if len(m.d.Closes) > 0 {
		words := make([]string, len(m.d.Closes))
		for i, c := range m.d.Closes {
			words[i] = "#" + strconv.Itoa(c.Number)
		}
		lines = append(lines, uiview.FactLine("closes", "Closes", uiview.AndWords(words)))
	}
	return lines
}

func (u *ShipView) mergeRowLanding(gtx layout.Context, x *uiview.RowView, m mergeRowFacts, st *MergeRowState) layout.Dimensions {
	if !m.read {
		return u.mergeLines(gtx, x.Id+":landing", u.mergeRowLandingLines(m, st))
	}
	commits := u.mergeRowCommits(m, st)
	shown := min(len(commits), 6)
	rows := make([]layout.FlexChild, 0, shown+6)
	rows = append(rows, layout.Rigid(u.Label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, "What lands on "+m.d.PR.BaseRef).Layout))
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
						d := u.unreadDot(x.Id + ":commit-unread:" + cm.short)(gtx)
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
						return u.Area(x.Id+":commit:"+cm.short, l.Layout)(gtx)
					}),
				)
			})
		}))
	}
	if rest := len(commits) - shown; rest > 0 {
		rows = append(rows, layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "and "+kit.Plural(rest, "more commit", "more commits")).Layout))
	}
	what := mergeWhat(m.d, stepKind{method: m.method, stacked: StackBelow(m.d) > 0, site: m.w.Site, project: !m.picks}, m.d.PR.HeadOID, m.info.CommitEmail).String()
	if what != "" {
		rows = append(rows, kit.Vspace(theme.PadSmall), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			l := u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, what)
			l.MaxLines = 2
			return l.Layout(gtx)
		}))
	}
	sum, summed := u.prFilesSum(m.wt, m.n, false, &st.prSum)
	line := kit.Plural(m.d.PR.ChangedFiles, "file", "files")
	if summed {
		line = sum.Line()
	}
	rows = append(rows, kit.Vspace(theme.Pad), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				l := u.Label(theme.FontUI, theme.TextSizeNote, theme.Text, line)
				l.MaxLines = 2
				if !summed {
					return u.Area(x.Id+":files", l.Layout)(gtx)
				}
				return u.Tipped(gtx, "tooltip:"+x.Id+":files", sum.Sentence(), u.Area(x.Id+":files", l.Layout))
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.ButtonWith(gtx, &st.reviewFile, x.Id+":review-files", kit.ButtonPlain, kit.ButtonSmall, u.ButtonLabel(kit.ButtonSmall, "Review Files…"))
				})
			}),
		)
	}))
	if len(m.d.Closes) > 0 {
		words := make([]string, len(m.d.Closes))
		for i, c := range m.d.Closes {
			words[i] = m.w.Ref(c.Number)
		}
		rows = append(rows, kit.Vspace(theme.PadSmall), layout.Rigid(u.Label(theme.FontUI, theme.TextSizeNote, theme.Text, "Closes "+uiview.AndWords(words)+" when it merges").Layout))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
}

func mergeRowText(m mergeRowFacts, it core.ApprovalItem) (text forge.CommitText, source string, ok bool) {
	if m.method == "REBASE" {
		return forge.CommitText{}, "", false
	}
	if it.MergeTextEdited() {
		return forge.CommitText{Headline: it.Param("title"), Body: it.Param("body")}, "Edited by you", true
	}
	if m.read {
		if t, ok := m.d.CommitTextFor(m.method); ok && t.Headline != "" {
			return t, mergeTextSourceOn(m.w.Site, m.info, m.method), true
		}
	}
	return forge.CommitText{}, mergeTextSourceOn(m.w.Site, m.info, m.method) + ", once " + m.w.Ref(m.n) + " is read", true
}

func (u *ShipView) mergeRowMethod(gtx layout.Context, x *uiview.RowView, m mergeRowFacts, st *MergeRowState) layout.Dimensions {
	if !m.picks {
		return u.Area(x.Id+":method:fact", u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, projectMergeOf(m.allowedMethods(), m.info.DefaultMergeMethod).words()).Layout)(gtx)
	}
	return u.methodDrop(gtx, x.Id+":method", m.method, m.allowedMethods(), x.Card.Open() && !x.It.Off, &st.methodBtn, &st.methodMenu, func(method string) {
		u.Sink().Push(core.EditApprovalItem{CardID: x.Card.ID, ItemID: x.It.ID, Key: "method", Value: method})
	})
}

func mergeRowWhen(m mergeRowFacts) uiview.MergeLine {
	if m.off {
		return uiview.FactLine("when", "When", "on Approve: auto-merge goes off, nothing merges")
	}
	words := methodWordsOn(m.host, m.method)
	site := m.w.Site
	if !m.read {
		return uiview.FactLine("when", "When", "on Approve, at once: "+words+"; "+site+" refuses it while the base's rules wait")
	}
	st := forge.StandingWith(m.d, m.w)
	if !st.CanMerge {
		return uiview.WarnLine("when", "When", "on Approve, at once: "+words+", but "+site+" refuses it now: "+kit.LowerFirst(st.Line))
	}
	return uiview.OkLine("when", "When", "on Approve, at once: "+words+" · "+site+" allows it now")
}
