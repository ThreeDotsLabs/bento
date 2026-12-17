package shipview

import (
	"fmt"
	"image"
	"image/color"
	"slices"
	"sort"
	"strings"
	"time"

	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/forge"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/markdown"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (v *PrTabView) ReadKey(e key.Event) bool { return v.read.Key(&v.List.List, e) }

type PrTabView struct {
	hostState HostStateView
	gears     [3]widget.Clickable
	gearFor   func(section string) layout.Widget
	mergeBox
	List                        widget.List
	read                        kit.ReadingList
	Comments                    map[core.PRKey]*prCommentBox
	Edits                       map[core.PRKey]*prEdit
	web                         kit.ActionClick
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
	BackTo                      core.ID
	BackPending                 bool
	newsFor                     core.PRKey
	newsFrom                    time.Time
	scrollNews                  bool
	Threads                     map[string]*ghThreadWidgets
	toGitHub                    map[core.PRKey]bool
	commitMenus                 map[string]*menus.Menu
	frame                       int
	Find                        prFind
	wide                        bool
	sendWords                   string
	sendDo                      func()
	sendBtn                     widget.Clickable
	sendArrow                   widget.Clickable
	sendMenu                    menus.Menu
	lines                       ChangedLines
	noLines                     bool
	in                          LinesIn
}

type ghThreadWidgets struct {
	Reply, Note                          widget.Editor
	dest                                 [2]widget.Clickable
	send, resolve, sendTo, web, viewDiff widget.Clickable
	batch, review, sendArrow             widget.Clickable
	run                                  uiview.ActionRun
	preview                              uiview.WritePreview
	runPending                           bool
	fold                                 widget.Clickable
	sendMenu                             menus.Menu
	folds                                uiview.ThreadFold
	seen                                 int
}

func (w *ghThreadWidgets) drafting() bool {
	return w.Reply.Len() > 0 || w.Note.Len() > 0 || w.run.Running()
}

type prCommentBox struct {
	Editor  widget.Editor
	post    widget.Clickable
	close   kit.ActionClick
	closing bool
	run     uiview.ActionRun
	preview uiview.WritePreview
}

func (v *PrTabView) CommentBoxOf(key core.PRKey) *prCommentBox {
	if v.Comments == nil {
		v.Comments = map[core.PRKey]*prCommentBox{}
	}
	b, ok := v.Comments[key]
	if !ok {
		b = &prCommentBox{}
		v.Comments[key] = b
	}
	return b
}

func (v *PrTabView) ThreadWidgets(id string) *ghThreadWidgets {
	if v.Threads == nil {
		v.Threads = map[string]*ghThreadWidgets{}
	}
	w, ok := v.Threads[id]
	if !ok {
		w = &ghThreadWidgets{}
		w.sendMenu.Area.Activation = pointer.ButtonPrimary
		v.Threads[id] = w
	}
	w.seen = v.frame
	return w
}

func (v *PrTabView) commitMenu(oid string) *menus.Menu {
	if v.commitMenus == nil {
		v.commitMenus = map[string]*menus.Menu{}
	}
	m, ok := v.commitMenus[oid]
	if !ok {
		m = &menus.Menu{}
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
	commit *forge.Commit
	review *forge.Review
	event  *forge.Event
	thread *forge.Thread
}

func prTimeline(d forge.Detail) []prItem {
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

func (v *PrTabView) Layout(u *ShipView, gtx layout.Context, wt core.Worktree, number int) layout.Dimensions {
	kit.Fill(gtx, theme.Bg)
	gtx = kit.OnPane(gtx)
	v.frame++
	v.methodMenu.Area.Activation = pointer.ButtonPrimary
	if u.Pulls() == nil {
		return u.EmptyHint(gtx, "Code host is not connected.")
	}
	w := u.WordsOf(wt.ID)
	if st := u.hostStateOf(wt.ID); unreadable(st) {
		return v.hostState.Layout(u, gtx, "pr-tab", st)
	}
	if !u.HostAuthOf(wt.ID).LoggedIn {
		return u.EmptyHint(gtx, "Sign in to "+w.Site+" in the "+w.PRsTitle+" tool window.")
	}
	d, ok := u.Pulls().PRDetail(wt.ID, number)
	if !ok {
		if err := u.Pulls().PRDetailError(wt.ID, number); err != "" && !u.Pulls().PRDetailRead(wt.ID, number).Reading {
			return v.failedRead(u, gtx, wt, number, err)
		}
		return u.LoadingHint(gtx, "Reading "+w.PR+" "+w.Ref(number)+"…", kit.Load{What: w.Site + " is reading " + w.Ref(number), Op: "load/pr"})
	}
	if v.number != number {
		v.number, v.chosen = number, ""
	}
	list, _ := u.Pulls().PullRequests(wt.ID)
	v.handle(u, gtx, wt, d, list.Info)
	v.handleEdit(u, gtx, wt, d, list)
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
				if e := v.EditOf(u.State().PRKeyOf(wt.ID, d.PR.Number)); e.bodyOn {
					return v.bodyEditor(u, gtx, e, u.LinksIn(wt))
				}
				edit := func(gtx layout.Context) layout.Dimensions { return v.bodyEditButton(u, gtx, wt, d) }
				return prCardWith(u, gtx, fmt.Sprintf("pr-body:%d", d.PR.Number), d.PR.Author, "opened this", body, uiview.Ago(gtx.Now, firstTime(items)), "", func(link string) { u.OpenLink(wt, link) }, edit)
			}
			if !v.wide {
				return card(gtx)
			}
			side := gtx.Dp(prSideWidth)
			cgtx := gtx
			cgtx.Constraints.Max.X = max(gtx.Constraints.Max.X-side-gtx.Dp(theme.Pad*3), 0)
			cgtx.Constraints.Min.X = cgtx.Constraints.Max.X
			dims := card(cgtx)
			sgtx := gtx
			sgtx.Constraints = layout.Exact(image.Pt(side, 0))
			sgtx.Constraints.Max.Y = gtx.Constraints.Max.Y
			at := op.Offset(image.Pt(gtx.Constraints.Max.X-side, 0)).Push(gtx.Ops)
			v.prSide(u, sgtx, wt.ID, d)
			at.Pop()
			return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, dims.Size.Y)}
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
		text, md := itemText(it, w)
		texts, prose = append(texts, text), append(prose, md)
	}
	v.findBack()
	v.findInput(u, gtx, d, texts, prose)
	v.scrollToThread(items, newAt)
	if v.scrollNews {
		v.scrollNews = false
		if newAt > 0 {
			v.List.List.ScrollTo(newAt)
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
			v.List.List.ScrollTo(firstCommit)
		}
	}
	if v.scrollChecks {
		v.scrollChecks = false
		v.List.List.ScrollTo(len(blocks))
	}
	railTo := len(blocks)
	blocks = append(blocks,
		func(gtx layout.Context) layout.Dimensions { return v.standingBox(u, gtx, wt, d, list.Info) },
		func(gtx layout.Context) layout.Dimensions { return v.commentBox(u, gtx, wt, d) },
	)
	v.anchors = append(v.anchors, core.PRFocusChecks, core.PRFocusChecks)
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.LayoutBatchBar(gtx, wt) }),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			size := gtx.Constraints.Max
			v.wide = size.X >= gtx.Dp(prSideFrom)
			column := gtx.Dp(prColumn)
			sideSpace := gtx.Dp(prSideWidth + theme.Pad*3)
			v.read.Laid(gtx, len(blocks))
			dims := kit.LayoutList(gtx, &v.List.List, len(blocks), func(gtx layout.Context, i int) layout.Dimensions {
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
						kit.FillRectAt(gtx, image.Rect(x, -gap, x+gtx.Dp(1), 0), theme.BorderLight)
					}
					if i == current {
						u.ShipMdExpectCurrent(v.currentInBlock())
					}
					d := blocks[i](gtx)
					u.ShipMdExpectCurrent(-1)
					if i == current {
						u.outlineCurrent(gtx, d.Size)
						kit.SemanticArea(gtx, fmt.Sprintf("pr-find-current:%d", i))
					}
					return d
				})
			})
			v.layoutFind(u, gtx, size)
			return dims
		}),
	)
}

