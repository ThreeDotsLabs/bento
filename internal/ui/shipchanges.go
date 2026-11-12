package ui

import (
	"fmt"
	"image"
	"slices"
	"strings"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/review"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

const shipTreeWidth = 360

type shipChanges struct {
	tree                commitView
	ship                shipTree
	pane                diffPane
	src                 diffShip
	at, atGen           int
	pending             string
	thread              core.ID
	card                core.ID
	message             stepMessage
	reword              string
	rewordDone          widget.Clickable
	stepSel             string
	replyFocus          bool
	replyHad            core.ID
	form                widget.List
	scopes              map[string]gitdiff.Changes
	ranges              map[string]core.CommitScope
	scores              shipScores
	revealed            string
	tools               []*fileTools
	stepClicks          []widget.Clickable
	stepMenus           []menu
	stepList            layout.List
	listShown           string
	marks               []stepRowMark
	marksGen, marksRead int
	marksCard           core.ID
	count, countFor     string
	countGen            int
	noted               string
	hand, pendingHand   bool
	restore             string
	restoreFor          core.ID
}

type diffShip struct {
	f        shipFile
	file     shipReadFile
	reviewed func(wt core.Worktree)
}

func (u *UI) shipChangesOf(k homeKind) *shipChanges {
	if u.shipSteps[k] == nil {
		sc := &shipChanges{at: -1}
		sc.tree.ship = &sc.ship
		sc.tree.list.Axis = layout.Vertical
		sc.form.Axis = layout.Vertical
		sc.pane.hover, sc.pane.menuRow = -1, -1
		sc.pane.list.Axis = layout.Vertical
		sc.ship.jump = sc.show
		sc.ship.reword = func(oid string) { sc.reword = oid }
		sc.src.reviewed = func(wt core.Worktree) { u.shipMarkReviewed(wt, sc) }
		u.shipSteps[k] = sc
	}
	return u.shipSteps[k]
}

func (u *UI) shipTreeInOf(c *shipCtx, sc *shipChanges) shipTreeIn {
	in := shipTreeIn{wt: c.wt, card: c.card, callee: c.callee, changes: c.changes, loaded: c.loaded, commits: c.card.ShipCommits(), spaces: u.state.Spaces}
	if c.hasAg {
		in.agent = c.ag.Edited
		if !core.IsShipCaller(c.card.Caller) {
			in.reply, in.asks = c.ag.Reply(), replyAsks(c.ag) != ""
		}
	}
	if sc.scopes == nil {
		sc.scopes, sc.ranges = map[string]gitdiff.Changes{}, map[string]core.CommitScope{}
	}
	clear(sc.scopes)
	clear(sc.ranges)
	if u.history != nil && len(in.commits) > 0 {
		if u.branches != nil {
			u.branches.BranchInfo(c.wt.ID)
		}
		for _, cm := range in.commits {
			if cm.Pushed {
				continue
			}
			scope := shipScopeOf(cm)
			sc.ranges[cm.OID] = scope
			if ch, ok := u.history.ScopeChanges(c.wt.ID, 0, scope); ok {
				sc.scopes[cm.OID] = ch
			}
			if g := shipBringsGroup(cm.OID); scope.Remerge && sc.tree.opened(c.wt.ID, "open:"+g) {
				bring := shipCommitScope(cm.OID)
				sc.ranges[g] = bring
				if ch, ok := u.history.ScopeChanges(c.wt.ID, 0, bring); ok {
					sc.scopes[g] = ch
				}
			}
		}
		if scope, n := shipOriginScope(c.card); n > 0 {
			sc.ranges["origin"] = scope
			if ch, ok := u.history.ScopeChanges(c.wt.ID, 0, scope); ok {
				sc.scopes["origin"] = ch
			}
		}
	}
	in.scopes, in.ranges = sc.scopes, sc.ranges
	var ins, branch review.Insights
	if u.changes != nil {
		ins, _ = u.changes.Insights(c.wt.ID)
	}
	if u.branches != nil && len(in.commits) > 0 {
		branch, _ = u.branches.BranchInsights(c.wt.ID)
	}
	in.hashes = ins.Hashes
	in.scores = sc.scores.of(ins.Scores, branch.Scores, c.card, u.state.Regen[c.card.ID])
	return in
}

func (u *UI) shipChangesBody(gtx layout.Context, c *shipCtx) layout.Dimensions {
	k := homeShip
	if c.tab == "" {
		k = homeOverviewShip
	}
	sc := u.shipChangesOf(k)
	if sc.card != c.card.ID {
		sc.card, sc.reword, sc.stepSel = c.card.ID, "", ""
		sc.ship.cur, sc.at, sc.noted = "", -1, ""
		sc.stepSel = shipFirstStep(c.card)
		if c.hasAg && !core.IsShipCaller(c.card.Caller) && c.ag.Reply().Has() && !c.ag.Reply().Read {
			sc.stepSel = shipReplyRow
		}
	}
	owner := c.tab
	if owner == "" && c.hasAg {
		owner = c.ag.PaneID
	}
	if sc.restore != "" && sc.restoreFor == owner {
		sc.stepSel, sc.pending, sc.thread, sc.pendingHand = "", sc.restore, "", false
		sc.restore, sc.restoreFor = "", ""
	}
	sc.ship.pick = func(key string) {
		sc.stepSel = key
		sc.replyFocus = key == shipReplyRow
		if it, ok := c.card.Item(core.ID(key)); ok && !it.StepSeen() {
			u.sink.Push(core.StepOpened{CardID: c.card.ID, ItemID: it.ID})
		}
	}
	in := u.shipTreeInOf(c, sc)
	if sc.stepSel == shipReplyRow && !in.reply.Has() {
		sc.stepSel = ""
	}
	sc.ship.replyOn = sc.stepSel == shipReplyRow
	if sc.stepSel == shipOriginStep && !slices.ContainsFunc(sc.ship.steps, func(r stepListRow) bool { return r.key == shipOriginStep }) {
		sc.stepSel = ""
	}
	if !sc.ship.replyOn && sc.replyHad != "" {
		if gtx.Source.Focused(&u.term.state(sc.replyHad).tag) {
			gtx.Execute(key.FocusCmd{Tag: &u.rootTag})
		}
		sc.replyHad = ""
	}
	sc.ship.read = c.read
	size := gtx.Constraints.Max
	gtx.Constraints = layout.Exact(size)
	fillRect(gtx, size, theme.Bg)
	treeW := min(gtx.Dp(shipTreeWidth), size.X*2/5)
	return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints = layout.Exact(image.Pt(treeW, size.Y))
			fillRect(gtx, gtx.Constraints.Max, theme.Surface)
			return u.area(stepSecID(core.RefCommit, "files"), u.area("ship-tree", func(gtx layout.Context) layout.Dimensions {
				return sc.layoutTree(u, gtx, c, in)
			}))(gtx)
		}),
		layout.Rigid(vline(theme.Border)),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			if sc.stepSel == shipOriginStep {
				fill(gtx, theme.Bg)
				return u.emptyHint(gtx, stepNoFilesWords(sc.chosenRow(), sc.ship.steps, c.callee))
			}
			if sc.stepSel == shipReplyRow {
				focus := sc.replyFocus
				sc.replyFocus, sc.replyHad = false, c.ag.PaneID
				return u.replyTerminal(gtx, c.ag, focus)
			}
			st, picked := shipPicked(c.card, sc.stepSel)
			if picked && st.it.Kind != core.KindCommit {
				return u.shipStepPane(gtx, c, st)
			}
			var f *shipFile
			if !picked {
				f = sc.file(u)
			}
			if f != nil && (c.tab != "" || c.hasAg && u.state.InFront() == c.ag.PaneID) {
				u.noteShipFile(sc, c.tab)
			}
			commitFile := picked
			if picked {
				c.step, c.hasStep = *st.it, true
				c.wt.Changes = stepChanges(c.wt.Changes, c.card, *st.it)
			} else if f != nil {
				if it, ok := shipStepForRow(c.card, f.group); ok && (f.group == "ship:draft" || strings.HasPrefix(f.group, "ship:cstep:")) {
					c.step, c.hasStep = it, true
					c.wt.Changes = stepChanges(c.wt.Changes, c.card, it)
					commitFile = true
				}
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if !commitFile || !c.hasStep {
						return layout.Dimensions{}
					}
					return u.shipCommitHead(gtx, c, c.step)
				}),
				layout.Rigid(u.area(stepSecID(core.RefCommit, "message"), func(gtx layout.Context) layout.Dimensions {
					if !commitFile && (f == nil || !strings.HasPrefix(f.group, "ship:commit:")) {
						return layout.Dimensions{}
					}
					return u.shipCommitForm(gtx, c, sc, size.Y*2/5, commitFile)
				})),
				layout.Flexed(1, u.area(stepSecID(core.RefCommit, "diff"), func(gtx layout.Context) layout.Dimensions {
					if f == nil {
						fill(gtx, theme.Bg)
						return u.emptyHint(gtx, "Nothing changed here.")
					}
					return sc.pane.layout(u, gtx, c.wt, u.shipSrcOf(c, sc, f))
				})),
			)
		}),
	)
}

