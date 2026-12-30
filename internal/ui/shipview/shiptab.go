package shipview

import (
	"slices"
	"strings"
	"time"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/forge"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/asksheet"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type ShipState struct {
	List, OvList                 widget.List
	rail                         widget.List
	read                         kit.ReadingList
	readL                        *layout.List
	partKeys                     []core.ID
	firstStep                    core.ID
	readAgain, takeNewer         widget.Clickable
	pushReread                   widget.Clickable
	toAsked                      widget.Clickable
	leaveOut                     widget.Clickable
	foot                         footArrival
	pullAsk, pullMine            widget.Clickable
	pullUndo                     widget.Clickable
	signIn                       widget.Clickable
	way                          approveWay
	signInRoom                   bool
	LookAgain, SSO               widget.Clickable
	others                       map[core.ID]*widget.Clickable
	linesFilled                  string
	linesSteps                   []string
	openChanges                  widget.Clickable
	facts                        map[string]*shipFactRow
	target, otherBtn, readTarget widget.Clickable
	targets                      []widget.Clickable
	targetRadios                 []*widget.Clickable
	targetOpen, otherTarget      bool
	merge                        [3]widget.Clickable
	methodBtn                    widget.Clickable
	methodMenu                   menus.Menu
	compare                      widget.Clickable
	comparing                    bool
	autoOff, prTab, removeWT     widget.Clickable
	prWeb                        widget.Clickable
	skipped                      widget.Clickable
	skippedOpen                  bool
	Reject                       widget.Clickable
	AsIs                         widget.Clickable
	showPR, closeTab             widget.Clickable
	sendNow                      map[core.ID]*widget.Clickable
	replies                      map[int]*shipReplyLine
	replyRows                    []asksheet.Row
	replyCol                     asksheet.Column
	viewBtns                     [4]widget.Clickable
	viewPtrs                     [4]*widget.Clickable
	viewLabels                   [4]string
	viewIDs                      [4]string
	viewTips                     [4]string
	viewFocus                    string
	seen                         map[string]int
	stepsList                    [4]widget.List
	Notes                        shipNotesWidgets
	heads                        map[string]*uiview.HoverState
	HoverStep                    string
	Read                         shipReadState
	Pr                           *PrForm
	MergeSt                      *shipMergeState
	conv                         *PrTabView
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

func (u *ShipView) ShipViews(card core.ApprovalCard) []string {
	i := 0
	if _, ok := u.State().AgentForPane(card.Caller); ok {
		i |= 1
	}
	if uiview.ShipTabOpen(card) {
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

func shownView(pane core.Pane, views []string) string {
	if slices.Contains(views, pane.View) {
		return pane.View
	}
	return views[0]
}

func (u *ShipView) SetShipView(st *ShipState, pane core.ID, v string) {
	u.Sink().Push(core.SetPaneView{PaneID: pane, View: v})
	st.viewFocus = v
}

type shipFactRow struct {
	first, second, third widget.Clickable
	name, email          widget.Editor
}

func (u *ShipView) ShipOf(id core.ID) *ShipState {
	if u.Ships == nil {
		u.Ships = map[core.ID]*ShipState{}
	}
	st, ok := u.Ships[id]
	if !ok {
		if len(u.Ships) > 8 {
			for k := range u.Ships {
				if _, ok := u.State().Card(k); !ok {
					delete(u.Ships, k)
				}
			}
		}
		st = &ShipState{facts: map[string]*shipFactRow{},
			sendNow: map[core.ID]*widget.Clickable{}}
		st.List.Axis, st.OvList.Axis, st.rail.Axis = layout.Vertical, layout.Vertical, layout.Vertical
		st.methodMenu.Area.Activation = pointer.ButtonPrimary
		st.methodMenu.Area.AbsolutePosition = true
		u.Ships[id] = st
	}
	return st
}

func (st *ShipState) fact(id string) *shipFactRow {
	r, ok := st.facts[id]
	if !ok {
		r = &shipFactRow{}
		r.name.SingleLine, r.name.Submit = true, true
		r.email.SingleLine, r.email.Submit = true, true
		st.facts[id] = r
	}
	return r
}

func (st *ShipState) send(id core.ID) *widget.Clickable {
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

type ShipCtx struct {
	Wt              core.Worktree
	step            core.ApprovalItem
	hasStep         bool
	Card            core.ApprovalCard
	St              *ShipState
	Tab             core.ID
	Callee          string
	ag              core.Agent
	hasAg           bool
	Now             time.Time
	changes         gitdiff.Changes
	loaded          bool
	Threads         []core.ID
	Batch           int
	Behind, headOut bool
	unexplained     []string
	read            *shipReadState
	steps           []shipStepRef
	stepsOK         bool
	Home            *uiview.CardHome
	newer           core.ApprovalCard
}

func (u *ShipView) LayoutShipTab(gtx layout.Context, wt core.Worktree, tab core.Tab) layout.Dimensions {
	card, ok := u.State().ShipShown(wt.ID)
	if !ok || u.askedSince(wt.ID, card) {
		return u.shipNoCard(gtx, wt)
	}
	h := u.CardWidgets(card.ID).Home(uiview.HomeShip)
	card, newer := u.See(gtx, h, uiview.HomeShip, card, false)
	c := &u.tabCtx
	u.FillShipCtx(c, gtx, wt, card, tab.ID)
	c.headOut, c.Home, c.newer, c.Behind = true, h, newer, newer.ID != ""
	st := c.St
	pane := tab.Active()
	views := u.ShipViews(card)
	view := shownView(pane, views)
	for i, v := range views {
		if st.viewBtns[i].Clicked(gtx) && view != v {
			u.SetShipView(st, pane.ID, v)
		}
	}
	if st.viewFocus != "" && st.viewFocus == view {
		st.viewFocus = ""
		var tag event.Tag = u.RootFocusTag()
		if view == core.ShipViewTerminal {
			tag = u.ShipTermTag(card.Caller)
		}
		gtx.Execute(key.FocusCmd{Tag: tag})
	}
	if st.seen == nil {
		st.seen = map[string]int{}
	}
	st.seen[view] = max(st.seen[view], card.Proposal)
	st.HoverStep = ""
	if card.Open() && u.RestoreNote(wt, "ship", card) {
		if d := wt.Review.Note; d.Context.Kind == core.ContextCard {
			for _, it := range card.Items {
				if it.RefOf() == d.Context.Ref && core.ShipStepView(it.Kind) != view {
					u.SetShipView(st, pane.ID, core.ShipStepView(it.Kind))
				}
			}
		} else {
			if view != core.ShipViewChanges {
				u.SetShipView(st, pane.ID, core.ShipViewChanges)
			}
			u.ShipChangesOf(uiview.HomeShip).ShowLater(d.Place, "")
		}
	}
	u.ShipClicks(gtx, c)
	size := gtx.Constraints.Max
	gtx.Constraints = layout.Exact(size)
	kit.FillRect(gtx, size, theme.Bg)
	gtx = kit.OnPane(gtx)
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.shipTabHead(gtx, c, views, view) }),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if !c.Behind {
				return layout.Dimensions{}
			}
			return u.ProposalBar(gtx, "ship:newer", "ship:show-newer", c.newer, &h.Show, kit.TabEdge)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.ShipNotesBar(gtx, c)
		}),
		layout.Rigid(kit.Hline(theme.Border)),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min = gtx.Constraints.Max
			if c.Behind {
				gtx = gtx.Disabled()
			}
			if view == core.ShipViewTerminal {
				return u.shipTerminalBody(gtx, c)
			}
			return u.ShipViewBody(gtx, c, view)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.SendBackBox(gtx, c) }),
		layout.Rigid(kit.Hline(theme.Border)),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			dims := u.ShipFooter(gtx, c)
			u.ShipFootH = dims.Size.Y
			return dims
		}),
	)
}

