package shipview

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
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type ShipChanges struct {
	tree                CommitView
	Ship                ShipTree
	home                uiview.HomeKind
	src                 uiview.DiffShip
	at, atGen           int
	own                 map[string]*ownEdit
	pending             string
	thread              core.ID
	edge                shipStepsEdge
	Card                core.ID
	message             stepMessage
	reword              string
	rewordDone          widget.Clickable
	StepSel             string
	replyFocus          bool
	replyHad            core.ID
	form                widget.List
	scopes              map[string]gitdiff.Changes
	ranges              map[string]core.CommitScope
	scores              ShipScores
	revealed            string
	tools               []*FileTools
	stepClicks          []widget.Clickable
	stepMenus           []menus.Menu
	stepList            layout.List
	listShown           string
	marks               []stepRowMark
	marksGen, marksRead int
	marksCard           core.ID
	count, countFor     string
	countGen            int
	noted               string
	hand, PendingHand   bool
	restore             string
	restoreFor          core.ID
}

func (u *ShipView) ShipChangesOf(k uiview.HomeKind) *ShipChanges {
	if u.ShipSteps[k] == nil {
		sc := &ShipChanges{at: -1, home: k}
		sc.tree.Ship = &sc.Ship
		sc.tree.List.Axis = layout.Vertical
		sc.form.Axis = layout.Vertical
		u.ShipNewChangesPane(k)
		sc.Ship.jump = sc.show
		sc.Ship.reword = func(oid string) { sc.reword = oid }
		sc.src.Reviewed = func(wt core.Worktree) { u.shipMarkReviewed(wt, sc) }
		u.ShipSteps[k] = sc
	}
	return u.ShipSteps[k]
}

func (u *ShipView) shipTreeInOf(c *ShipCtx, sc *ShipChanges) shipTreeIn {
	in := shipTreeIn{wt: c.Wt, site: u.WordsOf(c.Wt.ID).Site, card: c.Card, callee: c.Callee, changes: c.changes, loaded: c.loaded, commits: c.Card.ShipCommits(), spaces: u.State().Spaces}
	if it, ok := u.signInStep(c.Card); ok {
		in.signIn, in.signInTag = it.ID, u.signInTag(it)
	}
	if it, ok := c.Card.ItemByRef(core.RefOpenPR); ok && c.Card.Open() && u.Pulls() != nil {
		if !u.rowAuth(it).Checked {
			c.St.signInRoom = true
		}
		if c.St.signInRoom {
			in.signInRoom = it.ID
		}
	}
	if c.hasAg {
		in.agent = c.ag.Edited
		if !core.IsShipCaller(c.Card.Caller) {
			in.reply, in.asks = c.ag.Reply(), replyAsks(c.ag) != ""
		}
	}
	if sc.scopes == nil {
		sc.scopes, sc.ranges = map[string]gitdiff.Changes{}, map[string]core.CommitScope{}
	}
	clear(sc.scopes)
	clear(sc.ranges)
	if u.History() != nil && len(in.commits) > 0 {
		if u.Branches() != nil {
			u.Branches().BranchInfo(c.Wt.ID)
		}
		for _, cm := range in.commits {
			if cm.Pushed {
				continue
			}
			scope := shipScopeOf(cm)
			sc.ranges[cm.OID] = scope
			if ch, ok := u.History().ScopeChanges(c.Wt.ID, 0, scope); ok {
				sc.scopes[cm.OID] = ch
			}
			if g := shipBringsGroup(cm.OID); scope.Remerge && sc.tree.opened(c.Wt.ID, "open:"+g) {
				bring := shipCommitScope(cm.OID)
				sc.ranges[g] = bring
				if ch, ok := u.History().ScopeChanges(c.Wt.ID, 0, bring); ok {
					sc.scopes[g] = ch
				}
			}
		}
		if scope, n := shipOriginScope(c.Card); n > 0 {
			sc.ranges["origin"] = scope
			if ch, ok := u.History().ScopeChanges(c.Wt.ID, 0, scope); ok {
				sc.scopes["origin"] = ch
			}
		}
	}
	in.scopes, in.ranges = sc.scopes, sc.ranges
	var ins, branch review.Insights
	if u.Changes() != nil {
		ins, _ = u.Changes().Insights(c.Wt.ID)
	}
	if u.Branches() != nil && len(in.commits) > 0 {
		branch, _ = u.Branches().BranchInsights(c.Wt.ID, core.BranchCommitted)
	}
	in.hashes = ins.Hashes
	in.scores = sc.scores.Of(ins.Scores, branch.Scores, c.Card, u.State().Regen[c.Card.ID], u.CardCallee(c.Card))
	return in
}