func (v *PrTabView) failedRead(u *ShipView, gtx layout.Context, wt core.Worktree, number int, err string) layout.Dimensions {
	if v.reread.Clicked(gtx) {
		u.Sink().Push(core.RefreshPRs{WorktreeID: wt.ID})
	}
	return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(520))
		return u.Area("pr-tab:failed", func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(u.Label(theme.FontUIBold, theme.TextSize, theme.Text, "Could not read "+u.WordsOf(wt.ID).PR+" "+u.WordsOf(wt.ID).Ref(number)).Layout),
				kit.Vspace(theme.PadSmall),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					l := u.Label(theme.FontUI, theme.TextSize, theme.TextDim, err)
					l.MaxLines = 4
					return l.Layout(gtx)
				}),
				kit.Vspace(theme.Pad),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.Button(gtx, &v.reread, "pr-tab:retry", "Retry", true)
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

func (v *mergeBox) mergeMethod(info forge.RepoInfo) string {
	return mergeMethodOf(info, v.chosen)
}

func mergeMethodOf(info forge.RepoInfo, chosen string) string {
	allowed := allowedMethods(info)
	for _, m := range allowed {
		if m == chosen {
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

func allowedMethods(info forge.RepoInfo) []string {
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

func StackBelow(d forge.Detail) int {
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

func (v *PrTabView) readAge(u *ShipView, gtx layout.Context, wt core.Worktree, d forge.Detail) layout.Dimensions {
	return readAgeOf(u, gtx, &v.reread, "pr-tab:read:", u.Pulls().PRDetailRead(wt.ID, d.PR.Number))
}

func readAgeOf(u *ShipView, gtx layout.Context, reread *widget.Clickable, id string, read forge.DetailRead) layout.Dimensions {
	text, warn := ReadAgeText(gtx.Now, read)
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
		return u.Ringed(gtx, reread, kit.ButtonRadius(gtx)/2, func(gtx layout.Context) layout.Dimensions { return readAgeFace(u, gtx, reread, id+state, colour, text) })
	})
}

func readAgeFace(u *ShipView, gtx layout.Context, reread *widget.Clickable, id string, colour color.NRGBA, text string) layout.Dimensions {
	return reread.Layout(gtx, kit.LabelledBox(id, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return kit.SmallIconColour(gtx, u.Icons().Refresh, theme.IconInline, colour)
			}),
			kit.Hspace(theme.PadSmall),
			layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, colour, text).Layout),
		)
	}))
}

func (v *PrTabView) handle(u *ShipView, gtx layout.Context, wt core.Worktree, d forge.Detail, info forge.RepoInfo) {
	n := d.PR.Number
	key := u.State().PRKeyOf(wt.ID, n)
	box := v.CommentBoxOf(key)
	if _, done, ok := box.run.Poll(u.RunHost(), gtx); done && ok && box.run.Holds(box.Editor.Text()) {
		box.Editor.SetText("")
	}
	posted, _ := uiview.SubmitChord(gtx, &box.Editor)
	if (box.post.Clicked(gtx) || posted) && !box.run.Running() {
		if body := strings.TrimSpace(box.Editor.Text()); body != "" {
			box.closing = false
			box.run.Start(u.RunHost(), gtx, core.PRAction{WorktreeID: wt.ID, Number: n, Kind: core.PRComment, Body: body, Files: box.preview.FilesIn(body)})
		}
	}
	if box.close.Clicked(gtx) && !box.run.Running() {
		if act, ok := closeAction(wt, d, box); ok && closeAllowed(d, u.WordsOf(wt.ID)) == "" {
			u.ShareClick(closeKey(act))
			box.closing = true
			box.run.Start(u.RunHost(), gtx, act)
		}
	}
	box.Editor.ReadOnly = box.run.Running()
	for k, b := range v.Comments {
		if k != key && b.Editor.Len() == 0 && !b.run.Running() {
			delete(v.Comments, k)
		}
	}
	if v.ready.Clicked(gtx) && !u.CommandBusy(core.PRAction{WorktreeID: wt.ID, Number: n, Kind: core.PRReady}) {
		u.Sink().Push(core.PRAction{WorktreeID: wt.ID, Number: n, Kind: core.PRReady})
	}
	if v.web.Clicked(gtx) {
		u.ShareClick(keymap.OpenOnGitHub)
		u.Pulls().OpenURL(d.PR.URL)
	}
	if v.reread.Clicked(gtx) {
		u.Sink().Push(core.RefreshPRs{WorktreeID: wt.ID})
	}
	if v.commitsTab.Clicked(gtx) {
		v.scrollCommits = true
		u.JumpIn(core.PRFocusCommits)
	}
	if v.checksTab.Clicked(gtx) {
		v.scrollChecks = true
		u.JumpIn(core.PRFocusChecks)
	}
	if v.merge.Clicked(gtx) && forge.StandingWith(d, u.WordsOf(wt.ID)).CanMerge && !u.CommandBusy(core.PRAction{WorktreeID: wt.ID, Number: n, Kind: core.PRMerge}) {
		v.stepOf(key).start(false, d)
		v.scrollChecks = true
	}
	if st, ok := v.steps[key]; ok && st.run.Active {
		if _, done, ok := st.run.Poll(u.RunHost(), gtx); done && ok {
			delete(v.steps, key)
		}
	}
	for id, w := range v.Threads {
		if w.seen < v.frame-120 && !w.drafting() {
			delete(v.Threads, id)
		}
	}
}

