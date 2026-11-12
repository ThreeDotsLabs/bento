package ui

import (
	"slices"
	"strconv"
	"strings"
	"time"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/github"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type shipState struct {
	list, ovList                 widget.List
	rail                         widget.List
	partKeys                     []core.ID
	firstStep                    core.ID
	readAgain, takeNewer         widget.Clickable
	pushReread                   widget.Clickable
	pullAsk, pullMine            widget.Clickable
	pullUndo                     widget.Clickable
	others                       map[core.ID]*widget.Clickable
	openChanges                  widget.Clickable
	facts                        map[string]*shipFactRow
	target, otherBtn, readTarget widget.Clickable
	targets                      []widget.Clickable
	targetOpen, otherTarget      bool
	merge                        [3]widget.Clickable
	methodBtn                    widget.Clickable
	methodMenu                   menu
	compare                      widget.Clickable
	comparing                    bool
	autoOff, prTab, removeWT     widget.Clickable
	skipped                      widget.Clickable
	skippedOpen                  bool
	reject                       widget.Clickable
	asIs                         widget.Clickable
	showPR, closeTab             widget.Clickable
	sendNow                      map[core.ID]*widget.Clickable
	replies                      map[int]*shipReplyLine
	viewBtns                     [4]widget.Clickable
	viewPtrs                     [4]*widget.Clickable
	viewLabels                   [4]string
	viewIDs                      [4]string
	viewTips                     [4]string
	fileList                     ovFilesW
	viewFocus                    string
	seen                         map[string]int
	stepsList                    [4]widget.List
	notes                        shipNotesWidgets
	heads                        map[string]*hoverState
	hoverStep                    string
	read                         shipReadState
	pr                           *prForm
	mergeSt                      *shipMergeState
	conv                         *prTabView
	followBox                    mergeBox
	followList                   widget.List
	genW                         map[int]*shipGenWidgets
	ticked                       struct {
		key shipTickKey
		n   int
		ok  bool
	}
	changed struct {
		proposal int
		card     core.ID
		views    map[string]bool
		news     string
		newsFor  int
		newsCard core.ID
	}
}

func (u *UI) shipViews(card core.ApprovalCard) []string {
	i := 0
	if _, ok := u.state.AgentForPane(card.Caller); ok {
		i |= 1
	}
	if shipTabOpen(card) {
	} else if card.ShipPR() > 0 && (card.State == core.CardDone || card.Running()) {
		i |= 2 | 4
	}
	return shipViewSets[i]
}

var shipViewSets = func() [8][]string {
	var sets [8][]string
	for i := range sets {
		views := []string{core.ShipViewChanges}
		if i&2 != 0 {
			views = append(views, core.ShipViewPR)
		}
		if i&4 != 0 {
			views = append(views, core.ShipViewMerge)
		}
		if i&1 != 0 {
			views = append(views, core.ShipViewTerminal)
		}
		sets[i] = views
	}
	return sets
}()

func shipTabOpen(card core.ApprovalCard) bool {
	return card.Open() || card.State == core.CardRevising
}

func shownView(pane core.Pane, views []string) string {
	if slices.Contains(views, pane.View) {
		return pane.View
	}
	return views[0]
}

func (u *UI) setShipView(st *shipState, pane core.ID, v string) {
	u.sink.Push(core.SetPaneView{PaneID: pane, View: v})
	st.viewFocus = v
}

type shipFactRow struct{ first, second, third widget.Clickable }

func (u *UI) shipOf(id core.ID) *shipState {
	if u.ships == nil {
		u.ships = map[core.ID]*shipState{}
	}
	st, ok := u.ships[id]
	if !ok {
		if len(u.ships) > 8 {
			for k := range u.ships {
				if _, ok := u.state.Card(k); !ok {
					delete(u.ships, k)
				}
			}
		}
		st = &shipState{facts: map[string]*shipFactRow{},
			sendNow: map[core.ID]*widget.Clickable{}}
		st.list.Axis, st.ovList.Axis, st.rail.Axis = layout.Vertical, layout.Vertical, layout.Vertical
		st.methodMenu.area.Activation = pointer.ButtonPrimary
		st.methodMenu.area.AbsolutePosition = true
		u.ships[id] = st
	}
	return st
}

func (st *shipState) fact(id string) *shipFactRow {
	r, ok := st.facts[id]
	if !ok {
		r = &shipFactRow{}
		st.facts[id] = r
	}
	return r
}

func (st *shipState) send(id core.ID) *widget.Clickable {
	c, ok := st.sendNow[id]
	if !ok {
		c = &widget.Clickable{}
		st.sendNow[id] = c
	}
	return c
}

const (
	shipRailWidth unit.Dp = 270
	shipRailFrom  unit.Dp = 760
)

const shipSmallDiff = 12