func (u *ShipView) shipChangesBody(gtx layout.Context, c *ShipCtx) layout.Dimensions {
	k := uiview.HomeShip
	if c.Tab == "" {
		k = uiview.HomeOverviewShip
	}
	sc := u.ShipChangesOf(k)
	if sc.Card != c.Card.ID {
		sc.Card, sc.reword, sc.StepSel = c.Card.ID, "", ""
		sc.Ship.cur, sc.at, sc.noted = "", -1, ""
		sc.StepSel = shipFirstStep(c.Card)
		if c.hasAg && !core.IsShipCaller(c.Card.Caller) && c.ag.Reply().Has() && !c.ag.Reply().Read {
			sc.StepSel = ShipReplyRow
		}
	}
	owner := c.Tab
	if owner == "" && c.hasAg {
		owner = c.ag.PaneID
	}
	if sc.restore != "" && sc.restoreFor == owner {
		sc.StepSel, sc.pending, sc.thread, sc.PendingHand = "", sc.restore, "", false
		sc.restore, sc.restoreFor = "", ""
	}
	sc.Ship.pick = func(key string) {
		sc.StepSel = key
		sc.replyFocus = key == ShipReplyRow
		if it, ok := c.Card.Item(core.ID(key)); ok && !it.StepSeen() {
			u.Sink().Push(core.StepOpened{CardID: c.Card.ID, ItemID: it.ID})
		}
	}
	in := u.shipTreeInOf(c, sc)
	if sc.StepSel == ShipReplyRow && !in.reply.Has() {
		sc.StepSel = ""
	}
	sc.Ship.replyOn = sc.StepSel == ShipReplyRow
	if sc.StepSel == shipOriginStep && !slices.ContainsFunc(sc.Ship.steps, func(r stepListRow) bool { return r.key == shipOriginStep }) {
		sc.StepSel = ""
	}
	if !sc.Ship.replyOn && sc.replyHad != "" {
		if gtx.Source.Focused(u.ShipTermTag(sc.replyHad)) {
			gtx.Execute(key.FocusCmd{Tag: u.RootFocusTag()})
		}
		sc.replyHad = ""
	}
	sc.Ship.read = c.read
	size := gtx.Constraints.Max
	gtx.Constraints = layout.Exact(size)
	kit.FillRect(gtx, size, theme.Bg)
	sc.edge.update(u, gtx, size.X)
	treeW := u.shipStepsWidth(gtx, size.X)
	defer sc.edge.layout(gtx, treeW, size.Y)
	return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints = layout.Exact(image.Pt(treeW, size.Y))
			kit.FillRect(gtx, gtx.Constraints.Max, kit.PaneColumnFill())
			return u.Area(uiview.StepSecID(core.RefCommit, "files"), u.Area("ship-tree", func(gtx layout.Context) layout.Dimensions {
				return sc.layoutTree(u, gtx, c, in)
			}))(gtx)
		}),
		layout.Rigid(uiview.Vline(theme.Border)),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			if sc.StepSel == shipOriginStep {
				kit.Fill(gtx, theme.Bg)
				return u.EmptyHint(gtx, stepNoFilesWords(sc.chosenRow(), c.Callee))
			}
			if sc.StepSel == ShipReplyRow {
				focus := sc.replyFocus
				sc.replyFocus, sc.replyHad = false, c.ag.PaneID
				return u.ReplyTerminal(gtx, c.ag, focus)
			}
			st, picked := shipPickedIn(c.listSteps(), sc.StepSel)
			if picked && st.it.Kind != core.KindCommit {
				return u.shipStepPane(gtx, c, st)
			}
			var f *uiview.ShipFile
			if !picked {
				f = sc.file(u)
			}
			if f != nil && (c.Tab != "" || c.hasAg && u.State().InFront() == c.ag.PaneID) {
				u.noteShipFile(sc, c.Tab)
			}
			commitFile := picked
			if picked {
				c.step, c.hasStep = *st.it, true
				c.Wt.Changes = stepChanges(c.Wt.Changes, c.Card, *st.it)
			} else if f != nil {
				if it, ok := shipStepForRow(c.Card, f.Group); ok && (f.Group == "ship:draft" || strings.HasPrefix(f.Group, "ship:cstep:")) {
					c.step, c.hasStep = it, true
					c.Wt.Changes = stepChanges(c.Wt.Changes, c.Card, it)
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
				layout.Rigid(u.Area(uiview.StepSecID(core.RefCommit, "message"), func(gtx layout.Context) layout.Dimensions {
					if !commitFile && (f == nil || !strings.HasPrefix(f.Group, "ship:commit:")) {
						return layout.Dimensions{}
					}
					return u.shipCommitForm(gtx, c, sc, size.Y*2/5, commitFile)
				})),
				layout.Flexed(1, u.Area(uiview.StepSecID(core.RefCommit, "diff"), func(gtx layout.Context) layout.Dimensions {
					if f == nil {
						kit.Fill(gtx, theme.Bg)
						return u.EmptyHint(gtx, "Nothing changed here.")
					}
					return u.ShipChangesPane(gtx, sc.home, c.Wt, u.shipSrcOf(c, sc, f))
				})),
			)
		}),
	)
}