func (v *PrTabView) header(u *ShipView, gtx layout.Context, wt core.Worktree, d forge.Detail) layout.Dimensions {
	pr := d.PR
	w := u.WordsOf(wt.ID)
	if v.files.Clicked(gtx) {
		u.showPRFiles(gtx, wt)
	}
	v.conversation.Clicked(gtx)
	word := PrStateWord(pr)
	state, stateColour := strings.ToUpper(word[:1])+word[1:], PrColour(pr)
	edit := v.EditOf(u.State().PRKeyOf(wt.ID, pr.Number))
	lines := v.linesIn(u, wt, d)
	return layout.Inset{Top: theme.Pad * 2, Bottom: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if edit.on {
					return v.titleFields(u, gtx, wt, d, edit)
				}
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						var edit layout.Widget
						if pr.Open() {
							edit = func(gtx layout.Context) layout.Dimensions { return v.editButton(u, gtx, wt, d) }
						}
						dims := titleWithEdit(u, gtx, fmt.Sprintf("pr-tab:%d", pr.Number), pr.Title+"  "+w.Ref(pr.Number), edit)
						dims.Size.X = gtx.Constraints.Max.X
						return dims
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions { return v.readAge(u, gtx, wt, d) }),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.ActionTip(gtx, "pr-tab:open-on-github", openOnTitle(w), keymap.OpenOnGitHub, kit.TipBelowEnd, func(gtx layout.Context) layout.Dimensions {
							return u.IconButton(gtx, u.For(&v.web, keymap.OpenOnGitHub), "pr-tab:open-on-github", u.Icons().OpenExternal, false, 26)
						})
					}),
				)
			}),
			kit.Vspace(theme.Pad),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				files := 0
				if ch, ok := u.Pulls().PRChanges(wt.ID, pr.Number); ok {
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
						return u.SegmentedTips(gtx, kit.ButtonSmall, "pr-tab:nav", []*widget.Clickable{&v.conversation, &v.commitsTab, &v.checksTab, &v.files}, labels, []string{"conversation", "commits", "checks", "files"}, prNavTips(d, files), 0)
					}),
					layout.Flexed(1, layout.Spacer{}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions { return v.sendHead(u, gtx, wt, d) }),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.SubmitReviewButton(gtx, &v.submit, "btn:submit-review", wt.ID, d)
					}),
				)
			}),
			kit.Vspace(theme.Pad),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				sentence := func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.Area("pr-tab:state:"+strings.ToLower(state), func(gtx layout.Context) layout.Dimensions {
								return u.Pill(gtx, stateColour, theme.TextOnAccent, state)
							})(gtx)
						}),
						kit.Hspace(theme.Pad),
						layout.Rigid(u.Label(theme.FontUI, theme.TextSize, theme.TextDim, PrMergeWords(pr.Author, d.Viewer, len(d.Commits))).Layout),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if edit.on {
								return v.basePicker(u, gtx, edit)
							}
							return u.Label(theme.FontMono, theme.TextSizeSmall, theme.Accent, pr.BaseRef).Layout(gtx)
						}),
						layout.Rigid(u.Label(theme.FontUI, theme.TextSize, theme.TextDim, " from ").Layout),
						layout.Rigid(u.Label(theme.FontMono, theme.TextSizeSmall, theme.Accent, pr.HeadRef).Layout),
					)
				}
				size := func(gtx layout.Context) layout.Dimensions {
					if lines {
						return v.lines.Head(u, gtx, v.in)
					}
					return u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "+"+Thousands(pr.Additions)+" −"+Thousands(pr.Deletions)+" · "+kit.Plural(pr.ChangedFiles, "file", "files")).Layout(gtx)
				}
				return linesLine(gtx, sentence, size)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if !edit.on {
					return layout.Dimensions{}
				}
				return v.baseLine(u, gtx, wt, d, edit)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if v.wide {
					return layout.Dimensions{}
				}
				return layout.Inset{Top: theme.PadSmall}.Layout(gtx, u.Area("pr-side-line", func(gtx layout.Context) layout.Dimensions {
					l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, prSideText(d))
					l.MaxLines = 3
					return l.Layout(gtx)
				}))
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if !lines {
					return layout.Dimensions{}
				}
				return v.lines.under(u, gtx, linesAbove, v.in)
			}),
		)
	})
}

func (v *PrTabView) linesIn(u *ShipView, wt core.Worktree, d forge.Detail) bool {
	if v.noLines || u.Pulls() == nil {
		return false
	}
	wtID, n, title := wt.ID, d.PR.Number, d.PR.Title
	ch, read := u.Pulls().PRChanges(wtID, n)
	ins, _ := u.Pulls().PRInsights(wtID, n)
	in := u.linesIn("pr-lines", wt, uiview.FileSource{Number: n})
	in.Files, in.Scores, in.Read, in.Count = ch.Files, ins.Scores, read, d.PR.ChangedFiles
	in.Size = LinesSize{Added: d.PR.Additions, Deleted: d.PR.Deletions, Files: d.PR.ChangedFiles}
	in.Counted = d.PR.ChangedFiles == 0 && read && len(ch.Files) > 0
	in.Of = LinesOf{Worktree: wtID, Number: n}
	if !read {
		w := u.WordsOf(wtID)
		in.Load = kit.Load{What: "git is fetching the " + w.PR + " from " + w.Site, Op: "load/pr-files"}
		in.Err = u.Pulls().PRChangesError(wtID, n)
		in.Retry = func() { u.Sink().Push(core.RefreshPRs{WorktreeID: wtID, Number: n}) }
	}
	in.Open = func(gtx layout.Context, dir string) { u.showPRFilesUnder(gtx, wtID, n, title, dir) }
	v.in = in
	return true
}

func (v *PrTabView) card(u *ShipView, gtx layout.Context, wt core.Worktree, id, author, verb, body, when string) layout.Dimensions {
	return v.cardWith(u, gtx, wt, id, author, verb, body, when, "")
}

func (v *PrTabView) cardWith(u *ShipView, gtx layout.Context, wt core.Worktree, id, author, verb, body, when, sentID string) layout.Dimensions {
	return prCard(u, gtx, id, author, verb, body, when, sentID, func(link string) { u.OpenLink(wt, link) })
}

func prCard(u *ShipView, gtx layout.Context, id, author, verb, body, when, sentID string, open func(link string)) layout.Dimensions {
	return prCardWith(u, gtx, id, author, verb, body, when, sentID, open, nil)
}

func prCardWith(u *ShipView, gtx layout.Context, id, author, verb, body, when, sentID string, open func(link string), act layout.Widget) layout.Dimensions {
	return u.BoxPadded(gtx, theme.BorderLight, theme.Surface, prCardPad, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.Byline(gtx, author, AvatarHead, u.Label(theme.FontUIBold, theme.TextSize, theme.Text, author).Layout)
					}),
					kit.Hspace(theme.PadSmall),
					layout.Rigid(u.Label(theme.FontUI, theme.TextSize, theme.TextDim, verb).Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if sentID == "" {
							return layout.Dimensions{}
						}
						return layout.Inset{Left: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return u.JustSent(gtx, sentID)
						})
					}),
					layout.Flexed(1, layout.Spacer{}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if act == nil {
							return layout.Dimensions{}
						}
						return layout.Inset{Right: theme.Pad}.Layout(gtx, act)
					}),
					layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, when).Layout),
				)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if body == "" {
					return layout.Dimensions{}
				}
				return layout.Inset{Top: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.Markdown(gtx, id, body, open)
				})
			}),
		)
	})
}

