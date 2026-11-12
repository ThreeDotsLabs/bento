package ui

import (
	"fmt"
	"image"
	"image/color"
	"slices"
	"sort"
	"strings"
	"time"

	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/github"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/markdown"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type prTabView struct {
	mergeBox
	list                        widget.List
	comments                    map[core.PRKey]*prCommentBox
	web                         widget.Clickable
	rebase                      widget.Clickable
	submit, conversation, files widget.Clickable
	commitsTab, checksTab       widget.Clickable
	scrollCommits               bool
	reread                      widget.Clickable
	unstack, stackWith          widget.Clickable
	again                       map[string]*widget.Clickable
	number                      int
	scrollTo                    core.ID
	anchors                     []core.ID
	backTo                      core.ID
	backPending                 bool
	newsFor                     core.PRKey
	newsFrom                    time.Time
	scrollNews                  bool
	threads                     map[string]*ghThreadWidgets
	toGitHub                    map[core.PRKey]bool
	commitMenus                 map[string]*menu
	frame                       int
	find                        prFind
	wide                        bool
}

type ghThreadWidgets struct {
	reply, note                          widget.Editor
	dest                                 [2]widget.Clickable
	send, resolve, sendTo, web, viewDiff widget.Clickable
	batch, review, sendArrow             widget.Clickable
	run                                  actionRun
	preview                              writePreview
	runPending                           bool
	fold                                 widget.Clickable
	sendMenu                             menu
	folds                                threadFold
	seen                                 int
}

func (w *ghThreadWidgets) drafting() bool {
	return w.reply.Len() > 0 || w.note.Len() > 0 || w.run.running()
}

type prCommentBox struct {
	editor  widget.Editor
	post    widget.Clickable
	run     actionRun
	preview writePreview
}

func (v *prTabView) commentBoxOf(key core.PRKey) *prCommentBox {
	if v.comments == nil {
		v.comments = map[core.PRKey]*prCommentBox{}
	}
	b, ok := v.comments[key]
	if !ok {
		b = &prCommentBox{}
		v.comments[key] = b
	}
	return b
}

func (v *prTabView) threadWidgets(id string) *ghThreadWidgets {
	if v.threads == nil {
		v.threads = map[string]*ghThreadWidgets{}
	}
	w, ok := v.threads[id]
	if !ok {
		w = &ghThreadWidgets{}
		w.sendMenu.area.Activation = pointer.ButtonPrimary
		v.threads[id] = w
	}
	w.seen = v.frame
	return w
}

func (v *prTabView) commitMenu(oid string) *menu {
	if v.commitMenus == nil {
		v.commitMenus = map[string]*menu{}
	}
	m, ok := v.commitMenus[oid]
	if !ok {
		m = &menu{}
		v.commitMenus[oid] = m
	}
	return m
}

func (v *mergeBox) link(id string) *widget.Clickable {
	if v.links == nil {
		v.links = map[string]*widget.Clickable{}
	}
	c, ok := v.links[id]
	if !ok {
		c = &widget.Clickable{}
		v.links[id] = c
	}
	return c
}

const (
	prColumn  = unit.Dp(840)
	prCardPad = unit.Dp(17)
)

type prItem struct {
	at     time.Time
	commit *github.Commit
	review *github.Review
	event  *github.Event
	thread *github.Thread
}

func prTimeline(d github.Detail) []prItem {
	var items []prItem
	for i := range d.Commits {
		items = append(items, prItem{at: d.Commits[i].Date, commit: &d.Commits[i]})
	}
	for i := range d.Reviews {
		r := &d.Reviews[i]
		if r.State == "COMMENTED" && strings.TrimSpace(r.Body) == "" {
			continue
		}
		items = append(items, prItem{at: r.Submitted, review: r})
	}
	for i := range d.Events {
		items = append(items, prItem{at: d.Events[i].At, event: &d.Events[i]})
	}
	for i := range d.Threads {
		t := &d.Threads[i]
		at := time.Time{}
		if len(t.Comments) > 0 {
			at = t.Comments[0].Created
		}
		items = append(items, prItem{at: at, thread: t})
	}
	sort.SliceStable(items, func(i, j int) bool { return items[i].at.Before(items[j].at) })
	return items
}

func (v *prTabView) layout(u *UI, gtx layout.Context, wt core.Worktree, number int) layout.Dimensions {
	fill(gtx, theme.Bg)
	v.frame++
	v.methodMenu.area.Activation = pointer.ButtonPrimary
	if u.pulls == nil {
		return u.emptyHint(gtx, "GitHub is not connected.")
	}
	if !u.pulls.GitHubAuth().LoggedIn {
		return u.emptyHint(gtx, "Sign in to GitHub in the Pull Requests tool window.")
	}
	d, ok := u.pulls.PRDetail(wt.ID, number)
	if !ok {
		if err := u.pulls.PRDetailError(wt.ID, number); err != "" && !u.pulls.PRDetailRead(wt.ID, number).Reading {
			return v.failedRead(u, gtx, wt, number, err)
		}
		return u.loadingHint(gtx, fmt.Sprintf("Reading pull request #%d…", number))
	}
	if v.number != number {
		v.number, v.chosen = number, ""
	}
	list, _ := u.pulls.PullRequests(wt.ID)
	v.handle(u, gtx, wt, d, list.Info)
	items := prTimeline(d)
	body := markdown.Plain(markdown.Parse(d.Body))
	texts := []string{d.PR.Title, body}
	prose := [][]bool{nil, slices.Repeat([]bool{true}, strings.Count(body, "\n")+1)}
	v.anchors = append(v.anchors[:0], "", "")
	blocks := []layout.Widget{
		func(gtx layout.Context) layout.Dimensions { return v.header(u, gtx, wt, d) },
		func(gtx layout.Context) layout.Dimensions {
			body := strings.TrimSpace(d.Body)
			if body == "" {
				body = "No description provided."
			}
			card := func(gtx layout.Context) layout.Dimensions {
				return v.card(u, gtx, wt, fmt.Sprintf("pr-body:%d", d.PR.Number), d.PR.Author, "opened this", body, ago(gtx.Now, firstTime(items)))
			}
			if !v.wide {
				return card(gtx)
			}
			return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
				layout.Flexed(1, card),
				hspace(theme.Pad*3),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Max.X = gtx.Dp(prSideWidth)
					gtx.Constraints.Min.X = gtx.Constraints.Max.X
					return v.prSide(u, gtx, wt.ID, d)
				}),
			)
		},
	}
	newAt := 0
	from := v.unreadFrom(u, wt, number)
	firstCommit := 0
	var at core.ID
	for _, it := range items {
		it := it
		if firstCommit == 0 && it.commit != nil {
			firstCommit = len(blocks)
		}
		if newAt == 0 && !from.IsZero() && !it.at.Before(from) {
			newAt = len(blocks)
			blocks = append(blocks, u.newLine)
			texts, prose = append(texts, ""), append(prose, nil)
			v.anchors = append(v.anchors, at)
		}
		switch {
		case it.thread != nil:
			at = core.ID(it.thread.ID)
		case it.commit != nil && at == "":
			at = core.PRFocusCommits
		}
		blocks = append(blocks, func(gtx layout.Context) layout.Dimensions { return v.item(u, gtx, wt, d, it) })
		v.anchors = append(v.anchors, at)
		text, md := itemText(it)
		texts, prose = append(texts, text), append(prose, md)
	}
	v.findBack()
	v.findInput(u, gtx, d, texts, prose)
	v.scrollToThread(items, newAt)
	if v.scrollNews {
		v.scrollNews = false
		if newAt > 0 {
			v.list.List.ScrollTo(newAt)
		}
	}
	current := v.currentBlock()
	if d.Stack != nil && len(d.Stack.Entries) > 1 {
		blocks = append(blocks, func(gtx layout.Context) layout.Dimensions { return v.stack(u, gtx, wt, d) })
		texts = append(texts, "")
		v.anchors = append(v.anchors, at)
	} else if parent, ok := stackableOn(d, list); ok {
		blocks = append(blocks, func(gtx layout.Context) layout.Dimensions { return v.stackSuggestion(u, gtx, wt, d, parent) })
		texts = append(texts, "")
		v.anchors = append(v.anchors, at)
	}
	if v.scrollCommits {
		v.scrollCommits = false
		if firstCommit > 0 {
			v.list.List.ScrollTo(firstCommit)
		}
	}
	if v.scrollChecks {
		v.scrollChecks = false
		v.list.List.ScrollTo(len(blocks))
	}
	railTo := len(blocks)
	blocks = append(blocks,
		func(gtx layout.Context) layout.Dimensions { return v.standingBox(u, gtx, wt, d, list.Info) },
		func(gtx layout.Context) layout.Dimensions { return v.commentBox(u, gtx, wt, number) },
	)
	v.anchors = append(v.anchors, core.PRFocusChecks, core.PRFocusChecks)
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.layoutBatchBar(gtx, wt) }),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			size := gtx.Constraints.Max
			v.wide = size.X >= gtx.Dp(prSideFrom)
			column := gtx.Dp(prColumn)
			sideSpace := gtx.Dp(prSideWidth + theme.Pad*3)
			dims := layoutList(gtx, &v.list.List, len(blocks), func(gtx layout.Context, i int) layout.Dimensions {
				return layout.Inset{Left: theme.Pad * 3, Right: theme.Pad * 3, Top: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					width := column
					if v.wide {
						width = min(column, gtx.Constraints.Max.X-sideSpace)
						if i < 2 {
							width += sideSpace
						}
					}
					gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, width)
					gtx.Constraints.Min.X = gtx.Constraints.Max.X
					if i > 1 && i <= railTo {
						gap, x := gtx.Dp(theme.Pad), gtx.Dp(theme.Pad+theme.IconInline/2)
						fillRectAt(gtx, image.Rect(x, -gap, x+gtx.Dp(1), 0), theme.BorderLight)
					}
					if i == current {
						u.md.expectCurrent(v.currentInBlock())
					}
					d := blocks[i](gtx)
					u.md.expectCurrent(-1)
					if i == current {
						u.outlineCurrent(gtx, d.Size)
						semanticArea(gtx, fmt.Sprintf("pr-find-current:%d", i))
					}
					return d
				})
			})
			v.layoutFind(u, gtx, size)
			return dims
		}),
	)
}