func (sc *ShipChanges) show(seg string) bool {
	i := sc.indexOf(seg)
	if i < 0 {
		return false
	}
	sc.Ship.cur, sc.at, sc.atGen, sc.revealed = seg, i, sc.tree.shipGen, ""
	sc.StepSel = ""
	sc.hand = true
	return true
}

func (sc *ShipChanges) RestoreTo(owner core.ID, seg string) {
	sc.restore, sc.restoreFor = seg, owner
}

func (u *ShipView) noteShipFile(sc *ShipChanges, tab core.ID) {
	if sc.Ship.cur == sc.noted {
		return
	}
	sc.noted = sc.Ship.cur
	u.Sink().Push(core.NoteShipFile{TabID: tab, Seg: sc.Ship.cur, Hand: sc.hand})
	sc.hand = false
}

func (sc *ShipChanges) ShowLater(seg string, thread core.ID) {
	sc.pending, sc.thread = seg, thread
}

func (sc *ShipChanges) indexOf(seg string) int {
	for i := range sc.Ship.Order {
		if sc.Ship.Order[i].Seg == seg {
			return i
		}
	}
	return -1
}

func (sc *ShipChanges) file(u *ShipView) *uiview.ShipFile {
	o := sc.Ship.Order
	if sc.pending != "" && len(o) > 0 {
		if sc.show(sc.pending) && sc.thread != "" {
			u.ShipChangesPaneScrollTo(sc.home, sc.thread)
		}
		sc.hand = sc.PendingHand
		sc.pending, sc.thread, sc.PendingHand = "", "", false
	}
	if len(o) == 0 {
		return nil
	}
	if sc.atGen != sc.tree.shipGen || sc.at < 0 || sc.at >= len(o) || o[sc.at].Seg != sc.Ship.cur {
		was := sc.at
		sc.at, sc.atGen = sc.indexOf(sc.Ship.cur), sc.tree.shipGen
		if sc.at < 0 {
			sc.at = min(max(was, 0), len(o)-1)
			sc.Ship.cur, sc.revealed = o[sc.at].Seg, ""
		}
	}
	return &o[sc.at]
}

func (u *ShipView) shipSrcOf(c *ShipCtx, sc *ShipChanges, f *uiview.ShipFile) uiview.DiffSrc {
	sc.src.F = *f
	sc.src.File = u.shipFileOf(c.Wt, c.read, f)
	u.shipEditOf(c, sc, f)
	return uiview.DiffSrc{Path: f.File.Path, Branch: f.Src == SrcScope, Scope: f.Scope, Ship: &sc.src}
}

func (u *ShipView) shipFileOf(wt core.Worktree, read *shipReadState, f *uiview.ShipFile) uiview.ShipReadFile {
	if rf, ok := read.file(f.Seg); ok {
		return rf
	}
	rf := uiview.ShipReadFile{Seg: f.Seg, Group: f.Group, Path: f.File.Path, Content: f.Content, File: f.File, Src: f.Src, Scope: f.Scope}
	if f.Src == SrcDraft && u.Changes() != nil {
		if ins, ok := u.Changes().Insights(wt.ID); ok {
			rf.Hash = ins.Hashes[f.File.Path]
		}
	}
	rf.Mark = wt.Review.MarkIn(shipMarkKeys(f.Src, f.File.Path), rf.Hash, rf.Content)
	rf.Reviewed = rf.Mark == core.Reviewed
	return rf
}

