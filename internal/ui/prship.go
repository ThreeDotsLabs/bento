package ui

import (
	"fmt"
	"image"
	"image/color"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

var prShipText = []string{"title", "body"}

func (u *UI) shipPRForm(c *shipCtx, it core.ApprovalItem) *prForm {
	st := c.st
	if f := st.pr; f != nil && f.ship.item == it.ID {
		return f
	}
	f := newPRForm()
	f.ship = &prShip{wt: c.wt.ID, card: c.card.ID, item: it.ID, inTab: true, agent: u.callerOf(c.card)}
	f.preview.preview = strings.TrimSpace(it.Param("body")) != ""
	st.pr = f
	return f
}

func (u *UI) bindShipPR(f *prForm, wt core.Worktree) bool {
	card, ok := u.state.ShipCardOf(wt.ID)
	if !ok || !card.Open() {
		return false
	}
	it, ok := card.ItemByRef(core.RefOpenPR)
	if !ok || it.Off && it.Result != core.ResultPending {
		return false
	}
	f.ship = &prShip{wt: wt.ID, card: card.ID, item: it.ID, agent: u.callerOf(card)}
	return true
}

func (u *UI) shipPRRow(f *prForm) (core.ApprovalCard, core.ApprovalItem, bool) {
	if f.ship == nil {
		return core.ApprovalCard{}, core.ApprovalItem{}, false
	}
	card, ok := u.state.Card(f.ship.card)
	if !ok {
		return core.ApprovalCard{}, core.ApprovalItem{}, false
	}
	it, ok := card.Item(f.ship.item)
	return card, it, ok
}

func (u *UI) prShipValue(f *prForm, key string) string {
	switch key {
	case "title":
		return f.title.Text()
	case "body":
		return f.body.Text()
	case "base":
		return strings.TrimSpace(f.base.ed.Text())
	case "draft":
		return strconv.FormatBool(f.draft.Value)
	case "reviewers":
		return strings.Join(f.reviewerLogins(), ", ")
	case "stack":
		return strconv.FormatBool(f.stack.Value && f.stackOK)
	}
	return ""
}

func (u *UI) prShipRead(f *prForm, it core.ApprovalItem) {
	s := f.ship
	if s.row == nil {
		s.row, s.synced = map[string]string{}, map[string]string{}
	}
	for _, k := range append(slices.Clone(core.PRDraftFields), "stack") {
		v := it.Param(k)
		if seen, ok := s.row[k]; ok && seen == v {
			continue
		}
		s.row[k] = v
		if was, ok := s.synced[k]; ok && was == v {
			continue
		}
		s.synced[k] = v
		switch k {
		case "title":
			setEditorText(&f.title, v)
		case "body":
			setEditorText(&f.body, v)
		case "base":
			f.base.setText(v)
		case "draft":
			f.draft.Value = v == "true"
		case "reviewers":
			f.setReviewers(core.Logins(v))
		case "stack":
			f.stack.Value = v == "true"
		}
	}
	for _, k := range []string{"reviewers", "stack"} {
		s.synced[k] = u.prShipValue(f, k)
	}
}

func (u *UI) prShipWrite(f *prForm, card core.ApprovalCard, it core.ApprovalItem) {
	s := f.ship
	if !card.Open() || s.row == nil {
		return
	}
	for _, k := range append(slices.Clone(core.PRDraftFields), "stack") {
		v := u.prShipValue(f, k)
		if v == s.synced[k] || !slices.Contains(it.Editable, k) {
			continue
		}
		s.synced[k] = v
		u.sink.Push(core.EditApprovalItem{CardID: card.ID, ItemID: it.ID, Key: k, Value: v})
	}
}

func (u *UI) shipPRBody(gtx layout.Context, c *shipCtx, it core.ApprovalItem, r *approvalRow) layout.Dimensions {
	f := u.shipPRForm(c, it)
	f.ship.ctx = c
	editable := c.card.Open() && !c.behind
	if u.pulls != nil {
		if info, ok := u.pulls.CreatePRDefaults(c.wt.ID); ok {
			f.info.Reviewers, f.info.Pushed = info.Reviewers, info.Pushed
		}
		if f.base.options == nil {
			f.base.options = u.prBaseOptions(c.wt)
		}
	}
	u.prShipRead(f, it)
	u.noteDrawn(c.card.ID, it.ID, "title", f.title.Text())
	u.noteDrawn(c.card.ID, it.ID, "body", f.body.Text())
	f.title.ReadOnly, f.body.ReadOnly, f.base.ed.ReadOnly, f.reviewers.ed.ReadOnly = !editable, !editable, !editable, !editable
	u.prShipClicks(gtx, f, c, it)
	if editable {
		if f.base.update(gtx) {
			gtx.Execute(key.FocusCmd{Tag: &f.title})
		}
		u.textField(&f.base.ed, areaPane)
		u.textField(&f.reviewers.ed, areaPane)
		u.updatePRReviewers(gtx, f)
		for {
			ev, ok := f.title.Update(gtx)
			if !ok {
				break
			}
			if _, ok := ev.(widget.SubmitEvent); ok {
				f.titleReturn(gtx)
			}
		}
	}
	note := ""
	if push, ok := c.card.ItemByRef(core.RefPush); ok && !push.Off {
		note = "pushed first to " + shipTarget(c.card)
	}
	if !editable {
		gtx = gtx.Disabled()
	}
	dims := layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(u.area(stepSecID(it.RefOf(), "route"), func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, prWindowWidth(gtx))
			return u.prRoute(gtx, f, c.wt, note)
		})),
		vspace(theme.Pad),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.shipPRColumns(gtx, f, c)
		}),
	)
	if editable {
		u.prShipWrite(f, c.card, it)
	}
	return dims
}