func (v *prTabView) failedRead(u *UI, gtx layout.Context, wt core.Worktree, number int, err string) layout.Dimensions {
	if v.reread.Clicked(gtx) {
		u.sink.Push(core.RefreshPRs{WorktreeID: wt.ID})
	}
	return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(520))
		return u.area("pr-tab:failed", func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(u.label(theme.FontUIBold, theme.TextSize, theme.Text, fmt.Sprintf("Could not read pull request #%d", number)).Layout),
				vspace(theme.PadSmall),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					l := u.label(theme.FontUI, theme.TextSize, theme.TextDim, err)
					l.MaxLines = 4
					return l.Layout(gtx)
				}),
				vspace(theme.Pad),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.button(gtx, &v.reread, "pr-tab:retry", "Retry", true)
				}),
			)
		})(gtx)
	})
}

func firstTime(items []prItem) time.Time {
	for _, it := range items {
		if !it.at.IsZero() {
			return it.at
		}
	}
	return time.Time{}
}

func (v *mergeBox) mergeMethod(info github.RepoInfo) string {
	allowed := allowedMethods(info)
	for _, m := range allowed {
		if m == v.chosen {
			return m
		}
	}
	for _, m := range allowed {
		if m == info.DefaultMergeMethod {
			return m
		}
	}
	if len(allowed) > 0 {
		return allowed[0]
	}
	return "MERGE"
}

func allowedMethods(info github.RepoInfo) []string {
	var out []string
	if info.MergeAllowed {
		out = append(out, "MERGE")
	}
	if info.SquashAllowed {
		out = append(out, "SQUASH")
	}
	if info.RebaseAllowed {
		out = append(out, "REBASE")
	}
	if len(out) == 0 {
		out = []string{"MERGE"}
	}
	return out
}

func methodLabel(m string) string {
	switch m {
	case "SQUASH", "":
		return "Squash and merge"
	case "REBASE":
		return "Rebase and merge"
	}
	return "Create a merge commit"
}

func stackBelow(d github.Detail) int {
	if d.Stack == nil {
		return 0
	}
	pos := 0
	for _, e := range d.Stack.Entries {
		if e.Number == d.PR.Number {
			pos = e.Position
		}
	}
	n := 0
	for _, e := range d.Stack.Entries {
		if e.Position < pos && e.State == "OPEN" {
			n++
		}
	}
	return n
}