func (sc *shipChanges) show(seg string) bool {
	i := sc.indexOf(seg)
	if i < 0 {
		return false
	}
	sc.ship.cur, sc.at, sc.atGen, sc.revealed = seg, i, sc.tree.shipGen, ""
	sc.stepSel = ""
	sc.hand = true
	return true
}

func (sc *shipChanges) restoreTo(owner core.ID, seg string) {
	sc.restore, sc.restoreFor = seg, owner
}

func (u *UI) noteShipFile(sc *shipChanges, tab core.ID) {
	if sc.ship.cur == sc.noted {
		return
	}
	sc.noted = sc.ship.cur
	u.sink.Push(core.NoteShipFile{TabID: tab, Seg: sc.ship.cur, Hand: sc.hand})
	sc.hand = false
}

func (sc *shipChanges) showLater(seg string, thread core.ID) {
	sc.pending, sc.thread = seg, thread
}

func (sc *shipChanges) indexOf(seg string) int {
	for i := range sc.ship.order {
		if sc.ship.order[i].seg == seg {
			return i
		}
	}
	return -1
}

func (sc *shipChanges) file(u *UI) *shipFile {
	o := sc.ship.order
	if sc.pending != "" && len(o) > 0 {
		if sc.show(sc.pending) && sc.thread != "" {
			sc.pane.scrollTo = sc.thread
		}
		sc.hand = sc.pendingHand
		sc.pending, sc.thread, sc.pendingHand = "", "", false
	}
	if len(o) == 0 {
		return nil
	}
	if sc.atGen != sc.tree.shipGen || sc.at < 0 || sc.at >= len(o) || o[sc.at].seg != sc.ship.cur {
		was := sc.at
		sc.at, sc.atGen = sc.indexOf(sc.ship.cur), sc.tree.shipGen
		if sc.at < 0 {
			sc.at = min(max(was, 0), len(o)-1)
			sc.ship.cur, sc.revealed = o[sc.at].seg, ""
		}
	}
	return &o[sc.at]
}