type shipCtx struct {
	wt              core.Worktree
	step            core.ApprovalItem
	hasStep         bool
	card            core.ApprovalCard
	st              *shipState
	tab             core.ID
	callee          string
	ag              core.Agent
	hasAg           bool
	now             time.Time
	changes         gitdiff.Changes
	loaded          bool
	threads         []core.ID
	batch           int
	behind, headOut bool
	unexplained     []string
	read            *shipReadState
	home            *cardHome
	newer           core.ApprovalCard
}

func (u *UI) layoutShipTab(gtx layout.Context, wt core.Worktree, tab core.Tab) layout.Dimensions {
	card, ok := u.state.ShipShown(wt.ID)
	if !ok {
		return u.shipNothing(gtx, wt)
	}
	h := u.cardWidgets(card.ID).home(homeShip)
	card, newer := u.see(gtx, h, homeShip, card, false)
	c := u.newShipCtx(gtx, wt, card, tab.ID)
	c.headOut, c.home, c.newer, c.behind = true, h, newer, newer.ID != ""
	st := c.st
	pane := tab.Active()
	views := u.shipViews(card)
	view := shownView(pane, views)
	for i, v := range views {
		if st.viewBtns[i].Clicked(gtx) && view != v {
			u.setShipView(st, pane.ID, v)
		}
	}
	if st.viewFocus != "" && st.viewFocus == view {
		st.viewFocus = ""
		var tag event.Tag = &u.rootTag
		if view == core.ShipViewTerminal {
			tag = &u.term.state(card.Caller).tag
		}
		gtx.Execute(key.FocusCmd{Tag: tag})
	}
	if st.seen == nil {
		st.seen = map[string]int{}
	}
	st.seen[view] = max(st.seen[view], card.Proposal)
	st.hoverStep = ""
	if card.Open() && u.restoreNote(wt, "ship", card) {
		if d := wt.Review.Note; d.Context.Kind == core.ContextCard {
			for _, it := range card.Items {
				if it.RefOf() == d.Context.Ref && core.ShipStepView(it.Kind) != view {
					u.setShipView(st, pane.ID, core.ShipStepView(it.Kind))
				}
			}
		} else {
			if view != core.ShipViewChanges {
				u.setShipView(st, pane.ID, core.ShipViewChanges)
			}
			u.shipChangesOf(homeShip).showLater(d.Place, "")
		}
	}
	u.shipClicks(gtx, c)
	size := gtx.Constraints.Max
	gtx.Constraints = layout.Exact(size)
	fillRect(gtx, size, theme.Bg)
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.shipTabHead(gtx, c, views, view) }),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if !c.behind {
				return layout.Dimensions{}
			}
			return u.proposalBar(gtx, "ship:newer", "ship:show-newer", c.newer, &h.show, 28)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.shipNotesBar(gtx, c)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if a := u.shipAskOf(wt.ID); !a.open {
				return layout.Dimensions{}
			}
			return layout.Inset{Left: 28, Right: 28, Bottom: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.shipAskPanel(gtx, wt)
			})
		}),
		layout.Rigid(hline(theme.Border)),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min = gtx.Constraints.Max
			if c.behind {
				gtx = gtx.Disabled()
			}
			if view == core.ShipViewTerminal {
				return u.shipTerminalBody(gtx, c)
			}
			return u.shipViewBody(gtx, c, view)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.sendBackBox(gtx, c) }),
		layout.Rigid(hline(theme.Border)),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.shipFooter(gtx, c) }),
	)
}

func (u *UI) shipViewBody(gtx layout.Context, c *shipCtx, view string) layout.Dimensions {
	switch open := shipTabOpen(c.card); {
	case !open && view == core.ShipViewPR:
		return u.shipFollowConversation(gtx, c)
	case !open && view == core.ShipViewMerge:
		return u.shipFollowBox(gtx, c)
	case !open:
		return u.shipMain(gtx, c, true)
	case view == core.ShipViewPR, view == core.ShipViewMerge:
		return u.shipStepsBody(gtx, c, view)
	}
	return u.shipChangesBody(gtx, c)
}