func (v *prTabView) readAge(u *UI, gtx layout.Context, wt core.Worktree, d github.Detail) layout.Dimensions {
	read := u.pulls.PRDetailRead(wt.ID, d.PR.Number)
	text, warn := readAgeText(gtx.Now, read)
	colour := theme.TextDim
	if warn {
		colour = theme.CheckPending
	}
	state := "fresh"
	switch {
	case read.Err != "" && !read.Reading:
		state = "failed"
	case read.Reading:
		state = "reading"
	case warn:
		state = "old"
	}
	if !read.At.IsZero() {
		gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(time.Second)})
	}
	return layout.Inset{Left: theme.Pad, Right: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return v.reread.Layout(gtx, labelledBox("pr-tab:read:"+state, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return smallIconColour(gtx, u.icons.refresh, theme.IconInline, colour)
				}),
				hspace(theme.PadSmall),
				layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, colour, text).Layout),
			)
		}))
	})
}

func (v *prTabView) handle(u *UI, gtx layout.Context, wt core.Worktree, d github.Detail, info github.RepoInfo) {
	n := d.PR.Number
	key := u.state.PRKeyOf(wt.ID, n)
	box := v.commentBoxOf(key)
	if _, done, ok := box.run.poll(u, gtx); done && ok && box.run.holds(box.editor.Text()) {
		box.editor.SetText("")
	}
	posted, _ := submitChord(gtx, &box.editor)
	if (box.post.Clicked(gtx) || posted) && !box.run.running() {
		if body := strings.TrimSpace(box.editor.Text()); body != "" {
			box.run.start(u, gtx, core.PRAction{WorktreeID: wt.ID, Number: n, Kind: core.PRComment, Body: body})
		}
	}
	box.editor.ReadOnly = box.run.running()
	for k, b := range v.comments {
		if k != key && b.editor.Len() == 0 && !b.run.running() {
			delete(v.comments, k)
		}
	}
	if v.ready.Clicked(gtx) && !u.commandBusy(core.PRAction{WorktreeID: wt.ID, Number: n, Kind: core.PRReady}) {
		u.sink.Push(core.PRAction{WorktreeID: wt.ID, Number: n, Kind: core.PRReady})
	}
	if v.web.Clicked(gtx) {
		u.pulls.OpenURL(d.PR.URL)
	}
	if v.reread.Clicked(gtx) {
		u.sink.Push(core.RefreshPRs{WorktreeID: wt.ID})
	}
	if v.commitsTab.Clicked(gtx) {
		v.scrollCommits = true
		u.jumpIn(core.PRFocusCommits)
	}
	if v.checksTab.Clicked(gtx) {
		v.scrollChecks = true
		u.jumpIn(core.PRFocusChecks)
	}
	if v.merge.Clicked(gtx) && github.StandingOf(d).CanMerge && !u.commandBusy(core.PRAction{WorktreeID: wt.ID, Number: n, Kind: core.PRMerge}) {
		v.stepOf(key).start(false, d)
		v.scrollChecks = true
	}
	if st, ok := v.steps[key]; ok && st.run.active {
		if _, done, ok := st.run.poll(u, gtx); done && ok {
			delete(v.steps, key)
		}
	}
	for id, w := range v.threads {
		if w.seen < v.frame-120 && !w.drafting() {
			delete(v.threads, id)
		}
	}
}

func (v *prTabView) header(u *UI, gtx layout.Context, wt core.Worktree, d github.Detail) layout.Dimensions {
	pr := d.PR
	if v.files.Clicked(gtx) {
		u.showPRFiles(gtx, wt)
	}
	v.conversation.Clicked(gtx)
	word := prStateWord(pr)
	state, stateColour := strings.ToUpper(word[:1])+word[1:], prColour(pr)
	return layout.Inset{Top: theme.Pad * 2, Bottom: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, u.area(fmt.Sprintf("pr-tab:%d", pr.Number), func(gtx layout.Context) layout.Dimensions {
						l := u.label(theme.FontUIBold, theme.TextSizeDisplay, theme.Text, fmt.Sprintf("%s  #%d", pr.Title, pr.Number))
						l.MaxLines = 0
						return l.Layout(gtx)
					})),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions { return v.readAge(u, gtx, wt, d) }),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.actionTip(gtx, "pr-tab:open-on-github", "", keymap.OpenOnGitHub, tipBelowEnd, func(gtx layout.Context) layout.Dimensions {
							return u.iconButton(gtx, &v.web, "pr-tab:open-on-github", u.icons.openExternal, false, 26)
						})
					}),
				)
			}),
			vspace(theme.Pad),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				files := 0
				if ch, ok := u.pulls.PRChanges(wt.ID, pr.Number); ok {
					files = len(ch.Files)
				}
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						labels := []string{
							fmt.Sprintf("Conversation %d", conversationCount(d)),
							fmt.Sprintf("Commits %d", len(d.Commits)),
							fmt.Sprintf("Checks %d", max(d.ChecksTotal, len(d.Checks))),
							"Files",
						}
						if files > 0 {
							labels[3] = fmt.Sprintf("Files %d", files)
						}
						return u.segmentedTips(gtx, buttonSmall, "pr-tab:nav", []*widget.Clickable{&v.conversation, &v.commitsTab, &v.checksTab, &v.files}, labels, []string{"conversation", "commits", "checks", "files"}, prNavTips(d, files), 0)
					}),
					layout.Flexed(1, layout.Spacer{}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.submitReviewButton(gtx, &v.submit, "btn:submit-review", wt.ID, d)
					}),
				)
			}),
			vspace(theme.Pad),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.area("pr-tab:state:"+strings.ToLower(state), func(gtx layout.Context) layout.Dimensions {
							return u.pill(gtx, stateColour, theme.TextOnAccent, state)
						})(gtx)
					}),
					hspace(theme.Pad),
					layout.Rigid(u.label(theme.FontUI, theme.TextSize, theme.TextDim, prMergeWords(pr.Author, d.Viewer, len(d.Commits))).Layout),
					layout.Rigid(u.label(theme.FontMono, theme.TextSizeSmall, theme.Accent, pr.BaseRef).Layout),
					layout.Rigid(u.label(theme.FontUI, theme.TextSize, theme.TextDim, " from ").Layout),
					layout.Rigid(u.label(theme.FontMono, theme.TextSizeSmall, theme.Accent, pr.HeadRef).Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Left: theme.Pad}.Layout(gtx, u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, fmt.Sprintf("+%d −%d · %s", pr.Additions, pr.Deletions, plural(pr.ChangedFiles, "file", "files"))).Layout)
					}),
				)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if v.wide {
					return layout.Dimensions{}
				}
				return layout.Inset{Top: theme.PadSmall}.Layout(gtx, u.area("pr-side-line", func(gtx layout.Context) layout.Dimensions {
					l := u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, prSideText(d))
					l.MaxLines = 3
					return l.Layout(gtx)
				}))
			}),
		)
	})
}