func (u *UI) shipSrcOf(c *shipCtx, sc *shipChanges, f *shipFile) diffSrc {
	sc.src.f = *f
	sc.src.file = u.shipFileOf(c.wt, c.read, f)
	return diffSrc{path: f.file.Path, branch: f.src == srcScope, scope: f.scope, ship: &sc.src}
}

func (u *UI) shipFileOf(wt core.Worktree, read *shipReadState, f *shipFile) shipReadFile {
	if rf, ok := read.file(f.seg); ok {
		return rf
	}
	rf := shipReadFile{seg: f.seg, group: f.group, path: f.file.Path, content: f.content, file: f.file, src: f.src, scope: f.scope}
	if f.src == srcDraft && u.changes != nil {
		if ins, ok := u.changes.Insights(wt.ID); ok {
			rf.hash = ins.Hashes[f.file.Path]
		}
	}
	rf.mark = wt.Review.MarkIn(shipMarkKeys(f.src, f.file.Path), rf.hash, rf.content)
	rf.reviewed = rf.mark == core.Reviewed
	return rf
}

func (sc *shipChanges) step(d int) {
	o := sc.ship.order
	if len(o) == 0 {
		return
	}
	sc.show(o[min(max(sc.at+d, 0), len(o)-1)].seg)
}