func (u *UI) shipTabHead(gtx layout.Context, c *shipCtx, views []string, view string) layout.Dimensions {
	st := c.st
	btns, labels, ids, tips := st.viewPtrs[:len(views)], st.viewLabels[:len(views)], st.viewIDs[:len(views)], st.viewTips[:len(views)]
	on := 0
	for i, v := range views {
		btns[i] = &st.viewBtns[i]
		labels[i], ids[i], tips[i] = u.shipViewName(c, v)
		if v == view {
			on = i
		}
	}
	open := shipTabOpen(c.card)
	rows := make([]layout.FlexChild, 0, 8)
	rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if !u.shipMerged(c) {
					return layout.Dimensions{}
				}
				return layout.Inset{Right: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return smallIconColour(gtx, u.icons.pr, 20, theme.PRMerged)
				})
			}),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				ink := theme.Text
				if u.shipMerged(c) {
					ink = theme.PRMerged
				}
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						l := u.label(theme.FontUIMedium, theme.TextSizeDisplay, ink, u.shipTitle(c))
						l.MaxLines = 1
						return u.area("ship:title", l.Layout)(gtx)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if !open || c.card.Proposal < 2 {
							return layout.Dimensions{}
						}
						return layout.Inset{Left: theme.Pad}.Layout(gtx, u.area("ship:proposal", u.label(theme.FontUI, theme.TextSizeNote, theme.TextDim, "proposal "+itoa(c.card.Proposal)).Layout))
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if !u.state.CardPreparing(c.card) {
							return layout.Dimensions{}
						}
						return layout.Inset{Left: theme.Pad}.Layout(gtx, u.area("ship:preparing", u.label(theme.FontUI, theme.TextSizeNote, theme.TextDim, preparingWords(c.card)).Layout))
					}),
				)
			}),
			hspace(theme.Pad),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.segmentedTips(gtx, buttonRegular, "ship-view", btns, labels, ids, tips, on)
			}),
			hspace(theme.PadSmall+1),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				k := u.hint(keymap.ShipView)
				if k == "" {
					return layout.Dimensions{}
				}
				return u.keycap(gtx, k)
			}),
		)
	}))
	rows = append(rows, u.shipHeadLines(c)...)
	return layout.Inset{Left: 28, Right: 28, Top: 18, Bottom: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
	})
}

func (u *UI) shipHeadLines(c *shipCtx) []layout.FlexChild {
	if !shipTabOpen(c.card) {
		return []layout.FlexChild{vspace(theme.PadSmall), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			l := u.label(theme.FontUI, theme.TextSizeNote, theme.TextDim, u.shipSubtitle(c))
			l.MaxLines = 2
			return u.area("ship:subtitle", l.Layout)(gtx)
		})}
	}
	rows := []layout.FlexChild{vspace(theme.PadSmall), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		l := u.label(theme.FontUI, theme.TextSizeNote, theme.TextDim, u.shipStepsLine(c))
		l.MaxLines = 2
		return u.area("ship:steps-line", l.Layout)(gtx)
	})}
	if c.card.Open() {
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.shipCheckedLine(gtx, c) }))
	}
	rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.shipMoved(gtx, c) }))
	if shipRailNews(c.card) {
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.shipNews(gtx, c) }))
	}
	if c.card.Open() && c.card.CallerSaid != "" && !core.IsShipCaller(c.card.Caller) {
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.shipCallerSaid(gtx, c) }))
	}
	return rows
}

func (u *UI) shipViewName(c *shipCtx, v string) (string, string, string) {
	if !shipTabOpen(c.card) {
		switch v {
		case core.ShipViewTerminal:
			return "Terminal", v, ""
		case core.ShipViewPR:
			return "Pull request", v, "The pull request's conversation, as the PR tab shows it"
		case core.ShipViewMerge:
			if u.shipCheckFailed(c) {
				return "Merge · needs you", v, "A required check failed: send it to the agent, or look at its log"
			}
			return "Merge", v, "Where the pull request stands, live, with its merge"
		}
		return "Steps", v, ""
	}
	word := ""
	switch v {
	case core.ShipViewChanges:
		word = "Steps"
	case core.ShipViewPR:
		word = "Pull request"
		if !slices.ContainsFunc(c.card.Items, func(it core.ApprovalItem) bool {
			return it.Kind == core.KindOpenPR || it.Kind == core.KindShipReply
		}) {
			word = "Push"
		}
	case core.ShipViewMerge:
		word = "Merge"
	case core.ShipViewTerminal:
		return "Terminal", v, ""
	}
	switch {
	case c.card.Open() && c.card.WaitsForCaller():
		return word + " · waits for " + c.callee, v, shipWaitsForCallerWhy(c)
	case shipViewWaits(c.card, v):
		return word + " · needs you", v, "A step here waits for you before Approve can run"
	case v == core.ShipViewChanges && c.read != nil:
		if reviewed, total, _ := shipStepsRead(c.card, c.read); reviewed < total {
			return word + " · " + itoa(total-reviewed) + " to review", v, itoa(reviewed) + " of " + plural(total, "step", "steps") + " reviewed"
		}
	case c.card.Proposal > 1 && c.st.seen[v] < c.card.Proposal && c.st.viewChanged(c.card, v):
		return word + " · changed", v, "Proposal " + itoa(c.card.Proposal) + " changed what this tab shows since you looked"
	}
	return word, v, ""
}

func unreadSentence(n int) string {
	if n == 1 {
		return "1 file has changes you haven't read"
	}
	return itoa(n) + " files have changes you haven't read"
}

func shipViewWaits(card core.ApprovalCard, v string) bool {
	if !card.Open() || card.WaitsForCaller() {
		return false
	}
	for _, it := range card.Items {
		if it.Off || v != core.ShipViewChanges && core.ShipStepView(it.Kind) != v {
			continue
		}
		if it.Problem != "" {
			return true
		}
		for _, f := range it.Facts {
			if f.SecretWaits() {
				return true
			}
		}
	}
	return false
}