func (v *PrTabView) line(u *ShipView, gtx layout.Context, ic *widget.Icon, c color.NRGBA, id string, parts ...layout.FlexChild) layout.Dimensions {
	children := []layout.FlexChild{
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.ChecksIcon(gtx, ic, theme.IconInline, c)
		}),
		kit.Hspace(theme.Pad),
	}
	children = append(children, parts...)
	return layout.Inset{Left: theme.Pad, Top: 2, Bottom: 2}.Layout(gtx, u.Area(id, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
	}))
}

func (v *PrTabView) commitLine(u *ShipView, gtx layout.Context, link *widget.Clickable, ic *widget.Icon, colour color.NRGBA, c forge.Commit, when string) layout.Dimensions {
	return link.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return v.line(u, gtx, ic, colour, "pr-commit:"+c.Short,
			layout.Rigid(u.Label(theme.FontMono, theme.TextSizeSmall, theme.Accent, c.Short).Layout),
			kit.Hspace(theme.Pad),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				l := u.Label(theme.FontUI, theme.TextSize, theme.Text, c.Headline)
				l.MaxLines = 1
				return l.Layout(gtx)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.Tipped(gtx, "tip:commit-date:"+c.OID, c.Date.Local().Format("Mon Jan 2 2006, 15:04:05"), u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, c.Author+" · "+when).Layout)
			}),
		)
	})
}

func (v *PrTabView) item(u *ShipView, gtx layout.Context, wt core.Worktree, d forge.Detail, it prItem) layout.Dimensions {
	when := ""
	if !it.at.IsZero() {
		when = uiview.Ago(gtx.Now, it.at)
	}
	faint := func(s string) layout.FlexChild {
		return layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, s).Layout)
	}
	switch {
	case it.commit != nil:
		c := it.commit
		ic, colour := u.checksGlyph(c.Checks)
		if ic == nil {
			ic, colour = u.Icons().Commit, theme.TextDim
		}
		link := v.link("commit:" + c.OID)
		if link.Clicked(gtx) {
			u.Sink().Push(core.SetCommitScope{WorktreeID: wt.ID, Scope: core.CommitScope{From: c.OID + "^", To: c.OID, Count: 1}})
			u.showPRFiles(gtx, wt)
		}
		row := func(gtx layout.Context) layout.Dimensions {
			return u.RingedRow(gtx, link, false, func(gtx layout.Context) layout.Dimensions { return v.commitLine(u, gtx, link, ic, colour, *c, when) })
		}
		src := uiview.FileSource{Number: v.number}
		commits, idx := u.ReviewCommitAt(wt, src, c.OID)
		items := u.CommitMenuItems(gtx, wt, src, commits, idx)
		if items == nil {
			items = []menus.MenuItem{{Id: "commit-copy-sha", Label: "Copy SHA", Hint: u.Hint(keymap.EditCopy), Of: keymap.EditCopy, Action: func() { uiview.CopyText(gtx, c.OID) }}}
		}
		return v.commitMenu(c.OID).Layout(u.MenusOf(), gtx, row, items)
	case it.review != nil:
		r := it.review
		verb, ic, colour := "reviewed", u.Icons().Eye, theme.TextDim
		switch r.State {
		case "APPROVED":
			verb, ic, colour = "approved these changes", u.Icons().CheckOK, theme.PROpen
		case "CHANGES_REQUESTED":
			verb, ic, colour = "requested changes", u.Icons().CheckFail, theme.PRClosed
		case "DISMISSED":
			verb = "left a review (dismissed)"
		}
		if strings.TrimSpace(r.Body) == "" {
			return v.line(u, gtx, ic, colour, "pr-review:"+r.ID,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.Byline(gtx, r.Author, AvatarHead, u.Label(theme.FontUIBold, theme.TextSize, theme.Text, r.Author).Layout)
				}),
				kit.Hspace(theme.PadSmall),
				layout.Rigid(u.Label(theme.FontUI, theme.TextSize, theme.TextDim, verb).Layout),
				layout.Flexed(1, layout.Spacer{}.Layout),
				faint(when),
			)
		}
		return u.Area("pr-review:"+r.ID, func(gtx layout.Context) layout.Dimensions {
			return v.card(u, gtx, wt, "review:"+r.ID, r.Author, verb, r.Body, when)
		})(gtx)
	case it.thread != nil:
		return u.LayoutGitHubThread(gtx, wt, d, *it.thread, false)
	case it.event != nil:
		e := it.event
		if e.Kind == "IssueComment" {
			sent := ""
			if e.Sent {
				sent = "pr-comment-sent"
			}
			return v.cardWith(u, gtx, wt, fmt.Sprintf("comment:%s:%d", e.Actor, e.At.Unix()), e.Actor, "commented", e.Body, when, sent)
		}
		text := eventTextIn(*e, u.WordsOf(wt.ID))
		if text == "" {
			return layout.Dimensions{}
		}
		return v.line(u, gtx, u.Icons().History, theme.TextFaint, "pr-event:"+e.Kind,
			layout.Rigid(u.Label(theme.FontUIBold, theme.TextSizeSmall, theme.TextDim, e.Actor).Layout),
			kit.Hspace(theme.PadSmall),
			layout.Flexed(1, u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, text).Layout),
			faint(when),
		)
	}
	return layout.Dimensions{}
}

func eventTextIn(e forge.Event, w forge.Words) string {
	this := "this " + w.PR
	switch e.Kind {
	case "ReviewRequestedEvent":
		return "requested a review from " + e.Detail
	case "MergedEvent":
		return "merged " + this
	case "HeadRefForcePushedEvent":
		return "force-pushed the branch"
	case "ReadyForReviewEvent":
		return "marked " + this + " as ready for review"
	case "ConvertToDraftEvent":
		return "marked " + this + " as draft"
	case "LabeledEvent":
		return "added the label " + e.Detail
	case "ClosedEvent":
		return "closed " + this
	case "ReopenedEvent":
		return "reopened " + this
	case "BaseRefChangedEvent":
		return "changed the base branch: " + e.Detail
	case "RenamedTitleEvent":
		return "changed the title: " + e.Detail
	case "AddedToStackEvent":
		return "added " + this + " to a stack"
	case "RemovedFromStackEvent":
		return "removed " + this + " from its stack"
	}
	return ""
}