func (u *ShipView) ShipViewBody(gtx layout.Context, c *ShipCtx, view string) layout.Dimensions {
	switch open := uiview.ShipTabOpen(c.Card); {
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

func (u *ShipView) shipTabHead(gtx layout.Context, c *ShipCtx, views []string, view string) layout.Dimensions {
	st := c.St
	btns, labels, ids, tips := st.viewPtrs[:len(views)], st.viewLabels[:len(views)], st.viewIDs[:len(views)], st.viewTips[:len(views)]
	on := 0
	for i, v := range views {
		btns[i] = &st.viewBtns[i]
		labels[i], ids[i], tips[i] = u.ShipViewName(c, v)
		if v == view {
			on = i
		}
	}
	open := uiview.ShipTabOpen(c.Card)
	rows := make([]layout.FlexChild, 0, 8)
	title := func(gtx layout.Context) layout.Dimensions {
		merged := u.shipMerged(c)
		ink := theme.Text
		if merged {
			ink = theme.PRMerged
		}
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if !merged {
					return layout.Dimensions{}
				}
				return layout.Inset{Right: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return kit.SmallIconColour(gtx, u.Icons().Pr, 20, theme.PRMerged)
				})
			}),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = 0
				l := u.Label(theme.FontUIBold, theme.TextSizeDisplay, ink, u.shipTitle(c))
				l.MaxLines = 2
				return u.Area("ship:title", l.Layout)(gtx)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if !open || c.Card.Proposal < 2 {
					return layout.Dimensions{}
				}
				return layout.Inset{Left: theme.Pad}.Layout(gtx, u.Area("ship:proposal", u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, "proposal "+uiview.Itoa(c.Card.Proposal)).Layout))
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if !u.State().CardPreparing(c.Card) {
					return layout.Dimensions{}
				}
				return layout.Inset{Left: theme.Pad}.Layout(gtx, u.Area("ship:preparing", u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, preparingWords(c.Card)).Layout))
			}),
		)
	}
	rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return u.TabHeadView(gtx, kit.TabHead{ID: "ship", TitleW: title, Actions: func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.SegmentedTips(gtx, kit.ButtonRegular, "ship-view", btns, labels, ids, tips, on)
				}),
				kit.Hspace(theme.Pad),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					k := u.Hint(keymap.ShipView)
					if k == "" {
						return layout.Dimensions{}
					}
					return u.Keycap(gtx, k)
				}),
			)
		}})
	}))
	rows = append(rows, u.ShipHeadLines(c)...)
	return layout.Inset{Left: kit.TabEdge, Right: kit.TabEdge, Top: kit.TabTop, Bottom: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
	})
}