func (u *UI) shipCommitHead(gtx layout.Context, c *shipCtx, it core.ApprovalItem) layout.Dimensions {
	n := shipStepNumbers(c.card)(it)
	r := u.rowOf(c.card, it, true)
	id := "ship:step:" + it.RefOf()
	u.rowInput(gtx, c.card, it, r)
	children := []layout.FlexChild{
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.stepNumber(gtx, n, theme.TextDim) }),
				hspace(theme.PadSmall),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions { return u.shipStepHead(gtx, c, it, r, id) }),
			)
		}),
	}
	if line, ink := shipStepLine(c.card, it); line != "" {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				l := u.label(theme.FontUI, theme.TextSizeNote, ink, line)
				l.MaxLines = 3
				return u.area(id+":line", l.Layout)(gtx)
			})
		}))
	}
	children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return u.stepNotes(gtx, c, it, r, id)
	}))
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: theme.Pad, Right: theme.Pad, Top: 10, Bottom: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
			})
		}),
		layout.Rigid(hline(theme.BorderLight)),
	)
}

func (sc *shipChanges) layoutTree(u *UI, gtx layout.Context, c *shipCtx, in shipTreeIn) layout.Dimensions {
	v := &sc.tree
	sc.ship.area = areaPane
	if c.tab == "" {
		sc.ship.area = areaOverview
	}
	sc.stepListInput(u, gtx)
	in.chosen = sc.chosenOf()
	tools := sc.chosenTools(u, c, in.chosen)
	k := in.key(v.foldsGen)
	k.tools = u.stepToolsKey(c.wt, tools, sc.ship.cur)
	for _, ft := range tools {
		u.treeFilterInput(gtx, ft.filter, treeFilterNav{step: sc.step, open: sc.noOpen})
	}
	if k != sc.ship.key || v.rows == nil {
		sc.ship.key = k
		v.rows = v.buildShipRows(u, in)
		v.shipGen++
	}
	if v.reveal != "" {
		for i, r := range v.rows {
			if r.id == v.reveal {
				v.list.List.ScrollTo(i)
			}
		}
		v.reveal = ""
	}
	v.shipLit()
	if lit := sc.ship.litID; lit != "" && lit != sc.revealed {
		sc.revealed = lit
		if i := v.shipLitRow(); i >= 0 {
			pos := v.list.List.Position
			if i < pos.First || pos.Count > 0 && i >= pos.First+pos.Count-1 {
				v.list.List.ScrollTo(max(i-3, 0))
			}
		}
	}
	v.frame++
	sweepRowStates(v.states, v.frame)
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return sc.layoutStepList(u, gtx, c) }),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min = gtx.Constraints.Max
			return sc.layoutFilesPane(u, gtx, c)
		}),
	)
}