func (v *prTabView) card(u *UI, gtx layout.Context, wt core.Worktree, id, author, verb, body, when string) layout.Dimensions {
	return v.cardWith(u, gtx, wt, id, author, verb, body, when, "")
}

func (v *prTabView) cardWith(u *UI, gtx layout.Context, wt core.Worktree, id, author, verb, body, when, sentID string) layout.Dimensions {
	return u.boxPadded(gtx, theme.BorderLight, theme.Surface, prCardPad, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(u.label(theme.FontUIBold, theme.TextSize, theme.Text, author).Layout),
					hspace(theme.PadSmall),
					layout.Rigid(u.label(theme.FontUI, theme.TextSize, theme.TextDim, verb).Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if sentID == "" {
							return layout.Dimensions{}
						}
						return layout.Inset{Left: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return u.justSent(gtx, sentID)
						})
					}),
					layout.Flexed(1, layout.Spacer{}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if body == "" {
							return layout.Dimensions{}
						}
						return layout.Inset{Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return u.selectToggle(gtx, id)
						})
					}),
					layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, when).Layout),
				)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if body == "" {
					return layout.Dimensions{}
				}
				return layout.Inset{Top: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.markdown(gtx, id, body, func(link string) { u.openLink(wt, link) })
				})
			}),
		)
	})
}

func (v *prTabView) line(u *UI, gtx layout.Context, ic *widget.Icon, c color.NRGBA, id string, parts ...layout.FlexChild) layout.Dimensions {
	children := []layout.FlexChild{
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.checksIcon(gtx, ic, theme.IconInline, c)
		}),
		hspace(theme.Pad),
	}
	children = append(children, parts...)
	return layout.Inset{Left: theme.Pad, Top: 2, Bottom: 2}.Layout(gtx, u.area(id, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
	}))
}

func (v *prTabView) item(u *UI, gtx layout.Context, wt core.Worktree, d github.Detail, it prItem) layout.Dimensions {
	when := ""
	if !it.at.IsZero() {
		when = ago(gtx.Now, it.at)
	}
	faint := func(s string) layout.FlexChild {
		return layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, s).Layout)
	}
	switch {
	case it.commit != nil:
		c := it.commit
		ic, colour := u.checksGlyph(c.Checks)
		if ic == nil {
			ic, colour = u.icons.commit, theme.TextDim
		}
		link := v.link("commit:" + c.OID)
		if link.Clicked(gtx) {
			u.sink.Push(core.SetCommitScope{WorktreeID: wt.ID, Scope: core.CommitScope{From: c.OID + "^", To: c.OID, Count: 1}})
			u.showPRFiles(gtx, wt)
		}
		row := func(gtx layout.Context) layout.Dimensions {
			return link.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return v.line(u, gtx, ic, colour, "pr-commit:"+c.Short,
					layout.Rigid(u.label(theme.FontMono, theme.TextSizeSmall, theme.Accent, c.Short).Layout),
					hspace(theme.Pad),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						l := u.label(theme.FontUI, theme.TextSize, theme.Text, c.Headline)
						l.MaxLines = 1
						return l.Layout(gtx)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.tipped(gtx, "tip:commit-date:"+c.OID, c.Date.Local().Format("Mon Jan 2 2006, 15:04:05"), u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, c.Author+" · "+when).Layout)
					}),
				)
			})
		}
		src := fileSource{number: v.number}
		commits, idx := u.reviewCommitAt(wt, src, c.OID)
		items := u.commitMenuItems(gtx, wt, src, commits, idx)
		if items == nil {
			items = []menuItem{{id: "commit-copy-sha", label: "Copy SHA", hint: u.hint(keymap.EditCopy), action: func() { copyText(gtx, c.OID) }}}
		}
		return v.commitMenu(c.OID).layout(u, gtx, row, items)
	case it.review != nil:
		r := it.review
		verb, ic, colour := "reviewed", u.icons.eye, theme.TextDim
		switch r.State {
		case "APPROVED":
			verb, ic, colour = "approved these changes", u.icons.checkOK, theme.PROpen
		case "CHANGES_REQUESTED":
			verb, ic, colour = "requested changes", u.icons.checkFail, theme.PRClosed
		case "DISMISSED":
			verb = "left a review (dismissed)"
		}
		if strings.TrimSpace(r.Body) == "" {
			return v.line(u, gtx, ic, colour, "pr-review:"+r.ID,
				layout.Rigid(u.label(theme.FontUIBold, theme.TextSize, theme.Text, r.Author).Layout),
				hspace(theme.PadSmall),
				layout.Rigid(u.label(theme.FontUI, theme.TextSize, theme.TextDim, verb).Layout),
				layout.Flexed(1, layout.Spacer{}.Layout),
				faint(when),
			)
		}
		return u.area("pr-review:"+r.ID, func(gtx layout.Context) layout.Dimensions {
			return v.card(u, gtx, wt, "review:"+r.ID, r.Author, verb, r.Body, when)
		})(gtx)
	case it.thread != nil:
		return u.layoutGitHubThread(gtx, wt, d, *it.thread, false)
	case it.event != nil:
		e := it.event
		if e.Kind == "IssueComment" {
			sent := ""
			if e.Sent {
				sent = "pr-comment-sent"
			}
			return v.cardWith(u, gtx, wt, fmt.Sprintf("comment:%s:%d", e.Actor, e.At.Unix()), e.Actor, "commented", e.Body, when, sent)
		}
		text := eventText(*e)
		if text == "" {
			return layout.Dimensions{}
		}
		return v.line(u, gtx, u.icons.history, theme.TextFaint, "pr-event:"+e.Kind,
			layout.Rigid(u.label(theme.FontUIBold, theme.TextSizeSmall, theme.TextDim, e.Actor).Layout),
			hspace(theme.PadSmall),
			layout.Flexed(1, u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, text).Layout),
			faint(when),
		)
	}
	return layout.Dimensions{}
}