func (u *ShipView) ShipHeadLines(c *ShipCtx) []layout.FlexChild {
	if !uiview.ShipTabOpen(c.Card) {
		return []layout.FlexChild{kit.Vspace(theme.PadSmall), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			l := u.Label(theme.FontUI, theme.TextSize, theme.TextDim, u.shipSubtitle(c))
			l.MaxLines, l.LineHeightScale = 2, theme.Leading
			return u.Area("ship:subtitle", l.Layout)(gtx)
		})}
	}
	rows := []layout.FlexChild{kit.Vspace(theme.PadSmall), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		line := u.Label(theme.FontUI, theme.TextSize, theme.TextDim, u.shipStepsLine(c)+".")
		line.MaxLines, line.LineHeightScale = 2, theme.Leading
		steps := u.Area("ship:steps-line", line.Layout)
		if !u.shipWorksOn(c) {
			return steps(gtx)
		}
		works := u.Label(theme.FontUI, theme.TextSize, theme.TextDim, c.Callee+" is working: files may change.")
		works.MaxLines = 2
		return uiview.FlowRow(gtx, 5, 2, steps, u.Area("ship:working", works.Layout))
	})}
	if c.Card.Open() {
		for _, name := range c.Card.NotItsWorktree() {
			l := core.PinLine{Where: core.ReachWords(core.ReachWorktree), What: name}
			rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: 3}.Layout(gtx, u.Area("ship:pin:"+name, u.Label(theme.FontUI, theme.TextSizeSmall, theme.Batch, u.pinText(gtx, l)).Layout))
			}))
		}
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.shipCheckedLine(gtx, c) }))
	}
	rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.shipAskedToo(gtx, c) }))
	rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.shipMoved(gtx, c) }))
	if shipRailNews(c.Card) {
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.shipNews(gtx, c) }))
	}
	if c.Card.Open() && c.Card.CallerSaid != "" && !core.IsShipCaller(c.Card.Caller) {
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.shipCallerSaid(gtx, c) }))
	}
	return rows
}