func (sc *shipChanges) layoutFilesPane(u *UI, gtx layout.Context, c *shipCtx) layout.Dimensions {
	v := &sc.tree
	row := sc.chosenRow()
	if row == nil || !row.files {
		if len(v.rows) > 0 && row == nil {
			return layoutList(gtx, &v.list.List, len(v.rows), func(gtx layout.Context, i int) layout.Dimensions {
				return v.layoutRow(u, gtx, c.wt, v.rows[i])
			})
		}
		return u.layoutNoFiles(gtx, stepNoFilesWords(row, sc.ship.steps, cmpOr(c.callee, "the agent")))
	}
	marks := sc.stepMarks(c)
	var m stepRowMark
	for i := range sc.ship.steps {
		if &sc.ship.steps[i] == row && i < len(marks) {
			m = marks[i]
		}
	}
	r := *row
	title := func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.stepDiscOf(gtx, r, m) }),
			hspace(theme.PadSmall),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return u.titleTip(gtx, "files-head:"+r.id, r.name+"\n"+r.tip, func(gtx layout.Context) layout.Dimensions {
					return u.nameThenWords(gtx, r.id, r.name, r.who)
				})
			}),
		)
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return v.stepFilesHead(u, gtx, c.wt, r.id, title, sc.filesCount(r))
		}),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return layoutList(gtx, &v.list.List, len(v.rows), func(gtx layout.Context, i int) layout.Dimensions {
				return v.layoutRow(u, gtx, c.wt, v.rows[i])
			})
		}),
	)
}

func (sc *shipChanges) filesCount(r stepListRow) string {
	gid := r.id
	read := sc.ship.read
	gen := -1
	if read != nil {
		gen = read.gen
	}
	if sc.countFor == gid && sc.countGen == gen && sc.count != "" {
		return sc.count
	}
	reviewed := 0
	if read != nil {
		for _, f := range read.files {
			if f.group == gid && f.reviewed {
				reviewed++
			}
		}
	}
	words := plural(r.nfiles, "file", "files")
	if reviewed > 0 {
		words += ", " + itoa(reviewed) + " reviewed"
	}
	sc.count, sc.countFor, sc.countGen = words, gid, gen
	return words
}

func (sc *shipChanges) chosenTools(u *UI, c *shipCtx, chosen string) []*fileTools {
	sc.tools = sc.tools[:0]
	if chosen == "ship:draft" || strings.HasPrefix(chosen, "ship:cstep:") || strings.HasPrefix(chosen, "ship:commit:") {
		sc.tools = append(sc.tools, sc.tree.stepToolsOf(u, c.wt.ID, c.card.ID, chosen))
	}
	return sc.tools
}

func (sc *shipChanges) noOpen() {}

func (v *commitView) shipChoose(u *UI, wt core.Worktree, r changeRow, double bool) {
	t := v.ship
	switch {
	case double && r.kind == rowFile:
		u.openSource(wt.ID, r.path, 0, 0)
		return
	case double:
		v.foldRow(wt.ID, r, !r.folded)
		return
	}
	if strings.HasPrefix(r.id, "ship:srow:") {
		if key := t.stepOf[r.id]; key != "" && t.pick != nil {
			t.pick(key)
			t.litID, t.litFor = r.id, ""
		}
		return
	}
	if strings.HasPrefix(r.id, "ship:noreview:in:") {
		v.foldRow(wt.ID, r, false)
		return
	}
	seg := v.shipFirstSeg(r)
	if seg != "" && t.jump != nil && t.jump(seg) {
		t.litID, t.litFor = r.id, seg
		return
	}
	if key := t.stepOf[r.id]; key != "" && t.pick != nil {
		t.pick(key)
		t.litID, t.litFor = r.id, ""
	}
}