func (u *ShipView) LayoutGitHubThread(gtx layout.Context, wt core.Worktree, d forge.Detail, t forge.Thread, inDiff bool) layout.Dimensions {
	v := &u.PrTab
	w := v.ThreadWidgets(t.ID)
	n := d.PR.Number
	collapsed := w.folds.Folded(t.Resolved)
	if w.fold.Clicked(gtx) {
		collapsed = w.folds.Toggle()
	}
	body := strings.TrimSpace(w.Reply.Text())
	if _, done, ok := w.run.Poll(u.RunHost(), gtx); done && ok && w.run.Holds(w.Reply.Text()) {
		w.Reply.SetText("")
	}
	replying := w.run.Running()
	reply := func(pending bool) {
		if body == "" || replying {
			return
		}
		w.runPending = pending
		w.run.Start(u.RunHost(), gtx, core.PRAction{WorktreeID: wt.ID, Number: n, Kind: core.PRReply, ThreadID: t.ID, Body: body, Pending: pending, Files: w.preview.FilesIn(body)})
		replying = true
	}
	pending := d.PendingReview != ""
	replied, _ := uiview.SubmitChord(gtx, &w.Reply)
	if w.send.Clicked(gtx) || replied && !pending {
		reply(false)
	}
	if w.review.Clicked(gtx) || replied && pending {
		reply(true)
	}
	w.Reply.ReadOnly = replying
	resolveCmd := core.PRAction{WorktreeID: wt.ID, Number: n, Kind: core.PRResolve, ThreadID: t.ID, Resolved: !t.Resolved}
	unresolveCmd := core.PRAction{WorktreeID: wt.ID, Number: n, Kind: core.PRResolve, ThreadID: t.ID, Resolved: t.Resolved}
	resolving := u.CommandBusy(resolveCmd) || u.CommandBusy(unresolveCmd)
	resolveSince := u.CommandSince(resolveCmd)
	if resolveSince.IsZero() {
		resolveSince = u.CommandSince(unresolveCmd)
	}
	if w.resolve.Clicked(gtx) && !resolving {
		u.Sink().Push(resolveCmd)
	}
	if w.web.Clicked(gtx) {
		u.Pulls().OpenURL(t.URL)
	}
	if w.viewDiff.Clicked(gtx) {
		u.Sink().Push(core.NoteNavAnchor{Anchor: core.ID(t.ID)})
		u.Sink().Push(core.SelectPRFile{WorktreeID: wt.ID, Path: t.Path, Open: true})
	}
	head := threadPlace(t)
	site := u.WordsOf(wt.ID).Site
	if inDiff {
		head = site + " · " + strings.TrimPrefix(head, t.Path+" · ")
	}
	key := u.State().PRKeyOf(wt.ID, n)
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
	forward := func(target uiview.ReviewTarget, mode core.SendMode) {
		u.sendGitHubThread(wt, d, t, strings.TrimSpace(w.Note.Text()), target, mode)
		w.Note.SetText("")
	}
	batched := u.gitHubThreadInBatch(wt, t)
	noted, now := uiview.SubmitChord(gtx, &w.Note)
	if (w.batch.Clicked(gtx) || noted && !now) && !batched {
		forward(uiview.ReviewTarget{}, core.AddToBatch)
	}
	target := u.TargetFor(wt, t.Path)
	if (w.sendTo.Clicked(gtx) || noted && now) && !toGitHub {
		forward(target, u.SendMode())
	}
	inset := layout.Inset{Top: theme.PadSmall, Bottom: theme.PadSmall}
	if inDiff {
		inset = layout.Inset{Left: theme.DiffLineNoWidth + theme.DiffGutterWidth + theme.Pad, Right: theme.Pad * 3, Top: theme.PadSmall, Bottom: theme.PadSmall}
	}
	id := t.ID
	var load kit.Load
	switch site := u.WordsOf(wt.ID).Site; {
	case replying:
		load = kit.Load{What: site + " is posting the reply", Op: "pr/reply", Since: w.run.Since()}
	case resolving:
		load = kit.Load{What: site + " is resolving or unresolving the thread", Op: "pr/resolve", Since: resolveSince}
	}
	return u.UnderLoad(gtx, "gh-thread-wait:"+t.ID, load, layout.Inset{}, func(gtx layout.Context) layout.Dimensions {
		return inset.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return u.Box(gtx, theme.BorderLight, theme.Surface, func(gtx layout.Context) layout.Dimensions {
				return u.Area("gh-thread:"+id, func(gtx layout.Context) layout.Dimensions {
					children := u.threadHead(w, t, head, site, collapsed, !inDiff)
					if !collapsed {
						children = append(children, u.threadComments(t)...)
						children = append(children,
							layout.Rigid(kit.Hline(theme.Border)),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return layout.UniformInset(theme.Pad).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
									field := func(ed *widget.Editor, label, hint string) layout.Widget {
										return func(gtx layout.Context) layout.Dimensions {
											gtx.Constraints.Max.Y = gtx.Dp(120)
											return u.AreaWell(gtx, theme.BorderLight, func(gtx layout.Context) layout.Dimensions {
												u.TextField(ed, uiview.AreaPane)
												es := u.Editor(ed, hint)
												es.Font, es.TextSize, es.Color, es.HintColor, es.SelectionColor = theme.FontUI, theme.TextSize, theme.Text, theme.TextFaint, theme.TextSelection
												return u.Area(label+id, es.Layout)(gtx)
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
												return u.BusyButton(gtx, &w.resolve, "gh-thread-resolve:"+id, resolveLabel, false, resolving)
											}),
											kit.Hspace(theme.PadSmall),
										)
										if pending {
											buttons = append(buttons,
												layout.Rigid(func(gtx layout.Context) layout.Dimensions {
													return u.Tipped(gtx, "tip:gh-reply:"+id, "Posts to "+site+" now", func(gtx layout.Context) layout.Dimensions {
														return u.BusyButton(gtx, &w.send, "gh-thread-reply:"+id, "Add single comment", false, replying && !w.runPending)
													})
												}),
												kit.Hspace(theme.PadSmall),
												layout.Rigid(func(gtx layout.Context) layout.Dimensions {
													return u.TipWith(gtx, "tip:gh-review:"+id, "Only you see it until you submit the review", uiview.SubmitHint(), kit.TipAbove, func(gtx layout.Context) layout.Dimensions {
														return u.BusyButton(gtx, &w.review, "gh-thread-review:"+id, "Add review comment", true, replying && w.runPending)
													})
												}),
											)
										} else {
											buttons = append(buttons, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
												return u.TipWith(gtx, "tip:gh-reply:"+id, "Posts to "+site+" now", uiview.SubmitHint(), kit.TipAbove, func(gtx layout.Context) layout.Dimensions {
													return u.BusyButton(gtx, &w.send, "gh-thread-reply:"+id, "Reply", true, replying)
												})
											}))
										}
									} else {
										buttons = append(buttons,
											layout.Rigid(func(gtx layout.Context) layout.Dimensions {
												w.sendMenu.Width = uiview.SendMenuWidth
												return u.SplitButton(gtx, &w.sendTo, &w.sendArrow, &w.sendMenu, "gh-thread-send-to-agent:"+id, u.TargetLead(target), u.SendLabel(target), u.SendNowItems(gtx, wt, target, u.ChooseTarget(wt)))
											}),
											kit.Hspace(theme.PadSmall),
											layout.Rigid(func(gtx layout.Context) layout.Dimensions {
												if batched {
													return u.DisabledButton(gtx, "gh-thread-add-to-batch:"+id, "In Batch", "This reply is in the batch already: it goes with the batch")
												}
												label := "Add to Batch"
												if n := u.State().BatchCount(wt.ID); n > 0 {
													label = "Add to Batch · " + kit.Plural(n, "note", "notes")
												}
												return u.TipWith(gtx, "tip:gh-batch:"+id, "Add to Batch", uiview.SubmitHint()+" · "+sendNowHint()+" sends now", kit.TipAbove, func(gtx layout.Context) layout.Dimensions {
													return u.Button(gtx, &w.batch, "gh-thread-add-to-batch:"+id, label, true)
												})
											}),
										)
									}
									return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
										layout.Rigid(func(gtx layout.Context) layout.Dimensions {
											return u.threadDestination(gtx, w, id, site, toGitHub)
										}),
										kit.Vspace(theme.PadSmall),
										layout.Rigid(func(gtx layout.Context) layout.Dimensions {
											if !toGitHub {
												return field(&w.Note, "field:gh-note:", "What should the agent do about this?")(gtx)
											}
											u.GithubPaste(gtx, &w.Reply, &w.preview)
											return u.WriteOrPreview(gtx, "gh-reply:"+id, &w.preview, w.Reply.Text(), field(&w.Reply, "field:gh-reply:", replyHintOn(t, d.Viewer, site)), u.LinksIn(wt))
										}),
										kit.Vspace(theme.PadSmall),
										layout.Rigid(func(gtx layout.Context) layout.Dimensions {
											lead := layout.Flexed(1, layout.Spacer{}.Layout)
											if toGitHub {
												lead = layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
													return u.Refusal(gtx, "gh-reply:"+id, &w.run)
												})
											}
											row := append([]layout.FlexChild{lead, kit.Hspace(theme.Pad)}, buttons...)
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
	})
}

func (u *ShipView) threadHead(w *ghThreadWidgets, t forge.Thread, head, site string, collapsed, viewDiff bool) []layout.FlexChild {
	id := t.ID
	return []layout.FlexChild{
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return kit.Hbar(gtx, 26, theme.SurfaceRaised, func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: theme.Pad, Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							ic := u.Icons().Expanded
							if collapsed {
								ic = u.Icons().Collapsed
							}
							return u.Ringed(gtx, &w.fold, kit.ButtonRadius(gtx)/2, func(gtx layout.Context) layout.Dimensions {
								return w.fold.Layout(gtx, kit.Labelled("gh-thread-fold:"+id, func(gtx layout.Context) layout.Dimensions {
									return uiview.SmallIcon(gtx, ic, theme.IconChevron)
								}))
							})
						}),
						kit.Hspace(theme.PadSmall),
						layout.Flexed(1, u.Label(theme.FontMono, theme.TextSizeSmall, theme.TextDim, head).Layout),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if !viewDiff {
								return layout.Dimensions{}
							}
							return layout.Inset{Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								return u.Link(gtx, &w.viewDiff, "gh-thread-view-diff:"+id, "View in diff")
							})
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.Link(gtx, &w.web, "gh-thread-web:"+id, site+" ↗")
						}),
					)
				})
			})
		}),
	}
}