func (sc *ShipChanges) step(d int) {
	o := sc.Ship.Order
	if len(o) == 0 {
		return
	}
	sc.show(o[min(max(sc.at+d, 0), len(o)-1)].Seg)
}

func (u *ShipView) shipCommitHead(gtx layout.Context, c *ShipCtx, it core.ApprovalItem) layout.Dimensions {
	n := uiview.ShipStepNumbers(c.Card)(it)
	r := u.RowOf(c.Card, it, true)
	id := "ship:step:" + it.RefOf()
	u.RowInput(gtx, c.Card, it, r)
	children := []layout.FlexChild{
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.StepNumber(gtx, n, theme.TextDim) }),
				kit.Hspace(theme.PadSmall),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions { return u.shipStepHead(gtx, c, it, r, id) }),
			)
		}),
	}
	if line, ink := shipStepLine(c.Card, it); line != "" {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				l := u.Label(theme.FontUI, theme.TextSizeNote, ink, line)
				l.MaxLines = 3
				return u.Area(id+":line", l.Layout)(gtx)
			})
		}))
	}
	children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return u.StepNotes(gtx, c, it, r, id)
	}))
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: theme.Pad, Right: theme.Pad, Top: 10, Bottom: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
			})
		}),
		layout.Rigid(kit.Hline(theme.BorderLight)),
	)
}

func (sc *ShipChanges) layoutTree(u *ShipView, gtx layout.Context, c *ShipCtx, in shipTreeIn) layout.Dimensions {
	v := &sc.tree
	sc.Ship.area = uiview.AreaPane
	if c.Tab == "" {
		sc.Ship.area = uiview.AreaOverview
	}
	sc.stepListInput(u, gtx)
	in.chosen = sc.chosenOf()
	tools := sc.chosenTools(u, c, in.chosen)
	k := in.key(v.foldsGen)
	k.tools = u.StepToolsKey(c.Wt, tools, sc.Ship.cur)
	for _, ft := range tools {
		u.TreeFilterInput(gtx, ft.Filter, uiview.TreeFilterNav{Step: sc.step, Open: sc.noOpen})
	}
	if k != sc.Ship.key || v.Rows == nil {
		sc.Ship.key = k
		v.Rows = v.buildShipRows(u, in)
		v.shipGen++
	}
	if v.reveal != "" {
		for i, r := range v.Rows {
			if r.Id == v.reveal {
				v.List.List.ScrollTo(i)
			}
		}
		v.reveal = ""
	}
	v.shipLit()
	if lit := sc.Ship.litID; lit != "" && lit != sc.revealed {
		sc.revealed = lit
		if i := v.shipLitRow(); i >= 0 {
			pos := v.List.List.Position
			if i < pos.First || pos.Count > 0 && i >= pos.First+pos.Count-1 {
				v.List.List.ScrollTo(max(i-3, 0))
			}
		}
	}
	v.Frame++
	uiview.SweepRowStates(v.States, v.Frame)
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return sc.layoutStepList(u, gtx, c) }),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min = gtx.Constraints.Max
			return sc.layoutFilesPane(u, gtx, c)
		}),
	)
}

func (sc *ShipChanges) layoutFilesPane(u *ShipView, gtx layout.Context, c *ShipCtx) layout.Dimensions {
	v := &sc.tree
	row := sc.chosenRow()
	if row == nil || !row.files {
		if len(v.Rows) > 0 && row == nil {
			return kit.LayoutList(gtx, &v.List.List, len(v.Rows), func(gtx layout.Context, i int) layout.Dimensions {
				return v.layoutRow(u, gtx, c.Wt, v.Rows[i])
			})
		}
		return u.layoutNoFiles(gtx, stepNoFilesWords(row, kit.CmpOr(c.Callee, "the agent")))
	}
	marks := sc.stepMarks(c)
	var m stepRowMark
	for i := range sc.Ship.steps {
		if &sc.Ship.steps[i] == row && i < len(marks) {
			m = marks[i]
		}
	}
	r := *row
	title := func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.stepDiscOf(gtx, r, m) }),
			kit.Hspace(theme.PadSmall),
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
			return v.stepFilesHead(u, gtx, c.Wt, r.id, title, sc.filesCount(r))
		}),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return kit.LayoutList(gtx, &v.List.List, len(v.Rows), func(gtx layout.Context, i int) layout.Dimensions {
				return v.layoutRow(u, gtx, c.Wt, v.Rows[i])
			})
		}),
	)
}