func eventText(e github.Event) string {
	switch e.Kind {
	case "ReviewRequestedEvent":
		return "requested a review from " + e.Detail
	case "MergedEvent":
		return "merged this pull request"
	case "HeadRefForcePushedEvent":
		return "force-pushed the branch"
	case "ReadyForReviewEvent":
		return "marked this pull request as ready for review"
	case "ConvertToDraftEvent":
		return "marked this pull request as draft"
	case "LabeledEvent":
		return "added the label " + e.Detail
	case "ClosedEvent":
		return "closed this pull request"
	case "ReopenedEvent":
		return "reopened this pull request"
	case "BaseRefChangedEvent":
		return "changed the base branch: " + e.Detail
	case "RenamedTitleEvent":
		return "changed the title: " + e.Detail
	case "AddedToStackEvent":
		return "added this pull request to a stack"
	case "RemovedFromStackEvent":
		return "removed this pull request from its stack"
	}
	return ""
}

func (u *UI) layoutGitHubThread(gtx layout.Context, wt core.Worktree, d github.Detail, t github.Thread, inDiff bool) layout.Dimensions {
	v := &u.prTab
	w := v.threadWidgets(t.ID)
	n := d.PR.Number
	collapsed := w.folds.folded(t.Resolved)
	if w.fold.Clicked(gtx) {
		collapsed = w.folds.toggle()
	}
	body := strings.TrimSpace(w.reply.Text())
	if _, done, ok := w.run.poll(u, gtx); done && ok && w.run.holds(w.reply.Text()) {
		w.reply.SetText("")
	}
	replying := w.run.running()
	reply := func(pending bool) {
		if body == "" || replying {
			return
		}
		w.runPending = pending
		w.run.start(u, gtx, core.PRAction{WorktreeID: wt.ID, Number: n, Kind: core.PRReply, ThreadID: t.ID, Body: body, Pending: pending})
		replying = true
	}
	pending := d.PendingReview != ""
	replied, _ := submitChord(gtx, &w.reply)
	if w.send.Clicked(gtx) || replied && !pending {
		reply(false)
	}
	if w.review.Clicked(gtx) || replied && pending {
		reply(true)
	}
	w.reply.ReadOnly = replying
	resolveCmd := core.PRAction{WorktreeID: wt.ID, Number: n, Kind: core.PRResolve, ThreadID: t.ID, Resolved: !t.Resolved}
	resolving := u.commandBusy(resolveCmd) || u.commandBusy(core.PRAction{WorktreeID: wt.ID, Number: n, Kind: core.PRResolve, ThreadID: t.ID, Resolved: t.Resolved})
	if w.resolve.Clicked(gtx) && !resolving {
		u.sink.Push(resolveCmd)
	}
	if w.web.Clicked(gtx) {
		u.pulls.OpenURL(t.URL)
	}
	if w.viewDiff.Clicked(gtx) {
		u.sink.Push(core.NoteNavAnchor{Anchor: core.ID(t.ID)})
		u.sink.Push(core.SelectPRFile{WorktreeID: wt.ID, Path: t.Path, Open: true})
	}
	lines := fmt.Sprintf("line %d", t.Line)
	if t.StartLine > 0 && t.StartLine < t.Line {
		lines = fmt.Sprintf("lines %d–%d", t.StartLine, t.Line)
	}
	head := t.Path + " · " + lines
	if inDiff {
		head = "GitHub · " + lines
	}
	if t.Outdated {
		head += " · outdated"
	}
	if t.Resolved {
		head += " · resolved"
	}
	key := u.state.PRKeyOf(wt.ID, n)
	toGitHub := v.toGitHub[key]
	if w.dest[0].Clicked(gtx) {
		toGitHub = true
	}
	if w.dest[1].Clicked(gtx) {
		toGitHub = false
	}
	if toGitHub != v.toGitHub[key] {
		if v.toGitHub == nil {
			v.toGitHub = map[core.PRKey]bool{}
		}
		v.toGitHub[key] = toGitHub
	}
	forward := func(target reviewTarget, mode core.SendMode) {
		u.sendGitHubThread(wt, d, t, strings.TrimSpace(w.note.Text()), target, mode)
		w.note.SetText("")
	}
	batched := u.gitHubThreadInBatch(wt, t)
	noted, now := submitChord(gtx, &w.note)
	if (w.batch.Clicked(gtx) || noted && !now) && !batched {
		forward(reviewTarget{}, core.AddToBatch)
	}
	target := u.targetFor(wt, t.Path)
	if (w.sendTo.Clicked(gtx) || noted && now) && !toGitHub {
		forward(target, u.sendMode())
	}
	inset := layout.Inset{Top: theme.PadSmall, Bottom: theme.PadSmall}
	if inDiff {
		inset = layout.Inset{Left: theme.DiffLineNoWidth + theme.DiffGutterWidth + theme.Pad, Right: theme.Pad * 3, Top: theme.PadSmall, Bottom: theme.PadSmall}
	}
	id := t.ID
	return inset.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return u.box(gtx, theme.BorderLight, theme.Surface, func(gtx layout.Context) layout.Dimensions {
			return u.area("gh-thread:"+id, func(gtx layout.Context) layout.Dimensions {
				children := []layout.FlexChild{
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return hbar(gtx, 26, theme.SurfaceRaised, func(gtx layout.Context) layout.Dimensions {
							return layout.Inset{Left: theme.Pad, Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
									layout.Rigid(func(gtx layout.Context) layout.Dimensions {
										ic := u.icons.expanded
										if collapsed {
											ic = u.icons.collapsed
										}
										return w.fold.Layout(gtx, labelled("gh-thread-fold:"+id, func(gtx layout.Context) layout.Dimensions {
											return smallIcon(gtx, ic, theme.IconChevron)
										}))
									}),
									hspace(theme.PadSmall),
									layout.Flexed(1, u.label(theme.FontMono, theme.TextSizeSmall, theme.TextDim, head).Layout),
									layout.Rigid(func(gtx layout.Context) layout.Dimensions {
										if inDiff {
											return layout.Dimensions{}
										}
										return layout.Inset{Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
											return u.link(gtx, &w.viewDiff, "gh-thread-view-diff:"+id, "View in diff")
										})
									}),
									layout.Rigid(func(gtx layout.Context) layout.Dimensions {
										return u.link(gtx, &w.web, "gh-thread-web:"+id, "GitHub ↗")
									}),
								)
							})
						})
					}),
				}
				if !collapsed {
					for i, c := range t.Comments {
						cm := core.Comment{Author: c.Author, Body: c.Body, At: c.Created}
						chip, sent := "", ""
						if c.Pending {
							chip = "comment-pending:" + c.ID
						}
						if c.Sent {
							sent = fmt.Sprintf("comment-sent:%s:%d", id, i)
						}
						children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.layoutCommentWith(gtx, cm, i > 0, chip, sent)
						}))
					}
					children = append(children,
						layout.Rigid(hline(theme.Border)),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return layout.UniformInset(theme.Pad).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								field := func(ed *widget.Editor, label, hint string) layout.Widget {
									return func(gtx layout.Context) layout.Dimensions {
										gtx.Constraints.Max.Y = gtx.Dp(120)
										return u.box(gtx, theme.BorderLight, theme.Bg, func(gtx layout.Context) layout.Dimensions {
											u.textField(ed, areaPane)
											es := u.editor(ed, hint)
											es.Font, es.TextSize, es.Color, es.HintColor, es.SelectionColor = theme.FontUI, theme.TextSize, theme.Text, theme.TextFaint, theme.TextSelection
											return u.area(label+id, es.Layout)(gtx)
										})
									}
								}
								var buttons []layout.FlexChild
								if toGitHub {
									resolveLabel := "Resolve"
									if t.Resolved {
										resolveLabel = "Unresolve"
									}
									buttons = append(buttons,
										layout.Rigid(func(gtx layout.Context) layout.Dimensions {
											return u.busyButton(gtx, &w.resolve, "gh-thread-resolve:"+id, resolveLabel, false, resolving)
										}),
										hspace(theme.PadSmall),
									)
									if pending {
										buttons = append(buttons,
											layout.Rigid(func(gtx layout.Context) layout.Dimensions {
												return u.tipped(gtx, "tip:gh-reply:"+id, "Posts to GitHub now", func(gtx layout.Context) layout.Dimensions {
													return u.busyButton(gtx, &w.send, "gh-thread-reply:"+id, "Add single comment", false, replying && !w.runPending)
												})
											}),
											hspace(theme.PadSmall),
											layout.Rigid(func(gtx layout.Context) layout.Dimensions {
												return u.tipWith(gtx, "tip:gh-review:"+id, "Pending on GitHub: only you see it until you submit the review", submitHint, tipAbove, func(gtx layout.Context) layout.Dimensions {
													return u.busyButton(gtx, &w.review, "gh-thread-review:"+id, "Add review comment", true, replying && w.runPending)
												})
											}),
										)
									} else {
										buttons = append(buttons, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
											return u.tipWith(gtx, "tip:gh-reply:"+id, "Posts to GitHub now", submitHint, tipAbove, func(gtx layout.Context) layout.Dimensions {
												return u.busyButton(gtx, &w.send, "gh-thread-reply:"+id, "Reply", true, replying)
											})
										}))
									}
								} else {
									buttons = append(buttons,
										layout.Rigid(func(gtx layout.Context) layout.Dimensions {
											return u.splitButton(gtx, &w.sendTo, &w.sendArrow, &w.sendMenu, "gh-thread-send-to-agent:"+id, u.targetLead(target), u.sendLabel(target), u.sendNowItems(gtx, wt, target, u.chooseTarget(wt)))
										}),
										hspace(theme.PadSmall),
										layout.Rigid(func(gtx layout.Context) layout.Dimensions {
											if batched {
												return u.disabledButton(gtx, "gh-thread-add-to-batch:"+id, "In Batch", "This reply is in the batch already: it goes with the batch")
											}
											label := "Add to Batch"
											if n := u.state.BatchCount(wt.ID); n > 0 {
												label = "Add to Batch · " + plural(n, "note", "notes")
											}
											return u.tipWith(gtx, "tip:gh-batch:"+id, "Add to Batch", submitHint+" · "+sendNowHint+" sends now", tipAbove, func(gtx layout.Context) layout.Dimensions {
												return u.button(gtx, &w.batch, "gh-thread-add-to-batch:"+id, label, true)
											})
										}),
									)
								}
								return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
									layout.Rigid(func(gtx layout.Context) layout.Dimensions {
										return u.threadDestination(gtx, w, id, toGitHub)
									}),
									vspace(theme.PadSmall),
									layout.Rigid(func(gtx layout.Context) layout.Dimensions {
										if !toGitHub {
											return field(&w.note, "field:gh-note:", "What should the agent do about this?")(gtx)
										}
										return u.writeOrPreview(gtx, "gh-reply:"+id, &w.preview, w.reply.Text(), field(&w.reply, "field:gh-reply:", replyHint(t, d.Viewer)))
									}),
									vspace(theme.PadSmall),
									layout.Rigid(func(gtx layout.Context) layout.Dimensions {
										lead := layout.Flexed(1, layout.Spacer{}.Layout)
										if toGitHub {
											lead = layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
												return u.refusal(gtx, "gh-reply:"+id, &w.run)
											})
										}
										row := append([]layout.FlexChild{lead, hspace(theme.Pad)}, buttons...)
										return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, row...)
									}),
								)
							})
						}),
					)
				}
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
			})(gtx)
		})
	})
}