func (u *ShipView) threadComments(t forge.Thread) []layout.FlexChild {
	var children []layout.FlexChild
	for i, c := range t.Comments {
		cm := core.Comment{Author: c.Author, Body: c.Body, At: c.Created}
		chip, sent := "", ""
		if c.Pending {
			chip = "comment-pending:" + c.ID
		}
		if c.Sent {
			sent = fmt.Sprintf("comment-sent:%s:%d", t.ID, i)
		}
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			side := AvatarHead
			if i > 0 {
				side = AvatarReply
			}
			return u.LayoutCommentAs(gtx, cm, i > 0, chip, sent, side)
		}))
	}
	return children
}

func threadPlace(t forge.Thread) string {
	lines := fmt.Sprintf("line %d", t.Line)
	if t.StartLine > 0 && t.StartLine < t.Line {
		lines = fmt.Sprintf("lines %d–%d", t.StartLine, t.Line)
	}
	head := t.Path + " · " + lines
	if t.Outdated {
		head += " · outdated"
	}
	if t.Resolved {
		head += " · resolved"
	}
	return head
}

func (u *ShipView) threadDestination(gtx layout.Context, w *ghThreadWidgets, id, site string, toGitHub bool) layout.Dimensions {
	look := uiview.SegSmall
	height := u.SegHeight(gtx, look)
	segment := func(i int, side, label string, on bool) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			c, sid := &w.dest[i], "gh-thread-dest:"+id+":"+side
			return u.RingedInside(gtx, c, gtx.Dp(look.SegR), func(gtx layout.Context) layout.Dimensions {
				return c.Layout(gtx, kit.LabelledBox(sid, func(gtx layout.Context) layout.Dimensions {
					semantic.SelectedOp(on).Add(gtx.Ops)
					ink, face := theme.TextDim, theme.FontUI
					if on {
						ink, face = theme.Text, theme.FontUIBold
					}
					return layout.Background{}.Layout(gtx,
						func(gtx layout.Context) layout.Dimensions {
							return u.SegFace(gtx, look, on, u.Held(c, sid), c.Hovered())
						},
						func(gtx layout.Context) layout.Dimensions {
							return layout.Inset{Left: look.PadX, Right: look.PadX}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								gtx.Constraints.Min = image.Pt(0, height)
								return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
									return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
										layout.Rigid(func(gtx layout.Context) layout.Dimensions {
											if side != "github" || !uiview.HasHostMark(site) {
												return layout.Dimensions{}
											}
											return layout.Inset{Right: 5}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
												return u.HostMark(gtx, site, theme.IconInline, ink)
											})
										}),
										layout.Rigid(u.Label(face, look.Text, ink, label).Layout),
									)
								})
							})
						},
					)
				}))
			})
		})
	}
	means := "stays on this Mac"
	if toGitHub {
		means = "public, at once"
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.SegTrackOf(gtx, look, "gh-thread-dest:"+id, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					segment(0, "github", "Reply on "+site, toGitHub),
					segment(1, "agent", "Note for the agent", !toGitHub),
				)
			})
		}),
		kit.Hspace(theme.Pad),
		layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, means).Layout),
	)
}

func replyHintOn(t forge.Thread, viewer, site string) string {
	for i := len(t.Comments) - 1; i >= 0; i-- {
		if a := t.Comments[i].Author; a != "" && a != viewer {
			return "Reply to " + a
		}
	}
	return "Reply on " + site
}

func (u *ShipView) gitHubThreadInBatch(wt core.Worktree, t forge.Thread) bool {
	for _, b := range u.State().Batch(wt.ID) {
		if b.Source == core.SourceGitHub && b.URL == t.URL {
			return true
		}
	}
	return false
}

func (u *ShipView) sendGitHubThread(wt core.Worktree, d forge.Detail, t forge.Thread, note string, target uiview.ReviewTarget, mode core.SendMode) {
	side := core.SideNew
	if t.Side == "LEFT" {
		side = core.SideOld
	}
	start := t.StartLine
	if start == 0 || start > t.Line {
		start = t.Line
	}
	var quote []string
	if diff, ok := u.Pulls().PRDiff(wt.ID, d.PR.Number, t.Path); ok {
		quote = uiview.QuoteLines(diff, side, start, t.Line)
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
		cmd.AgentID, cmd.NewAgent = target.Agent, target.NewAgent
		if target.NewAgent {
			cmd.AgentID = ""
		}
	}
	u.Sink().Push(cmd)
	if mode != core.AddToBatch {
		u.PickTarget(wt.ID, target)
	}
}