func (sc *ShipChanges) filesCount(r stepListRow) string {
	gid := r.id
	read := sc.Ship.read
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
			if f.Group == gid && f.Reviewed {
				reviewed++
			}
		}
	}
	words := kit.Plural(r.nfiles, "file", "files")
	if reviewed > 0 {
		words += ", " + uiview.Itoa(reviewed) + " reviewed"
	}
	sc.count, sc.countFor, sc.countGen = words, gid, gen
	return words
}

func (sc *ShipChanges) chosenTools(u *ShipView, c *ShipCtx, chosen string) []*FileTools {
	sc.tools = sc.tools[:0]
	if chosen == "ship:draft" || strings.HasPrefix(chosen, "ship:cstep:") || strings.HasPrefix(chosen, "ship:commit:") {
		sc.tools = append(sc.tools, sc.tree.stepToolsOf(u, c.Wt.ID, c.Card.ID, chosen))
	}
	return sc.tools
}

func (sc *ShipChanges) noOpen() {}

func (v *CommitView) shipChoose(u *ShipView, wt core.Worktree, r changeRow, double bool) {
	t := v.Ship
	switch {
	case double && r.Kind == RowFile:
		u.OpenSource(wt.ID, r.Path, 0, 0)
		return
	case double:
		v.foldRow(wt.ID, r, !r.folded)
		return
	}
	if strings.HasPrefix(r.Id, "ship:srow:") {
		if key := t.stepOf[r.Id]; key != "" && t.pick != nil {
			t.pick(key)
			t.litID, t.litFor = r.Id, ""
		}
		return
	}
	if strings.HasPrefix(r.Id, "ship:noreview:in:") {
		v.foldRow(wt.ID, r, false)
		return
	}
	seg := v.shipFirstSeg(r)
	if seg != "" && t.jump != nil && t.jump(seg) {
		t.litID, t.litFor = r.Id, seg
		return
	}
	if key := t.stepOf[r.Id]; key != "" && t.pick != nil {
		t.pick(key)
		t.litID, t.litFor = r.Id, ""
	}
}

func (v *CommitView) shipRowMenu(u *ShipView, wt core.Worktree, r changeRow) []menus.MenuItem {
	t := v.Ship
	items := v.shipSeenItems(u, wt, r)
	if r.Kind == rowGroup && v.shipOf(&r).commit != "" {
		cm := t.commits[v.shipOf(&r).commit]
		if card, ok := u.State().ShipShown(wt.ID); ok {
			if own := u.shipCommitItems(wt, card, cm, t.newest, t.reword); len(own) > 0 {
				items = append(append(items, own...), menus.Separator())
			}
		}
		return append(items, menus.MenuItem{Id: "ship-copy-commit", Label: "Copy Commit ID", Action: func() { u.SetPendingCopy(cm.OID) }})
	}
	if r.Kind == RowFile {
		items = append(items,
			menus.MenuItem{Id: "ship-open-in-editor", Label: "Jump to Source", Action: func() { u.OpenSource(wt.ID, r.Path, 0, 0) }},
			menus.MenuItem{Id: "ship-copy-path", Label: "Copy Path", Action: func() { u.SetPendingCopy(r.Path) }},
		)
	}
	return append(items, v.TreeMenu(u, wt)...)
}

func (u *ShipView) shipCommitItems(wt core.Worktree, card core.ApprovalCard, cm core.ShipCommit, newest string, reword func(string)) []menus.MenuItem {
	if !card.Open() || cm.Pushed || cm.OID == "" {
		return nil
	}
	items := []menus.MenuItem{{Id: "ship-reword", Label: "Reword…", Hint: u.Hint(keymap.ShipReword), Of: keymap.ShipReword, Action: func() {
		if reword != nil {
			reword(cm.OID)
		}
	}}}
	if cm.OID == newest {
		items = append(items, menus.MenuItem{Id: "ship-undo-commit", Label: "Undo Commit", Hint: u.Hint(keymap.ShipUndoCommit), Of: keymap.ShipUndoCommit, Danger: true, Action: func() {
			u.Sink().Push(core.UndoCommit{WorktreeID: wt.ID, OID: cm.OID})
		}})
	}
	return items
}