func (st *shipState) viewChanged(card core.ApprovalCard, v string) bool {
	ch := &st.changed
	if ch.views == nil || ch.proposal != card.Proposal || ch.card != card.ID {
		ch.proposal, ch.card = card.Proposal, card.ID
		ch.views = map[string]bool{}
		for _, view := range []string{core.ShipViewChanges, core.ShipViewPR, core.ShipViewMerge} {
			ch.views[view] = shipViewChanged(card, view)
		}
	}
	return ch.views[v]
}

func shipViewChanged(card core.ApprovalCard, v string) bool {
	for _, ch := range card.Changed {
		_, title, _ := strings.Cut(ch, " ")
		for _, it := range card.Items {
			if it.Title == title && core.ShipStepView(it.Kind) == v {
				return true
			}
		}
	}
	for _, it := range card.Items {
		if core.ShipStepView(it.Kind) == v && len(it.Was) > 0 {
			now := shipFieldsNow(it)
			for _, key := range shipCompareKeys(it) {
				if was, ok := it.Was[key]; ok && was != now[key] {
					return true
				}
			}
		}
	}
	return false
}

func (u *UI) shipTerminalBody(gtx layout.Context, c *shipCtx) layout.Dimensions {
	_, _, pane, ok := u.state.Pane(c.card.Caller)
	if !ok {
		return layout.Dimensions{Size: gtx.Constraints.Max}
	}
	return u.area("ship:terminal:"+string(pane.ID), func(gtx layout.Context) layout.Dimensions {
		return u.term.layout(u, gtx, pane, u.shells(pane.ID))
	})(gtx)
}

func (u *UI) shipStepsBody(gtx layout.Context, c *shipCtx, view string) layout.Dimensions {
	parts := make([]layout.Widget, 0, 6)
	n := 0
	for _, it := range c.card.Items {
		if !it.Kind.Ships() {
			continue
		}
		n++
		if core.ShipStepView(it.Kind) != view {
			continue
		}
		num, it := n, it
		parts = append(parts, func(gtx layout.Context) layout.Dimensions { return u.shipStep(gtx, c, num, it) })
	}
	if view == core.ShipViewPR {
		for _, d := range u.droppedLines(c.card, &u.cardWidgets(c.card.ID).moments, "ship", 0) {
			parts = append(parts, d)
		}
	}
	k := 0
	if view == core.ShipViewMerge {
		k = 1
	}
	if c.tab == "" {
		k += 2
	}
	l := &c.st.stepsList[k]
	l.Axis = layout.Vertical
	return u.materialList(gtx, l, len(parts), func(gtx layout.Context, i int) layout.Dimensions {
		top := unit.Dp(0)
		if i == 0 {
			top = 6
		}
		return layout.Inset{Left: 28, Right: 28, Top: top, Bottom: shipBottomPad(i, len(parts))}.Layout(gtx, parts[i])
	})
}

func (u *UI) cycleShipView() {
	tab, ok := u.state.ActiveTab()
	if !ok || tab.Kind() != core.PaneShip {
		return
	}
	wt, ok := u.state.ActiveWorktree()
	if !ok {
		return
	}
	card, ok := u.state.ShipShown(wt.ID)
	if !ok {
		return
	}
	pane := tab.Active()
	views := u.shipViews(card)
	at := max(slices.Index(views, shownView(pane, views)), 0)
	u.setShipView(u.shipOf(card.ID), pane.ID, views[(at+1)%len(views)])
}

func (st *shipState) headHover(ref string) *hoverState {
	if st.heads == nil {
		st.heads = map[string]*hoverState{}
	}
	h := st.heads[ref]
	if h == nil {
		h = &hoverState{}
		st.heads[ref] = h
	}
	return h
}

func (u *UI) shipTabView() (string, core.Worktree, core.ApprovalCard, bool) {
	tab, ok := u.state.ActiveTab()
	if !ok || tab.Kind() != core.PaneShip {
		return "", core.Worktree{}, core.ApprovalCard{}, false
	}
	wt, ok := u.state.ActiveWorktree()
	if !ok {
		return "", core.Worktree{}, core.ApprovalCard{}, false
	}
	card, ok := u.state.ShipShown(wt.ID)
	if !ok {
		return "", core.Worktree{}, core.ApprovalCard{}, false
	}
	return shownView(tab.Active(), u.shipViews(card)), wt, card, true
}

func (u *UI) newShipCtx(gtx layout.Context, wt core.Worktree, card core.ApprovalCard, tab core.ID) *shipCtx {
	c := &shipCtx{wt: wt, card: card, st: u.shipOf(card.ID), tab: tab, callee: u.cardCallee(card), now: gtx.Now}
	c.stepDraft()
	c.ag, c.hasAg = u.state.AgentForPane(card.Caller)
	if u.changes != nil {
		c.changes, c.loaded = u.changes.Changes(wt.ID)
	}
	c.threads, c.batch = u.cardBatch(card)
	if core.IsShipCaller(card.Caller) {
		c.threads, c.batch, c.callee = nil, 0, ""
	}
	c.unexplained = u.shipUnexplained(c)
	c.read = u.shipRead(c)
	return c
}