func (u *UI) prShipClicks(gtx layout.Context, f *prForm, c *shipCtx, it core.ApprovalItem) {
	if f.suggest == nil {
		f.suggest = map[string]*widget.Clickable{}
	}
	for _, r := range f.suggestions() {
		cl, ok := f.suggest[r]
		if !ok {
			cl = &widget.Clickable{}
			f.suggest[r] = cl
		}
		if cl.Clicked(gtx) {
			f.addReviewers(r)
		}
	}
	if f.reviewFiles.Clicked(gtx) && c.tab != "" {
		if tab, ok := u.state.ActiveTab(); ok && tab.ID == c.tab {
			u.setShipView(c.st, tab.Active().ID, core.ShipViewChanges)
		}
	}
	u.prCompareClicks(gtx, f, c.card, it)
}

func (u *UI) prCompareClicks(gtx layout.Context, f *prForm, card core.ApprovalCard, it core.ApprovalItem) {
	s := f.ship
	if s.compare.Clicked(gtx) {
		s.comparing = !s.comparing
	}
	if !card.Open() {
		s.comparing = false
		return
	}
	if s.keepMine.Clicked(gtx) {
		for _, k := range prShipText {
			if _, ok := it.Newer[k]; ok {
				u.sink.Push(core.KeepMine{CardID: card.ID, ItemID: it.ID, Key: k})
			}
		}
		s.comparing = false
	}
	if s.useThis.Clicked(gtx) {
		for _, k := range prShipText {
			if _, ok := it.Newer[k]; ok {
				u.sink.Push(core.TakeNewer{CardID: card.ID, ItemID: it.ID, Key: k})
			} else if was, ok := it.Proposed[k]; ok {
				u.sink.Push(core.EditApprovalItem{CardID: card.ID, ItemID: it.ID, Key: k, Value: was})
			}
		}
		s.comparing = false
	}
}

func (u *UI) prBaseOptions(wt core.Worktree) []string {
	list, ok := u.pulls.PullRequests(wt.ID)
	if !ok {
		return nil
	}
	seen := map[string]bool{}
	opts := []string{}
	add := func(b string) {
		if b != "" && b != wt.Branch && !seen[b] {
			seen[b] = true
			opts = append(opts, b)
		}
	}
	add(list.Info.DefaultBranch)
	for _, pr := range list.PRs {
		add(pr.HeadRef)
	}
	return opts
}

func (u *UI) shipPRColumns(gtx layout.Context, f *prForm, c *shipCtx) layout.Dimensions {
	width := min(gtx.Constraints.Max.X, prWindowWidth(gtx))
	gtx.Constraints.Max.X = width
	descH := u.prShipDescHeight(gtx, f, width)
	text := u.area(stepSecID(core.RefOpenPR, "text"), func(gtx layout.Context) layout.Dimensions {
		return u.prText(gtx, f, c.wt, descH)
	})
	if width < gtx.Dp(prOneColumn) {
		sections := u.prShipSections(f, c.wt)
		children := make([]layout.FlexChild, 0, 2*len(sections))
		for _, s := range sections {
			s := s
			children = append(children, vspace(18), layout.Rigid(s))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(text),
			layout.Rigid(u.area(stepSecID(core.RefOpenPR, "holds"), func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
			})),
		)
	}
	side := gtx.Dp(prFactsWidth)
	return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Right: prTextInset}.Layout(gtx, text)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X, gtx.Constraints.Max.X = side, side
			sections := u.prShipSections(f, c.wt)
			children := make([]layout.FlexChild, 0, 2*len(sections))
			for i, s := range sections {
				if i > 0 {
					children = append(children, vspace(18))
				}
				children = append(children, layout.Rigid(s))
			}
			return layout.Inset{Left: 20}.Layout(gtx, u.area(stepSecID(core.RefOpenPR, "holds"), func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
			}))
		}),
	)
}