func (u *ShipView) ShipCommitKey(undo bool) (run func(), no core.Notice) {
	name, id := "Reword Commit", "ship-reword"
	if undo {
		name, id = "Undo Commit", "ship-undo-commit"
	}
	say := func(why string) (func(), core.Notice) { return nil, core.Notice{Title: name, Body: why} }
	view, wt, card, ok := u.ShipTabView()
	if !ok || !card.Open() {
		return say("Open a worktree's Ship tab: its commits not pushed yet are reworded or undone there")
	}
	sc := u.ShipChangesOf(uiview.HomeShip)
	newest, oid := "", ""
	for _, c := range card.ShipCommits() {
		if !c.Pushed && newest == "" {
			newest = c.OID
		}
	}
	if g, _, _ := strings.Cut(sc.Ship.cur, "\x00"); !undo && sc.Card == card.ID && strings.HasPrefix(g, "ship:commit:") {
		oid = strings.TrimPrefix(g, "ship:commit:")
	}
	if oid == "" {
		oid = newest
	}
	i := slices.IndexFunc(card.ShipCommits(), func(c core.ShipCommit) bool { return c.OID == oid })
	if i < 0 {
		return say("Every commit of the ship is on the remote already: a pushed commit is not rewritten")
	}
	cm := card.ShipCommits()[i]
	it, ok := menus.Find(u.shipCommitItems(wt, card, cm, newest, sc.Ship.reword), id)
	if !ok {
		return say(cm.Short + " is on the remote already: a pushed commit is not rewritten")
	}
	return func() {
		if !undo && view != core.ShipViewChanges {
			if tab, ok := u.State().ActiveTab(); ok {
				u.SetShipView(u.ShipOf(card.ID), tab.Active().ID, core.ShipViewChanges)
			}
		}
		it.Action()
	}, core.Notice{}
}

func (v *CommitView) shipDraftMenu(u *ShipView, wt core.Worktree, r changeRow) []menus.MenuItem {
	items := append(v.shipSeenItems(u, wt, r), v.fileMenu(u, wt, r)...)
	if pin, ok := wt.Changes.Pin(r.Path); ok && pin.Newer() {
		items = append([]menus.MenuItem{{Id: "ship-take-newer", Label: "Take Newer", Action: func() {
			if step, ok := shipCommitStep(v.Ship.card); ok {
				u.Sink().Push(core.TakeNewerOnDisk{WorktreeID: wt.ID, Paths: []string{r.Path}, CardID: v.Ship.card.ID, ItemID: step.ID})
			}
		}}, menus.Separator()}, items...)
	}
	return items
}

func (u *ShipView) ShipChangesAction(a keymap.Action, wt core.Worktree) bool {
	return u.ShipChangesActionIn(uiview.HomeShip, a, wt)
}

func (u *ShipView) ShipChangesActionIn(k uiview.HomeKind, a keymap.Action, wt core.Worktree) bool {
	sc := u.ShipSteps[k]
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
	if card, ok := u.State().ShipShown(wt.ID); ok && a == keymap.CommentOnLines && u.ShipOf(card.ID).HoverStep != "" {
		u.NoteOnHoveredStep(wt, card, core.ShipViewChanges)
		return true
	}
	return false
}

func (u *ShipView) shipMarkReviewed(wt core.Worktree, sc *ShipChanges) {
	f := sc.file(u)
	if f == nil {
		return
	}
	rf := u.shipFileOf(wt, sc.Ship.read, f)
	on := rf.Mark != core.Reviewed
	u.shipSetReviewed(wt, []uiview.ShipReadFile{rf}, on)
	if !on {
		return
	}
	o := sc.Ship.Order
	for i := sc.at + 1; i < len(o) && o[i].Group == f.Group; i++ {
		if u.shipFileOf(wt, sc.Ship.read, &o[i]).Mark != core.Reviewed {
			sc.show(o[i].Seg)
			return
		}
	}
	if _, ok := sc.Ship.stepOf[f.Group]; ok {
		sc.walkStep(1)
		return
	}
	for i := sc.at + 1; i < len(o); i++ {
		if u.shipFileOf(wt, sc.Ship.read, &o[i]).Mark != core.Reviewed {
			sc.show(o[i].Seg)
			return
		}
	}
}