func (u *UI) shipClicks(gtx layout.Context, c *shipCtx) {
	st, card := c.st, c.card
	head, push := st.readAgain.Clicked(gtx), st.pushReread.Clicked(gtx)
	if (head || push) && card.Open() {
		u.sink.Push(core.ReadCardAgain{CardID: card.ID})
	}
	if st.takeNewer.Clicked(gtx) && card.Open() && c.hasStep {
		u.sink.Push(core.TakeNewerOnDisk{WorktreeID: c.wt.ID, CardID: card.ID, ItemID: c.step.ID})
	}
	if st.target.Clicked(gtx) {
		st.targetOpen = !st.targetOpen
	}
	if st.compare.Clicked(gtx) {
		st.comparing = !st.comparing
	}
	if st.reject.Clicked(gtx) && (card.Open() || card.State == core.CardRevising || card.State == core.CardInterrupted) {
		u.sink.Push(core.RejectCard{CardID: card.ID, At: c.now})
	}
	w := u.cardWidgets(card.ID)
	u.momentClicks(gtx, card, &w.moments)
	if w.approve.Clicked(gtx) || st.asIs.Clicked(gtx) {
		u.shipApprove(c)
	}
	if w.send.Clicked(gtx) {
		u.shipSendBack(c)
	}
	if w.sendBack.Clicked(gtx) && !c.behind {
		u.openSendBack(card)
	}
	if w.cont.Clicked(gtx) && card.State == core.CardInterrupted {
		u.sink.Push(core.ContinueCard{CardID: card.ID, At: c.now})
	}
	if w.retry.Clicked(gtx) {
		if it, ok := firstUndone(card); ok {
			u.sink.Push(core.RetryCardFrom{CardID: card.ID, ItemID: it.ID, At: c.now})
		}
	}
	if w.skip.Clicked(gtx) {
		if f, ok := card.Failed(); ok {
			u.sink.Push(core.SkipAndGoOn{CardID: card.ID, ItemID: f.Item.ID, At: c.now})
		}
	}
	if w.dismiss.Clicked(gtx) {
		u.sink.Push(core.DismissCard{CardID: card.ID})
	}
	if st.closeTab.Clicked(gtx) && c.tab != "" {
		u.sink.Push(core.CloseTab{ID: c.tab})
	}
	if st.showPR.Clicked(gtx) {
		if n := card.ShipPR(); n > 0 {
			u.sink.Push(core.OpenPR{WorktreeID: c.wt.ID, Number: n, As: core.TabBranch})
		}
	}
	if st.removeWT.Clicked(gtx) {
		u.removeWorktree(u.spaceOfWorktree(c.wt.ID), c.wt)
	}
	for i, o := range shipMergeOptions(card) {
		if i < len(st.merge) && st.merge[i].Clicked(gtx) && card.Open() && o.Off == "" {
			if it, ok := shipRow(card, core.RefMerge); ok {
				u.sink.Push(core.EditApprovalItem{CardID: card.ID, ItemID: it.ID, Key: "when", Value: string(o.When)})
			}
		}
	}
}

func (u *UI) shipApprove(c *shipCtx) {
	if c.card.Open() && u.state.ShipBlocked(c.card) == "" && !c.behind && !u.cardDeaf(c.card, c.now) {
		u.sink.Push(core.ApproveCard{CardID: c.card.ID, At: c.now})
	}
}

func (u *UI) shipSendBack(c *shipCtx) {
	if c.card.Open() && c.batch > 0 && !c.behind && !u.cardDeaf(c.card, c.now) {
		u.sink.Push(core.ReviseCard{CardID: c.card.ID, Threads: c.threads, At: c.now})
	}
}

func (u *UI) shipChord(gtx layout.Context, send bool) {
	tab, ok := u.state.ActiveTab()
	if !ok || tab.Kind() != core.PaneShip {
		return
	}
	wt, ok := u.state.ActiveWorktree()
	if !ok {
		return
	}
	if a := u.shipAskOf(wt.ID); a.open && gtx.Source.Focused(&a.ed) {
		u.shipAskSend(wt)
		return
	}
	card, ok := u.state.ShipShown(wt.ID)
	if !ok {
		return
	}
	u.shipDecide(gtx, wt, card, send)
}

func (u *UI) shipDecide(gtx layout.Context, wt core.Worktree, card core.ApprovalCard, send bool) {
	if !card.Open() {
		return
	}
	c := &shipCtx{wt: wt, card: card, st: u.shipOf(card.ID), now: gtx.Now}
	c.stepDraft()
	c.threads, c.batch = u.cardBatch(card)
	if core.IsShipCaller(card.Caller) {
		c.threads, c.batch = nil, 0
	}
	if u.composerChord(gtx, wt, send) {
		return
	}
	bypass := shipBypasses(card)
	switch {
	case send && bypass && c.batch == 0:
		u.shipApprove(c)
	case send || c.batch > 0:
		u.shipSendBack(c)
	case bypass:
		u.sink.Push(core.AddNotice{Notice: core.Notice{Title: "⌘↩ doesn't merge past the rules", Body: "The merge bypasses " + shipBase(card) + "'s rules: ⌥⌘↩ or the red button approves it.",
			Info: true, Until: gtx.Now.Add(5 * time.Second)}})
	default:
		u.shipApprove(c)
	}
}