func (u *UI) threadDestination(gtx layout.Context, w *ghThreadWidgets, id string, toGitHub bool) layout.Dimensions {
	look := segSmall
	height := u.segHeight(gtx, look)
	segment := func(i int, side, label string, on bool) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			c, sid := &w.dest[i], "gh-thread-dest:"+id+":"+side
			return c.Layout(gtx, labelledBox(sid, func(gtx layout.Context) layout.Dimensions {
				semantic.SelectedOp(on).Add(gtx.Ops)
				ink, face := theme.TextDim, theme.FontUI
				if on {
					ink, face = theme.Text, theme.FontUIBold
				}
				return layout.Background{}.Layout(gtx,
					func(gtx layout.Context) layout.Dimensions {
						return u.segFace(gtx, look, on, u.held(c, sid), c.Hovered())
					},
					func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Left: look.padX, Right: look.padX}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							gtx.Constraints.Min = image.Pt(0, height)
							return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
									layout.Rigid(func(gtx layout.Context) layout.Dimensions {
										if side != "github" {
											return layout.Dimensions{}
										}
										return layout.Inset{Right: 5}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
											return u.githubMark(gtx, theme.IconInline, ink)
										})
									}),
									layout.Rigid(u.label(face, look.text, ink, label).Layout),
								)
							})
						})
					},
				)
			}))
		})
	}
	means := "stays on this Mac"
	if toGitHub {
		means = "public, at once"
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.segTrackOf(gtx, look, "gh-thread-dest:"+id, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					segment(0, "github", "Reply on GitHub", toGitHub),
					segment(1, "agent", "Note for the agent", !toGitHub),
				)
			})
		}),
		hspace(theme.Pad),
		layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, means).Layout),
	)
}