func (sc *ShipChanges) walkStep(d int) {
	t := sc.Ship
	steps := shipListSteps(t.card)
	if len(steps) == 0 {
		return
	}
	at := -1
	cur := sc.StepSel
	if cur == "" && sc.Ship.cur != "" {
		g, _, _ := strings.Cut(sc.Ship.cur, "\x00")
		cur = t.stepOf[g]
	}
	for i, st := range steps {
		if st.key == cur {
			at = i
		}
	}
	next := at + d
	switch {
	case cur == ShipReplyRow && d < 0:
		return
	case at < 0:
		next = 0
	case next < 0 && t.stepOf[ShipReplyRow] != "" && t.pick != nil:
		t.pick(ShipReplyRow)
		t.litID, t.litFor = ShipReplyRow, ""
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
		for _, f := range t.Order {
			if f.Group == gid && t.jump != nil && t.jump(f.Seg) {
				t.litID, t.litFor = gid, f.Seg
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

func (m *stepMessage) sync(u *ShipView, gtx layout.Context, card core.ApprovalCard, it core.ApprovalItem) {
	msg := it.CommitMessage()
	if m.step != it.ID && msg == "" && core.IsShipCaller(card.Caller) && card.Open() && u.Modal() == "" {
		gtx.Execute(key.FocusCmd{Tag: &m.ed})
	}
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
			u.Sink().Push(core.EditApprovalItem{CardID: card.ID, ItemID: it.ID, Key: core.ParamMessage, Value: text})
		}
	}
	m.ed.ReadOnly = !card.Open()
}

func (u *ShipView) shipCommitForm(gtx layout.Context, c *ShipCtx, sc *ShipChanges, maxH int, ofStep bool) layout.Dimensions {
	it, ok := shipRow(c.Card, core.RefCommit)
	if !ok || it.Step == nil || !c.Card.Open() && c.Card.State != core.CardRevising {
		return layout.Dimensions{}
	}
	if sc.rewordDone.Clicked(gtx) {
		sc.reword = ""
	}
	r := u.RowOf(c.Card, it, true)
	parts := make([]layout.Widget, 0, len(it.Facts)+3)
	order := make([]int, 0, len(it.Facts))
	for i, f := range it.Facts {
		if f.SecretWaits() {
			order = append(order, i)
		}
	}
	waits := len(order) > 0
	for i, f := range it.Facts {
		if !f.SecretWaits() {
			order = append(order, i)
		}
	}
	if waits && gtx.Constraints.Max.X < gtx.Dp(shipFormNarrow) {
		maxH = maxH * 3 / 2
	}
	for _, i := range order {
		f := it.Facts[i]
		if f.Kind == core.FactHeldBack || f.Kind == core.FactGenerated {
			continue
		}
		under := unit.Dp(theme.PadSmall)
		if f.SecretWaits() {
			under = shipNoticeGap
		}
		parts = append(parts, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Bottom: under}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.shipFact(gtx, c, it, fmt.Sprintf("ship:fact:%s:%d", it.RefOf(), i), f, false)
			})
		})
	}
	parts = append(parts, u.shipGeneratedParts(c)...)
	if cm, ok := sc.Ship.commits[sc.reword]; ok && sc.reword != "" && !cm.Pushed {
		key := core.RewordKey(cm.OID)
		ed, editable := u.FieldOf(c.Card, it, r, key, true)
		parts = append(parts, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Bottom: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
							layout.Flexed(1, u.Label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, "Reword "+cm.Short+", not pushed yet").Layout),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return u.LinkSized(gtx, &sc.rewordDone, "ship:reword-done", "Done", theme.TextSizeNote)
							}),
						)
					}),
					kit.Vspace(4),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.messageField(kit.OnPane(gtx), "ship:commit:"+cm.Short+":message", ed, editable, 96)
					}),
				)
			})
		})
	}
	if ofStep && c.hasStep && (len(c.step.Step.Files) > 0 || c.step.Step.Message != "") {
		sc.message.sync(u, gtx, c.Card, c.step)
		u.TabFollows(&sc.message.ed, shipFootRegion)
		parts = append(parts, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(u.Label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, "Commit message").Layout),
				kit.Vspace(4),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.messageField(kit.OnPane(gtx), "ship:message", &sc.message.ed, !c.Wt.Changes.Committing(), 120)
				}),
			)
		})
	}
	if len(parts) == 0 {
		return layout.Dimensions{}
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(kit.Hline(theme.Border)),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.Y = maxH
			gtx.Constraints.Min.Y = 0
			return u.MaterialList(gtx, &sc.form, len(parts), func(gtx layout.Context, i int) layout.Dimensions {
				top := 0
				if i == 0 {
					top = 10
				}
				return layout.Inset{Left: theme.Pad, Right: theme.Pad, Top: unit.Dp(top), Bottom: shipFormBottom(i, len(parts))}.Layout(gtx, parts[i])
			})
		}),
	)
}