func stackNeedsRebase(st *forge.Stack) bool {
	for _, e := range st.Entries {
		if e.State == "OPEN" && (e.MergeState == "BEHIND" || e.MergeState == "DIRTY") {
			return true
		}
	}
	return false
}

func (v *PrTabView) stack(u *ShipView, gtx layout.Context, wt core.Worktree, d forge.Detail) layout.Dimensions {
	st := d.Stack
	needsRebase := stackNeedsRebase(st)
	h := u.HostOf(wt.ID)
	w := h.Words
	writes, why := h.Can(forge.CanStackWrites)
	rebases, rebaseWhy := writes, why
	if fr, ok := u.FreshnessOf(wt.ID); ok && fr.StackWhy != "" && writes {
		rebases, rebaseWhy = false, fr.StackWhy
	}
	if v.rebase.Clicked(gtx) && rebases {
		u.OpenConfirm(uiview.ConfirmSpec{
			Title:   "Rebase the stack?",
			Message: fmt.Sprintf("Replays the %d %s onto %s and force-pushes them with a lease. Worktrees on these branches must be clean; a conflict stops it before anything moves.", len(st.Entries), w.PRs, st.Base),
			Action:  "Rebase and Push",
			Cmd:     core.PRAction{WorktreeID: wt.ID, Number: d.PR.Number, Kind: core.PRRebaseStack},
		})
	}
	if v.unstack.Clicked(gtx) && writes {
		open := 0
		for _, e := range st.Entries {
			if e.State != "MERGED" {
				open++
			}
		}
		u.OpenConfirm(uiview.ConfirmSpec{
			Title:   fmt.Sprintf("Unstack all %s?", kit.Plural(open, "open "+w.PR, "open "+w.PRs)),
			Message: "Each keeps its base branch. Merged ones stay.",
			Action:  "Unstack",
			Cmd:     core.PRAction{WorktreeID: wt.ID, Number: d.PR.Number, Kind: core.PRUnstack},
			Plain:   true,
		})
	}
	return u.Box(gtx, theme.BorderLight, theme.Surface, func(gtx layout.Context) layout.Dimensions {
		children := []layout.FlexChild{
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, u.Label(theme.FontUIBold, theme.TextSize, theme.Text, fmt.Sprintf("Stack of %d %s on %s", len(st.Entries), w.PRs, st.Base)).Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						switch {
						case !needsRebase:
							return u.Area("stack:linear", u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Up to date").Layout)(gtx)
						case !rebases:
							return u.DisabledButton(gtx, "btn:stack-rebase", "Rebase Stack…", rebaseWhy)
						}
						return u.Button(gtx, &v.rebase, "btn:stack-rebase", "Rebase Stack…", false)
					}),
					kit.Hspace(theme.Pad),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if !writes {
							return u.DisabledButton(gtx, "btn:stack-unstack", "Unstack…", why)
						}
						return u.BusyLink(gtx, &v.unstack, "btn:stack-unstack", "Unstack…", u.CommandBusy(core.PRAction{WorktreeID: wt.ID, Number: d.PR.Number, Kind: core.PRUnstack}))
					}),
				)
			}),
			kit.Vspace(theme.PadSmall),
		}
		for i := len(st.Entries) - 1; i >= 0; i-- {
			e := st.Entries[i]
			current := e.Number == d.PR.Number
			c := v.link(fmt.Sprintf("stack:%d", e.Number))
			if c.Clicked(gtx) && !current {
				u.Sink().Push(core.OpenPR{WorktreeID: wt.ID, Number: e.Number, Title: e.Title})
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
				return c.Layout(gtx, kit.Labelled(fmt.Sprintf("stack-entry:%d", e.Number), func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Top: 2, Bottom: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(u.Label(theme.FontMono, theme.TextSizeSmall, theme.TextFaint, fmt.Sprintf("%d", e.Position)).Layout),
							kit.Hspace(theme.Pad),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return kit.SmallIconColour(gtx, u.Icons().Pr, theme.IconInline, colour)
							}),
							kit.Hspace(theme.PadSmall),
							layout.Rigid(u.Label(font, theme.TextSize, text, w.Ref(e.Number)+" "+e.Title).Layout),
							layout.Flexed(1, layout.Spacer{}.Layout),
							layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, strings.ToLower(e.State)).Layout),
						)
					})
				}))
			}))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	})
}

func (v *mergeBox) afterMerge(u *ShipView, gtx layout.Context, d forge.Detail, w forge.Words) layout.Dimensions {
	if d.MergeOID == "" {
		return layout.Dimensions{}
	}
	base := d.PR.BaseRef
	if base == "" {
		base = "the base branch"
	}
	t := forge.TallyOf(d.MergeChecks)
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
		kit.Vspace(theme.Pad),
		layout.Rigid(kit.Hline(theme.BorderLight)),
		kit.Vspace(theme.Pad),
		layout.Rigid(u.Area("pr-after-merge:"+state, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
				layout.Rigid(u.Label(theme.FontUIBold, theme.TextSize, colour, "On "+base+" after the merge").Layout),
				kit.Hspace(theme.Pad),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					if len(d.MergeChecks) == 0 {
						return u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, "no checks have started").Layout(gtx)
					}
					return u.tallyOn(gtx, "pr-merge-checks:summary", t, 0, 0, w.Site)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if !quiet || len(d.MergeChecks) == 0 {
						return layout.Dimensions{}
					}
					text := "Show ▸"
					if v.mainOpen {
						text = "Hide ▾"
					}
					return u.Link(gtx, &v.showMain, "pr-merge-checks:show", text)
				}),
			)
		})),
		kit.Vspace(theme.PadSmall),
	}
	if !quiet || v.mainOpen {
		children = append(children, v.checkRows(u, gtx, mainCheckList, d.MergeChecks)...)
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func (v *PrTabView) commentBox(u *ShipView, gtx layout.Context, wt core.Worktree, d forge.Detail) layout.Dimensions {
	box := v.CommentBoxOf(u.State().PRKeyOf(wt.ID, d.PR.Number))
	label := "Comment"
	if box.run.Refused && !box.closing {
		label = "Try Again"
	}
	var load kit.Load
	if box.run.Running() {
		w := u.WordsOf(wt.ID)
		load = kit.Load{What: w.Site + " is posting the comment on " + w.Ref(d.PR.Number), Op: "pr/comment", Since: box.run.Since()}
		if box.closing {
			load = kit.Load{What: w.Site + " is closing or reopening " + w.Ref(d.PR.Number), Op: "pr/close", Since: box.run.Since()}
		}
	}
	return u.UnderLoad(gtx, "pr-comment-wait", load, layout.Inset{Bottom: theme.Pad}, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Bottom: theme.Pad * 3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					u.GithubPaste(gtx, &box.Editor, &box.preview)
					return u.WriteOrPreview(gtx, "pr-comment", &box.preview, box.Editor.Text(), func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.Y = gtx.Dp(84)
						gtx.Constraints.Max.Y = gtx.Dp(240)
						return u.AreaWell(gtx, theme.BorderLight, func(gtx layout.Context) layout.Dimensions {
							u.TextField(&box.Editor, uiview.AreaPane)
							es := u.Editor(&box.Editor, "Leave a comment on the "+u.WordsOf(wt.ID).PR)
							es.Font, es.TextSize, es.Color, es.HintColor, es.SelectionColor = theme.FontUI, theme.TextSize, theme.Text, theme.TextFaint, theme.TextSelection
							return u.Area("field:pr-comment", es.Layout)(gtx)
						})
					}, u.LinksIn(wt))
				}),
				kit.Vspace(theme.PadSmall),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							return u.Refusal(gtx, "pr-comment", &box.run)
						}),
						kit.Hspace(theme.Pad),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions { return v.closeButton(u, gtx, wt, d, box) }),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.TipWith(gtx, "tip:pr-comment", label, uiview.SubmitHint(), kit.TipAbove, func(gtx layout.Context) layout.Dimensions {
								return u.BusyButton(gtx, &box.post, "btn:pr-comment", label, true, box.run.Running() && !box.closing)
							})
						}),
					)
				}),
			)
		})
	})
}