func (u *UI) prShipDescHeight(gtx layout.Context, f *prForm, width int) int {
	lo, hi := gtx.Dp(160), gtx.Dp(520)
	text := strings.TrimSpace(f.body.Text())
	if text == "" {
		return lo
	}
	inner := width - gtx.Dp(prFactsWidth) - 2*gtx.Dp(prTextInset) - 2*gtx.Dp(prCardPad)
	if width < gtx.Dp(prOneColumn) {
		inner = width - 2*gtx.Dp(prCardPad)
	}
	if f.ship.measured.width == inner && f.ship.measured.text == text {
		return f.ship.measured.h
	}
	m := op.Record(gtx.Ops)
	mgtx := gtx
	mgtx.Constraints = layout.Constraints{Max: image.Pt(max(inner, 1), gtx.Dp(4000))}
	d := u.markdown(mgtx, "create-pr-body:preview", text, nil)
	m.Stop()
	h := min(max(d.Size.Y+2*gtx.Dp(prCardPad)+gtx.Dp(56), lo), hi)
	f.ship.measured.width, f.ship.measured.text, f.ship.measured.h = inner, text, h
	return h
}

func (u *UI) prShipSections(f *prForm, wt core.Worktree) []layout.Widget {
	c := f.ship.ctx
	sections := []layout.Widget{
		func(gtx layout.Context) layout.Dimensions { return u.prShipChanges(gtx, f, c) },
		func(gtx layout.Context) layout.Dimensions { return u.prReviewers(gtx, f) },
		func(gtx layout.Context) layout.Dimensions {
			f.stackOK = u.prStackable(wt.ID, strings.TrimSpace(f.base.ed.Text()))
			return u.prOptions(gtx, f, wt)
		},
	}
	if closes := prCloses(f.body.Text()); len(closes) > 0 {
		sections = append(sections, func(gtx layout.Context) layout.Dimensions { return u.prShipCloses(gtx, wt, closes) })
	}
	return sections
}

func (u *UI) prStackable(wt core.ID, base string) bool {
	if u.pulls == nil {
		return false
	}
	_, _, why, ok := u.stackParent(wt, base)
	return ok && why == ""
}

func (u *UI) prShipChanges(gtx layout.Context, f *prForm, c *shipCtx) layout.Dimensions {
	if c == nil {
		return layout.Dimensions{}
	}
	var subjects []string
	commits := c.card.ShipCommits()
	for i := len(commits) - 1; i >= 0; i-- {
		subjects = append(subjects, commits[i].Subject)
	}
	if it, ok := c.card.ItemByRef(core.RefCommit); ok && !it.Off && it.Step != nil && len(it.Step.Files) > 0 {
		msg := firstLineOf(c.wt.Changes.Message)
		if msg == "" && it.Step != nil {
			msg = firstLineOf(it.Step.Message)
		}
		subjects = append(subjects, cmpOr(msg, "the commit the Commit step makes"))
	}
	sum := u.shipSummaryOf(c)
	return u.prSection(gtx, "Changes", func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				l := u.label(theme.FontUIMedium, theme.TextSizeNote, theme.Text, plural(len(subjects), "commit", "commits"))
				return u.area("ship:pr:commits", l.Layout)(gtx)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.prCommits(gtx, f, subjects) }),
			vspace(10),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.tipped(gtx, "tooltip:ship:pr:summary", sum.Sentence(), func(gtx layout.Context) layout.Dimensions {
					l := u.label(theme.FontUI, theme.TextSizeNote, theme.TextDim, sum.Line())
					l.MaxLines = 3
					return u.area("ship:pr:summary", l.Layout)(gtx)
				})
			}),
			vspace(theme.Pad),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if c.tab == "" {
					return layout.Dimensions{}
				}
				return u.button(gtx, &f.reviewFiles, "btn:ship-pr-review", "Review Files…", false)
			}),
		)
	})
}

var closesRe = regexp.MustCompile(`(?i)\b(?:close[sd]?|fix(?:e[sd])?|resolve[sd]?)\s*:?\s+(?:[\w.-]+/[\w.-]+)?#(\d+)`)