func replyHint(t github.Thread, viewer string) string {
	for i := len(t.Comments) - 1; i >= 0; i-- {
		if a := t.Comments[i].Author; a != "" && a != viewer {
			return "Reply to " + a
		}
	}
	return "Reply on GitHub"
}

func (u *UI) gitHubThreadInBatch(wt core.Worktree, t github.Thread) bool {
	for _, b := range u.state.Batch(wt.ID) {
		if b.Source == core.SourceGitHub && b.URL == t.URL {
			return true
		}
	}
	return false
}

func (u *UI) sendGitHubThread(wt core.Worktree, d github.Detail, t github.Thread, note string, target reviewTarget, mode core.SendMode) {
	side := core.SideNew
	if t.Side == "LEFT" {
		side = core.SideOld
	}
	start := t.StartLine
	if start == 0 || start > t.Line {
		start = t.Line
	}
	var quote []string
	if diff, ok := u.pulls.PRDiff(wt.ID, d.PR.Number, t.Path); ok {
		quote = quoteLines(diff, side, start, t.Line)
	}
	comments := make([]core.Comment, 0, len(t.Comments))
	for _, c := range t.Comments {
		comments = append(comments, core.Comment{Author: c.Author, Body: c.Body, At: c.Created})
	}
	cmd := core.AddThread{
		WorktreeID: wt.ID, Path: t.Path, Start: start, End: t.Line, Side: side, Quote: quote,
		Context: core.ThreadContext{Kind: core.ContextPR, PR: d.PR.Number, Base: d.PR.BaseRef, Commit: d.PR.HeadOID},
		Body:    note, Mode: mode,
		Source: core.SourceGitHub, URL: t.URL, Comments: comments,
	}
	if mode != core.AddToBatch {
		cmd.AgentID, cmd.NewAgent = target.agent, target.newAgent
		if target.newAgent {
			cmd.AgentID = ""
		}
		u.pickTarget(wt.ID, target)
	}
	u.sink.Push(cmd)
}

func stackNeedsRebase(st *github.Stack) bool {
	for _, e := range st.Entries {
		if e.State == "OPEN" && (e.MergeState == "BEHIND" || e.MergeState == "DIRTY") {
			return true
		}
	}
	return false
}

func (v *prTabView) stack(u *UI, gtx layout.Context, wt core.Worktree, d github.Detail) layout.Dimensions {
	st := d.Stack
	needsRebase := stackNeedsRebase(st)
	if v.rebase.Clicked(gtx) {
		u.openConfirm(confirmSpec{
			title:   "Rebase the stack?",
			message: fmt.Sprintf("Replays the %d pull requests onto %s and force-pushes them with a lease. Worktrees on these branches must be clean; a conflict stops it before anything moves.", len(st.Entries), st.Base),
			action:  "Rebase and Push",
			cmd:     core.PRAction{WorktreeID: wt.ID, Number: d.PR.Number, Kind: core.PRRebaseStack},
		})
	}
	if v.unstack.Clicked(gtx) {
		open := 0
		for _, e := range st.Entries {
			if e.State != "MERGED" {
				open++
			}
		}
		u.openConfirm(confirmSpec{
			title:   fmt.Sprintf("Unstack all %s?", plural(open, "open pull request", "open pull requests")),
			message: "Each keeps its base branch. Merged ones stay.",
			action:  "Unstack",
			cmd:     core.PRAction{WorktreeID: wt.ID, Number: d.PR.Number, Kind: core.PRUnstack},
			plain:   true,
		})
	}
	return u.box(gtx, theme.BorderLight, theme.Surface, func(gtx layout.Context) layout.Dimensions {
		children := []layout.FlexChild{
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, u.label(theme.FontUIBold, theme.TextSize, theme.Text, fmt.Sprintf("Stack of %d pull requests on %s", len(st.Entries), st.Base)).Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if !needsRebase {
							return u.area("stack:linear", u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Up to date").Layout)(gtx)
						}
						return u.button(gtx, &v.rebase, "btn:stack-rebase", "Rebase Stack…", false)
					}),
					hspace(theme.Pad),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.busyLink(gtx, &v.unstack, "btn:stack-unstack", "Unstack…", u.commandBusy(core.PRAction{WorktreeID: wt.ID, Number: d.PR.Number, Kind: core.PRUnstack}))
					}),
				)
			}),
			vspace(theme.PadSmall),
		}
		for i := len(st.Entries) - 1; i >= 0; i-- {
			e := st.Entries[i]
			current := e.Number == d.PR.Number
			c := v.link(fmt.Sprintf("stack:%d", e.Number))
			if c.Clicked(gtx) && !current {
				u.sink.Push(core.OpenPR{WorktreeID: wt.ID, Number: e.Number, Title: e.Title})
			}
			colour := theme.PROpen
			switch {
			case e.State == "MERGED":
				colour = theme.PRMerged
			case e.State == "CLOSED":
				colour = theme.PRClosed
			case e.Draft:
				colour = theme.PRDraft
			}
			font, text := theme.FontUI, theme.TextDim
			if current {
				font, text = theme.FontUIBold, theme.Text
			}
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return c.Layout(gtx, labelled(fmt.Sprintf("stack-entry:%d", e.Number), func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Top: 2, Bottom: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(u.label(theme.FontMono, theme.TextSizeSmall, theme.TextFaint, fmt.Sprintf("%d", e.Position)).Layout),
							hspace(theme.Pad),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return smallIconColour(gtx, u.icons.pr, theme.IconInline, colour)
							}),
							hspace(theme.PadSmall),
							layout.Rigid(u.label(font, theme.TextSize, text, fmt.Sprintf("#%d %s", e.Number, e.Title)).Layout),
							layout.Flexed(1, layout.Spacer{}.Layout),
							layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, strings.ToLower(e.State)).Layout),
						)
					})
				}))
			}))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	})
}