func (u *ShipView) ShipViewName(c *ShipCtx, v string) (string, string, string) {
	if !uiview.ShipTabOpen(c.Card) {
		switch v {
		case core.ShipViewTerminal:
			return "Terminal", v, ""
		case core.ShipViewPR:
			w := u.WordsOf(c.Wt.ID)
			return uiview.UpperFirst(w.PR), v, "The " + w.PR + "'s conversation, as the " + w.Short + " tab shows it"
		case core.ShipViewMerge:
			if u.shipCheckFailed(c) {
				return "Merge · needs you", v, "A required check failed: send it to the agent, or look at its log"
			}
			return "Merge", v, "Live " + u.WordsOf(c.Wt.ID).PR + " status and merge"
		}
		return "Steps", v, ""
	}
	word := ""
	switch v {
	case core.ShipViewChanges:
		word = "Steps"
	case core.ShipViewPR:
		word = uiview.UpperFirst(u.WordsOf(c.Wt.ID).PR)
		if !slices.ContainsFunc(c.Card.Items, func(it core.ApprovalItem) bool {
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
	case c.Card.Open() && c.Card.WaitsForCaller():
		return word + " · waits for " + c.Callee, v, shipWaitsForCallerWhy(c)
	case shipViewWaits(c.Card, v):
		return word + " · needs you", v, "A step needs your attention before you can approve"
	case v == core.ShipViewChanges && c.read != nil:
		if reviewed, total, _ := shipStepsRead(c.listSteps(), c.read); reviewed < total {
			return word + " · " + uiview.Itoa(total-reviewed) + " to review", v, uiview.Itoa(reviewed) + " of " + kit.Plural(total, "step", "steps") + " reviewed"
		}
	case c.Card.Proposal > 1 && c.St.seen[v] < c.Card.Proposal && c.St.viewChanged(c.Card, v):
		return word + " · changed", v, "Proposal " + uiview.Itoa(c.Card.Proposal) + " changed what this tab shows since you looked"
	}
	return word, v, ""
}

func unreadSentence(n int) string {
	if n == 1 {
		return "1 file has changes you haven't read"
	}
	return uiview.Itoa(n) + " files have changes you haven't read"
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

func (st *ShipState) viewChanged(card core.ApprovalCard, v string) bool {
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
			now := uiview.ShipFieldsNow(it)
			for _, key := range uiview.ShipCompareKeys(it) {
				if was, ok := it.Was[key]; ok && was != now[key] {
					return true
				}
			}
		}
	}
	return false
}

func (u *ShipView) shipTerminalBody(gtx layout.Context, c *ShipCtx) layout.Dimensions {
	_, _, pane, ok := u.State().Pane(c.Card.Caller)
	if !ok {
		return layout.Dimensions{Size: gtx.Constraints.Max}
	}
	return u.Area("ship:terminal:"+string(pane.ID), func(gtx layout.Context) layout.Dimensions {
		return u.ShipPaneTerminal(gtx, pane)
	})(gtx)
}

func (u *ShipView) shipStepsBody(gtx layout.Context, c *ShipCtx, view string) layout.Dimensions {
	parts := make([]layout.Widget, 0, 6)
	n := 0
	for _, it := range c.Card.Items {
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
		for _, d := range u.DroppedLines(c.Card, &u.CardWidgets(c.Card.ID).Moments, "ship", 0) {
			parts = append(parts, d)
		}
	}
	k := 0
	if view == core.ShipViewMerge {
		k = 1
	}
	if c.Tab == "" {
		k += 2
	}
	l := &c.St.stepsList[k]
	l.Axis = layout.Vertical
	c.readList(gtx, l, len(parts))
	return u.MaterialList(gtx, l, len(parts), func(gtx layout.Context, i int) layout.Dimensions {
		top := unit.Dp(0)
		if i == 0 {
			top = 6
		}
		return layout.Inset{Left: kit.TabEdge, Right: kit.TabEdge, Top: top, Bottom: shipBottomPad(i, len(parts))}.Layout(gtx, parts[i])
	})
}

func (u *ShipView) CycleShipView() {
	tab, ok := u.State().ActiveTab()
	if !ok || tab.Kind() != core.PaneShip {
		return
	}
	wt, ok := u.State().ActiveWorktree()
	if !ok {
		return
	}
	card, ok := u.State().ShipShown(wt.ID)
	if !ok {
		return
	}
	pane := tab.Active()
	views := u.ShipViews(card)
	at := max(slices.Index(views, shownView(pane, views)), 0)
	u.SetShipView(u.ShipOf(card.ID), pane.ID, views[(at+1)%len(views)])
}

func (st *ShipState) headHover(ref string) *uiview.HoverState {
	if st.heads == nil {
		st.heads = map[string]*uiview.HoverState{}
	}
	h := st.heads[ref]
	if h == nil {
		h = &uiview.HoverState{}
		st.heads[ref] = h
	}
	return h
}

func (u *ShipView) ShipTabView() (string, core.Worktree, core.ApprovalCard, bool) {
	tab, ok := u.State().ActiveTab()
	if !ok || tab.Kind() != core.PaneShip {
		return "", core.Worktree{}, core.ApprovalCard{}, false
	}
	wt, ok := u.State().ActiveWorktree()
	if !ok {
		return "", core.Worktree{}, core.ApprovalCard{}, false
	}
	card, ok := u.State().ShipShown(wt.ID)
	if !ok {
		return "", core.Worktree{}, core.ApprovalCard{}, false
	}
	return shownView(tab.Active(), u.ShipViews(card)), wt, card, true
}

func (u *ShipView) NewShipCtx(gtx layout.Context, wt core.Worktree, card core.ApprovalCard, tab core.ID) *ShipCtx {
	c := &ShipCtx{}
	u.FillShipCtx(c, gtx, wt, card, tab)
	return c
}

func (u *ShipView) FillShipCtx(c *ShipCtx, gtx layout.Context, wt core.Worktree, card core.ApprovalCard, tab core.ID) {
	steps := c.steps[:0]
	*c = ShipCtx{Wt: wt, Card: card, St: u.ShipOf(card.ID), Tab: tab, Callee: u.CardCallee(card), Now: gtx.Now, steps: steps}
	c.stepDraft()
	c.ag, c.hasAg = u.State().AgentForPane(card.Caller)
	if u.Changes() != nil {
		c.changes, c.loaded = u.Changes().Changes(wt.ID)
	}
	c.Threads, c.Batch = u.CardBatch(card)
	if core.IsShipCaller(card.Caller) {
		c.Threads, c.Batch, c.Callee = nil, 0, ""
	}
	c.unexplained = u.shipUnexplained(c)
	c.read = u.shipRead(c)
}

func (u *ShipView) ShipClicks(gtx layout.Context, c *ShipCtx) {
	st, card := c.St, c.Card
	u.footHoldsPresses(gtx, c)
	head, push := st.readAgain.Clicked(gtx), st.pushReread.Clicked(gtx)
	if (head || push) && card.Open() {
		u.Sink().Push(core.ReadCardAgain{CardID: card.ID})
	}
	if st.takeNewer.Clicked(gtx) && card.Open() && c.hasStep {
		u.Sink().Push(core.TakeNewerOnDisk{WorktreeID: c.Wt.ID, CardID: card.ID, ItemID: c.step.ID})
	}
	if st.target.Clicked(gtx) {
		st.targetOpen = !st.targetOpen
	}
	if st.compare.Clicked(gtx) {
		st.comparing = !st.comparing
	}
	if st.Reject.Clicked(gtx) && (card.Open() || card.State == core.CardRevising || card.State == core.CardInterrupted) {
		u.Sink().Push(core.RejectCard{CardID: card.ID, At: c.Now})
	}
	w := u.CardWidgets(card.ID)
	u.MomentClicks(gtx, card, &w.Moments)
	if w.Approve.Clicked(gtx) || st.AsIs.Clicked(gtx) {
		u.shipApprove(c)
	}
	if w.Send.Clicked(gtx) {
		u.ShipSendBack(c)
	}
	if w.SendBack.Clicked(gtx) && !c.Behind {
		u.OpenSendBack(card)
	}
	if w.Cont.Clicked(gtx) && card.State == core.CardInterrupted {
		u.Sink().Push(core.ContinueCard{CardID: card.ID, At: c.Now})
	}
	if w.Retry.Clicked(gtx) {
		if it, ok := uiview.FirstUndone(card); ok {
			u.Sink().Push(core.RetryCardFrom{CardID: card.ID, ItemID: it.ID, At: c.Now})
		}
	}
	if w.Skip.Clicked(gtx) {
		if f, ok := card.Failed(); ok {
			u.Sink().Push(core.SkipAndGoOn{CardID: card.ID, ItemID: f.Item.ID, At: c.Now})
		}
	}
	if w.Dismiss.Clicked(gtx) {
		u.Sink().Push(core.DismissCard{CardID: card.ID})
	}
	if st.closeTab.Clicked(gtx) && c.Tab != "" {
		u.Sink().Push(core.CloseTab{ID: c.Tab})
	}
	if st.showPR.Clicked(gtx) {
		if n := card.ShipPR(); n > 0 {
			u.Sink().Push(core.OpenPR{WorktreeID: c.Wt.ID, Number: n, As: core.TabBranch})
		}
	}
	if st.removeWT.Clicked(gtx) {
		u.RemoveWorktree(u.SpaceOfWorktree(c.Wt.ID), c.Wt)
	}
	for i, o := range shipMergeOptions(card) {
		if i < len(st.merge) && st.merge[i].Clicked(gtx) && card.Open() && o.Off == "" {
			if it, ok := shipRow(card, core.RefMerge); ok {
				u.Sink().Push(core.EditApprovalItem{CardID: card.ID, ItemID: it.ID, Key: "when", Value: string(o.When)})
			}
		}
	}
}

func (u *ShipView) shipApprove(c *ShipCtx) {
	if c.St.way.justLeft(u.LiveCard(c.Card).ActionLabel(), c.Now) {
		return
	}
	if c.Card.Open() && u.State().ShipBlocked(c.Card) == "" && u.ShipSignInWaits(c.Card) == "" && !c.Behind && !u.CardDeaf(c.Card, c.Now) {
		u.ApproveCard(core.ApproveCard{CardID: c.Card.ID, At: c.Now})
	}
}

func (u *ShipView) ShipSendBack(c *ShipCtx) {
	if c.Card.Open() && c.Batch > 0 && !c.Behind && !u.CardDeaf(c.Card, c.Now) {
		u.Sink().Push(core.ReviseCard{CardID: c.Card.ID, Threads: c.Threads, At: c.Now})
	}
}

func (u *ShipView) ShipChord(gtx layout.Context, send bool) {
	tab, ok := u.State().ActiveTab()
	if !ok || tab.Kind() != core.PaneShip {
		return
	}
	wt, ok := u.State().ActiveWorktree()
	if !ok {
		return
	}
	card, ok := u.State().ShipShown(wt.ID)
	if !ok {
		return
	}
	u.ShipDecide(gtx, wt, card, send)
}

func (u *ShipView) ShipDecide(gtx layout.Context, wt core.Worktree, card core.ApprovalCard, send bool) {
	if !card.Open() {
		return
	}
	c := &ShipCtx{Wt: wt, Card: card, St: u.ShipOf(card.ID), Now: gtx.Now}
	c.stepDraft()
	c.Threads, c.Batch = u.CardBatch(card)
	if core.IsShipCaller(card.Caller) {
		c.Threads, c.Batch = nil, 0
	}
	if u.ComposerChord(gtx, wt, send) {
		return
	}
	bypass := ShipBypasses(card)
	switch {
	case send && bypass && c.Batch == 0:
		u.shipApprove(c)
	case send || c.Batch > 0:
		u.ShipSendBack(c)
	case bypass:
		u.Sink().Push(core.AddNotice{Notice: core.Notice{Title: u.Hint(keymap.ShipApprove) + " doesn't merge past the rules", Body: "The merge bypasses " + shipBase(card) + "'s rules: " + u.Hint(keymap.ShipSendBack) + " or the red button approves it.",
			Info: true, Until: gtx.Now.Add(5 * time.Second)}})
	case u.shipWay(c):
		u.shipSignInPress(c)
	default:
		u.shipApprove(c)
	}
}

func ShipBypasses(card core.ApprovalCard) bool {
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

func (u *ShipView) shipTitle(c *ShipCtx) string {
	branch := c.Wt.Branch
	switch c.Card.State {
	case core.CardApplying:
		return shipRunningWords(c.Card, branch)
	case core.CardDone:
		if _, failed := uiview.FirstUndone(c.Card); failed {
			return shipRunningWords(c.Card, branch) + " stopped"
		}
		pushed := slices.ContainsFunc(c.Card.Items, func(it core.ApprovalItem) bool {
			return it.Kind == core.KindPush && it.Result == core.ResultDone
		})
		p := u.shipPROf(c)
		return shipDoneTitle(branch, kit.CmpOr(p.detail.PR.BaseRef, shipBase(c.Card)), pushed, p)
	case core.CardRejected:
		return "You discarded the proposal for " + branch
	case core.CardWithdrawn:
		return c.Callee + " withdrew its proposal for " + branch
	case core.CardRevising:
		return "Sent back to " + c.Callee
	case core.CardInterrupted:
		return u.CardTitle(c.Card)
	}
	if core.IsShipCaller(c.Card.Caller) {
		return "Ship " + branch
	}
	return shipWantsWords(c.Callee, c.Card, branch)
}

func shipDoneTitle(branch, base string, pushed bool, p shipPRNow) string {
	n := p.words().Ref(p.n)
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
		return "Auto-merge on: " + n + " merges when " + p.words().Site + " allows it"
	case !p.read:
		return n + " is open"
	}
	st := forge.StandingWith(p.detail, p.words())
	var once []string
	switch {
	case st.Approvals == 1:
		once = append(once, "it's approved")
	case st.Approvals > 1:
		once = append(once, "it has "+uiview.Itoa(st.Approvals)+" more approvals")
	}
	if st.Checking > 0 {
		once = append(once, kit.Plural(st.Checking, "check passes", "checks pass"))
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
		return auto + n + " merges once " + uiview.AndWords(once)
	case p.auto:
		return auto + n + " merges when " + p.words().Site + " allows it"
	case st.Approvals > 0:
		return "Waiting for review on " + n
	case st.Tally.Running > 0:
		return n + " waits for " + kit.Plural(st.Tally.Running, "check", "checks")
	case p.detail.PR.Draft:
		return n + " is a draft"
	case st.CanMerge:
		return n + " is ready to merge"
	}
	return n + " is open"
}

func (u *ShipView) shipSubtitle(c *ShipCtx) string {
	sp := u.SpaceOfWorktree(c.Wt.ID)
	lead := sp.Name
	if pr := uiview.FirstLineOf(shipPRTitle(c.Card)); pr != "" {
		lead += ", " + pr
	}
	switch c.Card.State {
	case core.CardPending:
		if core.IsShipCaller(c.Card.Caller) {
			return lead + ". Drafted from what is here; everything here is editable."
		}
		return lead + ". Everything here is editable."
	case core.CardApplying:
		return lead
	case core.CardRevising:
		return "It is told what you suggested and sees the card as you left it. Its next proposal comes here."
	case core.CardRejected, core.CardWithdrawn:
		return "Nothing ran."
	case core.CardDone:
		who := "Approved by you " + uiview.Ago(c.Now, c.Card.Decided) + "."
		if !c.hasAg {
			return who
		}
		if c.Card.Delivered {
			return who + " " + c.Callee + " has the result."
		}
		return who + " " + c.Callee + " gets the result when its turn allows."
	}
	return lead
}

func (u *ShipView) shipMerged(c *ShipCtx) bool {
	return c.Card.State == core.CardDone && u.shipPROf(c).merged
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

func (u *ShipView) shipMain(gtx layout.Context, c *ShipCtx, narrow bool) layout.Dimensions {
	parts := make([]layout.Widget, 0, 10)
	parts = append(parts, func(gtx layout.Context) layout.Dimensions { return u.shipHead(gtx, c) })
	if c.Card.Running() || c.Card.State == core.CardDone {
		parts = append(parts, u.shipOutcome(gtx, c)...)
		c.readList(gtx, c.list(), len(parts))
		return u.MaterialList(gtx, c.list(), len(parts), func(gtx layout.Context, i int) layout.Dimensions {
			return layout.Inset{Left: kit.TabEdge, Right: kit.TabEdge, Top: shipTopPadOf(c, i), Bottom: shipBottomPad(i, len(parts))}.Layout(gtx, parts[i])
		})
	}
	n := 0
	morph := (*uiview.RowMorph)(nil)
	if c.Home != nil && c.Home.Morph.Active() {
		morph = &c.Home.Morph
	}
	keys := c.St.partKeys[:0]
	for range parts {
		keys = append(keys, "")
	}
	if morph != nil {
		for _, e := range morph.Entries(c.Card.Items) {
			e := e
			it := core.ApprovalItem{}
			if e.I >= 0 {
				it = c.Card.Items[e.I]
			} else {
				it = morph.LeavingItem(e.Id)
			}
			if !it.Kind.Ships() {
				continue
			}
			if e.I >= 0 {
				n++
			}
			num := n
			keys = append(keys, e.Id)
			parts = append(parts, func(gtx layout.Context) layout.Dimensions {
				return morph.Draw(u.MorphHost(), gtx, u.FrameN(), e.Id, func(gtx layout.Context) layout.Dimensions {
					if e.I < 0 {
						from := *c
						from.Card = morph.From
						return u.shipStep(gtx.Disabled(), &from, num, it)
					}
					return u.shipStep(gtx, c, num, it)
				})
			})
		}
	} else {
		for _, it := range c.Card.Items {
			if !it.Kind.Ships() {
				continue
			}
			n++
			num, it := n, it
			keys = append(keys, it.ID)
			parts = append(parts, func(gtx layout.Context) layout.Dimensions { return u.shipStep(gtx, c, num, it) })
		}
	}
	for _, d := range u.DroppedLines(c.Card, &u.CardWidgets(c.Card.ID).Moments, "ship", 0) {
		keys = append(keys, "")
		parts = append(parts, d)
	}
	c.St.partKeys = keys
	if c.Behind {
		gtx = gtx.Disabled()
	}
	l := c.list()
	if morph != nil {
		anchorPart(l, keys, c.St.firstStep)
	}
	c.readList(gtx, l, len(parts))
	dims := u.MaterialList(gtx, l, len(parts), func(gtx layout.Context, i int) layout.Dimensions {
		return layout.Inset{Left: kit.TabEdge, Right: kit.TabEdge, Top: shipTopPadOf(c, i), Bottom: shipBottomPad(i, len(parts))}.Layout(gtx, parts[i])
	})
	c.St.firstStep = ""
	if i := l.Position.First; i >= 0 && i < len(keys) {
		c.St.firstStep = keys[i]
	}
	if morph != nil {
		morph.Finish(u.MorphHost(), gtx, u.FrameN())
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

func shipTopPadOf(c *ShipCtx, i int) unit.Dp {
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

func (u *ShipView) shipHead(gtx layout.Context, c *ShipCtx) layout.Dimensions {
	var children []layout.FlexChild
	if !c.headOut {
		children = append(children,
			layout.Rigid(u.Area("ship:title", u.Label(theme.FontUIMedium, theme.TextSizeDisplay, theme.Text, u.shipTitle(c)).Layout)),
			kit.Vspace(theme.PadSmall),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				l := u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, u.shipSubtitle(c))
				l.MaxLines = 2
				return u.Area("ship:subtitle", l.Layout)(gtx)
			}),
		)
	}
	if c.Card.Open() && len(c.Card.ChangedAfter) > 0 {
		children = append(children, kit.Vspace(theme.Pad), layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.shipChangedAfter(gtx, c) }))
	}
	if c.Card.Open() {
		if n := len(c.Wt.Changes.NewerOnDisk()); n > 0 && c.Wt.Changes.From == c.Card.ID {
			children = append(children, kit.Vspace(theme.Pad), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.shipAmber(gtx, "ship:newer", kit.Plural(n, "file is", "files are")+" newer on disk than what you reviewed", &c.St.takeNewer, "ship:take-newer", "Take Newer")
			}))
		}
		for _, r := range c.Card.ShipRolledBackOf() {
			children = append(children, kit.Vspace(theme.Pad), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.shipAmber(gtx, "ship:rolled-back:"+r.Path, rolledBackWords(c, r), nil, "", "")
			}))
		}
		if c.hasAg && worksOnSomethingElse(c.ag) {
			children = append(children, kit.Vspace(theme.Pad), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.shipAmber(gtx, "ship:working", c.Callee+" is working: files may change", nil, "", "")
			}))
		}
	}
	children = append(children, kit.Vspace(theme.Pad))
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func worksOnSomethingElse(ag core.Agent) bool {
	return ag.Status == core.Working && !strings.HasSuffix(ag.Activity, "request_approval")
}