func prCloses(body string) []int {
	var out []int
	for _, m := range closesRe.FindAllStringSubmatch(body, -1) {
		n, err := strconv.Atoi(m[1])
		if err == nil && n > 0 && !slices.Contains(out, n) {
			out = append(out, n)
		}
	}
	return out
}

func (u *UI) prShipCloses(gtx layout.Context, wt core.Worktree, closes []int) layout.Dimensions {
	return u.prSection(gtx, "Closes when it merges", func(gtx layout.Context) layout.Dimensions {
		children := make([]layout.FlexChild, 0, len(closes))
		for _, n := range closes {
			line := fmt.Sprintf("#%d", n)
			if strings.HasSuffix(wt.Issue, fmt.Sprintf("#%d", n)) {
				line += " · the issue this worktree started from"
			}
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				l := u.label(theme.FontUI, theme.TextSizeNote, theme.Text, line)
				l.MaxLines = 1
				return u.area(fmt.Sprintf("ship:pr:closes:%d", n), l.Layout)(gtx)
			}))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	})
}

func (u *UI) prShipSourceLine(gtx layout.Context, f *prForm, wt core.Worktree) layout.Dimensions {
	card, it, ok := u.shipPRRow(f)
	if !ok {
		return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, gtx.Dp(prLineHeight))}
	}
	s := f.ship
	by := card.CallerName
	if core.IsShipCaller(card.Caller) || by == "" {
		by = ""
	}
	newer, edited := false, false
	for _, k := range prShipText {
		_, n := it.Newer[k]
		_, e := it.Proposed[k]
		newer, edited = newer || n, edited || e
	}
	show := "Compare"
	if s.comparing {
		show = "Hide"
	}
	link := func(id, label string) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return u.link(gtx, &s.compare, id, label) })
		}
	}
	say := func(ink color.NRGBA, text string) layout.Widget {
		l := u.label(theme.FontUI, theme.TextSizeNote, ink, text)
		l.MaxLines = 1
		return l.Layout
	}
	switch {
	case by == "":
		return u.prLine(gtx, color.NRGBA{}, "create-pr:from-commits", say(theme.TextDim, "From the branch's commits: everything here is yours to edit."))
	case newer && card.Open():
		return u.prLine(gtx, theme.WarnTint, "create-pr:proposed-else", say(theme.Text, by+" proposed something else in proposal "+itoa(card.Proposal)+" · your text is kept"), link("create-pr:compare", show))
	}
	proposal := card.Proposal
	if s.inTab && s.ctx != nil && s.ctx.card.ID == card.ID {
		proposal = s.ctx.card.Proposal
	}
	tail := ""
	if proposal > 1 {
		tail = "· proposal " + itoa(proposal)
	}
	if edited {
		tail = strings.TrimSpace(tail + " · edited by you")
	}
	right := []layout.Widget{}
	if edited && card.Open() {
		right = append(right, link("create-pr:compare", show))
	}
	return u.prLine(gtx, color.NRGBA{}, "create-pr:written", u.prWritten(wt, by, tail, theme.TextDim), right...)
}