func (v *mergeBox) afterMerge(u *UI, gtx layout.Context, d github.Detail) layout.Dimensions {
	if d.MergeOID == "" {
		return layout.Dimensions{}
	}
	base := d.PR.BaseRef
	if base == "" {
		base = "the base branch"
	}
	t := github.TallyOf(d.MergeChecks)
	state, colour := "passed", theme.PROpen
	switch {
	case len(d.MergeChecks) == 0:
		state, colour = "none", theme.TextDim
	case t.Failed > 0:
		state, colour = "failed", theme.StatusColor(core.Blocked)
	case t.Running > 0:
		state, colour = "running", theme.CheckPending
	}
	quiet := t.Failed+t.Running == 0
	if v.showMain.Clicked(gtx) {
		v.mainOpen = !v.mainOpen
	}
	children := []layout.FlexChild{
		vspace(theme.Pad),
		layout.Rigid(hline(theme.BorderLight)),
		vspace(theme.Pad),
		layout.Rigid(u.area("pr-after-merge:"+state, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
				layout.Rigid(u.label(theme.FontUIBold, theme.TextSize, colour, "On "+base+" after the merge").Layout),
				hspace(theme.Pad),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					if len(d.MergeChecks) == 0 {
						return u.label(theme.FontUI, theme.TextSizeNote, theme.TextDim, "no checks have started").Layout(gtx)
					}
					return u.tally(gtx, "pr-merge-checks:summary", t, 0)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if !quiet || len(d.MergeChecks) == 0 {
						return layout.Dimensions{}
					}
					text := "Show ▸"
					if v.mainOpen {
						text = "Hide ▾"
					}
					return u.link(gtx, &v.showMain, "pr-merge-checks:show", text)
				}),
			)
		})),
		vspace(theme.PadSmall),
	}
	if !quiet || v.mainOpen {
		children = append(children, v.checkRows(u, gtx, mainCheckList, d.MergeChecks)...)
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func (v *prTabView) commentBox(u *UI, gtx layout.Context, wt core.Worktree, number int) layout.Dimensions {
	box := v.commentBoxOf(u.state.PRKeyOf(wt.ID, number))
	label := "Comment"
	if box.run.refused {
		label = "Try Again"
	}
	return layout.Inset{Bottom: theme.Pad * 3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.writeOrPreview(gtx, "pr-comment", &box.preview, box.editor.Text(), func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.Y = gtx.Dp(84)
					gtx.Constraints.Max.Y = gtx.Dp(240)
					return u.box(gtx, theme.BorderLight, theme.Bg, func(gtx layout.Context) layout.Dimensions {
						u.textField(&box.editor, areaPane)
						es := u.editor(&box.editor, "Leave a comment on the pull request")
						es.Font, es.TextSize, es.Color, es.HintColor, es.SelectionColor = theme.FontUI, theme.TextSize, theme.Text, theme.TextFaint, theme.TextSelection
						return u.area("field:pr-comment", es.Layout)(gtx)
					})
				})
			}),
			vspace(theme.PadSmall),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return u.refusal(gtx, "pr-comment", &box.run)
					}),
					hspace(theme.Pad),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.tipWith(gtx, "tip:pr-comment", label, submitHint, tipAbove, func(gtx layout.Context) layout.Dimensions {
							return u.busyButton(gtx, &box.post, "btn:pr-comment", label, true, box.run.running())
						})
					}),
				)
			}),
		)
	})
}

func stackableOn(d github.Detail, list github.PRList) (github.PR, bool) {
	if d.Stack != nil || d.PR.BaseRef == "" {
		return github.PR{}, false
	}
	for _, pr := range list.PRs {
		if pr.HeadRef == d.PR.BaseRef && pr.Number != d.PR.Number {
			return pr, true
		}
	}
	return github.PR{}, false
}

func (v *prTabView) stackSuggestion(u *UI, gtx layout.Context, wt core.Worktree, d github.Detail, parent github.PR) layout.Dimensions {
	act := core.PRAction{WorktreeID: wt.ID, Number: d.PR.Number, Kind: core.PRStackWith, Parent: parent.Number}
	busy := u.commandBusy(act)
	if v.stackWith.Clicked(gtx) && !busy {
		u.sink.Push(act)
	}
	return u.box(gtx, theme.BorderLight, theme.Surface, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return smallIconColour(gtx, u.icons.pr, theme.IconInline, theme.PROpen)
			}),
			hspace(theme.PadSmall),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return u.area("stack:suggestion", u.label(theme.FontUI, theme.TextSize, theme.Text, fmt.Sprintf("This pull request is based on #%d (%s)", parent.Number, parent.Title)).Layout)(gtx)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.busyButton(gtx, &v.stackWith, "btn:stack-with", fmt.Sprintf("Stack with #%d", parent.Number), false, busy)
			}),
		)
	})
}

func (v *prTabView) findBack() {
	if !v.backPending {
		return
	}
	v.backPending = false
	switch v.backTo {
	case "":
		v.list.List.Position = layout.Position{}
	case core.PRFocusCommits:
		v.scrollCommits = true
	case core.PRFocusChecks:
		v.scrollChecks = true
	default:
		v.scrollTo = v.backTo
	}
}

func (v *prTabView) inView(cur core.NavPlace) (core.ID, bool) {
	if v.number != cur.PR || len(v.anchors) == 0 {
		return "", false
	}
	return v.anchors[min(max(v.list.List.Position.First, 0), len(v.anchors)-1)], true
}

func (v *prTabView) scrollToThread(items []prItem, newAt int) {
	if v.scrollTo == "" {
		return
	}
	for i, it := range items {
		if it.thread != nil && core.ID(it.thread.ID) == v.scrollTo {
			at := i + 2
			if newAt > 0 && at >= newAt {
				at++
			}
			v.list.List.ScrollTo(at)
			break
		}
	}
	v.scrollTo = ""
}

func (v *prTabView) unreadFrom(u *UI, wt core.Worktree, number int) time.Time {
	key := u.state.PRKeyOf(wt.ID, number)
	if from := u.newsFrom(key); !from.IsZero() && (v.newsFor != key || v.newsFrom.IsZero() || from.Before(v.newsFrom)) {
		v.newsFor, v.newsFrom = key, from
	}
	if v.newsFor != key {
		v.newsFor, v.newsFrom = core.PRKey{}, time.Time{}
	}
	return v.newsFrom
}

func (u *UI) newLine(gtx layout.Context) layout.Dimensions {
	return u.area("pr-new-line", func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(u.label(theme.FontUIMedium, theme.TextSizeSmall, theme.Accent, "New").Layout),
			hspace(8),
			layout.Flexed(1, hline(theme.Accent)),
		)
	})(gtx)
}

func prMergeWords(author, viewer string, commits int) string {
	what := plural(commits, "commit", "commits")
	if author != "" && author == viewer {
		return "You want to merge " + what + " into "
	}
	return author + " wants to merge " + what + " into "
}