func shipBypasses(card core.ApprovalCard) bool {
	return slices.ContainsFunc(card.Items, func(it core.ApprovalItem) bool { return !it.Off && it.Bypasses() })
}

func shipRow(card core.ApprovalCard, ref string) (core.ApprovalItem, bool) {
	for _, it := range card.Items {
		if it.RefOf() == ref {
			return it, true
		}
	}
	return core.ApprovalItem{}, false
}

func shipMergeOptions(card core.ApprovalCard) []core.MergeOption {
	it, ok := shipRow(card, core.RefMerge)
	if !ok || it.Step == nil || it.Step.Merge == nil {
		return nil
	}
	return it.Step.Merge.Options()
}

func (u *UI) shipTitle(c *shipCtx) string {
	branch := c.wt.Branch
	switch c.card.State {
	case core.CardApplying:
		return shipRunningWords(c.card, branch)
	case core.CardDone:
		if _, failed := firstUndone(c.card); failed {
			return shipRunningWords(c.card, branch) + " stopped"
		}
		pushed := slices.ContainsFunc(c.card.Items, func(it core.ApprovalItem) bool {
			return it.Kind == core.KindPush && it.Result == core.ResultDone
		})
		p := u.shipPROf(c)
		return shipDoneTitle(branch, cmpOr(p.detail.PR.BaseRef, shipBase(c.card)), pushed, p)
	case core.CardRejected:
		return "You discarded the proposal for " + branch
	case core.CardWithdrawn:
		return c.callee + " withdrew its proposal for " + branch
	case core.CardRevising:
		return "Sent back to " + c.callee
	case core.CardInterrupted:
		return u.cardTitle(c.card)
	}
	if core.IsShipCaller(c.card.Caller) {
		return "Ship " + branch
	}
	return shipWantsWords(c.callee, c.card, branch)
}

func shipDoneTitle(branch, base string, pushed bool, p shipPRNow) string {
	n := "#" + strconv.Itoa(p.n)
	switch {
	case p.merged:
		return "Merged into " + base
	case p.closed:
		return n + " closed without merging"
	case p.n == 0 && pushed:
		return "Pushed " + branch
	case p.n == 0:
		return "Committed on " + branch
	case !p.read && p.auto:
		return "Auto-merge on: " + n + " merges when GitHub allows it"
	case !p.read:
		return n + " is open"
	}
	st := github.StandingOf(p.detail)
	var once []string
	switch {
	case st.Approvals == 1:
		once = append(once, "it's approved")
	case st.Approvals > 1:
		once = append(once, "it has "+itoa(st.Approvals)+" more approvals")
	}
	if st.Checking > 0 {
		once = append(once, plural(st.Checking, "check passes", "checks pass"))
	}
	if st.Update {
		once = append(once, "its branch is updated")
	}
	auto := ""
	if p.auto {
		auto = "Auto-merge on: "
	}
	switch {
	case len(st.Blocked) > 0:
		return auto + n + " is blocked: " + strings.Join(st.Blocked, ", ")
	case p.auto && len(once) > 0:
		return auto + n + " merges once " + andWords(once)
	case p.auto:
		return auto + n + " merges when GitHub allows it"
	case st.Approvals > 0:
		return "Waiting for review on " + n
	case st.Tally.Running > 0:
		return n + " waits for " + plural(st.Tally.Running, "check", "checks")
	case p.detail.PR.Draft:
		return n + " is a draft"
	case st.CanMerge:
		return n + " is ready to merge"
	}
	return n + " is open"
}

func andWords(parts []string) string {
	if len(parts) < 2 {
		return strings.Join(parts, "")
	}
	return strings.Join(parts[:len(parts)-1], ", ") + " and " + parts[len(parts)-1]
}

func (u *UI) shipSubtitle(c *shipCtx) string {
	sp := u.spaceOfWorktree(c.wt.ID)
	lead := sp.Name
	if pr := firstLineOf(shipPRTitle(c.card)); pr != "" {
		lead += " · " + pr
	}
	switch c.card.State {
	case core.CardPending:
		if core.IsShipCaller(c.card.Caller) {
			return lead + " · drafted from what is here; everything here is editable"
		}
		return lead + " · everything here is editable"
	case core.CardApplying:
		return lead + " · one step after another; a step that needs one that fails is not run"
	case core.CardRevising:
		return "It is told what you suggested and sees the card as you left it. Its next proposal comes here."
	case core.CardRejected, core.CardWithdrawn:
		return "Nothing ran."
	case core.CardDone:
		who := "approved by you " + ago(c.now, c.card.Decided)
		if !c.hasAg {
			return who
		}
		if c.card.Delivered {
			return who + " · " + c.callee + " has the result"
		}
		return who + " · " + c.callee + " gets the result when its turn allows"
	}
	return lead
}