func closeAction(wt core.Worktree, d forge.Detail, box *prCommentBox) (core.PRAction, bool) {
	act := core.PRAction{WorktreeID: wt.ID, Number: d.PR.Number}
	switch d.PR.State {
	case "MERGED":
		return act, false
	case "CLOSED":
		act.Kind = core.PRReopen
	default:
		act.Kind = core.PRClose
		if body := strings.TrimSpace(box.Editor.Text()); body != "" {
			act.Body, act.Files = body, box.preview.FilesIn(body)
		}
	}
	return act, true
}

func closeLabel(act core.PRAction, w forge.Words) string {
	switch {
	case act.Kind == core.PRReopen:
		return "Reopen " + w.PRTitle
	case act.Body != "":
		return "Close with Comment"
	}
	return "Close " + w.PRTitle
}

func closeAllowed(d forge.Detail, w forge.Words) string {
	if d.CanUpdate || d.Viewer != "" && d.Viewer == d.PR.Author {
		return ""
	}
	return fmt.Sprintf("Only %s's author and people with write access to the repository can close or reopen it", w.Ref(d.PR.Number))
}

func (v *PrTabView) closeButton(u *ShipView, gtx layout.Context, wt core.Worktree, d forge.Detail, box *prCommentBox) layout.Dimensions {
	act, ok := closeAction(wt, d, box)
	if !ok {
		return layout.Dimensions{}
	}
	label := closeLabel(act, u.WordsOf(wt.ID))
	return layout.Inset{Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		why := closeAllowed(d, u.WordsOf(wt.ID))
		if why == "" && act.Kind == core.PRReopen {
			why = forge.ReopenGoneWhy(d, u.WordsOf(wt.ID).Ref(d.PR.Number))
		}
		if why != "" {
			return u.DisabledButton(gtx, "btn:pr-close", label, why)
		}
		return u.ButtonTip(gtx, "tip:pr-close", label, &box.close, closeKey(act), kit.TipAbove, func(gtx layout.Context) layout.Dimensions {
			return u.BusyButton(gtx, &box.close.Clickable, "btn:pr-close", label, false, box.run.Running() && box.closing)
		})
	})
}

func closeKey(act core.PRAction) keymap.Action {
	if act.Kind == core.PRReopen {
		return keymap.PRReopen
	}
	return keymap.PRClose
}

func stackableOn(d forge.Detail, list forge.PRList) (forge.PR, bool) {
	if d.Stack != nil || d.PR.BaseRef == "" {
		return forge.PR{}, false
	}
	for _, pr := range list.PRs {
		if pr.HeadRef == d.PR.BaseRef && pr.Number != d.PR.Number {
			return pr, true
		}
	}
	return forge.PR{}, false
}

func (v *PrTabView) stackSuggestion(u *ShipView, gtx layout.Context, wt core.Worktree, d forge.Detail, parent forge.PR) layout.Dimensions {
	act := core.PRAction{WorktreeID: wt.ID, Number: d.PR.Number, Kind: core.PRStackWith, Parent: parent.Number}
	busy := u.CommandBusy(act)
	h := u.HostOf(wt.ID)
	w := h.Words
	writes, why := h.Can(forge.CanStackWrites)
	if v.stackWith.Clicked(gtx) && !busy && writes {
		u.Sink().Push(act)
	}
	return u.Box(gtx, theme.BorderLight, theme.Surface, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return kit.SmallIconColour(gtx, u.Icons().Pr, theme.IconInline, theme.PROpen)
			}),
			kit.Hspace(theme.PadSmall),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return u.Area("stack:suggestion", u.Label(theme.FontUI, theme.TextSize, theme.Text, fmt.Sprintf("This %s is based on %s (%s)", w.PR, w.Ref(parent.Number), parent.Title)).Layout)(gtx)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				label := "Stack with " + w.Ref(parent.Number)
				if !writes {
					return u.DisabledButton(gtx, "btn:stack-with", label, why)
				}
				return u.BusyButton(gtx, &v.stackWith, "btn:stack-with", label, false, busy)
			}),
		)
	})
}

func (v *PrTabView) findBack() {
	if !v.BackPending {
		return
	}
	v.BackPending = false
	switch v.BackTo {
	case "":
		v.List.List.Position = layout.Position{}
	case core.PRFocusCommits:
		v.scrollCommits = true
	case core.PRFocusChecks:
		v.scrollChecks = true
	default:
		v.scrollTo = v.BackTo
	}
}

func (v *PrTabView) InView(cur core.NavPlace) (core.ID, bool) {
	if v.number != cur.PR || len(v.anchors) == 0 {
		return "", false
	}
	return v.anchors[min(max(v.List.List.Position.First, 0), len(v.anchors)-1)], true
}

func (v *PrTabView) scrollToThread(items []prItem, newAt int) {
	if v.scrollTo == "" {
		return
	}
	for i, it := range items {
		if it.thread != nil && core.ID(it.thread.ID) == v.scrollTo {
			at := i + 2
			if newAt > 0 && at >= newAt {
				at++
			}
			v.List.List.ScrollTo(at)
			break
		}
	}
	v.scrollTo = ""
}

func (v *PrTabView) unreadFrom(u *ShipView, wt core.Worktree, number int) time.Time {
	key := u.State().PRKeyOf(wt.ID, number)
	if from := u.newsFrom(key); !from.IsZero() && (v.newsFor != key || v.newsFrom.IsZero() || from.Before(v.newsFrom)) {
		v.newsFor, v.newsFrom = key, from
	}
	if v.newsFor != key {
		v.newsFor, v.newsFrom = core.PRKey{}, time.Time{}
	}
	return v.newsFrom
}

func (u *ShipView) newLine(gtx layout.Context) layout.Dimensions {
	return u.Area("pr-new-line", func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(u.Label(theme.FontUIMedium, theme.TextSizeSmall, theme.Accent, "New").Layout),
			kit.Hspace(8),
			layout.Flexed(1, kit.Hline(theme.Accent)),
		)
	})(gtx)
}

func PrMergeWords(author, viewer string, commits int) string {
	what := kit.Plural(commits, "commit", "commits")
	if author != "" && author == viewer {
		return "You want to merge " + what + " into "
	}
	return author + " wants to merge " + what + " into "
}