func (v *commitView) shipRowMenu(u *UI, wt core.Worktree, r changeRow) []menuItem {
	t := v.ship
	items := v.shipSeenItems(u, wt, r)
	if r.kind == rowGroup && v.shipOf(&r).commit != "" {
		cm := t.commits[v.shipOf(&r).commit]
		card, open := u.state.ShipShown(wt.ID)
		open = open && card.Open()
		if open && !cm.Pushed {
			items = append(items, menuItem{id: "ship-reword", label: "Reword…", action: func() {
				if t.reword != nil {
					t.reword(cm.OID)
				}
			}})
			if cm.OID == t.newest {
				items = append(items, menuItem{id: "ship-undo-commit", label: "Undo Commit", action: func() {
					u.sink.Push(core.UndoCommit{WorktreeID: wt.ID, OID: cm.OID})
				}})
			}
			items = append(items, separator())
		}
		return append(items, menuItem{id: "ship-copy-commit", label: "Copy Commit ID", action: func() { u.pendingCopy = cm.OID }})
	}
	if r.kind == rowFile {
		items = append(items,
			menuItem{id: "ship-open-in-editor", label: "Jump to Source", action: func() { u.openSource(wt.ID, r.path, 0, 0) }},
			menuItem{id: "ship-copy-path", label: "Copy Path", action: func() { u.pendingCopy = r.path }},
		)
	}
	return append(items, v.treeMenu(u, wt)...)
}

func (v *commitView) shipDraftMenu(u *UI, wt core.Worktree, r changeRow) []menuItem {
	items := append(v.shipSeenItems(u, wt, r), v.fileMenu(u, wt, r)...)
	if pin, ok := wt.Changes.Pin(r.path); ok && pin.Newer() {
		items = append([]menuItem{{id: "ship-take-newer", label: "Take Newer", action: func() {
			if step, ok := shipCommitStep(v.ship.card); ok {
				u.sink.Push(core.TakeNewerOnDisk{WorktreeID: wt.ID, Paths: []string{r.path}, CardID: v.ship.card.ID, ItemID: step.ID})
			}
		}}, separator()}, items...)
	}
	return items
}

func (u *UI) shipChangesAction(a keymap.Action, wt core.Worktree) bool {
	return u.shipChangesActionIn(homeShip, a, wt)
}

func (u *UI) shipChangesActionIn(k homeKind, a keymap.Action, wt core.Worktree) bool {
	sc := u.shipSteps[k]
	if sc == nil {
		return false
	}
	switch a {
	case keymap.MarkReviewed:
		u.shipMarkReviewed(wt, sc)
		return true
	case keymap.NextFile:
		sc.step(1)
		return true
	case keymap.PreviousFile:
		sc.step(-1)
		return true
	case keymap.ShipNextStep:
		sc.walkStep(1)
		return true
	case keymap.ShipPreviousStep:
		sc.walkStep(-1)
		return true
	}
	if card, ok := u.state.ShipShown(wt.ID); ok && a == keymap.CommentOnLines && u.shipOf(card.ID).hoverStep != "" {
		u.noteOnHoveredStep(wt, card, core.ShipViewChanges)
		return true
	}
	return false
}

func (u *UI) shipMarkReviewed(wt core.Worktree, sc *shipChanges) {
	f := sc.file(u)
	if f == nil {
		return
	}
	rf := u.shipFileOf(wt, sc.ship.read, f)
	on := rf.mark != core.Reviewed
	u.shipSetReviewed(wt, []shipReadFile{rf}, on)
	if !on {
		return
	}
	o := sc.ship.order
	for i := sc.at + 1; i < len(o) && o[i].group == f.group; i++ {
		if u.shipFileOf(wt, sc.ship.read, &o[i]).mark != core.Reviewed {
			sc.show(o[i].seg)
			return
		}
	}
	if _, ok := sc.ship.stepOf[f.group]; ok {
		sc.walkStep(1)
		return
	}
	for i := sc.at + 1; i < len(o); i++ {
		if u.shipFileOf(wt, sc.ship.read, &o[i]).mark != core.Reviewed {
			sc.show(o[i].seg)
			return
		}
	}
}