func (u *ShipView) shipAmber(gtx layout.Context, id, text string, btn *widget.Clickable, btnID, label string) layout.Dimensions {
	return u.Box(gtx, theme.Batch, theme.WarnTint, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return kit.SmallIconColour(gtx, u.Icons().Info, 15, theme.Batch)
			}),
			kit.Hspace(theme.PadSmall+2),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				l := u.Label(theme.FontUI, theme.TextSize, theme.Text, text)
				l.MaxLines = 2
				return u.Area(id, l.Layout)(gtx)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if btn == nil {
					return layout.Dimensions{}
				}
				return layout.Inset{Left: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.Button(gtx, btn, btnID, label, false)
				})
			}),
		)
	})
}

func (u *ShipView) shipScrollToChoice(card core.ApprovalCard) {
	it, ok := uiview.ShipChoice(card)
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
	u.ShipOf(card.ID).OvList.ScrollTo(at)
}

func (c *ShipCtx) readList(gtx layout.Context, l *widget.List, n int) {
	if c.Tab == "" {
		return
	}
	c.St.read.Laid(gtx, n)
	c.St.readL = &l.List
}

func (u *ShipView) ShipTabScrolled() (first, offset int, ok bool) {
	st := u.tabCtx.St
	if st == nil || st.readL == nil {
		return 0, 0, false
	}
	return st.readL.Position.First, st.readL.Position.Offset, true
}