const shipNoticeGap unit.Dp = 12

const shipFormNarrow unit.Dp = 320

func shipFormBottom(i, n int) unit.Dp {
	if i == n-1 {
		return 10
	}
	return 0
}

func (u *ShipView) shipUnexplained(c *ShipCtx) []string {
	if core.IsShipCaller(c.Card.Caller) || !c.Card.Open() {
		return nil
	}
	var out []string
	for _, l := range c.Card.ShipLeftOut() {
		if l.Why != "" || c.Wt.Changes.Ticked(l.Path, false) {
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
	return callee + " didn't say why it leaves out " + kit.Plural(len(paths), "change", "changes") + ": " + strings.Join(shown, ", ") + more
}

func unsentWords(n int) string {
	them := "them"
	if n == 1 {
		them = "it"
	}
	return kit.Plural(n, "note", "notes") + " not sent: Approve As It Is leaves " + them + " in the batch"
}

func (v *CommitView) shipSeenItems(u *ShipView, wt core.Worktree, r changeRow) []menus.MenuItem {
	if v.Ship == nil {
		return nil
	}
	var files []uiview.ShipReadFile
	if r.Kind == RowFile {
		if f, ok := v.Ship.read.file(v.shipOf(&r).seg); ok {
			files = []uiview.ShipReadFile{f}
		}
	} else {
		files = v.Ship.read.filesUnder(r)
	}
	return u.seenItems(wt, v.Ship.read, files, "ship-")
}

func shipPicked(card core.ApprovalCard, key string) (shipStepRef, bool) {
	if key == "" {
		return shipStepRef{}, false
	}
	return shipPickedIn(shipListSteps(card), key)
}

func shipPickedIn(steps []shipStepRef, key string) (shipStepRef, bool) {
	if key == "" {
		return shipStepRef{}, false
	}
	for _, st := range steps {
		if st.key == key && st.row {
			return st, true
		}
	}
	return shipStepRef{}, false
}

func (u *ShipView) shipStepPane(gtx layout.Context, c *ShipCtx, st shipStepRef) layout.Dimensions {
	k := 0
	if c.Tab == "" {
		k = 2
	}
	l := &c.St.stepsList[k]
	l.Axis = layout.Vertical
	kit.Fill(gtx, theme.Bg)
	head, rest := u.shipStepParts(gtx, c, *st.it)
	indent := 0
	return u.Area("ship:step-view:"+st.it.RefOf(), func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: kit.TabEdge, Right: kit.TabEdge, Top: 20, Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							d := u.StepNumber(gtx, st.n, theme.TextDim)
							indent = d.Size.X + gtx.Dp(10)
							return d
						}),
						kit.Hspace(10),
						layout.Flexed(1, head),
					)
				})
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if l.Position.First == 0 && l.Position.Offset <= 0 {
					return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, 1)}
				}
				return kit.Hline(theme.Border)(gtx)
			}),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return u.MaterialList(gtx, l, 1, func(gtx layout.Context, _ int) layout.Dimensions {
					in := layout.Inset{Left: kit.TabEdge, Right: kit.TabEdge, Bottom: 28}
					in.Left += gtx.Metric.PxToDp(indent)
					return in.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rest...)
					})
				})
			}),
		)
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

func (u *ShipView) ShipLand(k uiview.HomeKind, card core.ApprovalCard) {
	if sc := u.ShipChangesOf(k); sc.Card == card.ID {
		sc.StepSel = shipFirstStep(card)
	}
}

func (u *ShipView) ShipStepPaneShown(k uiview.HomeKind, card core.ApprovalCard) bool {
	sc := u.ShipSteps[k]
	if sc == nil || sc.Card != card.ID {
		return false
	}
	st, ok := shipPicked(card, sc.StepSel)
	return ok && st.it.Kind != core.KindCommit
}

func (sc *ShipChanges) MarkForTest() string {
	if sc == nil {
		return ""
	}
	return fmt.Sprint(sc.StepSel, sc.Ship.cur, sc.at, sc.pending, sc.reword)
}