func (u *UI) shipMerged(c *shipCtx) bool {
	return c.card.State == core.CardDone && u.shipPROf(c).merged
}

func shipBase(card core.ApprovalCard) string {
	for _, it := range card.Items {
		if it.Step != nil && it.Step.Base != "" {
			return it.Step.Base
		}
	}
	return "the base"
}

func shipPRTitle(card core.ApprovalCard) string {
	if it, ok := shipRow(card, core.RefOpenPR); ok {
		return it.Param("title")
	}
	return ""
}

func (u *UI) shipMain(gtx layout.Context, c *shipCtx, narrow bool) layout.Dimensions {
	parts := make([]layout.Widget, 0, 10)
	parts = append(parts, func(gtx layout.Context) layout.Dimensions { return u.shipHead(gtx, c) })
	if c.card.Running() || c.card.State == core.CardDone {
		parts = append(parts, u.shipOutcome(gtx, c)...)
		return u.materialList(gtx, c.list(), len(parts), func(gtx layout.Context, i int) layout.Dimensions {
			return layout.Inset{Left: 28, Right: 28, Top: shipTopPadOf(c, i), Bottom: shipBottomPad(i, len(parts))}.Layout(gtx, parts[i])
		})
	}
	n := 0
	morph := (*rowMorph)(nil)
	if c.home != nil && c.home.morph.active() {
		morph = &c.home.morph
	}
	keys := c.st.partKeys[:0]
	for range parts {
		keys = append(keys, "")
	}
	if morph != nil {
		for _, e := range morph.entries(c.card.Items) {
			e := e
			it := core.ApprovalItem{}
			if e.i >= 0 {
				it = c.card.Items[e.i]
			} else {
				it = morph.leavingItem(e.id)
			}
			if !it.Kind.Ships() {
				continue
			}
			if e.i >= 0 {
				n++
			}
			num := n
			keys = append(keys, e.id)
			parts = append(parts, func(gtx layout.Context) layout.Dimensions {
				return morph.draw(u, gtx, u.frameN, e.id, func(gtx layout.Context) layout.Dimensions {
					if e.i < 0 {
						from := *c
						from.card = morph.from
						return u.shipStep(gtx.Disabled(), &from, num, it)
					}
					return u.shipStep(gtx, c, num, it)
				})
			})
		}
	} else {
		for _, it := range c.card.Items {
			if !it.Kind.Ships() {
				continue
			}
			n++
			num, it := n, it
			keys = append(keys, it.ID)
			parts = append(parts, func(gtx layout.Context) layout.Dimensions { return u.shipStep(gtx, c, num, it) })
		}
	}
	for _, d := range u.droppedLines(c.card, &u.cardWidgets(c.card.ID).moments, "ship", 0) {
		keys = append(keys, "")
		parts = append(parts, d)
	}
	c.st.partKeys = keys
	if c.behind {
		gtx = gtx.Disabled()
	}
	l := c.list()
	if morph != nil {
		anchorPart(l, keys, c.st.firstStep)
	}
	dims := u.materialList(gtx, l, len(parts), func(gtx layout.Context, i int) layout.Dimensions {
		return layout.Inset{Left: 28, Right: 28, Top: shipTopPadOf(c, i), Bottom: shipBottomPad(i, len(parts))}.Layout(gtx, parts[i])
	})
	c.st.firstStep = ""
	if i := l.Position.First; i >= 0 && i < len(keys) {
		c.st.firstStep = keys[i]
	}
	if morph != nil {
		morph.finish(u, gtx, u.frameN)
	}
	return dims
}

func anchorPart(l *widget.List, keys []core.ID, first core.ID) {
	if first == "" || l.Position.First == 0 && l.Position.Offset == 0 {
		return
	}
	for i, k := range keys {
		if k == first {
			l.Position.First = i
			return
		}
	}
}

func shipTopPad(i int) unit.Dp {
	if i == 0 {
		return 18
	}
	return 0
}

func shipTopPadOf(c *shipCtx, i int) unit.Dp {
	if c.headOut {
		return 0
	}
	return shipTopPad(i)
}

func shipBottomPad(i, n int) unit.Dp {
	if i == n-1 {
		return 24
	}
	return 0
}