func (sc *shipChanges) walkStep(d int) {
	t := sc.ship
	steps := shipListSteps(t.card)
	if len(steps) == 0 {
		return
	}
	at := -1
	cur := sc.stepSel
	if cur == "" && sc.ship.cur != "" {
		g, _, _ := strings.Cut(sc.ship.cur, "\x00")
		cur = t.stepOf[g]
	}
	for i, st := range steps {
		if st.key == cur {
			at = i
		}
	}
	next := at + d
	switch {
	case cur == shipReplyRow && d < 0:
		return
	case at < 0:
		next = 0
	case next < 0 && t.stepOf[shipReplyRow] != "" && t.pick != nil:
		t.pick(shipReplyRow)
		t.litID, t.litFor = shipReplyRow, ""
		return
	}
	if next < 0 || next >= len(steps) {
		return
	}
	st := steps[next]
	for gid, key := range t.stepOf {
		if key != st.key || strings.HasPrefix(gid, "ship:srow:") {
			continue
		}
		for _, f := range t.order {
			if f.group == gid && t.jump != nil && t.jump(f.seg) {
				t.litID, t.litFor = gid, f.seg
				return
			}
		}
	}
	if t.pick != nil {
		t.pick(st.key)
		for id, key := range t.stepOf {
			if key == st.key {
				t.litID, t.litFor = id, ""
			}
		}
	}
}

type stepMessage struct {
	ed   widget.Editor
	step core.ID
	text string
}

func (m *stepMessage) sync(u *UI, gtx layout.Context, card core.ApprovalCard, it core.ApprovalItem) {
	msg := it.CommitMessage()
	if m.step != it.ID || (msg != m.text && m.ed.Text() == m.text) {
		m.step, m.text = it.ID, msg
		m.ed.SetText(msg)
	}
	for {
		if _, ok := m.ed.Update(gtx); !ok {
			break
		}
		if text := m.ed.Text(); text != m.text {
			m.text = text
			u.sink.Push(core.EditApprovalItem{CardID: card.ID, ItemID: it.ID, Key: core.ParamMessage, Value: text})
		}
	}
	m.ed.ReadOnly = !card.Open()
}

func (u *UI) shipCommitForm(gtx layout.Context, c *shipCtx, sc *shipChanges, maxH int, ofStep bool) layout.Dimensions {
	it, ok := shipRow(c.card, core.RefCommit)
	if !ok || it.Step == nil || !c.card.Open() && c.card.State != core.CardRevising {
		return layout.Dimensions{}
	}
	if sc.rewordDone.Clicked(gtx) {
		sc.reword = ""
	}
	r := u.rowOf(c.card, it, true)
	parts := make([]layout.Widget, 0, len(it.Facts)+3)
	for i, f := range it.Facts {
		if f.Kind == core.FactHeldBack || f.Kind == core.FactGenerated {
			continue
		}
		i, f := i, f
		parts = append(parts, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Bottom: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.shipFact(gtx, c, it, fmt.Sprintf("ship:fact:%s:%d", it.RefOf(), i), f, false)
			})
		})
	}
	parts = append(parts, u.shipGeneratedParts(c)...)
	if cm, ok := sc.ship.commits[sc.reword]; ok && sc.reword != "" && !cm.Pushed {
		key := core.RewordKey(cm.OID)
		ed, editable := u.fieldOf(c.card, it, r, key, true)
		parts = append(parts, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Bottom: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
							layout.Flexed(1, u.label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, "Reword "+cm.Short+", not pushed yet").Layout),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return u.linkSized(gtx, &sc.rewordDone, "ship:reword-done", "Done", theme.TextSizeNote)
							}),
						)
					}),
					vspace(4),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.shipField(gtx, "ship:commit:"+cm.Short+":message", ed, editable, true, 96)
					}),
				)
			})
		})
	}
	if ofStep && c.hasStep && (len(c.step.Step.Files) > 0 || c.step.Step.Message != "") {
		sc.message.sync(u, gtx, c.card, c.step)
		parts = append(parts, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(u.label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, "Commit message").Layout),
				vspace(4),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.shipField(gtx, "ship:message", &sc.message.ed, !c.wt.Changes.Committing(), true, 120)
				}),
			)
		})
	}
	if len(parts) == 0 {
		return layout.Dimensions{}
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(hline(theme.Border)),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.Y = maxH
			gtx.Constraints.Min.Y = 0
			return u.materialList(gtx, &sc.form, len(parts), func(gtx layout.Context, i int) layout.Dimensions {
				top := 0
				if i == 0 {
					top = 10
				}
				return layout.Inset{Left: theme.Pad, Right: theme.Pad, Top: unit.Dp(top), Bottom: shipFormBottom(i, len(parts))}.Layout(gtx, parts[i])
			})
		}),
	)
}