func (u *ShipView) ReadShipTab(e key.Event) bool {
	st := u.tabCtx.St
	if st == nil || st.readL == nil {
		return false
	}
	return st.read.Key(st.readL, e)
}

func (c *ShipCtx) list() *widget.List {
	if c.Tab == "" {
		return &c.St.OvList
	}
	return &c.St.List
}

func (c *ShipCtx) stepDraft() {
	c.step, c.hasStep = shipCommitStep(c.Card)
	if c.hasStep {
		c.Wt.Changes = stepChanges(c.Wt.Changes, c.Card, c.step)
	}
}

func (c *ShipCtx) listSteps() []shipStepRef {
	if !c.stepsOK {
		c.steps, c.stepsOK = appendListSteps(c.steps[:0], c.Card), true
	}
	return c.steps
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

func (u *ShipView) shipStepsLine(c *ShipCtx) string {
	total := 0
	for _, st := range c.listSteps() {
		if st.runs() && st.n > 0 {
			total++
		}
	}
	into := ""
	switch n := c.Card.ShipPR(); {
	case n > 0:
		w := u.WordsOf(c.Wt.ID)
		into = " into " + w.Short + " " + w.Ref(n)
	default:
		if it, ok := shipRow(c.Card, core.RefPush); ok && it.Step != nil && it.Step.Target.Remote != "" && it.OffReason() == "" {
			into = " to " + it.Step.Target.String()
		}
	}
	if into != "" {
		if it, ok := shipRow(c.Card, core.RefPush); ok && it.Step != nil && it.Step.HeadRepo != "" {
			into += " on " + it.Step.HeadRepo
		}
	}
	return kit.Plural(total, "step", "steps") + into
}

func (st *ShipState) otherList(id core.ID) *widget.Clickable {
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