func (u *UI) shipHead(gtx layout.Context, c *shipCtx) layout.Dimensions {
	var children []layout.FlexChild
	if !c.headOut {
		children = append(children,
			layout.Rigid(u.area("ship:title", u.label(theme.FontUIMedium, theme.TextSizeDisplay, theme.Text, u.shipTitle(c)).Layout)),
			vspace(theme.PadSmall),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				l := u.label(theme.FontUI, theme.TextSizeNote, theme.TextDim, u.shipSubtitle(c))
				l.MaxLines = 2
				return u.area("ship:subtitle", l.Layout)(gtx)
			}),
		)
	}
	if c.card.Open() {
		if n := len(c.wt.Changes.NewerOnDisk()); n > 0 && c.wt.Changes.From == c.card.ID {
			children = append(children, vspace(theme.Pad), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.shipAmber(gtx, "ship:newer", plural(n, "file is", "files are")+" newer on disk than what you reviewed", &c.st.takeNewer, "ship:take-newer", "Take Newer")
			}))
		}
		for _, r := range c.card.ShipRolledBackOf() {
			children = append(children, vspace(theme.Pad), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.shipAmber(gtx, "ship:rolled-back:"+r.Path, rolledBackWords(c, r), nil, "", "")
			}))
		}
		if c.hasAg && worksOnSomethingElse(c.ag) {
			children = append(children, vspace(theme.Pad), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.shipAmber(gtx, "ship:working", c.callee+" is working: files may change", nil, "", "")
			}))
		}
	}
	children = append(children, vspace(theme.Pad))
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func worksOnSomethingElse(ag core.Agent) bool {
	return ag.Status == core.Working && !strings.HasSuffix(ag.Activity, "request_approval")
}

func (u *UI) shipAmber(gtx layout.Context, id, text string, btn *widget.Clickable, btnID, label string) layout.Dimensions {
	return u.box(gtx, theme.Batch, theme.WarnTint, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return smallIconColour(gtx, u.icons.info, 15, theme.Batch) }),
			hspace(theme.PadSmall+2),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				l := u.label(theme.FontUI, theme.TextSize, theme.Text, text)
				l.MaxLines = 2
				return u.area(id, l.Layout)(gtx)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if btn == nil {
					return layout.Dimensions{}
				}
				return layout.Inset{Left: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.button(gtx, btn, btnID, label, false)
				})
			}),
		)
	})
}

func shipStepName(it core.ApprovalItem) string {
	switch it.Kind {
	case core.KindCommit:
		return "Commit"
	case core.KindPush:
		return "Push"
	case core.KindOpenPR:
		return "Pull request"
	case core.KindMergeOn:
		return "Merge"
	case core.KindShipReply:
		return "Reply"
	}
	return it.Title
}

func shipChoice(card core.ApprovalCard) (core.ApprovalItem, bool) {
	if !card.Open() || card.WaitsForCaller() {
		return core.ApprovalItem{}, false
	}
	for _, it := range card.Items {
		if it.Kind.Ships() && !it.Off && it.Problem != "" {
			return it, true
		}
	}
	return core.ApprovalItem{}, false
}

func (u *UI) shipScrollToChoice(card core.ApprovalCard) {
	it, ok := shipChoice(card)
	if !ok {
		return
	}
	at := 2
	for _, x := range card.Items {
		if x.ID == it.ID {
			break
		}
		if x.Kind.Ships() {
			at++
		}
	}
	u.shipOf(card.ID).ovList.ScrollTo(at)
}

func (c *shipCtx) list() *widget.List {
	if c.tab == "" {
		return &c.st.ovList
	}
	return &c.st.list
}

func (c *shipCtx) stepDraft() {
	c.step, c.hasStep = shipCommitStep(c.card)
	if c.hasStep {
		c.wt.Changes = stepChanges(c.wt.Changes, c.card, c.step)
	}
}

func shipCommitStep(card core.ApprovalCard) (core.ApprovalItem, bool) {
	for _, it := range card.CommitSteps() {
		if it.Result != core.ResultDone {
			return it, true
		}
	}
	return core.ApprovalItem{}, false
}

func stepChanges(real core.Changes, card core.ApprovalCard, it core.ApprovalItem) core.Changes {
	d := it.CommitDraft()
	d.NotSecrets, d.Selected, d.Run = real.NotSecrets, real.Selected, real.Run
	d.From, d.By = card.ID, card.CallerName
	return d
}

func (u *UI) shipStepsLine(c *shipCtx) string {
	total := len(shipListSteps(c.card))
	into := ""
	switch n := c.card.ShipPR(); {
	case n > 0:
		into = " into PR #" + itoa(n)
	default:
		if it, ok := shipRow(c.card, core.RefPush); ok && it.Step != nil && it.Step.Target.Remote != "" {
			into = " to " + it.Step.Target.String()
		}
	}
	if into != "" {
		if it, ok := shipRow(c.card, core.RefPush); ok && it.Step != nil && it.Step.HeadRepo != "" {
			into += " on " + it.Step.HeadRepo
		}
	}
	return plural(total, "step", "steps") + into
}

func (st *shipState) otherList(id core.ID) *widget.Clickable {
	if st.others == nil {
		st.others = map[core.ID]*widget.Clickable{}
	}
	b, ok := st.others[id]
	if !ok {
		b = new(widget.Clickable)
		st.others[id] = b
	}
	return b
}