func shipFormBottom(i, n int) unit.Dp {
	if i == n-1 {
		return 10
	}
	return 0
}

func (u *UI) shipUnexplained(c *shipCtx) []string {
	if core.IsShipCaller(c.card.Caller) || !c.card.Open() {
		return nil
	}
	var out []string
	for _, l := range c.card.ShipLeftOut() {
		if l.Why != "" || c.wt.Changes.Ticked(l.Path, false) {
			continue
		}
		out = append(out, l.Path)
	}
	return out
}

func unexplainedWords(callee, verb string, paths []string) string {
	if len(paths) == 1 {
		return callee + " didn't say why it leaves " + paths[0] + " out: tick it to " + verb + " it anyway"
	}
	shown := paths[:min(len(paths), 3)]
	more := ""
	if len(paths) > len(shown) {
		more = fmt.Sprintf(" and %d more", len(paths)-len(shown))
	}
	return callee + " didn't say why it leaves out " + plural(len(paths), "change", "changes") + ": " + strings.Join(shown, ", ") + more
}

func unsentWords(n int) string {
	them := "them"
	if n == 1 {
		them = "it"
	}
	return plural(n, "note", "notes") + " not sent: Approve As It Is leaves " + them + " in the batch"
}

func (v *commitView) shipSeenItems(u *UI, wt core.Worktree, r changeRow) []menuItem {
	if v.ship == nil {
		return nil
	}
	var files []shipReadFile
	if r.kind == rowFile {
		if f, ok := v.ship.read.file(v.shipOf(&r).seg); ok {
			files = []shipReadFile{f}
		}
	} else {
		files = v.ship.read.filesUnder(r)
	}
	return u.seenItems(wt, v.ship.read, files, "ship-")
}

func shipPicked(card core.ApprovalCard, key string) (shipStepRef, bool) {
	if key == "" {
		return shipStepRef{}, false
	}
	for _, st := range shipListSteps(card) {
		if st.key == key && st.row {
			return st, true
		}
	}
	return shipStepRef{}, false
}

func (u *UI) shipStepPane(gtx layout.Context, c *shipCtx, st shipStepRef) layout.Dimensions {
	k := 0
	if c.tab == "" {
		k = 2
	}
	l := &c.st.stepsList[k]
	l.Axis = layout.Vertical
	fill(gtx, theme.Bg)
	return u.area("ship:step-view:"+st.it.RefOf(), func(gtx layout.Context) layout.Dimensions {
		return u.materialList(gtx, l, 1, func(gtx layout.Context, _ int) layout.Dimensions {
			return layout.Inset{Left: 28, Right: 28, Top: 6, Bottom: 28}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.shipStep(gtx, c, st.n, *st.it)
			})
		})
	})(gtx)
}

func shipFirstStep(card core.ApprovalCard) string {
	if !card.Open() {
		return ""
	}
	for _, st := range shipListSteps(card) {
		if !st.row || st.it.Off || st.it.Kind == core.KindCommit {
			continue
		}
		if st.it.Problem != "" || slices.ContainsFunc(st.it.Facts, func(f core.RowFact) bool { return f.SecretWaits() }) {
			return st.key
		}
	}
	return ""
}

func (u *UI) shipStepPaneShown(k homeKind, card core.ApprovalCard) bool {
	sc := u.shipSteps[k]
	if sc == nil || sc.card != card.ID {
		return false
	}
	st, ok := shipPicked(card, sc.stepSel)
	return ok && st.it.Kind != core.KindCommit
}