func (u *UI) prShipCompare(gtx layout.Context, f *prForm) layout.Dimensions {
	card, it, ok := u.shipPRRow(f)
	if !ok {
		return layout.Dimensions{}
	}
	theirs := func(k string) string {
		if v, ok := it.Newer[k]; ok {
			return v
		}
		if v, ok := it.Proposed[k]; ok {
			return v
		}
		return it.Param(k)
	}
	whose := card.CallerName + "'s"
	if _, ok := it.Newer["body"]; ok || it.Newer["title"] != "" {
		whose += ", proposal " + itoa(card.Proposal)
	}
	mineBody, theirBody := it.Param("body"), theirs("body")
	mineChunks, theirChunks := mdChunks(mineBody), mdChunks(theirBody)
	mineMarks, theirMarks := chunkDiff(mineChunks, theirChunks)
	s := f.ship
	side := func(id, head, title string, titleMarked bool, chunks []string, marks []bool, list *widget.List) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			list.Axis = layout.Vertical
			return u.fieldFrame(gtx, theme.BorderLight, func(gtx layout.Context) layout.Dimensions {
				return u.area(id, func(gtx layout.Context) layout.Dimensions {
					items := 2 + len(chunks)
					return u.materialList(gtx, list, items, func(gtx layout.Context, i int) layout.Dimensions {
						in := layout.Inset{Left: prCardPad - 1, Right: prCardPad - 1, Top: theme.PadSmall}
						if i == 0 {
							in.Top = prCardPad - 1
						}
						if i == items-1 {
							in.Bottom = prCardPad - 1
						}
						return in.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							switch i {
							case 0:
								l := u.label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, head)
								l.MaxLines = 1
								return l.Layout(gtx)
							case 1:
								return u.compareMarked(gtx, id+":title", titleMarked, func(gtx layout.Context) layout.Dimensions {
									l := u.label(theme.FontUIMedium, theme.TextSize, theme.Text, title)
									l.MaxLines = 0
									return l.Layout(gtx)
								})
							}
							n := i - 2
							return u.compareMarked(gtx, fmt.Sprintf("%s:%d", id, n), marks[n], func(gtx layout.Context) layout.Dimensions {
								return u.markdown(gtx, fmt.Sprintf("%s:md:%d", id, n), chunks[n], nil)
							})
						})
					})
				})(gtx)
			})
		}
	}
	titleDiffers := strings.TrimSpace(it.Param("title")) != strings.TrimSpace(theirs("title"))
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
				layout.Flexed(1, side("pr-compare:mine", "Yours", it.Param("title"), titleDiffers, mineChunks, mineMarks, &s.mineList)),
				hspace(theme.Pad),
				layout.Flexed(1, side("pr-compare:theirs", whose, theirs("title"), titleDiffers, theirChunks, theirMarks, &s.theirList)),
			)
		}),
		vspace(theme.Pad),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if !card.Open() {
				return layout.Dimensions{}
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					l := u.label(theme.FontUI, theme.TextSizeNote, theme.TextDim, "Marked: what differs. Yours ships unless you take the other.")
					l.MaxLines = 2
					return u.area("pr-compare:note", l.Layout)(gtx)
				}),
				hspace(theme.Pad),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.button(gtx, &s.keepMine, "btn:pr-compare-keep-mine", "Keep Mine", false)
				}),
				hspace(theme.Pad),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.button(gtx, &s.useThis, "btn:pr-compare-use-this", "Use This", false)
				}),
			)
		}),
	)
}

func (u *UI) compareMarked(gtx layout.Context, id string, marked bool, w layout.Widget) layout.Dimensions {
	if !marked {
		return w(gtx)
	}
	bar := gtx.Dp(3)
	m := op.Record(gtx.Ops)
	cgtx := gtx
	cgtx.Constraints.Min = image.Point{}
	d := layout.Inset{Left: theme.Pad}.Layout(cgtx, w)
	call := m.Stop()
	size := image.Pt(gtx.Constraints.Max.X, d.Size.Y)
	fillRectAt(gtx, image.Rectangle{Max: size}, theme.Selected)
	fillRectAt(gtx, image.Rect(0, 0, bar, size.Y), theme.Accent)
	call.Add(gtx.Ops)
	labelledBox(id+":changed", func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{Size: size} })(gtx)
	return layout.Dimensions{Size: size, Baseline: d.Baseline}
}

func mdChunks(src string) []string {
	var out []string
	var cur []string
	fence := false
	flush := func() {
		if len(cur) > 0 {
			out = append(out, strings.Join(cur, "\n"))
			cur = nil
		}
	}
	for _, line := range strings.Split(strings.ReplaceAll(src, "\r\n", "\n"), "\n") {
		t := strings.TrimSpace(line)
		if strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~") {
			fence = !fence
		}
		if t == "" && !fence {
			flush()
			continue
		}
		cur = append(cur, line)
	}
	flush()
	return out
}

func chunkDiff(a, b []string) (inA, inB []bool) {
	n, m := len(a), len(b)
	lcs := make([][]int, n+1)
	for i := range lcs {
		lcs[i] = make([]int, m+1)
	}
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			if strings.TrimSpace(a[i]) == strings.TrimSpace(b[j]) {
				lcs[i][j] = lcs[i+1][j+1] + 1
			} else {
				lcs[i][j] = max(lcs[i+1][j], lcs[i][j+1])
			}
		}
	}
	inA, inB = make([]bool, n), make([]bool, m)
	for i := range inA {
		inA[i] = true
	}
	for j := range inB {
		inB[j] = true
	}
	i, j := 0, 0
	for i < n && j < m {
		switch {
		case strings.TrimSpace(a[i]) == strings.TrimSpace(b[j]):
			inA[i], inB[j] = false, false
			i++
			j++
		case lcs[i+1][j] >= lcs[i][j+1]:
			i++
		default:
			j++
		}
	}
	return inA, inB
}
